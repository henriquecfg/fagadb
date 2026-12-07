package protocol

import "io"

// ValueType identifies the RESP2 frame type (see ADR 0004).
type ValueType byte

const (
	TypeSimpleString ValueType = '+'
	TypeError        ValueType = '-'
	TypeInteger      ValueType = ':'
	TypeBulkString   ValueType = '$'
	TypeArray        ValueType = '*'
)

// Value represents a decoded or outgoing RESP2 wire protocol value.
type Value struct {
	Type   ValueType
	Str    string
	Int    int64
	Bulk   []byte
	IsNull bool
	Array  []Value
}

// Command represents a parsed client command ready for execution against the engine.
type Command struct {
	Name string
	Args [][]byte
}

// Decoder reads RESP2 frames from a stream.
type Decoder interface {
	Decode() (Value, error)
}

// Encoder writes RESP2 frames to a stream.
type Encoder interface {
	Encode(w io.Writer, val Value) error
}
