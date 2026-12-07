package engine

import (
	"errors"
	"testing"
)

func TestDefaultOptionsValid(t *testing.T) {
	opts := DefaultOptions("./data")
	if err := opts.Validate(); err != nil {
		t.Fatalf("expected DefaultOptions to be valid, got error: %v", err)
	}
}

func TestOptionsValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Options)
		wantErr bool
	}{
		{
			name:    "valid defaults",
			mutate:  func(_ *Options) {},
			wantErr: false,
		},
		{
			name: "empty data dir",
			mutate: func(o *Options) {
				o.DataDir = "   "
			},
			wantErr: true,
		},
		{
			name: "zero memtable size",
			mutate: func(o *Options) {
				o.MemTableMaxBytes = 0
			},
			wantErr: true,
		},
		{
			name: "negative memtable size",
			mutate: func(o *Options) {
				o.MemTableMaxBytes = -1024
			},
			wantErr: true,
		},
		{
			name: "compaction threshold below 2",
			mutate: func(o *Options) {
				o.CompactionThreshold = 1
			},
			wantErr: true,
		},
		{
			name: "bloom false positive rate zero",
			mutate: func(o *Options) {
				o.BloomFalsePositiveRate = 0
			},
			wantErr: true,
		},
		{
			name: "bloom false positive rate one",
			mutate: func(o *Options) {
				o.BloomFalsePositiveRate = 1
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultOptions("/tmp/fagadb-test")
			tc.mutate(&opts)

			err := opts.Validate()
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected validation error, got nil")
				}
				if !errors.Is(err, ErrInvalidOptions) {
					t.Fatalf("expected ErrInvalidOptions, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected nil error, got %v", err)
			}
		})
	}
}
