package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAuthPageBackgroundValidation(t *testing.T) {
	tests := []struct {
		name  string
		value string
		valid bool
	}{
		{name: "empty falls back to built-in", value: "", valid: true},
		{name: "absolute https URL", value: "https://cdn.example.com/login.jpg", valid: true},
		{name: "absolute http URL with query", value: "http://cdn.example.com/login.mp4?token=abc", valid: true},
		{name: "absolute https URL with explicit port", value: "https://cdn.example.com:8443/login.jpg", valid: true},
		{name: "root relative asset", value: "/auth/login-bg.webp", valid: true},
		{name: "missing slashes after scheme", value: "https:cdn.example.com/login.jpg", valid: false},
		{name: "empty authority", value: "https:///cdn.example.com/login.jpg", valid: false},
		{name: "hostname without value", value: "https://:443/login.jpg", valid: false},
		{name: "out of range port", value: "https://cdn.example.com:99999/login.jpg", valid: false},
		{name: "zero port", value: "https://cdn.example.com:0/login.jpg", valid: false},
		{name: "protocol relative URL", value: "//cdn.example.com/login.jpg", valid: false},
		{name: "javascript URL", value: "javascript:alert(1)", valid: false},
		{name: "ftp URL", value: "ftp://cdn.example.com/login.jpg", valid: false},
		{name: "URL with credentials", value: "https://user:pass@cdn.example.com/login.jpg", valid: false},
		{name: "leading whitespace", value: " https://cdn.example.com/login.jpg", valid: false},
		{name: "embedded whitespace", value: "https://cdn.example.com/login bg.jpg", valid: false},
		{name: "backslash", value: "/auth\\login.jpg", valid: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.valid, common.IsValidAuthPageBackground(tt.value))
		})
	}
}

func TestUpdateOptionRejectsInvalidAuthPageSettings(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		value   string
		message string
	}{
		{
			name:    "login background script URL",
			key:     "LoginPageBackground",
			value:   "javascript:alert(1)",
			message: "Enter an http(s) URL or a path starting with /",
		},
		{
			name:    "register background protocol relative URL",
			key:     "RegisterPageBackground",
			value:   "//cdn.example.com/register.jpg",
			message: "Enter an http(s) URL or a path starting with /",
		},
		{
			name:    "login form position",
			key:     "LoginPageFormPosition",
			value:   "center",
			message: "Auth page form position must be left or right",
		},
		{
			name:    "register form position uppercase",
			key:     "RegisterPageFormPosition",
			value:   "RIGHT",
			message: "Auth page form position must be left or right",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			context, _ := gin.CreateTestContext(response)
			context.Request = httptest.NewRequest(
				http.MethodPut,
				"/api/option/",
				strings.NewReader(`{"key":"`+tt.key+`","value":"`+tt.value+`"}`),
			)

			UpdateOption(context)

			assert.Equal(t, http.StatusOK, response.Code)
			var payload struct {
				Success bool   `json:"success"`
				Message string `json:"message"`
			}
			require.NoError(t, common.Unmarshal(response.Body.Bytes(), &payload))
			assert.False(t, payload.Success)
			assert.Equal(t, tt.message, payload.Message)
		})
	}
}

func TestGetStatusReturnsAuthPageSettings(t *testing.T) {
	originalMap := common.OptionMap
	originalLoginBackground := common.LoginPageBackground
	originalRegisterBackground := common.RegisterPageBackground
	originalLoginPosition := common.LoginPageFormPosition
	originalRegisterPosition := common.RegisterPageFormPosition
	t.Cleanup(func() {
		common.OptionMap = originalMap
		common.LoginPageBackground = originalLoginBackground
		common.RegisterPageBackground = originalRegisterBackground
		common.LoginPageFormPosition = originalLoginPosition
		common.RegisterPageFormPosition = originalRegisterPosition
	})
	common.OptionMap = map[string]string{}
	common.LoginPageBackground = "https://cdn.example.com/login.jpg"
	common.RegisterPageBackground = "/auth/register.mp4"
	common.LoginPageFormPosition = "right"
	common.RegisterPageFormPosition = "left"

	response := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(response)
	context.Request = httptest.NewRequest(http.MethodGet, "/api/status", nil)

	GetStatus(context)

	var payload struct {
		Success bool           `json:"success"`
		Data    map[string]any `json:"data"`
	}
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &payload))
	require.True(t, payload.Success)
	assert.Equal(t, "https://cdn.example.com/login.jpg", payload.Data["login_page_background"])
	assert.Equal(t, "/auth/register.mp4", payload.Data["register_page_background"])
	assert.Equal(t, "right", payload.Data["login_page_form_position"])
	assert.Equal(t, "left", payload.Data["register_page_form_position"])
}
