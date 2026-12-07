package wal

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
)

const (
	// headerSize is the fixed binary header size in bytes:
	// CRC32 (4B) + Type (1B) + KeyLen (4B) + ValLen (4B).
	headerSize = 4 + 1 + 4 + 4

	// MaxRecordSize bounds key+value bytes per WAL record (64 MiB) to guard against
	// OOM allocations when decoding corrupted headers.
	MaxRecordSize = 64 * 1024 * 1024
)

var (
	// ErrCorruptedRecord is returned when a WAL record fails header or CRC32 validation.
	ErrCorruptedRecord = errors.New("wal: corrupted record")

	// ErrInvalidRecord is returned when attempting to append a malformed record.
	ErrInvalidRecord = errors.New("wal: invalid record")

	// ErrClosed is returned when operating on a closed WAL file.
	ErrClosed = errors.New("wal: file is closed")
)

// FileWAL is an append-only binary Write-Ahead Log backed by an OS file.
// It implements both Writer and Reader so the engine can replay existing logs on startup
// and continue appending to the same file seamlessly.
type FileWAL struct {
	path       string
	file       *os.File
	writer     *bufio.Writer
	syncWrites bool
	size       int64
	closed     bool
}

// Compile-time interface checks.
var (
	_ Writer = (*FileWAL)(nil)
	_ Reader = (*FileWAL)(nil)
)

// Open opens or creates a binary WAL file at path.
func Open(path string, syncWrites bool) (*FileWAL, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, fmt.Errorf("wal: open %q: %w", path, err)
	}

	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("wal: stat %q: %w", path, err)
	}

	if _, err := f.Seek(0, io.SeekEnd); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("wal: seek end %q: %w", path, err)
	}

	return &FileWAL{
		path:       path,
		file:       f,
		writer:     bufio.NewWriter(f),
		syncWrites: syncWrites,
		size:       info.Size(),
	}, nil
}

// Path returns the filesystem path of the WAL file.
func (w *FileWAL) Path() string {
	return w.path
}

// Size returns the current persisted byte size of the WAL file.
func (w *FileWAL) Size() int64 {
	return w.size
}

// Append encodes rec into binary format with a CRC32 checksum and writes it to the WAL.
func (w *FileWAL) Append(rec Record) error {
	if w.closed {
		return ErrClosed
	}

	if err := validateRecord(rec); err != nil {
		return err
	}

	var val []byte
	if rec.Type == RecordTypePut {
		val = rec.Value
	}

	totalLen := headerSize + len(rec.Key) + len(val)
	buf := make([]byte, totalLen)

	buf[4] = byte(rec.Type)
	binary.BigEndian.PutUint32(buf[5:9], uint32(len(rec.Key)))
	binary.BigEndian.PutUint32(buf[9:13], uint32(len(val)))
	copy(buf[13:13+len(rec.Key)], rec.Key)
	copy(buf[13+len(rec.Key):], val)

	checksum := crc32.ChecksumIEEE(buf[4:])
	binary.BigEndian.PutUint32(buf[0:4], checksum)

	if _, err := w.writer.Write(buf); err != nil {
		return fmt.Errorf("wal: write record: %w", err)
	}
	if err := w.writer.Flush(); err != nil {
		return fmt.Errorf("wal: flush buffer: %w", err)
	}
	if w.syncWrites {
		if err := w.file.Sync(); err != nil {
			return fmt.Errorf("wal: fsync: %w", err)
		}
	}

	w.size += int64(totalLen)
	return nil
}

