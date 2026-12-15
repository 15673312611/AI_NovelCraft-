package lifecycle

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"
)

var jobs sync.WaitGroup
var draining = make(chan struct{})

func Draining() <-chan struct{} { return draining }

// Start registers detached work before the handler or parent worker returns.
func Start(work func()) {
	jobs.Add(1)
	go func() { defer jobs.Done(); work() }()
}

// The launcher holds the listening socket across releases. Do not accept
// requests or start recovery loops before the launcher approves this build.
func Listen(addr string, handler http.Handler, prefix string, db *sql.DB) (net.Listener, error) {
	raw := os.Getenv("NOVEL_LISTEN_FD")
	if raw == "" {
		return net.Listen("tcp", addr)
	}
	fd, err := strconv.Atoi(raw)
	if err != nil || fd < 3 {
		return nil, fmt.Errorf("invalid listener")
	}
	f := os.NewFile(uintptr(fd), "listener")
	defer f.Close()
	ln, err := net.FileListener(f)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return nil, err
	}
	for _, path := range []string{prefix + "/health", "/"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || w.Body.Len() == 0 {
			return nil, fmt.Errorf("startup check %s: %d", path, w.Code)
		}
	}
	readyFD, err := strconv.Atoi(os.Getenv("NOVEL_READY_FD"))
	if err != nil || readyFD < 3 {
		return nil, fmt.Errorf("invalid readiness pipe")
	}
	ready := os.NewFile(uintptr(readyFD), "ready")
	defer ready.Close()
	if _, err = ready.Write([]byte("R")); err != nil {
		return nil, err
	}
	var gate [1]byte
	if _, err = os.Stdin.Read(gate[:]); err != nil || gate[0] != 'G' {
		return nil, fmt.Errorf("launch cancelled")
	}
	return ln, nil
}

func Serve(server *http.Server, ln net.Listener) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	result := make(chan error, 1)
	go func() { result <- server.Serve(ln) }()
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		close(draining)
		if err := server.Shutdown(context.Background()); err != nil {
			return err
		}
		jobs.Wait()
		if err := <-result; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
