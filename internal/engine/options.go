package engine

import (
	"fmt"
	"strings"
)

const (
	// DefaultMemTableMaxBytes is the default MemTable size threshold before flushing to an SSTable (4 MiB).
	DefaultMemTableMaxBytes int64 = 4 * 1024 * 1024

	// DefaultCompactionThreshold is the default number of SSTables in a tier that triggers compaction.
	DefaultCompactionThreshold = 4

	// DefaultBloomFalsePositiveRate is the target Bloom filter false positive probability (1%).
	DefaultBloomFalsePositiveRate = 0.01
)

// Options configures the LSM-Tree storage engine.
type Options struct {
	// DataDir is the directory where WAL, SSTables, and MANIFEST files are stored.
	DataDir string

	// MemTableMaxBytes is the approximate byte size threshold at which the active
	// MemTable is frozen and flushed to disk as an immutable SSTable.
	MemTableMaxBytes int64

	// SyncWrites controls whether each WAL append calls fsync before returning.
	// When true, every acknowledged write is durable against power loss at the cost of higher latency.
	SyncWrites bool

	// CompactionThreshold defines how many SSTables in a tier trigger background compaction.
	CompactionThreshold int

	// BloomFalsePositiveRate is the target false-positive rate for per-SSTable Bloom filters (0 < rate < 1).
	BloomFalsePositiveRate float64
}

// DefaultOptions returns production-sensible defaults for a storage engine rooted at dataDir.
func DefaultOptions(dataDir string) Options {
	return Options{
		DataDir:                dataDir,
		MemTableMaxBytes:       DefaultMemTableMaxBytes,
		SyncWrites:             true,
		CompactionThreshold:    DefaultCompactionThreshold,
		BloomFalsePositiveRate: DefaultBloomFalsePositiveRate,
	}
}

// Validate checks that all option fields contain valid values.
func (o Options) Validate() error {
	if strings.TrimSpace(o.DataDir) == "" {
		return fmt.Errorf("%w: DataDir must not be empty", ErrInvalidOptions)
	}
	if o.MemTableMaxBytes <= 0 {
		return fmt.Errorf("%w: MemTableMaxBytes must be positive, got %d", ErrInvalidOptions, o.MemTableMaxBytes)
	}
	if o.CompactionThreshold < 2 {
		return fmt.Errorf("%w: CompactionThreshold must be at least 2, got %d", ErrInvalidOptions, o.CompactionThreshold)
	}
	if o.BloomFalsePositiveRate <= 0 || o.BloomFalsePositiveRate >= 1 {
		return fmt.Errorf(
			"%w: BloomFalsePositiveRate must be in (0, 1), got %v",
			ErrInvalidOptions,
			o.BloomFalsePositiveRate,
		)
	}
	return nil
}
