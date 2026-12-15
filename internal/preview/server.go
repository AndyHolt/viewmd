package preview

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"
)

// Server serves a preview of the selected source on a private loopback listener.
type Server struct {
	listener net.Listener
	http     *http.Server
}

// Listen binds an OS-assigned IPv4 loopback port without starting to serve yet.
func Listen(source Source) (*Server, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen for preview: %w", err)
	}
	return &Server{
		listener: listener,
		http: &http.Server{
			Handler:           viewHandler{host: listener.Addr().String(), source: source},
			ReadHeaderTimeout: 5 * time.Second,
			IdleTimeout:       time.Minute,
		},
	}, nil
}

// URL is the preview address to print and open in the browser.
func (s *Server) URL() string { return "http://" + s.listener.Addr().String() + "/" }

// Close stops serving and releases the listener even if Serve hasn't started.
func (s *Server) Close() {
	_ = s.http.Close()
	_ = s.listener.Close()
}

// Serve handles requests until ctx is canceled, Close is called, or serving fails.
func (s *Server) Serve(ctx context.Context) error {
	defer s.Close()
	stop := context.AfterFunc(ctx, s.Close)
	defer stop()
	if err := s.http.Serve(s.listener); !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve preview: %w", err)
	}
	return nil
}
