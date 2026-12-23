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
	"github.com/oscarhg1996/DFIR-Timeline/internal/diagnostics"
	"github.com/oscarhg1996/DFIR-Timeline/internal/hunt"
	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
	"github.com/oscarhg1996/DFIR-Timeline/internal/server"
)

const version = "0.10.0"

func applicationBanner() string {
	return fmt.Sprintf("DFIR-Timeline v%s", version)
}

func main() {
	fmt.Println(applicationBanner())

	if err := run(); err != nil {
		log.Print("Application failed. Review local diagnostics if available.")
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

	return runLifecycle(ctx, runApplicationCycle)
}

// runApplicationCycle initializes and closes the resources
// associated with one application lifecycle.
func runApplicationCycle(ctx context.Context) (result error) {
	directory, err := profile.DefaultDirectory()
	if err != nil {
		return fmt.Errorf("initialize profile directory: %w", err)
	}

	diagnosticLog, diagnosticErr := diagnostics.New(
		directory,
		version,
	)

	if diagnosticErr != nil {
		log.Print("Local diagnostics unavailable.")
	} else {
		defer func() {
			switch {
			case result == errRestartRequested:
				recordDiagnostic(
					diagnosticLog,
					diagnostics.ApplicationRestart,
				)
			case result != nil:
				recordDiagnostic(
					diagnosticLog,
					diagnostics.ApplicationFailed,
				)
			default:
				recordDiagnostic(
					diagnosticLog,
					diagnostics.ApplicationStopped,
				)
			}

			if err := diagnosticLog.Close(); err != nil {
				log.Print("Unable to close diagnostics.")
			}
		}()

		recordDiagnostic(
			diagnosticLog,
			diagnostics.ApplicationStarted,
		)
	}

	store, err := profile.NewStore(directory)
	if err != nil {
		recordDiagnostic(diagnosticLog, diagnostics.ProfileStorageFailed)
		return fmt.Errorf("initialize profile store: %w", err)
	}

	incidentStore, activeConfig, err := openConfiguredWorkspaceStorage(directory)

	if err != nil {
		log.Print(
			"Incident storage unavailable. " +
				"Incident management will be unavailable.",
		)
		recordDiagnostic(
			diagnosticLog,
			diagnostics.StorageUnavailable,
		)

		incidentStore = nil
	} else {
		defer func() {
			if err := incidentStore.Close(); err != nil {
				result = errors.Join(
					result,
					fmt.Errorf("close incident storage: %w", err),
				)
			}
		}()
	}

	var huntStore *hunt.Store

	if incidentStore != nil {
		huntStore, err = incidentStore.OpenHuntStore()

		if err != nil {
			log.Print("Threat hunting storage unavailable.")
			huntStore = nil
		} else {
			defer func() {
				if err := huntStore.Close(); err != nil {
					result = errors.Join(
						result,
						fmt.Errorf("close hunt storage: %w", err),
					)
				}
			}()
		}
	}

	return runApplicationWithWorkspace(
		ctx,
		browser.OpenAuthenticated,
		store,
		incidentStore,
		true,
		server.StorageOptions{
			Diagnostics:     diagnosticLog,
			ConfigDirectory: directory,
			ActiveConfig:    activeConfig,
			HuntStore:       huntStore,
		},
	)
}

// runApplication manages the legacy application lifecycle.
func runApplication(
	ctx context.Context,
	launchBrowser func(string) error,
) error {
	return runApplicationWithProfile(
		ctx,
		launchBrowser,
		nil,
	)
}

// runApplicationWithProfile preserves profile-only startup.
func runApplicationWithProfile(
	ctx context.Context,
	launchBrowser func(string) error,
	store *profile.Store,
) error {
	return runApplicationWithWorkspace(
		ctx,
		launchBrowser,
		store,
		nil,
		false,
	)
}

// runApplicationWithWorkspace manages the application server
// with optional investigator and incident storage.
func runApplicationWithWorkspace(
	ctx context.Context,
	launchBrowser func(string) error,
	store *profile.Store,
	incidentStore *incident.Store,
	enableIncidents bool,
	storageOptions ...server.StorageOptions,
) error {
	if ctx.Err() != nil {
		return nil
	}

	if launchBrowser == nil {
		return errors.New("browser launcher unavailable")
	}

	var diagnosticLog *diagnostics.Logger

	if len(storageOptions) == 1 {
		diagnosticLog = storageOptions[0].Diagnostics
	}

	listener, err := server.NewListener()
	if err != nil {
		recordDiagnostic(diagnosticLog, diagnostics.ListenerFailed)
		return fmt.Errorf("create listener: %w", err)
	}
	defer listener.Close()

	var app *server.ApplicationServer

	if len(storageOptions) > 1 {
		return errors.New("multiple storage configurations")
	}

	if enableIncidents && len(storageOptions) == 1 {
		app, err = server.NewApplicationServerWithStorageSettings(
			listener.Addr().String(),
			store,
			incidentStore,
			storageOptions[0],
		)
	} else if enableIncidents {
		app, err = server.NewApplicationServerWithWorkspace(
			listener.Addr().String(),
			store,
			incidentStore,
		)
	} else if store == nil {
		app, err = server.NewApplicationServer(
			listener.Addr().String(),
		)
	} else {
		app, err = server.NewApplicationServerWithProfile(
			listener.Addr().String(),
			store,
		)
	}

	if err != nil {
		recordDiagnostic(diagnosticLog, diagnostics.ServerInitializationFailed)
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
		launchURL, err := app.LaunchURL(
			listener.Addr().String(),
		)

		if err != nil {
			recordDiagnostic(diagnosticLog, diagnostics.AuthenticationSetupFailed)
			log.Print("Unable to prepare application authentication.")
		} else if err := launchBrowser(launchURL); err != nil {
			recordDiagnostic(diagnosticLog, diagnostics.BrowserLaunchFailed)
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

	case <-app.RestartRequested():
		exiting := app.ExitRequested()

		if exiting {
			fmt.Println("Exiting application...")
		} else {
			fmt.Println("Restarting application...")
		}

		shutdownCtx, cancel := context.WithTimeout(
			context.Background(),
			15*time.Second,
		)

		defer cancel()

		if err := app.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("restart shutdown: %w", err)
		}

		select {
		case err := <-serverErrors:
			if !errors.Is(err, http.ErrServerClosed) {
				return fmt.Errorf("restart server: %w", err)
			}

		case <-shutdownCtx.Done():
			return fmt.Errorf(
				"restart termination: %w",
				shutdownCtx.Err(),
			)
		}

		if exiting {
			fmt.Println("Application stopped.")
			return nil
		}

		return errRestartRequested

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

// recordDiagnostic records only approved diagnostic events.
// Diagnostic failures must not interrupt an investigation.
func recordDiagnostic(
	logger *diagnostics.Logger,
	event diagnostics.Event,
) {
	if logger == nil {
		return
	}

	if err := logger.Record(event); err != nil {
		log.Print("Unable to record diagnostic event.")
	}
}
