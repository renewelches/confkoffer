package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/renewelches/confkoffer/internal/archive"
	"github.com/renewelches/confkoffer/internal/scan"
)

// writeMatch creates a file under dir and returns the scan.Match pack
// would build for it.
func writeMatch(t *testing.T, dir, rel string, body []byte) scan.Match {
	t.Helper()
	abs := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, body, 0o600); err != nil {
		t.Fatal(err)
	}
	return scan.Match{AbsPath: abs, RelPath: rel, Mode: 0o600, Size: int64(len(body))}
}

// buildArchive must carry every file's full content into the archive.
// Nothing else exercises pack's file reading end to end.
func TestBuildArchiveRoundTripsContent(t *testing.T) {
	src := t.TempDir()
	files := map[string][]byte{
		"app.env":           []byte("API_KEY=hello\nDB=postgres\n"),
		"infra/prod.tfvars": []byte(`region = "eu-central-1"` + "\n"),
		"empty.conf":        {},
	}
	var matches []scan.Match
	for rel, body := range files {
		matches = append(matches, writeMatch(t, src, rel, body))
	}

	blob, err := buildArchive(matches)
	if err != nil {
		t.Fatalf("buildArchive: %v", err)
	}
	out := t.TempDir()
	if _, err := archive.Unpack(blob, out, false); err != nil {
		t.Fatalf("Unpack: %v", err)
	}
	for rel, want := range files {
		got, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", rel, got, want)
		}
	}
}

func TestBuildArchiveRejectsFileOverEntryLimit(t *testing.T) {
	src := t.TempDir()
	// A real config file is KiB-sized; MaxEntrySize is 128 MiB. Write
	// one byte past the cap as a sparse file so the test stays cheap.
	m := writeMatch(t, src, "cache/huge.bin", nil)
	if err := os.Truncate(m.AbsPath, archive.MaxEntrySize+1); err != nil {
		t.Fatal(err)
	}

	_, err := buildArchive([]scan.Match{m})
	if !errors.Is(err, archive.ErrEntryTooLarge) {
		t.Fatalf("err=%v, want ErrEntryTooLarge", err)
	}
	if !strings.Contains(err.Error(), "cache/huge.bin") {
		t.Errorf("error %q does not name the file", err)
	}
}

func TestCheckBlobSize(t *testing.T) {
	old := maxBlobSize
	maxBlobSize = 1024
	t.Cleanup(func() { maxBlobSize = old })

	if err := checkBlobSize(1024); err != nil {
		t.Errorf("at limit: %v, want nil", err)
	}
	err := checkBlobSize(1025)
	if err == nil {
		t.Fatal("over limit: got nil, want error")
	}
	for _, want := range []string{"1025", "1024"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %s", err, want)
		}
	}
}
