package common

import (
	"net/url"
	"strings"
	"unicode"
)

const (
	AuthPageFormPositionLeft  = "left"
	AuthPageFormPositionRight = "right"
)

var (
	LoginPageBackground      = ""
	RegisterPageBackground   = ""
	LoginPageFormPosition    = AuthPageFormPositionLeft
	RegisterPageFormPosition = AuthPageFormPositionLeft
)

// IsValidAuthPageBackground accepts an absolute HTTP(S) URL or a root-relative
// site path. Empty is allowed and means "use the built-in background".
func IsValidAuthPageBackground(value string) bool {
	if value == "" {
		return true
	}
	if value != strings.TrimSpace(value) {
		return false
	}
	for _, character := range value {
		if unicode.IsControl(character) || unicode.IsSpace(character) || character == '\\' {
			return false
		}
	}
	if strings.HasPrefix(value, "/") {
		return !strings.HasPrefix(value, "//")
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}
	return parsed.Host != "" && parsed.User == nil
}

func NormalizeAuthPageBackground(value string) string {
	if !IsValidAuthPageBackground(value) {
		return ""
	}
	return value
}

func NormalizeAuthPageFormPosition(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), AuthPageFormPositionRight) {
		return AuthPageFormPositionRight
	}
	return AuthPageFormPositionLeft
}
