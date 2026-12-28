package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenExplains(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can write everywhere")
	}
	fails := func(path, want string) {
		t.Helper()
		s, err := Open(path)
		if err == nil {
			s.Close()
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", path, err, want)
		}
	}
	dir := t.TempDir()
	fails(filepath.Join(dir, "none", "t.db"), "does not exist")

	locked := filepath.Join(dir, "locked")
	os.Mkdir(locked, 0o500)
	fails(filepath.Join(locked, "t.db"), "can't write to the folder "+locked)

	file := filepath.Join(dir, "t.db")
	s, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	os.Chmod(file, 0o400)
	fails(file, "can't write to "+file)

	junk := filepath.Join(dir, "junk.db")
	os.WriteFile(junk, []byte(strings.Repeat("not a database ", 100)), 0o600)
	fails(junk, "open database "+junk)
}
