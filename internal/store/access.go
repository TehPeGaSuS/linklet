package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// explain says what to do if the database can't be opened because of missing
// rights or a missing folder, which SQLite only describes as error 14 or 8.
func explain(path string, err error) error {
	dir := filepath.Dir(path)
	if abs, e := filepath.Abs(dir); e == nil {
		dir = abs
	}
	if _, e := os.Stat(dir); errors.Is(e, fs.ErrNotExist) {
		return fmt.Errorf("the folder %s for the database does not exist, create it first", dir)
	}
	what := ""
	if f, e := os.CreateTemp(dir, ".linklet-*"); e != nil {
		what = "the folder " + dir
	} else {
		f.Close()
		os.Remove(f.Name())
		for _, name := range []string{path, path + "-wal", path + "-shm"} {
			if f, e := os.OpenFile(name, os.O_RDWR, 0); e == nil {
				f.Close()
			} else if errors.Is(e, fs.ErrPermission) {
				what = name
				break
			}
		}
	}
	if what == "" {
		return fmt.Errorf("open database %s: %w", path, err)
	}
	return fmt.Errorf("Linklet runs as user %d and can't write to %s. Give the folder with the database to that user, "+
		"with Docker for example: sudo chown -R %d:%d data (with rootless Docker, set user: \"0:0\" in compose.yaml instead)",
		os.Getuid(), what, os.Getuid(), os.Getgid())
}
