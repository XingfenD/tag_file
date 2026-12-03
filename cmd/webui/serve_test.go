package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"
)

// Shutdown runs in order: stop accepting requests, then let the worker wind
// down. The worker hook checks the listener is already closed, which is the
// part a caller cannot see from the outside.
func TestServeShutsDownThenStopsWorker(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()

	var order []string
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			order = append(order, "request")
			w.WriteHeader(http.StatusOK)
		}), func() {
			order = append(order, "worker")
			if conn, dialErr := net.DialTimeout("tcp", addr, 200*time.Millisecond); dialErr == nil {
				conn.Close()
				order = append(order, "listener still open")
			}
		})
	}()

	resp, err := http.Get("http://" + addr + "/")
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp.Body.Close()

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve returned %v, want nil after a graceful shutdown", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not return after the context was cancelled")
	}

	want := []string{"request", "worker"}
	if len(order) != len(want) || order[0] != want[0] || order[1] != want[1] {
		t.Errorf("order = %v, want %v (listener closed before the worker stops)", order, want)
	}
}

// A listener failure is reported and still stops the worker.
func TestServeReportsListenFailureAndStopsWorker(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	ln.Close()

	stopped := false
	err = serve(context.Background(), ln, http.NotFoundHandler(), func() { stopped = true })
	if err == nil || errors.Is(err, http.ErrServerClosed) {
		t.Fatalf("serve = %v, want the listener error", err)
	}
	if !stopped {
		t.Error("worker was not stopped after the listener failed")
	}
}

// A live long-poll (SSE) connection must not delay shutdown: the server's
// BaseContext ties request contexts to the signal context, so cancelling it

// A long-lived SSE handler blocks Shutdown until its request context ends.
// Binding the server's BaseContext to ctx makes cancellation unblock it at once
// instead of waiting out shutdownTimeout.
func TestServe_CancelsActiveSSEOnShutdown(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(started)
			<-r.Context().Done()
		}), func() {})
	}()

	go func() {
		resp, getErr := http.Get("http://" + addr + "/events")
		if getErr == nil {
			resp.Body.Close()
		}
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("handler never started")
	}
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve = %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatal("serve did not return within 1s; an active SSE request kept Shutdown waiting")
	}
}

// A long-lived SSE handler blocks Shutdown until its request context ends.
// Binding the server's BaseContext to ctx makes cancellation unblock it at once
