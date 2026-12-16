package preview

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"testing"
	"time"
)

func TestServeStopsOnCancellation(t *testing.T) {
	s, err := Listen(t.Context(), DirectorySource{root: t.TempDir()}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	addr, err := url.Parse(s.URL())
	if err != nil || addr.Hostname() != "127.0.0.1" || addr.Port() == "" || addr.Port() == "0" {
		t.Fatalf("unexpected preview URL: %q", s.URL())
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx) }()
	client := http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(s.URL())
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("HTTP status = %d", resp.StatusCode)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not shut down after cancellation")
	}
	if conn, err := net.DialTimeout("tcp4", addr.Host, time.Second); err == nil {
		conn.Close()
		t.Fatal("loopback listener is still open")
	}
}

func TestServeReportsListenerFailure(t *testing.T) {
	s, err := Listen(t.Context(), DirectorySource{root: t.TempDir()}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.listener.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Serve(t.Context()); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("Serve returned %v after listener failed", err)
	}
}
