package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"
)

// shutdownTimeout bounds how long in-flight requests may run after a signal;
// the worker is stopped when it expires too, so a stuck client cannot keep the
// process from finishing its bookkeeping.
const shutdownTimeout = 10 * time.Second

// serve runs the HTTP server on ln until ctx is cancelled or the listener
// fails, then stops accepting requests before handing control to stopWorker.
// The order matters: a request must not be able to enqueue work after the
// worker has been told to wind down.
func serve(ctx context.Context, ln net.Listener, handler http.Handler, stopWorker func()) error {
	srv := &http.Server{Handler: handler, BaseContext: func(net.Listener) context.Context { return ctx }}

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- srv.Serve(ln)
	}()

	select {
	case err := <-serveErr:
		stopWorker()
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	// Shutdown never returns ErrServerClosed, so its result is returned as-is.
	err := srv.Shutdown(shutdownCtx)
	stopWorker()
	return err
}
