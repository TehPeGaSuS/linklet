package store

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
)

func TestStore(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "odd name?#%.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Create(ctx, NewLink{Slug: "Hello", URL: "https://example.com/"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Create(ctx, NewLink{Slug: "hello", URL: "https://other.example/"}); !errors.Is(err, ErrExists) {
		t.Fatalf("same slug in another case: %v", err)
	}
	if _, err := s.Destination(ctx, "nope", 3); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing slug: %v", err)
	}
	s.Close()

	// Links survive a restart, and the migration does not run twice.
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if u, err := s.Destination(ctx, "HELLO", 3); err != nil || u.URL != "https://example.com/" {
		t.Fatalf("got %q, %v", u.URL, err)
	}
}

func TestSameSlugAtOnce(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for range 20 {
		wg.Go(func() { errs <- s.Create(context.Background(), NewLink{Slug: "race", URL: "https://example.com/"}) })
	}
	wg.Wait()
	close(errs)
	won := 0
	for err := range errs {
		if err == nil {
			won++
		} else if !errors.Is(err, ErrExists) {
			t.Error(err)
		}
	}
	if won != 1 {
		t.Fatalf("%d creators got the slug", won)
	}
}
