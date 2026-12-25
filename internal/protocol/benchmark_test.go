package protocol

import (
	"bufio"
	"bytes"
	"io"
	"strings"
	"testing"
)

func BenchmarkFrameSizes(b *testing.B) {
	for _, tc := range []struct {
		name string
		size int
	}{
		{"1KiB", 1 << 10},
		{"16KiB", 16 << 10},
		{"64KiB", 64 << 10},
		{"1MiB", MaxFrame},
	} {
		// Size includes the envelope, JSON string quotes and final newline.
		const prefix = `{"version":1,"id":1,"method":"echo","data":"`
		const suffix = "\"}\n"
		wire := []byte(prefix + strings.Repeat("x", tc.size-len(prefix)-len(suffix)) + suffix)
		frame, err := Receive(bufio.NewReader(bytes.NewReader(wire)))
		if err != nil {
			b.Fatal(err)
		}
		var check bytes.Buffer
		if err := Send(&check, frame); err != nil || !bytes.Equal(check.Bytes(), wire) {
			b.Fatalf("round trip failed for %s: %v", tc.name, err)
		}

		b.Run(tc.name+"/encode", func(b *testing.B) {
			b.SetBytes(int64(len(wire)))
			for b.Loop() {
				if err := Send(io.Discard, frame); err != nil {
					b.Fatal(err)
				}
			}
		})

		b.Run(tc.name+"/decode", func(b *testing.B) {
			src := bytes.NewReader(wire)
			reader := bufio.NewReader(src)
			b.SetBytes(int64(len(wire)))
			for b.Loop() {
				src.Reset(wire)
				reader.Reset(src)
				if _, err := Receive(reader); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
