package app

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"securemeet/backend/internal/httpapi"
	"securemeet/backend/internal/utils"
)

func (a *app) handler() http.Handler {
	return httpapi.NewHandler(httpapi.Handlers{
		Health: func(w http.ResponseWriter, r *http.Request) {
			utils.WriteJSON(w, http.StatusOK, map[string]any{
				"status": "ok", "timestamp": time.Now().UTC().Format(time.RFC3339Nano),
				"uptime": time.Since(startedAt).Seconds(),
			})
		},
		Ready: func(w http.ResponseWriter, r *http.Request) {
			storeMode := "memory"
			if a.store != nil {
				storeMode = "redis"
				if err := a.store.Ping(r.Context()); err != nil {
					utils.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{
						"status": "degraded",
						"store":  storeMode,
						"error":  err.Error(),
					})
					return
				}
			}
			utils.WriteJSON(w, http.StatusOK, map[string]any{
				"status": "ready",
				"store":  storeMode,
			})
		},
		GoogleStatus: func(w http.ResponseWriter, r *http.Request) {
			utils.WriteJSON(w, http.StatusOK, map[string]bool{"enabled": a.cfg.GoogleClientID != "" && a.cfg.GoogleSecret != ""})
		},
		GoogleAuth:     a.startGoogleAuth,
		GoogleCallback: a.googleCallback,
		CurrentUser: func(w http.ResponseWriter, r *http.Request) {
			user := a.sessionUser(r)
			utils.WriteJSON(w, http.StatusOK, map[string]any{"authenticated": user != nil, "user": user})
		},
		Logout:          a.logout,
		CreateSession:   a.createSession,
		VerifySession:   a.verifySession,
		Room:            a.handleRoom,
		RoomEvents:      a.roomEvents,
		TelemetryStream: a.telemetryStream,
		ReportTelemetry: a.reportTelemetry,
		Status: func(w http.ResponseWriter, r *http.Request) {
			a.mu.Lock()
			threatCount := len(a.currentThreats)
			a.mu.Unlock()
			utils.WriteJSON(w, http.StatusOK, map[string]any{"status": "online", "service": "SecureMeet Anti-Cheat Engine", "activeThreats": threatCount})
		},
		SaveAudit: a.saveAudit,
	}, http.HandlerFunc(a.serveFrontend), a.cfg.AllowedOrigins)
}

func (a *app) originAllowed(origin string) bool {
	return a.cfg.AllowedOrigins[origin]
}

var startedAt = time.Now()

func (a *app) serveFrontend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	root, err := filepath.Abs(a.cfg.FrontendDir)
	if err != nil {
		http.Error(w, "frontend build not found", http.StatusNotFound)
		return
	}
	clean := filepath.Clean("/" + r.URL.Path)
	target := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(clean, "/")))
	if !strings.HasPrefix(target, root+string(os.PathSeparator)) && target != root {
		http.NotFound(w, r)
		return
	}
	info, err := os.Stat(target)
	if err == nil && info.IsDir() {
		target = filepath.Join(target, "index.html")
	}
	if _, err := os.Stat(target); err != nil {
		if filepath.Ext(clean) != "" {
			http.NotFound(w, r)
			return
		}
		target = filepath.Join(root, "index.html")
	}
	if _, err := os.Stat(target); err != nil {
		http.Error(w, "Frontend build not found. Run npm run build from SecureMeet.", http.StatusNotFound)
		return
	}
	http.ServeFile(w, r, target)
}