// Replay reads all valid records from the beginning of the WAL file in order and invokes fn
// for each record. If a torn trailing write is detected (unexpected EOF mid-header or mid-payload),
// the file is truncated back to the end of the last valid record so future appends stay clean.
// A CRC32 mismatch or invalid header returns ErrCorruptedRecord.
func (w *FileWAL) Replay(fn func(Record) error) error {
	if w.closed {
		return ErrClosed
	}
	if err := w.writer.Flush(); err != nil {
		return fmt.Errorf("wal: flush before replay: %w", err)
	}
	if _, err := w.file.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("wal: seek start: %w", err)
	}

	reader := bufio.NewReader(w.file)
	var header [headerSize]byte
	var validOffset int64
	truncated := false

	for {
		_, err := io.ReadFull(reader, header[:])
		if err == io.EOF {
			break
		}
		if err == io.ErrUnexpectedEOF {
			truncated = true
			break
		}
		if err != nil {
			return fmt.Errorf("wal: read header at offset %d: %w", validOffset, err)
		}

		expectedCRC := binary.BigEndian.Uint32(header[0:4])
		recType := RecordType(header[4])
		keyLen := binary.BigEndian.Uint32(header[5:9])
		valLen := binary.BigEndian.Uint32(header[9:13])

		if err := validateHeader(recType, keyLen, valLen); err != nil {
			return fmt.Errorf("%w: offset %d: %v", ErrCorruptedRecord, validOffset, err)
		}

		payloadLen := int(keyLen) + int(valLen)
		payload := make([]byte, payloadLen)
		if _, err := io.ReadFull(reader, payload); err != nil {
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				truncated = true
				break
			}
			return fmt.Errorf("wal: read payload at offset %d: %w", validOffset, err)
		}

		h := crc32.NewIEEE()
		_, _ = h.Write(header[4:])
		_, _ = h.Write(payload)
		if actualCRC := h.Sum32(); actualCRC != expectedCRC {
			return fmt.Errorf(
				"%w: offset %d: crc mismatch (got 0x%08x, want 0x%08x)",
				ErrCorruptedRecord,
				validOffset,
				actualCRC,
				expectedCRC,
			)
		}

		key := payload[:keyLen:keyLen]
		var val []byte
		if recType == RecordTypePut {
			if valLen == 0 {
				val = []byte{}
			} else {
				val = payload[keyLen:]
			}
		}

		validOffset += int64(headerSize) + int64(payloadLen)

		if fn != nil {
			if err := fn(Record{
				Type:  recType,
				Key:   key,
				Value: val,
			}); err != nil {
				return err
			}
		}
	}

	if truncated {
		if err := w.file.Truncate(validOffset); err != nil {
			return fmt.Errorf("wal: truncate torn tail to %d: %w", validOffset, err)
		}
		if err := w.file.Sync(); err != nil {
			return fmt.Errorf("wal: sync after truncate: %w", err)
		}
	}

	if _, err := w.file.Seek(validOffset, io.SeekStart); err != nil {
		return fmt.Errorf("wal: seek to valid offset %d: %w", validOffset, err)
	}
	w.size = validOffset
	w.writer.Reset(w.file)
	return nil
}

// Sync flushes buffered writes and invokes fsync on the underlying file.
func (w *FileWAL) Sync() error {
	if w.closed {
		return ErrClosed
	}
	if err := w.writer.Flush(); err != nil {
		return fmt.Errorf("wal: flush: %w", err)
	}
	if err := w.file.Sync(); err != nil {
		return fmt.Errorf("wal: fsync: %w", err)
	}
	return nil
}

// Close flushes pending writes and closes the underlying file. Calling Close more than once is a no-op.
func (w *FileWAL) Close() error {
	if w.closed {
		return nil
	}
	w.closed = true

	flushErr := w.writer.Flush()
	closeErr := w.file.Close()
	if flushErr != nil {
		return fmt.Errorf("wal: flush on close: %w", flushErr)
	}
	if closeErr != nil {
		return fmt.Errorf("wal: close file: %w", closeErr)
	}
	return nil
}

func validateRecord(rec Record) error {
	if rec.Type != RecordTypePut && rec.Type != RecordTypeDelete {
		return fmt.Errorf("%w: unsupported record type %d", ErrInvalidRecord, rec.Type)
	}
	if len(rec.Key) == 0 {
		return fmt.Errorf("%w: key must not be empty", ErrInvalidRecord)
	}
	valLen := 0
	if rec.Type == RecordTypePut {
		valLen = len(rec.Value)
	}
	if uint64(len(rec.Key))+uint64(valLen) > MaxRecordSize {
		return fmt.Errorf("%w: record payload exceeds max size %d", ErrInvalidRecord, MaxRecordSize)
	}
	return nil
}

func validateHeader(recType RecordType, keyLen, valLen uint32) error {
	if recType != RecordTypePut && recType != RecordTypeDelete {
		return fmt.Errorf("unknown record type %d", recType)
	}
	if keyLen == 0 {
		return errors.New("zero key length")
	}
	if recType == RecordTypeDelete && valLen != 0 {
		return fmt.Errorf("delete record has non-zero value length %d", valLen)
	}
	if uint64(keyLen)+uint64(valLen) > MaxRecordSize {
		return fmt.Errorf("record payload %d exceeds max size %d", uint64(keyLen)+uint64(valLen), MaxRecordSize)
	}
	return nil
}
