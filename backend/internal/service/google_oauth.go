package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"securemeet/backend/internal/domain"
	"securemeet/backend/internal/utils"
)

func ExchangeGoogleCode(ctx context.Context, clientID, clientSecret, code, redirectURI string) (*domain.User, error) {
	form := url.Values{
		"code": {code}, "client_id": {clientID}, "client_secret": {clientSecret},
		"redirect_uri": {redirectURI}, "grant_type": {"authorization_code"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://oauth2.googleapis.com/token", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, errors.New("Google token exchange failed")
	}
	var token struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&token); err != nil || token.AccessToken == "" {
		return nil, errors.New("Google returned an invalid token response")
	}

	profileReq, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://openidconnect.googleapis.com/v1/userinfo", nil)
	if err != nil {
		return nil, err
	}
	profileReq.Header.Set("Authorization", "Bearer "+token.AccessToken)
	profileResp, err := client.Do(profileReq)
	if err != nil {
		return nil, err
	}
	defer profileResp.Body.Close()
	var profile struct {
		Sub     string `json:"sub"`
		Email   string `json:"email"`
		Name    string `json:"name"`
		Picture string `json:"picture"`
	}
	if profileResp.StatusCode < 200 || profileResp.StatusCode >= 300 ||
		json.NewDecoder(io.LimitReader(profileResp.Body, 1<<20)).Decode(&profile) != nil ||
		profile.Sub == "" || profile.Email == "" {
		return nil, errors.New("Google did not return a usable account identity")
	}
	return &domain.User{
		ID: profile.Sub, Email: profile.Email,
		Name: utils.DefaultString(profile.Name, profile.Email), Picture: profile.Picture,
	}, nil
}
