package utils

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"securemeet/backend/internal/domain"
)

func DefaultString(value, fallback string) string {
	if strings.TrimSpace(value) != "" {
		return value
	}
	return fallback
}

func UserName(user *domain.User) string {
	if user == nil {
		return ""
	}
	return user.Name
}

func StringValue(value any) string {
	result, _ := value.(string)
	return result
}

func RandomID(size int) string {
	data := make([]byte, size)
	if _, err := rand.Read(data); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return base64.RawURLEncoding.EncodeToString(data)
}

func RandomMeetingCode() string {
	const chars = "abcdefghijklmnopqrstuvwxyz"
	randomSegment := func(size int) string {
		data := make([]byte, size)
		for i := range data {
			var b [1]byte
			if _, err := rand.Read(b[:]); err != nil {
				data[i] = chars[time.Now().UnixNano()%int64(len(chars))]
			} else {
				data[i] = chars[int(b[0])%len(chars)]
			}
		}
		return string(data)
	}
	return randomSegment(3) + "-" + randomSegment(4) + "-" + randomSegment(3)
}
