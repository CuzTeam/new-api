package common

import (
	"net/url"
	"strconv"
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
	if parsed.User != nil || parsed.Hostname() == "" {
		return false
	}
	if port := parsed.Port(); port != "" {
		parsedPort, err := strconv.Atoi(port)
		if err != nil || parsedPort < 1 || parsedPort > 65535 {
			return false
		}
	}
	return true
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
