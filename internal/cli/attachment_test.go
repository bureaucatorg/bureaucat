package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLocalFilename(t *testing.T) {
	tests := map[string]string{
		"report.pdf":       "report.pdf",
		"../../etc/passwd": "passwd",
		`..\..\evil.bat`:   "evil.bat",
		"/abs/path/a.txt":  "a.txt",
		".bashrc":          "bashrc",
		"..":               "attachment",
		"":                 "attachment",
		"archive.tar.gz":   "archive.tar.gz",
	}
	for in, want := range tests {
		if got := localFilename(in); got != want {
			t.Errorf("localFilename(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWriteNewFileRefusesToOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	if err := writeNewFile(path, []byte("one")); err != nil {
		t.Fatal(err)
	}
	if err := writeNewFile(path, []byte("two")); err == nil {
		t.Error("writing over an existing file should fail")
	}
	if got, _ := os.ReadFile(path); string(got) != "one" {
		t.Errorf("file = %q, want it unchanged", got)
	}
}
