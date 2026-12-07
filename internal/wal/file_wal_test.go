package wal

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFileWALRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "000001.wal")

	w, err := Open(path, true)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	input := []Record{
		{Type: RecordTypePut, Key: []byte("user:1"), Value: []byte("Henrique")},
		{Type: RecordTypePut, Key: []byte("binary"), Value: []byte{0x00, '\n', '\r', 0xff}},
		{Type: RecordTypePut, Key: []byte("empty"), Value: []byte{}},
		{Type: RecordTypeDelete, Key: []byte("user:1")},
	}

	for _, rec := range input {
		if err := w.Append(rec); err != nil {
			t.Fatalf("Append(%q) failed: %v", rec.Key, err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	// Reopen and replay.
	w2, err := Open(path, false)
	if err != nil {
		t.Fatalf("reopen failed: %v", err)
	}
	defer func() { _ = w2.Close() }()

	var got []Record
	if err := w2.Replay(func(rec Record) error {
		got = append(got, rec)
		return nil
	}); err != nil {
		t.Fatalf("Replay failed: %v", err)
	}

	if len(got) != len(input) {
		t.Fatalf("expected %d records, got %d", len(input), len(got))
	}
	for i := range input {
		if got[i].Type != input[i].Type {
			t.Fatalf("record %d: want type %d, got %d", i, input[i].Type, got[i].Type)
		}
		if !bytes.Equal(got[i].Key, input[i].Key) {
			t.Fatalf("record %d: want key %q, got %q", i, input[i].Key, got[i].Key)
		}
		if !bytes.Equal(got[i].Value, input[i].Value) {
			t.Fatalf("record %d: want value %x, got %x", i, input[i].Value, got[i].Value)
		}
		if input[i].Type == RecordTypePut && len(input[i].Value) == 0 && got[i].Value == nil {
			t.Fatalf("record %d: expected non-nil empty value slice", i)
		}
	}
}

func TestFileWALDetectsBitFlipCRC(t *testing.T) {
	path := filepath.Join(t.TempDir(), "corrupt.wal")

	w, err := Open(path, false)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	if err := w.Append(Record{Type: RecordTypePut, Key: []byte("k1"), Value: []byte("value-one")}); err != nil {
		t.Fatalf("Append failed: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	// Flip a single bit in the last byte of the payload.
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	raw[len(raw)-1] ^= 0x01
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	w2, err := Open(path, false)
	if err != nil {
		t.Fatalf("reopen failed: %v", err)
	}
	defer func() { _ = w2.Close() }()

	err = w2.Replay(func(_ Record) error { return nil })
	if !errors.Is(err, ErrCorruptedRecord) {
		t.Fatalf("expected ErrCorruptedRecord on bit flip, got: %v", err)
	}
}

func TestFileWALTruncatesTornTailWrite(t *testing.T) {
	tests := []struct {
		name      string
		trimBytes int64
	}{
		{name: "truncated payload", trimBytes: 3},
		{name: "truncated header", trimBytes: 15},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "torn.wal")

			w, err := Open(path, false)
			if err != nil {
				t.Fatalf("Open failed: %v", err)
			}
			if err := w.Append(Record{Type: RecordTypePut, Key: []byte("k1"), Value: []byte("safe")}); err != nil {
				t.Fatalf("Append 1 failed: %v", err)
			}
			sizeAfterFirst := w.Size()

			if err := w.Append(Record{Type: RecordTypePut, Key: []byte("k2"), Value: []byte("partial-write")}); err != nil {
				t.Fatalf("Append 2 failed: %v", err)
			}
			sizeAfterSecond := w.Size()
			if err := w.Close(); err != nil {
				t.Fatalf("Close failed: %v", err)
			}

			// Simulate a crash mid-write on the second record by truncating trailing bytes.
			if err := os.Truncate(path, sizeAfterSecond-tc.trimBytes); err != nil {
				t.Fatalf("os.Truncate failed: %v", err)
			}

			w2, err := Open(path, false)
			if err != nil {
				t.Fatalf("reopen failed: %v", err)
			}

			var replayed []Record
			if err := w2.Replay(func(rec Record) error {
				replayed = append(replayed, rec)
				return nil
			}); err != nil {
				t.Fatalf("Replay failed: %v", err)
			}

			if len(replayed) != 1 || string(replayed[0].Key) != "k1" {
				t.Fatalf("expected only record k1 to survive, got %+v", replayed)
			}
			if w2.Size() != sizeAfterFirst {
				t.Fatalf("expected WAL truncated back to %d bytes, got %d", sizeAfterFirst, w2.Size())
			}

			// Subsequent appends after recovery must succeed and replay cleanly.
			if err := w2.Append(Record{Type: RecordTypePut, Key: []byte("k3"), Value: []byte("after-recovery")}); err != nil {
				t.Fatalf("Append after recovery failed: %v", err)
			}
			if err := w2.Close(); err != nil {
				t.Fatalf("Close failed: %v", err)
			}

			w3, err := Open(path, false)
			if err != nil {
				t.Fatalf("reopen 3 failed: %v", err)
			}
			defer func() { _ = w3.Close() }()

			var final []Record
			if err := w3.Replay(func(rec Record) error {
				final = append(final, rec)
				return nil
			}); err != nil {
				t.Fatalf("Replay 3 failed: %v", err)
			}
			if len(final) != 2 || string(final[0].Key) != "k1" || string(final[1].Key) != "k3" {
				t.Fatalf("expected [k1, k3] after recovery append, got %+v", final)
			}
		})
	}
}

func TestFileWALValidationAndClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "val.wal")
	w, err := Open(path, false)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	if err := w.Append(Record{Type: RecordTypePut, Key: nil, Value: []byte("x")}); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("expected ErrInvalidRecord for empty key, got %v", err)
	}
	if err := w.Append(Record{Type: RecordType(99), Key: []byte("k")}); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("expected ErrInvalidRecord for unknown type, got %v", err)
	}

	if err := w.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	// Idempotent Close.
	if err := w.Close(); err != nil {
		t.Fatalf("second Close failed: %v", err)
	}
	if err := w.Append(Record{Type: RecordTypePut, Key: []byte("k"), Value: []byte("v")}); !errors.Is(err, ErrClosed) {
		t.Fatalf("expected ErrClosed on Append after Close, got %v", err)
	}
}
