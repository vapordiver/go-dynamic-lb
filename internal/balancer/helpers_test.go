package balancer

import (
	"fmt"
	"net/url"
	"testing"
)

func createBackends(t *testing.T, amount int) []*Backend {
	t.Helper()
	backends := make([]*Backend, amount)
	for idx := range backends {
		u, _ := url.Parse(fmt.Sprintf("http://backend-%d", idx))
		backends[idx] = NewBackend(u)
	}

	return backends
}
