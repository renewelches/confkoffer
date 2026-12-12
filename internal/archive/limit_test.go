package archive

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// withMaxEntrySize lowers the entry cap for one test so the over-limit
// paths run without 128 MiB fixtures. Tests that call it must not run
// in parallel.
func withMaxEntrySize(t *testing.T, n int64) {
	t.Helper()
	old := maxEntrySize
	maxEntrySize = n
	t.Cleanup(func() { maxEntrySize = old })
}

func TestAddRejectsEntryOverLimit(t *testing.T) {
	withMaxEntrySize(t, 1024)

	w := NewWriter()
	err := w.Add("sub/too-big.env", 0o600, bytes.NewReader(make([]byte, 1025)))
	if !errors.Is(err, ErrEntryTooLarge) {
		t.Fatalf("Add err=%v, want ErrEntryTooLarge", err)
	}
	if !strings.Contains(err.Error(), "sub/too-big.env") {
		t.Errorf("error %q does not name the file", err)
	}
}

// An entry exactly at the limit must pack and unpack: both sides use
// the same boundary, so anything Add accepts, Unpack accepts.
func TestEntryAtLimitRoundTrips(t *testing.T) {
	withMaxEntrySize(t, 1024)

	body := bytes.Repeat([]byte("k=v\n"), 256) // exactly 1024 bytes
	w := NewWriter()
	if err := w.Add("at-limit.env", 0o600, bytes.NewReader(body)); err != nil {
		t.Fatalf("Add: %v", err)
	}
	blob, err := w.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}

	out := t.TempDir()
	if _, err := Unpack(blob, out, false); err != nil {
		t.Fatalf("Unpack: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(out, "at-limit.env"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, body) {
		t.Fatal("content mismatch at the size limit")
	}
}
