package browser

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"testing"
	"time"
)

func TestManualBrowserLaunch(t *testing.T) {
	if os.Getenv("DFIR_TEST_BROWSER") != "1" {
		t.Skip("manual browser launch test disabled")
	}

	listener, err := net.Listen(
		"tcp4",
		"127.0.0.1:0",
	)
	if err != nil {
		t.Fatal("test listener initialization failed")
	}
	defer listener.Close()

	received := make(chan struct{}, 1)

	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		w.Header().Set(
			"Content-Type",
			"text/plain; charset=utf-8",
		)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")

		w.Write([]byte(
			"DFIR-Timeline: Browser launch test successful.",
		))

		select {
		case received <- struct{}{}:
		default:
		}
	})

	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       10 * time.Second,
		MaxHeaderBytes:    16 * 1024,
	}
	defer server.Close()

	go func() {
		_ = server.Serve(listener)
	}()

	target := fmt.Sprintf(
		"http://%s/",
		listener.Addr().String(),
	)

	if err := Open(target); err != nil {
		t.Fatal("native browser launch failed")
	}

	select {
	case <-received:
		t.Log("Browser successfully reached the local HTTP server")

	case <-time.After(30 * time.Second):
		t.Fatal("browser did not reach the local HTTP server")
	}
}
