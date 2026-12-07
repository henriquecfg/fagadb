package memtable

// Entry represents a single versioned record inside a MemTable.
type Entry struct {
	Key     []byte
	Value   []byte
	Deleted bool
}

// Iterator iterates over MemTable entries in ascending lexicographical key order.
type Iterator interface {
	Next() bool
	Seek(target []byte) bool
	Entry() Entry
}

// MemTable defines the in-memory sorted key-value table contract.
// Concrete implementations (such as Skip List) are introduced in Phase 1.
type MemTable interface {
	// Put inserts or updates key with value.
	Put(key, value []byte)

	// Get looks up key. If found is true and deleted is true, the entry is a tombstone.
	Get(key []byte) (value []byte, deleted bool, found bool)

	// Delete writes a tombstone entry for key.
	Delete(key []byte)

	// ApproximateSize returns the estimated memory footprint in bytes.
	ApproximateSize() int64

	// Len returns the number of keys currently stored (including tombstones).
	Len() int

	// Iterator returns an ordered iterator over all entries in the MemTable.
	Iterator() Iterator
}
