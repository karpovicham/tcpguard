package protocol

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"testing"
)

func FuzzReceive(f *testing.F) {
	for _, seed := range []string{"", "{}\n", "{", "invalid\n", "{}\n{}\n", "{\"version\":1,\"id\":1,\"method\":\"ping\"}\n"} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		frame, err := Receive(bufio.NewReaderSize(bytes.NewReader(data), 64))

		end := bytes.IndexByte(data, '\n')
		if end >= MaxFrame || end < 0 && len(data) > MaxFrame {
			if !errors.Is(err, ErrTooLarge) {
				t.Fatal("oversized frame accepted")
			}

			return
		}

		if end < 0 {
			if !errors.Is(err, io.EOF) {
				t.Fatal("expected incomplete frame")
			}

			return
		}

		if err != nil {
			if !errors.Is(err, ErrInvalid) {
				t.Fatal(err)
			}

			return
		}

		var wire bytes.Buffer
		if err := Send(&wire, frame); errors.Is(err, ErrTooLarge) {
			return
		} else if err != nil {
			t.Fatal(err)
		}

		encoded := bytes.Clone(wire.Bytes())

		decoded, err := Receive(bufio.NewReader(&wire))
		if err != nil {
			t.Fatal(err)
		}

		wire.Reset()

		if err := Send(&wire, decoded); err != nil || !bytes.Equal(encoded, wire.Bytes()) {
			t.Fatal("unstable encoding")
		}
	})
}

func BenchmarkFrameEncode(b *testing.B) {
	frame := Frame{Version: Version, ID: 42, Method: "ping"}
	for b.Loop() {
		if err := Send(io.Discard, frame); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFrameDecode(b *testing.B) {
	wire := []byte("{\"version\":1,\"id\":42,\"method\":\"ping\"}\n")
	src := bytes.NewReader(wire)

	reader := bufio.NewReader(src)
	for b.Loop() {
		src.Reset(wire)
		reader.Reset(src)

		if _, err := Receive(reader); err != nil {
			b.Fatal(err)
		}
	}
}
