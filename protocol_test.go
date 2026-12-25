package tcpguard

import (
	"bufio"
	"io"
	"strings"
	"testing"
)

func TestFrames(t *testing.T) {
	for _, test := range []struct {
		line string
		want error
	}{
		{"{}\n", nil}, {"{", io.EOF}, {"xxx\n", Invalid}, {strings.Repeat(" ", MaxFrame-3) + "{}\n", nil}, {strings.Repeat(" ", MaxFrame-2) + "{}\n", TooLarge},
	} {
		if _, e := receive(bufio.NewReaderSize(strings.NewReader(test.line), 16)); e != test.want {
			t.Errorf("%d bytes: got %v want %v", len(test.line), e, test.want)
		}
	}
}
