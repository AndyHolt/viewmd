package preview

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"sync"
	"time"
)

// Server serves a preview of the selected source on a private loopback listener.
type Server struct {
	listener net.Listener
	http     *http.Server
	root     *os.Root
	watches  *documentWatches
	start    string
	close    sync.Once
}

type Options struct {
	AllowRemoteImages bool
}

// Listen pins the selected root and scans it in directory mode before binding.
func Listen(ctx context.Context, source Source, options Options) (*Server, error) {
	root, err := os.OpenRoot(source.Root())
	if err != nil {
		return nil, fmt.Errorf("open preview root: %w", err)
	}
	h, start, err := prepareView(ctx, root, source)
	if err != nil {
		root.Close()
		return nil, err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		root.Close()
		return nil, fmt.Errorf("listen for preview: %w", err)
	}
	h.host = listener.Addr().String()
	h.options = options
	h.watches = &documentWatches{follow: h.followDocument}
	return &Server{
		listener: listener,
		root:     root,
		watches:  h.watches,
		start:    start,
		http: &http.Server{
			Handler:           h.routes(),
			ReadHeaderTimeout: 5 * time.Second,
			IdleTimeout:       time.Minute,
		},
	}, nil
}

func prepareView(ctx context.Context, root *os.Root, source Source) (viewHandler, string, error) {
	h := viewHandler{root: root}
	if file, ok := source.(FileSource); ok {
		if _, ok := relativePath(file.Name()); !ok {
			return h, "", fmt.Errorf("filename %q cannot be used in a preview URL", file.Name())
		}
		h.file = file
		return h, docURL(file.Name()), nil
	}
	dir, ok := source.(DirectorySource)
	if !ok {
		return h, "", fmt.Errorf("unsupported preview source %T", source)
	}
	h.tree = &directoryTree{root: root, alias: dir.alias}
	if err := h.tree.rescan(ctx); err != nil {
		return h, "", fmt.Errorf("scan preview directory: %w", err)
	}
	return h, "/", nil
}

// URL is the preview address to print and open in the browser.
func (s *Server) URL() string { return "http://" + s.listener.Addr().String() + s.start }

// Close stops serving and releases the listener even if Serve hasn't started.
func (s *Server) Close() {
	s.close.Do(func() {
		_ = s.http.Close()
		_ = s.listener.Close()
		s.watches.close()
		_ = s.root.Close()
	})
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
