package balancer

import "sync/atomic"

type RoundRobin struct {
	counter atomic.Uint64
}

func (rr *RoundRobin) Balance(backends []*Backend) (*Backend, error) {
	amountBackends := len(backends)
	if amountBackends == 0 {
		return nil, ErrNoHealthyBackends
	}

	count := rr.counter.Add(1) - 1
	for range amountBackends {
		idx := count % uint64(amountBackends)
		if backends[idx].IsAlive() {
			return backends[idx], nil
		}
		count++
	}

	return nil, ErrNoHealthyBackends
}
