package paircode

import (
	"strings"
	"testing"
)

func TestClosedAlphabet(t *testing.T) {
	if len(Alphabet) != 32 {
		t.Fatal("base32 alphabet changed")
	}
	for _, c := range Alphabet {
		if !Valid(strings.Repeat(string(c), 8)) {
			t.Fatal("canonical symbol refused")
		}
	}
	for _, s := range []string{"", "ABCDEFG", "ABCDEFGHI", "IIIIIIII", "OOOOOOOO", "11111111", "00000000", "abcdefgh", "ABCDEFG ", "ABCDEFG\n", "ÁBCDEFGH"} {
		if Valid(s) {
			t.Fatal("noncanonical code accepted")
		}
	}
}
