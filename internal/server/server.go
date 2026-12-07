package server

import (
	"context"
	"time"
)

const (
	// DefaultAddr is the default TCP bind address for the FagaDB server.
	DefaultAddr = "127.0.0.1:6380"

	// DefaultShutdownTimeout is the default grace period for closing active client connections.
	DefaultShutdownTimeout = 5 * time.Second
)

// Config holds TCP server configuration parameters.
type Config struct {
	Addr            string
	ShutdownTimeout time.Duration
}

// DefaultConfig returns sensible default settings for the TCP server.
func DefaultConfig() Config {
	return Config{
		Addr:            DefaultAddr,
		ShutdownTimeout: DefaultShutdownTimeout,
	}
}

// Server defines the lifecycle contract for the FagaDB network server.
type Server interface {
	ListenAndServe(ctx context.Context) error
}
