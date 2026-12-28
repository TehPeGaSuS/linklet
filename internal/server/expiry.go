package server

import (
	"context"
	"log"
	"net/http"
	"time"

	"linklet/internal/store"
)

const day24 = 24 * time.Hour

// ExpireLinks looks for unused links every hour until ctx ends.
func (s *Server) ExpireLinks(ctx context.Context) {
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		s.expire(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Server) expire(ctx context.Context) {
	// Clicks that are not saved yet count too.
	err := s.clicks.Flush(ctx)
	var expired, deleted int64
	if err == nil {
		expired, deleted, err = s.store.Expire(ctx, time.Now(), time.Duration(s.settings.Load().ExpireDays)*day24)
	}
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("expire links: %v", err)
		}
		return
	}
	if expired+deleted > 0 {
		log.Printf("%d unused links expired, %d expired links were deleted", expired, deleted)
	}
}

// expiry says when a link will expire, or when it will be deleted if it has
// expired already. Both are 0 if it won't.
func (s *Server) expiry(l store.Link) (expires, deletes int64) {
	switch idle := s.settings.Load().ExpireDays; {
	case l.ExpiredAt > 0:
		return 0, l.ExpiredAt + int64(store.Grace.Seconds())
	case idle > 0 && !l.Permanent:
		return l.ActiveAt + int64(idle)*int64(day24.Seconds()), 0
	}
	return 0, 0
}

func (s *Server) reviveOwn(w http.ResponseWriter, r *http.Request, hash []byte, l store.Link, _ string) {
	if err := s.store.Revive(r.Context(), []int64{l.ID}); err != nil {
		s.broken(w, "bring link back", err)
		return
	}
	l, err := s.store.Managed(r.Context(), hash)
	if err != nil {
		s.broken(w, "find own link", err)
		return
	}
	s.showOwn(w, r, hash, l, "")
}
