// Package protocol encodes and decodes bounded newline-delimited JSON frames.
package protocol

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"sync"
)

const (
	Version  = 1
	MaxFrame = 1 << 20
)

var (
	ErrTooLarge = errors.New("frame too large")
	ErrInvalid  = errors.New("invalid frame")
)

type Frame struct {
	Version int             `json:"version"`
	ID      uint64          `json:"id"`
	Method  string          `json:"method,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
	Error   string          `json:"error,omitempty"`
}

func Send(c io.Writer, f Frame) error {
	b, err := json.Marshal(f)
	if err != nil {
		return err
	}

	if len(b) >= MaxFrame {
		return ErrTooLarge
	}

	_, err = c.Write(append(b, '\n'))

	return err
}

// Only fragmented lines need scratch space. A slow or idle connection
// waiting for its first fragment holds no pooled buffer.
var fragments = sync.Pool{
	New: func() any { return new(bytes.Buffer) },
}

// Receive reads one bounded JSON line. Unmarshal copies RawMessage data,
// so the returned frame never borrows the reader or the scratch buffer.
func Receive(r *bufio.Reader) (Frame, error) {
	line, err := r.ReadSlice('\n')
	if len(line) > MaxFrame {
		return Frame{}, ErrTooLarge
	}
	if err == nil {
		return decode(line)
	}
	if !errors.Is(err, bufio.ErrBufferFull) {
		return Frame{}, err
	}

	buf := fragments.Get().(*bytes.Buffer)
	defer func() {
		// Clear credentials before another connection can reuse this storage.
		clear(buf.Bytes())
		buf.Reset()
		if buf.Cap() <= MaxFrame {
			fragments.Put(buf)
		}
	}()

	buf.Write(line)
	for {
		// ReadSlice may wait for its entire buffer before returning. Once the
		// frame is within one reader buffer of the limit, read one byte at a
		// time so an oversized peer cannot stall just past the boundary.
		if buf.Len()+r.Size() > MaxFrame {
			for {
				b, err := r.ReadByte()
				if err != nil {
					return Frame{}, err
				}
				if buf.Len()+1 > MaxFrame {
					return Frame{}, ErrTooLarge
				}
				buf.WriteByte(b)
				if b == '\n' {
					return decode(buf.Bytes())
				}
			}
		}

		part, err := r.ReadSlice('\n')
		if buf.Len()+len(part) > MaxFrame {
			return Frame{}, ErrTooLarge
		}
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
			return Frame{}, err
		}
		buf.Write(part)
		if err == nil {
			return decode(buf.Bytes())
		}
	}
}

func decode(line []byte) (Frame, error) {
	var f Frame
	if json.Unmarshal(line, &f) != nil {
		return Frame{}, ErrInvalid
	}
	return f, nil
}
