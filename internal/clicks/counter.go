package clicks

import (
	"context"
	"log"
	"sync"
	"time"

	"linklet/internal/store"
)

const flushEvery = 5 * time.Second

// Counter collects visits and saves them together every few seconds, so that
// nobody waits for the database.
type Counter struct {
	store   *store.Store
	mu      sync.Mutex
	pending map[store.Click]int
	saving  sync.Mutex
	now     func() time.Time
}

func New(st *store.Store) *Counter {
	return &Counter{store: st, pending: map[store.Click]int{}, now: time.Now}
}

func (c *Counter) Add(link int64, v Visit) {
	day := c.now().Format(time.DateOnly)
	c.mu.Lock()
	defer c.mu.Unlock()
	add := func(kind, name string) { c.pending[store.Click{Link: link, Kind: kind, Day: day, Name: name}]++ }
	if v.Bot {
		add(store.Bots, "")
		return
	}
	add(store.Clicks, "")
	add(store.Referrers, v.Referrer)
	add(store.Browsers, v.Browser)
	add(store.Systems, v.System)
}

// Flush saves what was counted so far.
func (c *Counter) Flush(ctx context.Context) error {
	c.saving.Lock()
	defer c.saving.Unlock()
	c.mu.Lock()
	batch := c.pending
	c.pending = map[store.Click]int{}
	c.mu.Unlock()
	if len(batch) == 0 {
		return nil
	}
	err := c.store.AddClicks(ctx, batch)
	if err != nil {
		c.mu.Lock()
		for k, n := range batch {
			c.pending[k] += n
		}
		c.mu.Unlock()
	}
	return err
}

// Run saves regularly until ctx ends. Call Flush once more afterwards.
func (c *Counter) Run(ctx context.Context) {
	tick := time.NewTicker(flushEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if err := c.Flush(ctx); err != nil && ctx.Err() == nil {
				log.Printf("save clicks: %v", err)
			}
		}
	}
}
