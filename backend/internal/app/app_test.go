package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"securemeet/backend/internal/config"
	"securemeet/backend/internal/validation"
)

func testApp() *app {
	cfg := config.Config{
		Port:           "3000",
		Host:           "127.0.0.1",
		SessionSecret:  []byte("securemeet-test-secret-with-enough-length"),
		FrontendURL:    "http://localhost:5173",
		AllowedOrigins: map[string]bool{"http://localhost:5173": true},
	}
	return newApp(cfg)
}

func TestNormalizeCode(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{input: " ABC-123 ", want: "abc-123"},
		{input: "https://meet.example/?room=Room-42", want: "room-42"},
		{input: "?code=Invite-7", want: "invite-7"},
		{input: "", want: ""},
	}
	for _, test := range tests {
		if got := validation.NormalizeCode(test.input); got != test.want {
			t.Errorf("validation.NormalizeCode(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}

func TestSignedTokenRejectsTamperingAndExpiry(t *testing.T) {
	a := testApp()
	token, err := a.tokens.Sign(map[string]any{"user": map[string]string{"id": "person-1"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := a.tokens.Verify(token); !ok {
		t.Fatal("expected valid token to verify")
	}
	if _, ok := a.tokens.Verify(token + "x"); ok {
		t.Fatal("expected modified token to be rejected")
	}
	expired, err := a.tokens.Sign(map[string]any{"exp": 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := a.tokens.Verify(expired); ok {
		t.Fatal("expected expired token to be rejected")
	}
}

func TestMeetingPasscodeFlow(t *testing.T) {
	a := testApp()
	create := httptest.NewRequest(http.MethodPost, "/api/session/create", strings.NewReader(
		`{"title":"Test","passcode":"1234"}`,
	))
	created := httptest.NewRecorder()
	a.handler().ServeHTTP(created, create)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d: %s", created.Code, http.StatusCreated, created.Body)
	}

	var response struct {
		Session struct {
			SessionID string `json:"sessionId"`
		} `json:"session"`
	}
	if err := json.NewDecoder(created.Body).Decode(&response); err != nil {
		t.Fatal(err)
	}

	verify := httptest.NewRequest(http.MethodPost, "/api/session/verify", strings.NewReader(
		`{"sessionId":"`+response.Session.SessionID+`","passcode":"wrong"}`,
	))
	denied := httptest.NewRecorder()
	a.handler().ServeHTTP(denied, verify)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("wrong passcode status = %d, want %d", denied.Code, http.StatusForbidden)
	}

	verify = httptest.NewRequest(http.MethodPost, "/api/session/verify", strings.NewReader(
		`{"sessionId":"`+response.Session.SessionID+`","passcode":"1234"}`,
	))
	allowed := httptest.NewRecorder()
	a.handler().ServeHTTP(allowed, verify)
	if allowed.Code != http.StatusOK || !strings.Contains(allowed.Body.String(), `"authorized":true`) {
		t.Fatalf("correct passcode response = %d %s", allowed.Code, allowed.Body)
	}
}

func TestHealthRouteAndMethodMismatch(t *testing.T) {
	a := testApp()
	health := httptest.NewRecorder()
	a.handler().ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if health.Code != http.StatusOK || !strings.Contains(health.Body.String(), `"status":"ok"`) {
		t.Fatalf("health response = %d %s", health.Code, health.Body)
	}

	ready := httptest.NewRecorder()
	a.handler().ServeHTTP(ready, httptest.NewRequest(http.MethodGet, "/api/ready", nil))
	if ready.Code != http.StatusOK || !strings.Contains(ready.Body.String(), `"status":"ready"`) {
		t.Fatalf("ready response = %d %s", ready.Code, ready.Body)
	}

	wrongMethod := httptest.NewRecorder()
	a.handler().ServeHTTP(wrongMethod, httptest.NewRequest(http.MethodGet, "/api/session/create", nil))
	if wrongMethod.Code != http.StatusNotFound {
		t.Fatalf("wrong method status = %d, want %d", wrongMethod.Code, http.StatusNotFound)
	}
}

func TestConfigProductionRequiresStrongSessionSecret(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("SESSION_SECRET", "")
	if _, err := config.Load(); err == nil {
		t.Fatal("expected error when SESSION_SECRET is unset in production")
	}

	t.Setenv("SESSION_SECRET", "prod-session-secret-with-at-least-32-chars")
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("expected valid production config, got %v", err)
	}
	if cfg.Host != "0.0.0.0" {
		t.Fatalf("expected Host=0.0.0.0 in production, got %q", cfg.Host)
	}
}

func TestRemovedAIAndProcessTerminationRoutes(t *testing.T) {
	a := testApp()
	for _, path := range []string{"/api/ai/translate", "/api/ai/memo", "/api/threat/kill"} {
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
		response := httptest.NewRecorder()
		a.handler().ServeHTTP(response, request)
		if response.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want %d", path, response.Code, http.StatusNotFound)
		}
	}
}
