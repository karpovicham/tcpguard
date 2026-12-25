package protocol

import (
	"bufio"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestFrames(t *testing.T) {
	for _, test := range []struct {
		line string
		want error
	}{
		{"{}\n", nil},
		{"{", io.EOF},
		{"xxx\n", ErrInvalid},
		{strings.Repeat(" ", MaxFrame-3) + "{}\n", nil},
		{strings.Repeat(" ", MaxFrame-2) + "{}\n", ErrTooLarge},
	} {
		if _, err := Receive(bufio.NewReaderSize(strings.NewReader(test.line), 16)); !errors.Is(err, test.want) {
			t.Errorf("%d bytes: got %v want %v", len(test.line), err, test.want)
		}
	}
}

func TestReceiveOwnsData(t *testing.T) {
	for _, size := range []int{16, 128} {
		first := `{"id":1,"data":"first payload"}` + "\n"
		second := `{"id":2,"data":"later payload"}` + "\n"
		r := bufio.NewReaderSize(strings.NewReader(first+strings.Repeat(second, 10)), size)
		f, err := Receive(r)
		if err != nil {
			t.Fatal(err)
		}
		for range 10 {
			next, err := Receive(r)
			if err != nil || next.ID != 2 || string(next.Data) != `"later payload"` {
				t.Fatal(next, err)
			}
		}
		if f.ID != 1 || string(f.Data) != `"first payload"` {
			t.Fatalf("earlier frame overwritten: %s", f.Data)
		}
	}
}

func TestReceiveAfterMalformedFragment(t *testing.T) {
	r := bufio.NewReaderSize(strings.NewReader(strings.Repeat("x", 100)+"\n"+`{"id":42,"method":"ping"}`+"\n"), 16)
	if _, err := Receive(r); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if f, err := Receive(r); err != nil || f.ID != 42 {
		t.Fatal(f, err)
	}
}

func TestConcurrentFragmentedFrames(t *testing.T) {
	for _, marker := range []string{"a", "b", "c", "d"} {
		t.Run(marker, func(t *testing.T) {
			t.Parallel()
			want := `"` + strings.Repeat(marker, 32<<10) + `"`
			line := `{"data":` + want + "}\n"
			reader := bufio.NewReader(strings.NewReader(strings.Repeat(line, 20)))
			for range 20 {
				frame, err := Receive(reader)
				if err != nil {
					t.Fatal(err)
				}
				if string(frame.Data) != want {
					t.Fatal("payload from another read")
				}
			}
		})
	}
}

// An oversized sender may leave the socket open without sending a newline.
func TestOversizedFrameDoesNotWaitForMoreInput(t *testing.T) {
	for _, size := range []int{4096, 4095} {
		src := io.MultiReader(strings.NewReader(strings.Repeat("x", MaxFrame+1)), unexpectedRead{t})
		if _, err := Receive(bufio.NewReaderSize(src, size)); !errors.Is(err, ErrTooLarge) {
			t.Fatalf("buffer size %d: got %v, want ErrTooLarge", size, err)
		}
	}
}

type unexpectedRead struct{ t *testing.T }

func (r unexpectedRead) Read([]byte) (int, error) {
	r.t.Fatal("read past the first oversized byte")
	return 0, io.EOF
}
