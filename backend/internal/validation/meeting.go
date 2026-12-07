package validation

import (
	"errors"
	"net/url"
	"strings"
)

func NormalizeCode(code string) string {
	cleaned := strings.ToLower(strings.TrimSpace(code))
	if strings.Contains(cleaned, "://") || strings.ContainsAny(cleaned, "?/") {
		if !strings.Contains(cleaned, "://") {
			cleaned = "http://localhost/" + cleaned
		}
		if parsed, err := url.Parse(cleaned); err == nil {
			query := parsed.Query()
			for _, key := range []string{"room", "code", "sessionId"} {
				if value := query.Get(key); value != "" {
					cleaned = value
					break
				}
			}
			if parsed.Path != "" && (cleaned == parsed.String() || strings.Contains(cleaned, "://")) {
				parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
				if len(parts) > 0 && parts[len(parts)-1] != "" && query.Get("room") == "" && query.Get("code") == "" && query.Get("sessionId") == "" {
					cleaned = parts[len(parts)-1]
				}
			}
		}
	}
	var out strings.Builder
	for _, ch := range cleaned {
		if ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '-' {
			out.WriteRune(ch)
		}
	}
	return out.String()
}

func ValidatePasscode(passcode string) error {
	if len(passcode) > 0 && len(passcode) < 4 {
		return errors.New("passcode must be at least 4 characters long")
	}
	return nil
}
