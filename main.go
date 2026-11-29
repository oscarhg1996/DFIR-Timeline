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

	"github.com/oscarhg1996/DFIR-Timeline/internal/browser"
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

	return runApplication(ctx, browser.OpenAuthenticated)
}

// runApplication manages the application server lifecycle.
func runApplication(
	ctx context.Context,
	launchBrowser func(string) error,
) error {
	if ctx.Err() != nil {
		return nil
	}

	if launchBrowser == nil {
		return errors.New("browser launcher unavailable")
	}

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

	target := fmt.Sprintf(
		"http://%s/",
		listener.Addr().String(),
	)

	fmt.Printf("Listening on %s\n", target)
	fmt.Println("Press Ctrl+C to stop the application.")

	if ctx.Err() == nil {
		launchURL, err := app.LaunchURL(listener.Addr().String())

		if err != nil {
			log.Print("Unable to prepare application authentication.")
		} else if err := launchBrowser(launchURL); err != nil {
			log.Print(
				"Automatic browser launch failed. " +
					"Restart the application to authenticate.",
			)
		}
	}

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
