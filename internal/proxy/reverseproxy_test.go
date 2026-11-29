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
		t.Errorf("Expected status %d, received %d", http.StatusCreated, res.StatusCode)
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
		t.Errorf("Expected body %s, received %s", body, expectedBody)
	}

}
