package app

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"securemeet/backend/internal/config"
	"securemeet/backend/internal/service"
	"securemeet/backend/internal/storage"
	"securemeet/backend/internal/utils"
)

const (
	authCookieName  = "securemeet_auth"
	stateCookieName = "securemeet_oauth_state"
)

type app struct {
	cfg               config.Config
	tokens            service.TokenService
	mu                sync.Mutex
	store             *storage.Redis
	redisEventsCancel context.CancelFunc
	instanceID        string

	sessions map[string]*meetingSession
	rooms    map[string]*meetingRoom

	currentThreats []map[string]any
	telemetrySubs  map[chan []byte]struct{}
}

type meetingSession struct {
	SessionID     string         `json:"sessionId"`
	Title         string         `json:"title"`
	Passcode      string         `json:"-"`
	CandidateName string         `json:"candidateName"`
	CreatedBy     any            `json:"createdBy"`
	CreatedAt     string         `json:"createdAt"`
	AllowedRoles  []string       `json:"-"`
	Settings      map[string]any `json:"settings,omitempty"`
	PasscodeHash  string         `json:"-"`
}

func newApp(cfg config.Config) *app {
	a := &app{
		cfg:            cfg,
		tokens:         service.NewTokenService(cfg.SessionSecret),
		instanceID:     utils.RandomID(12),
		sessions:       make(map[string]*meetingSession),
		rooms:          make(map[string]*meetingRoom),
		currentThreats: []map[string]any{},
		telemetrySubs:  make(map[chan []byte]struct{}),
	}
	a.sessions["sec-meet-demo"] = &meetingSession{
		SessionID: "sec-meet-demo", Title: "Technical Interview & Integrity Assessment",
		CandidateName: "Candidate", CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		AllowedRoles: []string{"candidate", "interviewer"},
	}
	return a
}

func Run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	a := newApp(cfg)
	if cfg.RedisURL != "" {
		var err error
		a.store, err = storage.OpenRedis(cfg.RedisURL)
		if err != nil {
			return err
		}
		if err := a.startRedisEvents(); err != nil {
			_ = a.store.Close()
			return fmt.Errorf("could not start Redis room events: %w", err)
		}
		defer a.store.Close()
	}
	a.startDetector(ctx)

	server := &http.Server{
		Addr:              cfg.Host + ":" + cfg.Port,
		Handler:           a.handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    1 << 20,
	}
	serverErrors := make(chan error, 1)
	go func() {
		log.Printf("SecureMeet Go server listening on http://%s (env=%s)", server.Addr, cfg.Env)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			serverErrors <- err
		}
	}()

	select {
	case err := <-serverErrors:
		if a.redisEventsCancel != nil {
			a.redisEventsCancel()
		}
		return fmt.Errorf("HTTP server: %w", err)
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	if a.redisEventsCancel != nil {
		a.redisEventsCancel()
	}
	return nil
}
