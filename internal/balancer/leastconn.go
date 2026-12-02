package balancer

import "sync/atomic"

type LeastConnections struct {
	counter atomic.Uint64
}

func (lc *LeastConnections) Balance(backends []*Backend) (*Backend, error) {
	amountBackends := len(backends)
	if amountBackends == 0 {
		return nil, ErrNoHealthyBackends
	}

	var best *Backend
	var minConns int64

	count := lc.counter.Add(1) - 1

	for range amountBackends {
		idx := count % uint64(amountBackends)
		currBackend := backends[idx]
		currConns := currBackend.ActiveConns()
		if currBackend.IsAlive() && (best == nil || currConns < minConns) {
			best = currBackend
			minConns = currConns
		}
		count++
	}

	if best == nil {
		return nil, ErrNoHealthyBackends
	}

	return best, nil
}
