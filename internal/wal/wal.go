package wal

// RecordType distinguishes mutation kinds stored in the Write-Ahead Log.
type RecordType byte

const (
	// RecordTypePut represents an upsert (SET) mutation.
	RecordTypePut RecordType = 1

	// RecordTypeDelete represents a tombstone (DEL) mutation.
	RecordTypeDelete RecordType = 2
)

// Record represents a single binary mutation persisted in the WAL.
type Record struct {
	Type  RecordType
	Key   []byte
	Value []byte
}

// Writer appends mutation records sequentially to a WAL file.
type Writer interface {
	Append(rec Record) error
	Sync() error
	Close() error
}

// Reader replays persisted records sequentially during crash recovery.
type Reader interface {
	Replay(fn func(Record) error) error
	Close() error
}
