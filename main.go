package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/server"
)

const version = "0.1.0-dev"

func applicationBanner() string {
	return fmt.Sprintf("DFIR-Timeline v%s", version)
}

func main() {
	fmt.Println(applicationBanner())

	if err := run(); err != nil {
		log.Printf("Application error: %v", err)
		os.Exit(1)
	}
}

// run handles operating system shutdown signals.
func run() error {
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	return runApplication(ctx)
}

// runApplication manages the application server lifecycle.
func runApplication(ctx context.Context) error {
	listener, err := server.NewListener()
	if err != nil {
		return fmt.Errorf("create listener: %w", err)
	}
	defer listener.Close()

	app, err := server.NewApplicationServer(
		listener.Addr().String(),
	)
	if err != nil {
		return fmt.Errorf("initialize application server: %w", err)
	}

	serverErrors := make(chan error, 1)

	go func() {
		serverErrors <- app.Serve(listener)
	}()

	fmt.Printf("Listening on http://%s\n", listener.Addr())
	fmt.Println("Press Ctrl+C to stop the application.")

	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			shutdownCtx, cancel := context.WithTimeout(
				context.Background(),
				5*time.Second,
			)
			defer cancel()

			shutdownErr := app.Shutdown(shutdownCtx)

			return errors.Join(
				fmt.Errorf("HTTP server: %w", err),
				shutdownErr,
			)
		}

		return nil

	case <-ctx.Done():
		fmt.Println("Shutting down application...")

		shutdownCtx, cancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cancel()

		if err := app.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("server shutdown: %w", err)
		}

		select {
		case err := <-serverErrors:
			if !errors.Is(err, http.ErrServerClosed) {
				return fmt.Errorf("HTTP server: %w", err)
			}

		case <-shutdownCtx.Done():
			return fmt.Errorf(
				"server termination: %w",
				shutdownCtx.Err(),
			)
		}

		fmt.Println("Application stopped.")
		return nil
	}
}
