package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
)

func HashPasscode(secret []byte, passcode string) string {
	if passcode == "" {
		return ""
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(passcode))
	return fmt.Sprintf("%x", mac.Sum(nil))
}
