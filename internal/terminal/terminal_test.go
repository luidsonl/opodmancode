package terminal

import (
	"os"
	"strings"
	"testing"
)

func TestIsTerminal(t *testing.T) {
	if IsTerminal(strings.NewReader("input")) {
		t.Fatal("string reader must not be a terminal")
	}

	file, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatalf("open %s: %v", os.DevNull, err)
	}
	defer file.Close()
	if !IsTerminal(file) {
		t.Fatalf("%s must be detected as a character device", os.DevNull)
	}
}
