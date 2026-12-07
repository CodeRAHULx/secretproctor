package httpapi

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	"securemeet/backend/internal/middleware"
)

type Handlers struct {
	Health          http.HandlerFunc
	Ready           http.HandlerFunc
	GoogleStatus    http.HandlerFunc
	GoogleAuth      http.HandlerFunc
	GoogleCallback  http.HandlerFunc
	CurrentUser     http.HandlerFunc
	Logout          http.HandlerFunc
	CreateSession   http.HandlerFunc
	VerifySession   http.HandlerFunc
	Room            http.HandlerFunc
	RoomEvents      http.HandlerFunc
	TelemetryStream http.HandlerFunc
	ReportTelemetry http.HandlerFunc
	Status          http.HandlerFunc
	SaveAudit       http.HandlerFunc
}

func NewHandler(handlers Handlers, frontend http.Handler, allowedOrigins map[string]bool) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/api/", newAPI(handlers))
	mux.Handle("/", frontend)

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	chain := middleware.RateLimit(120, time.Minute)(mux)
	chain = middleware.CORS(allowedOrigins)(chain)
	chain = middleware.RequestLogger(logger)(chain)
	chain = middleware.SecurityHeaders(chain)
	return middleware.Recovery(logger)(chain)
}
