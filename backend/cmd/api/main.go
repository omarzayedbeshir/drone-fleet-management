package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/administration"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/aipolicy"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/anthropic"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/audit"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/auth"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/catalog"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/connectors"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/database"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/drones"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/fleetqa"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/flightsummary"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/httpapi"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/maintenance"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/missions"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/reports"
	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/telemetry"
)

func main() {
	if err := run(); err != nil {
		slog.Error("API stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	pool, err := database.Open(context.Background())
	if err != nil {
		return err
	}
	defer pool.Close()
	secure := true
	if value := os.Getenv("COOKIE_SECURE"); value != "" {
		secure, err = strconv.ParseBool(value)
		if err != nil {
			return errors.New("COOKIE_SECURE must be true or false")
		}
	}
	freshness := 30 * time.Second
	if value := os.Getenv("TELEMETRY_FRESHNESS"); value != "" {
		freshness, err = time.ParseDuration(value)
		if err != nil || freshness <= 0 {
			return errors.New("TELEMETRY_FRESHNESS must be a positive duration")
		}
	}
	profiles, err := connectors.LoadProfiles(os.Getenv("CONNECTOR_PROFILES_FILE"))
	if err != nil {
		return err
	}
	vendors, err := profiles.VendorDefinitions()
	if err != nil {
		return err
	}
	if err = catalog.Install(context.Background(), pool, vendors); err != nil {
		return errors.New("cannot install adapter vendor catalog; apply migrations first")
	}
	connectorStore := &connectors.PostgresStore{Pool: pool, Profiles: profiles}
	summarySchedule := &flightsummary.PostgresSchedule{Pool: pool}
	policy := &aipolicy.Store{Pool: pool}
	flightSummary := &flightsummary.Service{Reader: flightsummary.PostgresReader{Pool: pool}, AIEnabled: policy.Enabled}
	fleetQA := &fleetqa.Service{Store: fleetqa.PostgresStore{Pool: pool}, AIEnabled: policy.Enabled}
	if key, model := os.Getenv("ANTHROPIC_API_KEY"), os.Getenv("FLIGHT_SUMMARY_ANTHROPIC_MODEL"); key != "" && model != "" {
		flightSummary.Writer = flightsummary.AnthropicWriter{APIKey: key, Model: model}
		fleetQA.Model = anthropic.Client{APIKey: key, Model: model}
	}
	var invitationMailer *administration.Mailer
	if address := os.Getenv("INVITATION_SMTP_ADDRESS"); address != "" {
		invitationMailer = &administration.Mailer{Address: address, Username: os.Getenv("INVITATION_SMTP_USERNAME"), Password: os.Getenv("INVITATION_SMTP_PASSWORD"), From: os.Getenv("INVITATION_SMTP_FROM"), PublicOrigin: os.Getenv("APP_ORIGIN")}
	}
	handler, err := httpapi.NewAuthenticatedHandler(httpapi.AuthConfig{
		AISettings:     policy,
		Administration: &administration.Store{Pool: pool, Mailer: invitationMailer},
		Reports:        &reports.Store{Pool: pool, Freshness: freshness},
		Store:          &auth.PostgresStore{Pool: pool}, Registry: &drones.PostgresStore{Pool: pool, Recorder: audit.PostgresRecorder{}, Freshness: freshness}, Telemetry: &telemetry.PostgresStore{Pool: pool}, Connectors: connectorStore, Origin: os.Getenv("APP_ORIGIN"), SecureCookies: secure,
		FleetQA:                fleetQA,
		ScheduledFlightSummary: summarySchedule,
		FlightSummary:          flightSummary,
		AuditHistory:           audit.PostgresHistory{Pool: pool},
		Maintenance:            &maintenance.Store{Pool: pool},
		Missions:               &missions.PostgresStore{Pool: pool, Recorder: audit.PostgresRecorder{}, Freshness: freshness},
	})
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr: addr, Handler: handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	summaryDone := make(chan struct{})
	go func() {
		defer close(summaryDone)
		summarySchedule.Run(ctx, *flightSummary)
	}()
	defer func() { stop(); <-summaryDone }()
	connectorDone := make(chan struct{})
	go func() { defer close(connectorDone); (&connectors.Manager{Store: connectorStore}).Run(ctx) }()
	defer func() { stop(); <-connectorDone }()
	escalationDone := make(chan struct{})
	go func() { defer close(escalationDone); httpapi.RunMaintenanceEscalation(ctx, pool) }()
	defer func() { stop(); <-escalationDone }()
	serveError := make(chan error, 1)
	go func() { serveError <- server.ListenAndServe() }()
	slog.Info("API listening", "address", addr)
	select {
	case err := <-serveError:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("HTTP server failed: %w", err)
		}
		return nil
	case <-ctx.Done():
	}
	// Wait for active handlers before closing their database pool.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		_ = server.Close()
		return fmt.Errorf("HTTP shutdown failed: %w", err)
	}
	return nil
}
