package proxy

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestReverseProxyHappyPath(t *testing.T) {
	rp := NewDefault()
	var (
		gotDelay         string
		gotForwardedHost []string
		gotForwardedFor  []string
	)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotDelay = r.URL.Query().Get("delay")
		gotForwardedHost = r.Header.Values("X-Forwarded-Host")
		gotForwardedFor = r.Header.Values("X-Forwarded-For")

		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, "OK")
	}))
	defer ts.Close()

	delay := "1s"
	target, _ := url.Parse(ts.URL)

	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/work?delay=%s", delay), nil)

	testForwardedHosts := []string{"1.2.3.4", "5.6.7.8"}

	for _, testForwardedHost := range testForwardedHosts {
		req.Header.Add("X-Forwarded-Host", testForwardedHost)
	}

	testForwardedHosts = append(testForwardedHosts, req.Host)

	testForwardedFor := "1.1.1.1, 2.2.2.2"
	req.Header.Set("X-Forwarded-For", testForwardedFor)

	clientIP, _, _ := net.SplitHostPort(req.RemoteAddr)
	testForwardedFor = testForwardedFor + ", " + clientIP

	rec := httptest.NewRecorder()

	statusCode, err := rp.Forward(rec, req, target)
	res := rec.Result()
	defer res.Body.Close()

	if err != nil {
		t.Errorf("Forward() returned an error: %v", err)
	}

	if statusCode != http.StatusCreated {
		t.Errorf("Expected status %d, received %d", http.StatusCreated, statusCode)
	}

	if gotDelay != delay {
		t.Errorf("Expected Delay header %s, received %s", delay, gotDelay)
	}

	if !slices.Equal(gotForwardedHost, testForwardedHosts) {
		t.Errorf("Expected X-Forwarded-Host header %q, received %q", testForwardedHosts, gotForwardedHost)
	}

	resForwardedFor := strings.Join(gotForwardedFor, ", ")
	if resForwardedFor != testForwardedFor {
		t.Errorf("Expected X-Forwarded-For header %q, received %q", testForwardedFor, resForwardedFor)
	}

	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Errorf("Error while reading response body: %v", err)
	}

	expectedBody := "OK"
	if string(body) != expectedBody {
		t.Errorf("Expected body %s, received %s", expectedBody, body)
	}

}

func TestHopByHop(t *testing.T) {
	rp := NewDefault()
	var (
		gotKeepAlive  string
		gotConnection string
		gotCustomHop  string
	)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKeepAlive = r.Header.Get("Keep-Alive")
		gotConnection = r.Header.Get("Connection")
		gotCustomHop = r.Header.Get("X-Custom-Hop")

		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "OK")
	}))
	defer ts.Close()

	target, _ := url.Parse(ts.URL)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	customHopHeader := "testHop"

	req.Header.Set("Connection", "X-Custom-Hop")
	req.Header.Set("X-Custom-Hop", customHopHeader)
	req.Header.Set("Keep-Alive", "timeout=5, max=200")

	rec := httptest.NewRecorder()

	statusCode, err := rp.Forward(rec, req, target)
	res := rec.Result()
	defer res.Body.Close()

	if err != nil {
		t.Errorf("Forward() returned an error: %v", err)
	}

	if statusCode != http.StatusOK {
		t.Errorf("Expected status %d, received %d", http.StatusOK, statusCode)
	}

	if gotKeepAlive != "" {
		t.Errorf("Expected Keep-Alive header to be removed, received %s", gotKeepAlive)
	}

	if gotConnection != "" {
		t.Errorf("Expected Connection header to be removed, received %s", gotConnection)
	}

	if gotCustomHop != "" {
		t.Errorf("Expected X-Custom-Hop header to be removed, received %s", gotCustomHop)
	}
}

func TestBackendHeaders(t *testing.T) {
	rp := NewDefault()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Set-Cookie", "first")
		w.Header().Add("Set-Cookie", "second")

		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "OK")
	}))
	defer ts.Close()

	target, _ := url.Parse(ts.URL)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	statusCode, err := rp.Forward(rec, req, target)
	res := rec.Result()
	defer res.Body.Close()

	if err != nil {
		t.Errorf("Forward() returned an error: %v", err)
	}

	if statusCode != http.StatusOK {
		t.Errorf("Expected status %d, received %d", http.StatusOK, statusCode)
	}

	expectedCookies := []string{"first", "second"}
	amountCookies := rec.Header().Values("Set-Cookie")
	if !slices.Equal(amountCookies, expectedCookies) {
		t.Errorf("Expected Set-Cookie headers %q, received %q", expectedCookies, amountCookies)
	}
}

func TestBadGateway(t *testing.T) {
	rp := NewDefault()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "OK")
	}))
	defer ts.Close()

	target, _ := url.Parse(ts.URL)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	ts.Close()

	statusCode, err := rp.Forward(rec, req, target)
	res := rec.Result()
	defer res.Body.Close()

	if err == nil {
		t.Error("Forward() was expected to return an error")
	}

	if statusCode != http.StatusBadGateway || res.StatusCode != http.StatusBadGateway {
		t.Errorf("Expected status %d, received from Forward() %d, received from response %d", http.StatusBadGateway, statusCode, res.StatusCode)
	}
}

func TestGatewayTimeout(t *testing.T) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 50 * time.Millisecond

	rp := New(transport)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		timer := time.NewTimer(1 * time.Second)
		select {
		case <-timer.C:
			w.WriteHeader(http.StatusOK)
			io.WriteString(w, "OK")
		case <-r.Context().Done():
		}
	}))
	defer ts.Close()

	target, _ := url.Parse(ts.URL)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	statusCode, err := rp.Forward(rec, req, target)
	res := rec.Result()
	defer res.Body.Close()

	if err == nil {
		t.Error("Forward() was expected to return an error")
	}

	if statusCode != http.StatusGatewayTimeout || res.StatusCode != http.StatusGatewayTimeout {
		t.Errorf("Expected status code %d, received from Forward() %d, received from response %d", http.StatusGatewayTimeout, statusCode, res.StatusCode)
	}
}
