package httpapi

import (
	"net/http"

	"securemeet/backend/internal/middleware"
)

type Handlers struct {
	Health          http.HandlerFunc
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
	return middleware.CORS(allowedOrigins)(mux)
}
