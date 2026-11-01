package app

import (
	"context"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"
)

func TestServeShutdown(t *testing.T) {
	for _, force := range []bool{false, true} {
		name := "drains active request"
		if force {
			name = "closes connection after deadline"
		}
		t.Run(name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			entered := make(chan struct{})
			release := make(chan struct{})
			releaseRequest := sync.OnceFunc(func() { close(release) })
			defer releaseRequest()
			handlerDone := make(chan struct{})
			server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				defer close(handlerDone)
				close(entered)
				select {
				case <-release:
				case <-r.Context().Done():
				}
				_, _ = io.WriteString(w, "complete")
			})}
			defer server.Close()
			timeout := 2 * time.Second
			if force {
				timeout = 10 * time.Millisecond
			}
			result := make(chan error, 1)
			go func() { result <- serve(ctx, server, listener, timeout) }()
			client := &http.Client{Timeout: 3 * time.Second}
			defer client.CloseIdleConnections()
			response := make(chan error, 1)
			go func() {
				r, err := client.Get("http://" + listener.Addr().String())
				if err == nil {
					_, err = io.Copy(io.Discard, r.Body)
					r.Body.Close()
				}
				response <- err
			}()
			select {
			case <-entered:
			case <-time.After(3 * time.Second):
				t.Fatal("request did not reach handler")
			}
			cancel()
			if !force {
				select {
				case err := <-result:
					t.Fatalf("shutdown returned before request completed: %v", err)
				case <-time.After(20 * time.Millisecond):
				}
				releaseRequest()
			}
			select {
			case err := <-result:
				if (err != nil) != force {
					t.Fatalf("shutdown error = %v, force = %v", err, force)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("shutdown did not finish")
			}
			select {
			case err := <-response:
				if !force && err != nil {
					t.Fatalf("active request interrupted: %v", err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("client connection remained open")
			}
			select {
			case <-handlerDone:
			case <-time.After(3 * time.Second):
				t.Fatal("handler did not finish")
			}
		})
	}
}
