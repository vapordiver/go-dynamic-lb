package balancer

import (
	"net/url"
	"sync/atomic"
)

// Backend represents a signle backend server instance.
type Backend struct {
	URL         *url.URL
	alive       atomic.Bool
	activeConns atomic.Int64
}

func NewBackend(u *url.URL) *Backend {
	b := &Backend{
		URL: u,
	}
	b.alive.Store(true)
	b.activeConns.Store(0)

	return b
}

func (b *Backend) IsAlive() bool {
	return b.alive.Load()
}

func (b *Backend) SetAlive(status bool) {
	b.alive.Store(status)
}

func (b *Backend) ActiveConns() int64 {
	return b.activeConns.Load()
}

func (b *Backend) IncConns() {
	b.activeConns.Add(1)
}

func (b *Backend) DecConns() {
	b.activeConns.Add(-1)
}
