package app

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"securemeet/backend/internal/domain"
	"securemeet/backend/internal/service"
	"securemeet/backend/internal/utils"
)

func (a *app) startGoogleAuth(w http.ResponseWriter, r *http.Request) {
	if a.cfg.GoogleClientID == "" || a.cfg.GoogleSecret == "" {
		http.Redirect(w, r, a.cfg.FrontendURL+"/?auth=not-configured", http.StatusFound)
		return
	}
	redirectURI := a.redirectURI(r)
	returnTo := r.URL.Query().Get("returnTo")
	if returnTo == "" {
		returnTo = a.cfg.FrontendURL + "/"
	}
	returnTo = a.safeReturnTo(returnTo)
	state, err := a.tokens.Sign(map[string]any{
		"nonce": utils.RandomID(16), "redirectUri": redirectURI, "returnTo": returnTo,
		"exp": time.Now().Add(15 * time.Minute).Unix(),
	})
	if err != nil {
		http.Error(w, "Could not start sign-in", http.StatusInternalServerError)
		return
	}
	q := url.Values{
		"client_id": {a.cfg.GoogleClientID}, "redirect_uri": {redirectURI}, "response_type": {"code"},
		"scope": {"openid email profile"}, "state": {state}, "access_type": {"online"}, "prompt": {"select_account"},
	}
	a.setCookie(w, r, stateCookieName, state, 900)
	http.Redirect(w, r, "https://accounts.google.com/o/oauth2/v2/auth?"+q.Encode(), http.StatusFound)
}

func (a *app) googleCallback(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	if r.URL.Query().Get("code") == "" || state == "" || utils.CookieValue(r, stateCookieName) != state {
		http.Redirect(w, r, a.cfg.FrontendURL+"/?auth=failed", http.StatusFound)
		return
	}
	claims, ok := a.tokens.Verify(state)
	if !ok || claims["nonce"] == nil {
		http.Redirect(w, r, a.cfg.FrontendURL+"/?auth=failed", http.StatusFound)
		return
	}
	user, err := service.ExchangeGoogleCode(
		r.Context(), a.cfg.GoogleClientID, a.cfg.GoogleSecret,
		r.URL.Query().Get("code"), utils.StringValue(claims["redirectUri"]),
	)
	if err != nil {
		http.Redirect(w, r, a.cfg.FrontendURL+"/?auth=failed", http.StatusFound)
		return
	}
	sessionToken, err := a.tokens.Sign(map[string]any{"user": user, "exp": time.Now().Add(7 * 24 * time.Hour).Unix()})
	if err != nil {
		http.Redirect(w, r, a.cfg.FrontendURL+"/?auth=failed", http.StatusFound)
		return
	}
	a.setCookie(w, r, authCookieName, sessionToken, 7*24*60*60)
	a.setCookie(w, r, stateCookieName, "", 0)
	http.Redirect(w, r, a.safeReturnTo(utils.StringValue(claims["returnTo"])), http.StatusFound)
}

func (a *app) redirectURI(r *http.Request) string {
	if a.cfg.GoogleRedirectURI != "" {
		return a.cfg.GoogleRedirectURI
	}
	host := r.Header.Get("X-Forwarded-Host")
	if host == "" {
		host = r.Host
	}
	proto := r.Header.Get("X-Forwarded-Proto")
	if proto == "" {
		proto = "https"
		if strings.HasPrefix(host, "localhost") || strings.HasPrefix(host, "127.0.0.1") {
			proto = "http"
		}
	}
	return proto + "://" + host + "/api/auth/google/callback"
}

func (a *app) safeReturnTo(value string) string {
	if parsed, err := url.Parse(value); err == nil && parsed.IsAbs() {
		if a.originAllowed(parsed.Scheme + "://" + parsed.Host) {
			return value
		}
	}
	if strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") {
		return value
	}
	if a.cfg.FrontendURL != "" {
		return a.cfg.FrontendURL + "/"
	}
	return "/"
}

func (a *app) logout(w http.ResponseWriter, r *http.Request) {
	a.setCookie(w, r, authCookieName, "", 0)
	a.setCookie(w, r, stateCookieName, "", 0)
	if strings.Contains(r.Header.Get("Accept"), "application/json") {
		utils.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Logged out successfully"})
		return
	}
	http.Redirect(w, r, a.cfg.FrontendURL+"/", http.StatusFound)
}

func (a *app) sessionUser(r *http.Request) *domain.User {
	claims, ok := a.tokens.Verify(utils.CookieValue(r, authCookieName))
	if !ok {
		return nil
	}
	raw, ok := claims["user"]
	if !ok {
		return nil
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var user domain.User
	if json.Unmarshal(data, &user) != nil || user.ID == "" {
		return nil
	}
	return &user
}

func (a *app) setCookie(w http.ResponseWriter, r *http.Request, name, value string, maxAge int) {
	secure := r.Header.Get("X-Forwarded-Proto") == "https" || r.TLS != nil
	sameSite := http.SameSiteLaxMode
	if secure {
		sameSite = http.SameSiteNoneMode
	}
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", HttpOnly: true, Secure: secure,
		SameSite: sameSite, MaxAge: maxAge,
	})
}
