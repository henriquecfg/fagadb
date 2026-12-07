package engine

import "errors"

var (
	// ErrKeyNotFound is returned when a key does not exist or was deleted via a tombstone.
	ErrKeyNotFound = errors.New("engine: key not found")

	// ErrEmptyKey is returned when an operation receives an empty or nil key.
	ErrEmptyKey = errors.New("engine: key must not be empty")

	// ErrClosed is returned when an operation is attempted on a closed engine instance.
	ErrClosed = errors.New("engine: database is closed")

	// ErrCorruptedRecord is returned when an on-disk WAL or SSTable record fails validation.
	ErrCorruptedRecord = errors.New("engine: corrupted record")

	// ErrInvalidOptions is returned when database configuration options are invalid.
	ErrInvalidOptions = errors.New("engine: invalid options")
)
