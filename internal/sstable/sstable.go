package sstable

// Entry represents a sorted key-value record stored inside an SSTable.
type Entry struct {
	Key     []byte
	Value   []byte
	Deleted bool
}

// Meta summarizes immutable metadata for an on-disk SSTable file.
type Meta struct {
	ID         uint64
	Path       string
	FileSize   int64
	EntryCount uint64
	MinKey     []byte
	MaxKey     []byte
}

// Iterator iterates over entries of an SSTable in ascending key order.
type Iterator interface {
	Next() bool
	Seek(target []byte) bool
	Entry() Entry
	Err() error
	Close() error
}

// Writer writes sorted entries sequentially to produce a new immutable SSTable.
type Writer interface {
	Add(entry Entry) error
	Finish() (Meta, error)
	Abort() error
}

// Reader provides concurrent-safe point lookups and range iteration over an immutable SSTable.
type Reader interface {
	Meta() Meta
	Get(key []byte) (value []byte, deleted bool, found bool, err error)
	Iterator() (Iterator, error)
	Close() error
}
