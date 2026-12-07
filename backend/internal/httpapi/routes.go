package httpapi

import (
	"encoding/json"
	"net/http"
)

func newAPI(handlers Handlers) http.Handler {
	get := func(handler http.HandlerFunc) map[string]http.HandlerFunc {
		return map[string]http.HandlerFunc{http.MethodGet: handler}
	}
	post := func(handler http.HandlerFunc) map[string]http.HandlerFunc {
		return map[string]http.HandlerFunc{http.MethodPost: handler}
	}
	endpoints := map[string]map[string]http.HandlerFunc{
		"/api/health":               get(handlers.Health),
		"/api/ready":                get(handlers.Ready),
		"/api/auth/google/status":   get(handlers.GoogleStatus),
		"/api/auth/google":          get(handlers.GoogleAuth),
		"/api/auth/google/callback": get(handlers.GoogleCallback),
		"/api/auth/me":              get(handlers.CurrentUser),
		"/api/auth/logout": {
			http.MethodGet:  handlers.Logout,
			http.MethodPost: handlers.Logout,
		},
		"/api/session/create":     post(handlers.CreateSession),
		"/api/session/verify":     post(handlers.VerifySession),
		"/api/room/join":          post(handlers.Room),
		"/api/room/admit":         post(handlers.Room),
		"/api/room/signal":        post(handlers.Room),
		"/api/room/chat":          post(handlers.Room),
		"/api/room/screenshare":   post(handlers.Room),
		"/api/room/media":         post(handlers.Room),
		"/api/room/leave":         post(handlers.Room),
		"/api/room/end":           post(handlers.Room),
		"/api/room/transfer-host": post(handlers.Room),
		"/api/room/events":        get(handlers.RoomEvents),
		"/api/telemetry/stream":   get(handlers.TelemetryStream),
		"/api/telemetry/report":   post(handlers.ReportTelemetry),
		"/api/status":             get(handlers.Status),
		"/api/audit/save":         post(handlers.SaveAudit),
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods, ok := endpoints[r.URL.Path]
		if ok {
			if handler, methodAllowed := methods[r.Method]; methodAllowed {
				handler(w, r)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "API endpoint not found: " + r.URL.Path})
	})
}
