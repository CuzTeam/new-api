package controller

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/oauth"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type emailHTTPTransport func(*http.Request) (*http.Response, error)

func (transport emailHTTPTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func configureEmailDelivery(t *testing.T, options map[string]string) {
	t.Helper()
	common.OptionMapRWMutex.Lock()
	original := common.OptionMap
	common.OptionMap = options
	common.OptionMapRWMutex.Unlock()
	originalTransport := http.DefaultTransport
	originalFrom, originalAccount, originalServer := common.SMTPFrom, common.SMTPAccount, common.SMTPServer
	common.SMTPFrom, common.SMTPAccount, common.SMTPServer = "", "", ""
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		common.OptionMap = original
		common.OptionMapRWMutex.Unlock()
		http.DefaultTransport = originalTransport
		common.SMTPFrom, common.SMTPAccount, common.SMTPServer = originalFrom, originalAccount, originalServer
	})
}

func TestResendDeliversThroughSelectedProvider(t *testing.T) {
	configureEmailDelivery(t, map[string]string{"EmailProvider": "resend", "ResendApiKey": "test-key", "ResendFrom": "New API <sender@example.com>"})
	calls := 0
	http.DefaultTransport = emailHTTPTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		assert.Equal(t, "https://api.resend.com/emails", request.URL.String())
		assert.Equal(t, http.MethodPost, request.Method)
		assert.Equal(t, "Bearer test-key", request.Header.Get("Authorization"))
		assert.Equal(t, "application/json", request.Header.Get("Content-Type"))
		_, hasDeadline := request.Context().Deadline()
		assert.True(t, hasDeadline, "email delivery must have a bounded wait")
		var body struct {
			From    string   `json:"from"`
			To      []string `json:"to"`
			Subject string   `json:"subject"`
			HTML    *string  `json:"html"`
			Text    *string  `json:"text"`
		}
		require.NoError(t, common.DecodeJson(request.Body, &body))
		assert.Equal(t, `"New API" <sender@example.com>`, body.From)
		assert.Equal(t, []string{"one@example.com", "two@example.com"}, body.To)
		assert.Equal(t, "验证码", body.Subject)
		assert.Nil(t, body.HTML, "the default plain theme must not send an html field")
		require.NotNil(t, body.Text)
		assert.Contains(t, *body.Text, "123456")
		assert.NotContains(t, *body.Text, "<p>")
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"email-test-id"}`)), Header: make(http.Header)}, nil
	})
	require.NoError(t, common.SendEmail("验证码", "one@example.com; two@example.com", "<p>123456</p>"))
	assert.Equal(t, 1, calls, "no SMTP configuration is needed and no duplicate request is made")
}

func TestResendUsesSelectedEmailTheme(t *testing.T) {
	tests := []struct {
		name, theme string
		plain       bool
	}{
		{"plain", common.EmailThemePlain, true},
		{"barebone", common.EmailThemeBarebone, false},
		{"matte", common.EmailThemeMatte, false},
		{"protocol", common.EmailThemeProtocol, false},
		{"studio", common.EmailThemeStudio, false},
		{"unknown theme falls back to plain", "unknown", true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			configureEmailDelivery(t, map[string]string{
				"EmailProvider": "resend",
				"ResendApiKey":  "test-key",
				"ResendFrom":    "sender@example.com",
				"EmailTheme":    test.theme,
			})
			var body struct {
				HTML *string `json:"html"`
				Text *string `json:"text"`
			}
			calls := 0
			http.DefaultTransport = emailHTTPTransport(func(request *http.Request) (*http.Response, error) {
				calls++
				require.NoError(t, common.DecodeJson(request.Body, &body))
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"email-theme"}`)), Header: make(http.Header)}, nil
			})
			require.NoError(t, common.SendEmail("Verification", "one@example.com", "<p>123456</p>"))
			require.Equal(t, 1, calls)
			if test.plain {
				assert.Nil(t, body.HTML, "plain themes must not send an html field")
				require.NotNil(t, body.Text)
				assert.Contains(t, *body.Text, "123456")
				assert.NotContains(t, *body.Text, "<p>")
				return
			}
			assert.Nil(t, body.Text, "HTML themes must use the html field")
			require.NotNil(t, body.HTML)
			assert.True(t, strings.HasPrefix(*body.HTML, "<!DOCTYPE html>"))
			assert.Contains(t, *body.HTML, "<p>123456</p>")
			assert.Contains(t, *body.HTML, "New API")
		})
	}
}

func TestResendFailuresDoNotRetryFallbackOrExposeSensitiveContent(t *testing.T) {
	for _, status := range []int{302, 400, 401, 403, 429, 500} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			configureEmailDelivery(t, map[string]string{"EmailProvider": "resend", "ResendApiKey": "test-key", "ResendFrom": "sender@example.com"})
			calls := 0
			http.DefaultTransport = emailHTTPTransport(func(request *http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: status, Header: http.Header{"Location": []string{"https://untrusted.example/emails"}}, Body: io.NopCloser(strings.NewReader(`{"message":"test-key 123456 reset-token"}`))}, nil
			})
			err := common.SendEmail("verification", "one@example.com", "123456 reset-token")
			require.EqualError(t, err, "Resend email delivery failed (HTTP "+strconv.Itoa(status)+")")
			assert.Equal(t, 1, calls, "do not retry or follow redirects")
		})
	}
}

func TestResendRejectsIncompleteOrInvalidConfigurationBeforeSending(t *testing.T) {
	tests := []struct{ name, key, from, receiver string }{
		{"missing key", "", "sender@example.com", "one@example.com"},
		{"header injection", "key\r\nInjected: value", "sender@example.com", "one@example.com"},
		{"missing sender", "test-key", "", "one@example.com"},
		{"invalid sender", "test-key", "bad-address", "one@example.com"},
		{"invalid recipient", "test-key", "sender@example.com", "bad-address"},
		{"empty recipient", "test-key", "sender@example.com", ""},
		{"too many recipients", "test-key", "sender@example.com", strings.Repeat("one@example.com;", 50) + "two@example.com"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			configureEmailDelivery(t, map[string]string{"EmailProvider": "resend", "ResendApiKey": test.key, "ResendFrom": test.from})
			http.DefaultTransport = emailHTTPTransport(func(*http.Request) (*http.Response, error) {
				t.Fatal("invalid settings must not make a request")
				return nil, errors.New("unexpected request")
			})
			err := common.SendEmail("verification", test.receiver, "123456")
			require.Error(t, err)
			assert.NotContains(t, err.Error(), "123456")
			assert.NotContains(t, err.Error(), "test-key")
		})
	}
}

func TestResendRejectsMalformedSuccessAndSanitizesTransportErrors(t *testing.T) {
	for _, body := range []string{`{}`, `not json`, `{"id":false}`, `{"id":""}`} {
		t.Run(body, func(t *testing.T) {
			configureEmailDelivery(t, map[string]string{"EmailProvider": "resend", "ResendApiKey": "test-key", "ResendFrom": "sender@example.com"})
			http.DefaultTransport = emailHTTPTransport(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
			})
			require.EqualError(t, common.SendEmail("verification", "one@example.com", "123456"), "Invalid Resend delivery response")
		})
	}
	configureEmailDelivery(t, map[string]string{"EmailProvider": "resend", "ResendApiKey": "test-key", "ResendFrom": "sender@example.com"})
	http.DefaultTransport = emailHTTPTransport(func(*http.Request) (*http.Response, error) { return nil, errors.New("test-key 123456 reset-token") })
	require.EqualError(t, common.SendEmail("verification", "one@example.com", "123456"), "Resend request failed")
}

func TestSMTPAndLegacyConfigurationNeverUseResend(t *testing.T) {
	for _, provider := range []string{"", "smtp", "invalid"} {
		t.Run("provider="+provider, func(t *testing.T) {
			configureEmailDelivery(t, map[string]string{"EmailProvider": provider, "ResendApiKey": "test-key", "ResendFrom": "sender@example.com"})
			http.DefaultTransport = emailHTTPTransport(func(*http.Request) (*http.Response, error) {
				t.Fatal("SMTP and unknown providers must not invoke Resend")
				return nil, errors.New("unexpected request")
			})
			require.Error(t, common.SendEmail("verification", "one@example.com", "123456"))
		})
	}
}

func TestEmailOptionsNeverReturnResendCredentials(t *testing.T) {
	configureEmailDelivery(t, map[string]string{"EmailProvider": "resend", "ResendApiKey": "private-email-credential", "ResendFrom": "sender@example.com"})
	response := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(response)
	context.Request = httptest.NewRequest(http.MethodGet, "/api/option/", nil)
	GetOptions(context)
	require.Equal(t, http.StatusOK, response.Code)
	assert.NotContains(t, response.Body.String(), "private-email-credential")
	assert.NotContains(t, response.Body.String(), "ResendApiKey")
	assert.Contains(t, response.Body.String(), "ResendFrom")
	assert.Contains(t, response.Body.String(), `"key":"ResendKeyConfigured","value":"true"`)
}

func TestEmailProviderOptionRejectsInvalidValues(t *testing.T) {
	for _, provider := range []string{"", "both", "SMTP", "smtp,resend"} {
		t.Run(provider, func(t *testing.T) {
			configureEmailDelivery(t, map[string]string{"EmailProvider": "smtp"})
			body, err := common.Marshal(OptionUpdateRequest{Key: "EmailProvider", Value: provider})
			require.NoError(t, err)
			response := httptest.NewRecorder()
			context, _ := gin.CreateTestContext(response)
			context.Request = httptest.NewRequest(http.MethodPut, "/api/option/", strings.NewReader(string(body)))
			UpdateOption(context)
			assert.Contains(t, response.Body.String(), `"success":false`)
			assert.Contains(t, response.Body.String(), `"message_key":"Email sending method must be SMTP or Resend"`)
			assert.Equal(t, "smtp", common.OptionMap["EmailProvider"])
		})
	}
}

func TestEmailProviderCannotActivateIncompleteResend(t *testing.T) {
	for name, settings := range map[string]map[string]string{
		"missing key":    {"ResendFrom": "sender@example.com"},
		"missing sender": {"ResendApiKey": "test-key"},
		"invalid sender": {"ResendApiKey": "test-key", "ResendFrom": "invalid"},
		"invalid key":    {"ResendApiKey": "key\r\nInjected: value", "ResendFrom": "sender@example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			settings["EmailProvider"] = "smtp"
			configureEmailDelivery(t, settings)
			response := httptest.NewRecorder()
			context, _ := gin.CreateTestContext(response)
			context.Request = httptest.NewRequest(http.MethodPut, "/api/option/", strings.NewReader(`{"key":"EmailProvider","value":"resend"}`))
			require.NotPanics(t, func() { UpdateOption(context) }, "invalid activation must fail before accessing storage")
			assert.Contains(t, response.Body.String(), `"success":false`)
			assert.Contains(t, response.Body.String(), `"message_key":"Resend `)
			assert.Equal(t, "smtp", common.OptionMap["EmailProvider"])
			assert.NotContains(t, response.Body.String(), "test-key")
		})
	}
}

func TestResendSettingsChangesKeepActiveDeliveryWorking(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Option{}))
	previousDB, previousRedis := model.DB, common.RedisEnabled
	model.DB, common.RedisEnabled = db, false
	t.Cleanup(func() { model.DB, common.RedisEnabled = previousDB, previousRedis })

	tests := []struct {
		name, provider, key, value string
		saved                      bool
	}{
		{"active sender the parser rejects", "resend", "ResendFrom", "notify..team@example.com", false},
		{"active key cleared", "resend", "ResendApiKey", " ", false},
		{"active sender renamed", "resend", "ResendFrom", `"New API" <notify@example.com>`, true},
		{"inactive sender saved before its key", "smtp", "ResendFrom", "notify@example.com", true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			settings := map[string]string{"EmailProvider": test.provider, "ResendApiKey": "test-key", "ResendFrom": "sender@example.com"}
			if test.provider == "smtp" {
				settings["ResendApiKey"] = ""
			}
			configureEmailDelivery(t, settings)
			before := settings[test.key]
			body, err := common.Marshal(OptionUpdateRequest{Key: test.key, Value: test.value})
			require.NoError(t, err)
			response := httptest.NewRecorder()
			context, _ := gin.CreateTestContext(response)
			context.Request = httptest.NewRequest(http.MethodPut, "/api/option/", strings.NewReader(string(body)))
			UpdateOption(context)
			if test.saved {
				assert.Contains(t, response.Body.String(), `"success":true`)
				assert.Equal(t, test.value, common.OptionMap[test.key])
				return
			}
			assert.Contains(t, response.Body.String(), `"message_key":"Resend `)
			assert.Equal(t, before, common.OptionMap[test.key])
		})
	}
}

func TestEmailKeyStatusIsDerivedAndReadOnly(t *testing.T) {
	configureEmailDelivery(t, map[string]string{"EmailProvider": "smtp", "ResendKeyConfigured": "true"})
	response := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(response)
	context.Request = httptest.NewRequest(http.MethodGet, "/api/option/", nil)
	GetOptions(context)
	assert.Contains(t, response.Body.String(), `"key":"ResendKeyConfigured","value":"false"`)
	assert.NotContains(t, response.Body.String(), `"value":"true"`)

	response = httptest.NewRecorder()
	context, _ = gin.CreateTestContext(response)
	context.Request = httptest.NewRequest(http.MethodPut, "/api/option/", strings.NewReader(`{"key":"ResendKeyConfigured","value":true}`))
	UpdateOption(context)
	assert.Contains(t, response.Body.String(), `"success":false`)
	assert.Contains(t, response.Body.String(), "read-only")
}

func TestPublicEmailResponsesDoNotWaitForDelivery(t *testing.T) {
	db := setupManageUserTestDB(t)
	const signup, reset = "new@example.org", "existing@example.org"
	require.NoError(t, db.Create(&model.User{Username: "existing", Email: reset, Status: common.UserStatusEnabled}).Error)
	register, password := common.RegisterEnabled, common.PasswordRegisterEnabled
	verification, login := common.EmailVerificationEnabled, common.PasswordLoginEnabled
	common.RegisterEnabled, common.PasswordRegisterEnabled = true, true
	common.EmailVerificationEnabled, common.PasswordLoginEnabled = true, true
	t.Cleanup(func() {
		common.RegisterEnabled, common.PasswordRegisterEnabled = register, password
		common.EmailVerificationEnabled, common.PasswordLoginEnabled = verification, login
		common.DeleteKey(signup, common.EmailVerificationPurpose)
		common.DeleteKey(reset, common.PasswordResetPurpose)
	})
	configureEmailDelivery(t, map[string]string{"EmailProvider": "resend", "ResendApiKey": "test-key", "ResendFrom": "sender@example.org"})
	engine := gin.New()
	engine.GET("/api/verification", SendEmailVerification)
	engine.GET("/api/reset_password", SendPasswordResetEmail)
	for _, path := range []string{"/api/verification?email=" + signup, "/api/reset_password?email=" + reset} {
		t.Run(path, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				release := make(chan struct{})
				defer close(release)
				var delivering bool
				http.DefaultTransport = emailHTTPTransport(func(req *http.Request) (*http.Response, error) {
					delivering = true
					<-release
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"id":"sent"}`))}, nil
				})
				var result *httptest.ResponseRecorder
				go func() {
					rec := httptest.NewRecorder()
					engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
					result = rec
				}()
				synctest.Wait()
				require.True(t, delivering)
				require.NotNil(t, result, "the handler must return while the provider is still blocked")
				assert.Equal(t, http.StatusOK, result.Code)
				assert.JSONEq(t, `{"success":true,"message":""}`, result.Body.String())
			})
		})
	}
}

func TestRegistrationEmailRequiresSuccessfulLookupAndSingleUseCode(t *testing.T) {
	db := setupManageUserTestDB(t)
	const email = "signup@example.org"
	register, password, verification := common.RegisterEnabled, common.PasswordRegisterEnabled, common.EmailVerificationEnabled
	common.RegisterEnabled, common.PasswordRegisterEnabled, common.EmailVerificationEnabled = true, true, true
	t.Cleanup(func() {
		common.RegisterEnabled, common.PasswordRegisterEnabled, common.EmailVerificationEnabled = register, password, verification
		common.DeleteKey(email, common.EmailVerificationPurpose)
	})
	configureEmailDelivery(t, map[string]string{"EmailProvider": "resend", "ResendApiKey": "test-key", "ResendFrom": "sender@example.org"})
	var code string
	welcomeEmails := 0
	codePattern := regexp.MustCompile(`Your verification code is: ([0-9a-f]{6})`)
	failDelivery := true
	http.DefaultTransport = emailHTTPTransport(func(req *http.Request) (*http.Response, error) {
		var mail struct {
			HTML *string `json:"html"`
			Text *string `json:"text"`
		}
		if err := common.DecodeJson(req.Body, &mail); err != nil {
			return nil, err
		}
		if mail.HTML != nil || mail.Text == nil {
			return nil, errors.New("expected a plain text email")
		}
		match := codePattern.FindStringSubmatch(*mail.Text)
		if len(match) != 2 {
			if strings.Contains(*mail.Text, "Welcome") {
				welcomeEmails++
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"id":"welcome-email"}`))}, nil
			}
			return nil, errors.New("missing verification code")
		}
		code = match[1]
		if failDelivery {
			return nil, errors.New("delivery unavailable")
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"id":"test-email"}`))}, nil
	})
	engine := gin.New()
	engine.GET("/api/verification", SendEmailVerification)
	engine.POST("/api/user/register", Register)
	const path = "/api/verification?email=" + email
	const accepted = `{"success":true,"message":""}`

	model.DB = db.Session(&gorm.Session{})
	model.DB.AddError(errors.New("lookup unavailable"))
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	require.NoError(t, WaitForAccountEmails(t.Context()))
	model.DB = db
	assert.JSONEq(t, accepted, rec.Body.String())
	assert.Empty(t, code, "lookup failures must not trigger delivery")

	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	require.NoError(t, WaitForAccountEmails(t.Context()))
	require.NotEmpty(t, code)
	assert.JSONEq(t, accepted, rec.Body.String())
	assert.False(t, common.VerifyCodeWithKey(email, code, common.EmailVerificationPurpose))

	failDelivery = false
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	require.NoError(t, WaitForAccountEmails(t.Context()))
	require.JSONEq(t, accepted, rec.Body.String())
	available := rec
	body, err := common.Marshal(model.User{Username: "signup", Password: "Test-password-123", Email: email, VerificationCode: code})
	require.NoError(t, err)
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(string(body))))
	require.Contains(t, rec.Body.String(), `"success":true`)
	require.NoError(t, WaitForAccountEmails(t.Context()))
	assert.Equal(t, 1, welcomeEmails, "successful registration sends one welcome email")
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(string(body))))
	assert.Contains(t, rec.Body.String(), `"message_key":"Verification code is incorrect or has expired"`)

	// The same request after registration must look identical, without issuing a new code.
	code = ""
	common.RegisterVerificationCodeWithKey(email, "previous", common.EmailVerificationPurpose)
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/verification?email=Signup@Example.ORG", nil))
	require.NoError(t, WaitForAccountEmails(t.Context()))
	assert.Equal(t, available.Code, rec.Code)
	assert.Equal(t, available.Header(), rec.Header())
	assert.Equal(t, available.Body.String(), rec.Body.String())
	assert.Empty(t, code)
	assert.True(t, common.VerifyCodeWithKey(email, "previous", common.EmailVerificationPurpose))
}

func TestPasswordResetUsesStoredEmailAndSingleUseToken(t *testing.T) {
	require.NoError(t, i18n.Init())
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.UserSession{}))
	previousDB, previousRedis, previousServerAddress, previousValidMinutes := model.DB, common.RedisEnabled, system_setting.ServerAddress, common.VerificationValidMinutes
	previousLogin := common.PasswordLoginEnabled
	common.PasswordLoginEnabled = true
	model.DB, common.RedisEnabled, system_setting.ServerAddress = db, false, "https://gateway.example"
	t.Cleanup(func() {
		model.DB = previousDB
		common.RedisEnabled = previousRedis
		system_setting.ServerAddress = previousServerAddress
		common.VerificationValidMinutes = previousValidMinutes
		common.PasswordLoginEnabled = previousLogin
		common.DeleteKey("victim+tag@example.com", common.PasswordResetPurpose)
		common.DeleteKey("victim+tag@exámple.com", common.PasswordResetPurpose)
	})

	originalHash, err := common.HashAccountPassword("OriginalPass123!")
	require.NoError(t, err)
	victim := model.User{
		Username:    "victim",
		Password:    originalHash,
		Email:       "Victim+Tag@Example.com",
		AffCode:     "vic1",
		Status:      common.UserStatusEnabled,
		AuthVersion: 1,
	}
	require.NoError(t, db.Create(&victim).Error)
	// Also ensure a look-alike email stored alongside does not confuse lookup.
	require.NoError(t, db.Create(&model.User{
		Username: "other",
		Password: originalHash,
		Email:    "victim+tag@exàmple.com",
		AffCode:  "oth1",
		Status:   common.UserStatusEnabled,
	}).Error)

	type deliveredEmail struct {
		To   []string
		Text string
	}
	var delivered []deliveredEmail
	failDelivery := false
	var replacementCode string
	configureEmailDelivery(t, map[string]string{
		"EmailProvider": "resend",
		"ResendApiKey":  "test-key",
		"ResendFrom":    "sender@example.com",
	})
	http.DefaultTransport = emailHTTPTransport(func(request *http.Request) (*http.Response, error) {
		var body struct {
			To   []string `json:"to"`
			HTML *string  `json:"html"`
			Text *string  `json:"text"`
		}
		if err := common.DecodeJson(request.Body, &body); err != nil {
			return nil, err
		}
		if body.HTML != nil || body.Text == nil {
			return nil, errors.New("expected a plain text email")
		}
		delivered = append(delivered, deliveredEmail{To: body.To, Text: *body.Text})
		if failDelivery {
			if replacementCode != "" {
				common.RegisterVerificationCodeWithKey(model.NormalizeEmail(victim.Email), replacementCode, common.PasswordResetPurpose)
			}
			return &http.Response{StatusCode: http.StatusInternalServerError, Body: io.NopCloser(strings.NewReader(`{"message":"smtp down"}`)), Header: make(http.Header)}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"id":"email-1"}`)), Header: make(http.Header)}, nil
	})

	tokenRe := regexp.MustCompile(`https://gateway\.example/user/reset\?email=([^&'"<\s]+)&token=([0-9a-f]+)`)

	// 1. Accent look-alike address does not match victim and sends no mail.
	resp := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(resp)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/reset_password?email="+url.QueryEscape("victim+tag@exámple.com"), nil)
	SendPasswordResetEmail(ctx)
	require.NoError(t, WaitForAccountEmails(t.Context()))
	require.Equal(t, http.StatusOK, resp.Code)
	assert.Contains(t, resp.Body.String(), `"success":true`)
	assert.Empty(t, delivered)

	// 2. Preserve the mailbox on file for delivery, but use the normalized key in the URL.
	resp = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(resp)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/reset_password?email="+url.QueryEscape("VICTIM+TAG@EXAMPLE.COM"), nil)
	SendPasswordResetEmail(ctx)
	require.NoError(t, WaitForAccountEmails(t.Context()))
	require.Equal(t, http.StatusOK, resp.Code)
	require.Len(t, delivered, 1)
	assert.Equal(t, []string{victim.Email}, delivered[0].To)
	matches := tokenRe.FindStringSubmatch(delivered[0].Text)
	require.Len(t, matches, 3)
	assert.Equal(t, url.QueryEscape("victim+tag@example.com"), matches[1])
	token := matches[2]

	// Closing password login must also block redemption of a previously issued link.
	common.PasswordLoginEnabled = false
	resp = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(resp)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/user/reset", strings.NewReader(`{"email":"victim+tag@example.com","token":"`+token+`"}`))
	ResetPassword(ctx)
	require.Contains(t, resp.Body.String(), `"message_key":"Password login has been disabled by administrator"`)
	common.PasswordLoginEnabled = true

	// 3. Redeeming with look-alike email fails even with the real token.
	resp = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(resp)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/user/reset", strings.NewReader(`{"email":"victim+tag@exámple.com","token":"`+token+`"}`))
	ResetPassword(ctx)
	assert.Contains(t, resp.Body.String(), `"success":false`)

	// 4. Redeeming once with the real email resets the password and rotates auth version.
	resp = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(resp)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/user/reset", strings.NewReader(`{"email":"Victim+Tag@Example.com","token":"`+token+`"}`))
	ResetPassword(ctx)
	require.Equal(t, http.StatusOK, resp.Code)
	var resetResp struct {
		Success bool   `json:"success"`
		Data    string `json:"data"`
	}
	require.NoError(t, common.Unmarshal(resp.Body.Bytes(), &resetResp))
	require.True(t, resetResp.Success)
	require.NotEmpty(t, resetResp.Data)

	var updated model.User
	require.NoError(t, db.First(&updated, victim.Id).Error)
	assert.True(t, common.ValidatePasswordAndHash(resetResp.Data, updated.Password))
	assert.False(t, common.ValidatePasswordAndHash("OriginalPass123!", updated.Password))
	assert.Equal(t, int64(2), updated.AuthVersion)

	// 5. Replaying the same token is rejected.
	resp = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(resp)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/user/reset", strings.NewReader(`{"email":"victim+tag@example.com","token":"`+token+`"}`))
	ResetPassword(ctx)
	assert.Contains(t, resp.Body.String(), `"success":false`)

	// 6. Failed delivery revokes the generated token so no undelivered code remains active.
	failDelivery = true
	resp = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(resp)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/reset_password?email="+url.QueryEscape("victim+tag@example.com"), nil)
	SendPasswordResetEmail(ctx)
	require.NoError(t, WaitForAccountEmails(t.Context()))
	require.Len(t, delivered, 2)
	failedMatches := tokenRe.FindStringSubmatch(delivered[1].Text)
	require.Len(t, failedMatches, 3)
	assert.False(t, common.VerifyCodeWithKey("victim+tag@example.com", failedMatches[2], common.PasswordResetPurpose))

	// A late delivery failure must not revoke the code issued by a newer request.
	replacementCode = common.GenerateVerificationCode(0)
	ctx, _ = gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/reset_password?email="+url.QueryEscape(victim.Email), nil)
	SendPasswordResetEmail(ctx)
	require.NoError(t, WaitForAccountEmails(t.Context()))
	require.Len(t, delivered, 3)
	assert.True(t, common.ConsumeCodeWithKey(model.NormalizeEmail(victim.Email), replacementCode, common.PasswordResetPurpose))

	// 7. Expired token is rejected and cleared.
	failDelivery = false
	common.VerificationValidMinutes = 0
	common.RegisterVerificationCodeWithKey("victim+tag@example.com", "expired-token-value", common.PasswordResetPurpose)
	resp = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(resp)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/user/reset", strings.NewReader(`{"email":"victim+tag@example.com","token":"expired-token-value"}`))
	ResetPassword(ctx)
	assert.Contains(t, resp.Body.String(), `"success":false`)
}

func TestEmailThemeOptionPersistsOnlySupportedThemes(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Option{}))
	previousDB, previousRedis := model.DB, common.RedisEnabled
	model.DB, common.RedisEnabled = db, false
	t.Cleanup(func() { model.DB, common.RedisEnabled = previousDB, previousRedis })
	configureEmailDelivery(t, map[string]string{"EmailTheme": common.EmailThemePlain})

	update := func(theme string) string {
		body, err := common.Marshal(OptionUpdateRequest{Key: "EmailTheme", Value: theme})
		require.NoError(t, err)
		response := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(response)
		context.Request = httptest.NewRequest(http.MethodPut, "/api/option/", strings.NewReader(string(body)))
		UpdateOption(context)
		return response.Body.String()
	}
	for _, theme := range []string{common.EmailThemeBarebone, common.EmailThemeMatte, common.EmailThemeProtocol, common.EmailThemeStudio, common.EmailThemePlain} {
		t.Run("accepts "+theme, func(t *testing.T) {
			response := update(theme)
			assert.Contains(t, response, `"success":true`)
			assert.Equal(t, theme, common.OptionMap["EmailTheme"])
			var stored model.Option
			require.NoError(t, db.First(&stored, "key = ?", "EmailTheme").Error)
			assert.Equal(t, theme, stored.Value)
		})
	}
	for _, test := range []struct{ name, theme string }{
		{"empty", ""},
		{"wrong case", "Plain"},
		{"unknown", "neon"},
	} {
		t.Run("rejects "+test.name, func(t *testing.T) {
			response := update(test.theme)
			assert.Contains(t, response, `"success":false`)
			assert.Contains(t, response, `"message_key":"Unsupported email theme"`)
			assert.Equal(t, common.EmailThemePlain, common.OptionMap["EmailTheme"])
			var stored model.Option
			require.NoError(t, db.First(&stored, "key = ?", "EmailTheme").Error)
			assert.Equal(t, common.EmailThemePlain, stored.Value)
		})
	}
}

func TestEmailThemePreviewUsesCurrentBranding(t *testing.T) {
	configureEmailDelivery(t, map[string]string{
		"EmailProvider": "resend",
		"ResendApiKey":  "test-key",
		"ResendFrom":    "sender@example.com",
	})
	http.DefaultTransport = emailHTTPTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("email theme preview must not send an email")
		return nil, errors.New("unexpected request")
	})
	previousName, previousLogo, previousFooter := common.SystemName, common.Logo, common.Footer
	previousServerAddress := system_setting.ServerAddress
	common.SystemName, common.Logo = `<b>Preview & Co</b>`, "https://cdn.example.com/logo.png?a=1&b=2"
	common.Footer = ""
	system_setting.ServerAddress = "https://gateway.example"
	t.Cleanup(func() {
		common.SystemName, common.Logo, common.Footer = previousName, previousLogo, previousFooter
		system_setting.ServerAddress = previousServerAddress
	})
	const previewResetLink = "https://gateway.example/user/reset?email=alex%40example.com&token=preview-token"

	preview := func(theme string, kind ...string) (*httptest.ResponseRecorder, emailThemePreview, map[string]any) {
		response := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(response)
		target := "/api/option/email_theme_preview"
		query := url.Values{}
		if theme != "" {
			query.Set("theme", theme)
		}
		if len(kind) > 0 && kind[0] != "" {
			query.Set("kind", kind[0])
		}
		if encoded := query.Encode(); encoded != "" {
			target += "?" + encoded
		}
		context.Request = httptest.NewRequest(http.MethodGet, target, nil)
		GetEmailThemePreview(context)
		var result struct {
			Success    bool              `json:"success"`
			Message    string            `json:"message"`
			Data       emailThemePreview `json:"data"`
			MessageKey string            `json:"message_key"`
		}
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
		return response, result.Data, map[string]any{
			"success":     result.Success,
			"message":     result.Message,
			"message_key": result.MessageKey,
		}
	}

	for _, test := range []struct {
		theme, format string
		plain         bool
	}{
		{common.EmailThemePlain, "text", true},
		{common.EmailThemeBarebone, "html", false},
		{common.EmailThemeMatte, "html", false},
		{common.EmailThemeProtocol, "html", false},
		{common.EmailThemeStudio, "html", false},
	} {
		t.Run(test.theme, func(t *testing.T) {
			response, data, result := preview(test.theme)
			require.Equal(t, http.StatusOK, response.Code)
			assert.Equal(t, true, result["success"])
			assert.Equal(t, "", result["message"])
			assert.Equal(t, test.theme, data.Theme)
			assert.Equal(t, test.format, data.Format)
			if test.plain {
				assert.Contains(t, data.Content, "Hello, you are resetting your password for")
				assert.Contains(t, data.Content, "Reset password ("+previewResetLink+")")
				assert.Contains(t, data.Content, "<b>Preview & Co</b>")
				assert.NotContains(t, data.Content, "<p>")
				assert.NotContains(t, data.Content, "<a ")
				assert.NotContains(t, data.Content, ".email-action")
				assert.NotContains(t, data.Content, "<!DOCTYPE html>")
				return
			}
			assert.True(t, strings.HasPrefix(data.Content, "<!DOCTYPE html>"))
			assert.Contains(t, data.Content, "Reset your password")
			assert.Contains(t, data.Content, `class="email-action"`)
			assert.Contains(t, data.Content, `href="`+strings.ReplaceAll(previewResetLink, "&", "&amp;")+`"`)
			assert.Contains(t, data.Content, "&lt;b&gt;Preview &amp; Co&lt;/b&gt;")
			assert.Contains(t, data.Content, `<img src="https://cdn.example.com/logo.png?a=1&amp;b=2"`)
			assert.Contains(t, data.Content, ".email-action a{")
			assert.Contains(t, data.Content, "&copy;")
		})
	}

	for _, test := range []struct {
		theme, kind string
		contains    []string
	}{
		{common.EmailThemeBarebone, "welcome", []string{"Welcome to", "barebones/barebones-image.png", "Get started in four steps"}},
		{common.EmailThemeMatte, "welcome", []string{"Welcome to", "collage/collage-image-5.png", "collage/collage-image-4.png"}},
		{common.EmailThemeProtocol, "welcome", []string{"Welcome to", "dither/dither-image-1.png"}},
		{common.EmailThemeStudio, "welcome", []string{"Welcome to", "tech/tech-image-5.png", "tech/tech-image-6.png"}},
		{common.EmailThemeProtocol, "activation", []string{"Confirm your email address", "123456", "dither/dither-image-1.png"}},
		{common.EmailThemeMatte, "subscription_confirmation", []string{"You&#39;re subscribed", ">Plan<", ">Pro<", "#D3D9CB"}},
		{common.EmailThemeProtocol, "subscription_confirmation", []string{"You&#39;re subscribed", "dither/dither-image-1.png"}},
	} {
		t.Run("kind "+test.kind+"/"+test.theme, func(t *testing.T) {
			response, data, result := preview(test.theme, test.kind)
			require.Equal(t, http.StatusOK, response.Code)
			assert.Equal(t, true, result["success"])
			assert.Equal(t, "html", data.Format)
			for _, expected := range test.contains {
				assert.Contains(t, data.Content, expected)
			}
		})
	}

	response, data, result := preview(common.EmailThemePlain, "activation")
	require.Equal(t, http.StatusOK, response.Code)
	assert.Equal(t, true, result["success"])
	assert.Equal(t, "text", data.Format)
	assert.Contains(t, data.Content, "Continue signup")
	assert.Contains(t, data.Content, "123456")

	response, _, result = preview(common.EmailThemeBarebone, "unknown")
	assert.Equal(t, http.StatusOK, response.Code)
	assert.Equal(t, false, result["success"])
	assert.Equal(t, "Unsupported email template", result["message_key"])

	// Ensure the invalid-kind check above does not reuse response.
	response, _, result = preview("unknown")
	assert.Equal(t, http.StatusOK, response.Code)
	assert.Equal(t, false, result["success"])
	assert.Equal(t, "Unsupported email theme", result["message_key"])

	for _, theme := range []string{"", "Plain", "neon"} {
		t.Run("rejects "+theme, func(t *testing.T) {
			response, _, result := preview(theme)
			assert.Equal(t, http.StatusOK, response.Code)
			assert.Equal(t, false, result["success"])
			assert.Equal(t, "Unsupported email theme", result["message_key"])
			assert.NotContains(t, response.Body.String(), "<!DOCTYPE html>")
		})
	}

	common.Footer = "<p>Custom footer for preview</p>"
	response, data, result = preview(common.EmailThemeBarebone, "welcome")
	require.Equal(t, http.StatusOK, response.Code)
	assert.Equal(t, true, result["success"])
	assert.Contains(t, data.Content, "<p>Custom footer for preview</p>")
	assert.NotContains(t, data.Content, "&copy; Preview")

	response, data, result = preview(common.EmailThemePlain, "password_reset")
	require.Equal(t, http.StatusOK, response.Code)
	assert.Equal(t, true, result["success"])
	assert.Contains(t, data.Content, "Custom footer for preview")
	assert.NotContains(t, data.Content, "&copy; Preview")
}

func TestRegistrationSendsWelcomeEmailOnlyAfterSuccess(t *testing.T) {
	_ = setupManageUserTestDB(t)
	const email = "welcome@example.org"
	register, password, verification := common.RegisterEnabled, common.PasswordRegisterEnabled, common.EmailVerificationEnabled
	previousName := common.SystemName
	common.RegisterEnabled, common.PasswordRegisterEnabled, common.EmailVerificationEnabled = true, true, true
	common.SystemName = "New API"
	t.Cleanup(func() {
		common.RegisterEnabled, common.PasswordRegisterEnabled, common.EmailVerificationEnabled = register, password, verification
		common.SystemName = previousName
		common.DeleteKey(email, common.EmailVerificationPurpose)
	})
	configureEmailDelivery(t, map[string]string{"EmailProvider": "resend", "ResendApiKey": "test-key", "ResendFrom": "sender@example.org"})

	type deliveredEmail struct {
		To      []string
		Subject string
		Text    string
	}
	var delivered []deliveredEmail
	http.DefaultTransport = emailHTTPTransport(func(req *http.Request) (*http.Response, error) {
		var body struct {
			To      []string `json:"to"`
			Subject string   `json:"subject"`
			HTML    *string  `json:"html"`
			Text    *string  `json:"text"`
		}
		if err := common.DecodeJson(req.Body, &body); err != nil {
			return nil, err
		}
		if body.HTML != nil || body.Text == nil {
			return nil, errors.New("expected a plain text email")
		}
		delivered = append(delivered, deliveredEmail{To: body.To, Subject: body.Subject, Text: *body.Text})
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"id":"welcome"}`)), Header: make(http.Header)}, nil
	})

	engine := gin.New()
	engine.POST("/api/user/register", Register)
	registerRequest := func(verificationCode string) *httptest.ResponseRecorder {
		body, err := common.Marshal(model.User{Username: "welcome", Password: "Test-password-123", Email: email, VerificationCode: verificationCode})
		require.NoError(t, err)
		rec := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(string(body)))
		request.Header.Set("Accept-Language", "en")
		engine.ServeHTTP(rec, request)
		return rec
	}

	const code = "a1b2c3"
	common.RegisterVerificationCodeWithKey(email, code, common.EmailVerificationPurpose)
	rec := registerRequest("wrong1")
	assert.Contains(t, rec.Body.String(), `"message_key":"Verification code is incorrect or has expired"`)
	require.NoError(t, WaitForAccountEmails(t.Context()))
	assert.Empty(t, delivered, "failed registration must not send a welcome email")

	rec = registerRequest(code)
	require.JSONEq(t, `{"success":true,"message":""}`, rec.Body.String())
	require.NoError(t, WaitForAccountEmails(t.Context()))
	require.Len(t, delivered, 1)
	assert.Equal(t, []string{email}, delivered[0].To)
	assert.Equal(t, i18n.Translate(i18n.LangEn, i18n.MsgEmailWelcomeSubject, map[string]any{"SystemName": "New API"}), delivered[0].Subject)
	assert.Contains(t, delivered[0].Text, "Welcome to New API")
	assert.NotContains(t, delivered[0].Text, code, "the welcome email must not include the registration code")

	rec = registerRequest(code)
	assert.Contains(t, rec.Body.String(), `"message_key":"Verification code is incorrect or has expired"`)
	require.NoError(t, WaitForAccountEmails(t.Context()))
	assert.Len(t, delivered, 1, "a failed replay must not send another welcome email")
}

func TestOAuthNewUserSendsWelcomeEmailOnlyForNewUsers(t *testing.T) {
	_ = setupManageUserTestDB(t)
	previousRegister, previousName, previousServer := common.RegisterEnabled, common.SystemName, system_setting.ServerAddress
	common.RegisterEnabled = true
	common.SystemName = "New API"
	system_setting.ServerAddress = "https://gateway.example"
	t.Cleanup(func() {
		common.RegisterEnabled, common.SystemName, system_setting.ServerAddress = previousRegister, previousName, previousServer
	})
	configureEmailDelivery(t, map[string]string{"EmailProvider": "resend", "ResendApiKey": "test-key", "ResendFrom": "sender@example.org"})

	type deliveredEmail struct {
		To      []string
		Subject string
		Text    string
	}
	var delivered []deliveredEmail
	http.DefaultTransport = emailHTTPTransport(func(req *http.Request) (*http.Response, error) {
		var body struct {
			To      []string `json:"to"`
			Subject string   `json:"subject"`
			HTML    *string  `json:"html"`
			Text    *string  `json:"text"`
		}
		if err := common.DecodeJson(req.Body, &body); err != nil {
			return nil, err
		}
		if body.HTML != nil || body.Text == nil {
			return nil, errors.New("expected a plain text email")
		}
		delivered = append(delivered, deliveredEmail{To: body.To, Subject: body.Subject, Text: *body.Text})
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"id":"welcome"}`)), Header: make(http.Header)}, nil
	})

	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	ctx.Request.Header.Set("Accept-Language", "en")
	provider := &oauth.GitHubProvider{}
	newUser := &oauth.OAuthUser{ProviderUserID: "welcome-oauth-1", Username: "welcome-oauth", Email: "Welcome.OAuth@Example.com"}
	created, _, err := findOrCreateOAuthUser(ctx, provider, newUser, &oauth.OAuthToken{}, "")
	require.NoError(t, err)
	require.NoError(t, WaitForAccountEmails(t.Context()))
	require.Len(t, delivered, 1)
	assert.Equal(t, []string{"welcome.oauth@example.com"}, delivered[0].To)
	assert.Equal(t, i18n.Translate(i18n.LangEn, i18n.MsgEmailWelcomeSubject, map[string]any{"SystemName": "New API"}), delivered[0].Subject)
	assert.Contains(t, delivered[0].Text, "Welcome to New API")

	existing, _, err := findOrCreateOAuthUser(ctx, provider, newUser, &oauth.OAuthToken{}, "")
	require.NoError(t, err)
	assert.Equal(t, created.Id, existing.Id)
	require.NoError(t, WaitForAccountEmails(t.Context()))
	assert.Len(t, delivered, 1, "an existing OAuth user must not receive a welcome email")

	noEmailUser := &oauth.OAuthUser{ProviderUserID: "welcome-oauth-2", Username: "welcome-oauth-no-email"}
	createdWithoutEmail, _, err := findOrCreateOAuthUser(ctx, provider, noEmailUser, &oauth.OAuthToken{}, "")
	require.NoError(t, err)
	assert.Empty(t, createdWithoutEmail.Email)
	require.NoError(t, WaitForAccountEmails(t.Context()))
	assert.Len(t, delivered, 1, "an OAuth user without an email must not receive a welcome email")
}

func TestEmailThemeCustomizationAPIs(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Option{}))
	previousDB, previousRedis := model.DB, common.RedisEnabled
	model.DB, common.RedisEnabled = db, false
	t.Cleanup(func() { model.DB, common.RedisEnabled = previousDB, previousRedis })
	configureEmailDelivery(t, map[string]string{common.EmailTemplateCustomizationsOptionKey: ""})

	previousName, previousLogo, previousFooter := common.SystemName, common.Logo, common.Footer
	previousServerAddress := system_setting.ServerAddress
	common.SystemName, common.Logo, common.Footer = "New API", "/logo.png", ""
	system_setting.ServerAddress = "https://gateway.example"
	t.Cleanup(func() {
		common.SystemName, common.Logo, common.Footer = previousName, previousLogo, previousFooter
		system_setting.ServerAddress = previousServerAddress
	})

	type customizationResult struct {
		Success    bool                                    `json:"success"`
		Message    string                                  `json:"message"`
		MessageKey string                                  `json:"message_key"`
		Data       service.EmailThemeCustomizationResponse `json:"data"`
	}
	call := func(handler gin.HandlerFunc, method, target string, payload map[string]any) customizationResult {
		var body string
		if payload != nil {
			encoded, err := common.Marshal(payload)
			require.NoError(t, err)
			body = string(encoded)
		}
		response := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(response)
		context.Request = httptest.NewRequest(method, target, strings.NewReader(body))
		handler(context)
		var result customizationResult
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
		return result
	}
	imageMap := func(data service.EmailThemeCustomizationResponse) map[string]service.EmailTemplateImageField {
		result := make(map[string]service.EmailTemplateImageField, len(data.Images))
		for _, field := range data.Images {
			result[field.Key] = field
		}
		return result
	}
	textMap := func(data service.EmailThemeCustomizationResponse) map[string]service.EmailTemplateTextField {
		result := make(map[string]service.EmailTemplateTextField, len(data.Texts))
		for _, field := range data.Texts {
			result[field.Key] = field
		}
		return result
	}
	getCustomization := func(theme, kind, lang string) customizationResult {
		query := url.Values{"theme": {theme}, "kind": {kind}, "lang": {lang}}
		return call(GetEmailThemeCustomization, http.MethodGet, "/api/option/email_theme_customization?"+query.Encode(), nil)
	}
	putCustomization := func(payload map[string]any) customizationResult {
		return call(UpdateEmailThemeCustomization, http.MethodPut, "/api/option/email_theme_customization", payload)
	}
	preview := func(theme, kind, lang string) (map[string]any, emailThemePreview) {
		query := url.Values{"theme": {theme}, "kind": {kind}, "lang": {lang}}
		response := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(response)
		context.Request = httptest.NewRequest(http.MethodGet, "/api/option/email_theme_preview?"+query.Encode(), nil)
		GetEmailThemePreview(context)
		var result struct {
			Success    bool              `json:"success"`
			Message    string            `json:"message"`
			MessageKey string            `json:"message_key"`
			Data       emailThemePreview `json:"data"`
		}
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
		return map[string]any{"success": result.Success, "message": result.Message, "message_key": result.MessageKey}, result.Data
	}

	defaults := getCustomization(common.EmailThemeBarebone, "welcome", "en")
	require.True(t, defaults.Success)
	assert.Equal(t, common.EmailThemeBarebone, defaults.Data.Theme)
	assert.Equal(t, "welcome", defaults.Data.Kind)
	assert.Equal(t, "en", defaults.Data.Lang)
	defaultImages := imageMap(defaults.Data)
	require.Len(t, defaultImages, 2)
	assert.Equal(t, "/logo.png", defaultImages["logo"].Default)
	assert.Equal(t, "/logo.png", defaultImages["logo"].Value)
	assert.False(t, defaultImages["logo"].Overridden)
	assert.Equal(t, common.EmailTemplateAssetURL("/barebones/barebones-image.png"), defaultImages["cover"].Default)
	defaultTexts := textMap(defaults.Data)
	assert.Equal(t, "Welcome to {{.SystemName}}", defaultTexts[i18n.MsgEmailWelcomeSubject].Default)
	assert.Contains(t, defaultTexts[i18n.MsgEmailWelcomeSubject].Label, "Subject")
	assert.True(t, defaultTexts[i18n.MsgEmailWelcomeIntro].Multiline)
	assert.NotContains(t, defaultTexts, i18n.MsgEmailWelcomeTopBar)

	saved := putCustomization(map[string]any{
		"theme": common.EmailThemeBarebone,
		"kind":  "welcome",
		"lang":  "en",
		"images": map[string]string{
			"logo":  "https://cdn.example.com/logo-new.png",
			"cover": "https://cdn.example.com/cover.png",
		},
		"texts": map[string]string{
			i18n.MsgEmailWelcomeSubject: "Hello {{.SystemName}}",
			i18n.MsgEmailWelcomeIntro:   "Custom intro",
		},
	})
	require.True(t, saved.Success, saved.MessageKey)
	savedImages := imageMap(saved.Data)
	assert.Equal(t, "https://cdn.example.com/logo-new.png", savedImages["logo"].Value)
	assert.Equal(t, "/logo.png", savedImages["logo"].Default)
	assert.True(t, savedImages["logo"].Overridden)
	assert.Equal(t, "https://cdn.example.com/cover.png", savedImages["cover"].Value)
	assert.True(t, savedImages["cover"].Overridden)
	savedTexts := textMap(saved.Data)
	assert.Equal(t, "Hello {{.SystemName}}", savedTexts[i18n.MsgEmailWelcomeSubject].Value)
	assert.Equal(t, "Welcome to {{.SystemName}}", savedTexts[i18n.MsgEmailWelcomeSubject].Default)
	assert.True(t, savedTexts[i18n.MsgEmailWelcomeSubject].Overridden)
	assert.Equal(t, "Custom intro", savedTexts[i18n.MsgEmailWelcomeIntro].Value)
	assert.True(t, savedTexts[i18n.MsgEmailWelcomeIntro].Overridden)

	zhDefaults := getCustomization(common.EmailThemeBarebone, "welcome", "zh-CN")
	require.True(t, zhDefaults.Success)
	zhImages := imageMap(zhDefaults.Data)
	assert.True(t, zhImages["logo"].Overridden, "images are shared across email languages")
	assert.Equal(t, "https://cdn.example.com/logo-new.png", zhImages["logo"].Value)
	zhTexts := textMap(zhDefaults.Data)
	assert.Equal(t, "欢迎使用{{.SystemName}}", zhTexts[i18n.MsgEmailWelcomeSubject].Value)
	assert.False(t, zhTexts[i18n.MsgEmailWelcomeSubject].Overridden)
	assert.False(t, zhTexts[i18n.MsgEmailWelcomeIntro].Overridden)

	zhSaved := putCustomization(map[string]any{
		"theme": common.EmailThemeBarebone,
		"kind":  "welcome",
		"lang":  "zh-CN",
		"texts": map[string]string{i18n.MsgEmailWelcomeSubject: "你好 {{.SystemName}}"},
	})
	require.True(t, zhSaved.Success)
	zhSavedTexts := textMap(zhSaved.Data)
	assert.Equal(t, "你好 {{.SystemName}}", zhSavedTexts[i18n.MsgEmailWelcomeSubject].Value)
	assert.True(t, zhSavedTexts[i18n.MsgEmailWelcomeSubject].Overridden)
	assert.True(t, imageMap(zhSaved.Data)["logo"].Overridden, "omitted images keep existing overrides")

	enAfterZh := getCustomization(common.EmailThemeBarebone, "welcome", "en")
	require.True(t, enAfterZh.Success)
	enAfterZhTexts := textMap(enAfterZh.Data)
	assert.Equal(t, "Hello {{.SystemName}}", enAfterZhTexts[i18n.MsgEmailWelcomeSubject].Value)
	assert.Equal(t, "Custom intro", enAfterZhTexts[i18n.MsgEmailWelcomeIntro].Value)

	// Echoing the system default (even a relative /logo.png) or an empty value
	// clears the override instead of failing URL validation.
	clearedImages := putCustomization(map[string]any{
		"theme":  common.EmailThemeBarebone,
		"kind":   "welcome",
		"lang":   "en",
		"images": map[string]string{"logo": "/logo.png", "cover": ""},
	})
	require.True(t, clearedImages.Success, clearedImages.MessageKey)
	clearedImageMap := imageMap(clearedImages.Data)
	assert.False(t, clearedImageMap["logo"].Overridden)
	assert.Equal(t, "/logo.png", clearedImageMap["logo"].Value)
	assert.False(t, clearedImageMap["cover"].Overridden)
	assert.Equal(t, common.EmailTemplateAssetURL("/barebones/barebones-image.png"), clearedImageMap["cover"].Value)

	// Empty string is a valid text override when it differs from the default;
	// sending the raw default removes the override.
	emptyIntro := putCustomization(map[string]any{
		"theme": common.EmailThemeBarebone,
		"kind":  "welcome",
		"lang":  "en",
		"texts": map[string]string{
			i18n.MsgEmailWelcomeSubject: "Welcome to {{.SystemName}}",
			i18n.MsgEmailWelcomeIntro:   "",
		},
	})
	require.True(t, emptyIntro.Success)
	emptyIntroTexts := textMap(emptyIntro.Data)
	assert.False(t, emptyIntroTexts[i18n.MsgEmailWelcomeSubject].Overridden)
	assert.True(t, emptyIntroTexts[i18n.MsgEmailWelcomeIntro].Overridden)
	assert.Equal(t, "", emptyIntroTexts[i18n.MsgEmailWelcomeIntro].Value)
	enIntroDefault, ok := i18n.Raw(i18n.LangEn, i18n.MsgEmailWelcomeIntro)
	require.True(t, ok)
	clearedTexts := putCustomization(map[string]any{
		"theme": common.EmailThemeBarebone,
		"kind":  "welcome",
		"lang":  "en",
		"texts": map[string]string{i18n.MsgEmailWelcomeIntro: enIntroDefault},
	})
	require.True(t, clearedTexts.Success)
	assert.False(t, textMap(clearedTexts.Data)[i18n.MsgEmailWelcomeIntro].Overridden)
	zhSubjectDefault, ok := i18n.Raw(i18n.LangZhCN, i18n.MsgEmailWelcomeSubject)
	require.True(t, ok)
	clearedZh := putCustomization(map[string]any{
		"theme": common.EmailThemeBarebone,
		"kind":  "welcome",
		"lang":  "zh-CN",
		"texts": map[string]string{i18n.MsgEmailWelcomeSubject: zhSubjectDefault},
	})
	require.True(t, clearedZh.Success)
	assert.False(t, textMap(clearedZh.Data)[i18n.MsgEmailWelcomeSubject].Overridden)
	assert.Equal(t, "", common.OptionMap[common.EmailTemplateCustomizationsOptionKey], "store only real overrides")

	for _, test := range []struct {
		name    string
		payload map[string]any
		key     string
	}{
		{"invalid theme", map[string]any{"theme": "neon", "kind": "welcome", "lang": "en"}, "Unsupported email theme"},
		{"invalid kind", map[string]any{"theme": common.EmailThemeBarebone, "kind": "generic", "lang": "en"}, "Unsupported email template"},
		{"invalid lang", map[string]any{"theme": common.EmailThemeBarebone, "kind": "welcome", "lang": "fr"}, "Unsupported email language"},
		{"unknown image slot", map[string]any{"theme": common.EmailThemeBarebone, "kind": "welcome", "lang": "en", "images": map[string]string{"hero": "https://cdn.example.com/hero.png"}}, "Invalid email template customization"},
		{"image slot not visible for plain", map[string]any{"theme": common.EmailThemePlain, "kind": "welcome", "lang": "en", "images": map[string]string{"logo": "https://cdn.example.com/logo.png"}}, "Invalid email template customization"},
		{"invalid image url", map[string]any{"theme": common.EmailThemeBarebone, "kind": "welcome", "lang": "en", "images": map[string]string{"logo": "ftp://cdn.example.com/logo.png"}}, "Image URL must use http:// or https://"},
		{"relative image url", map[string]any{"theme": common.EmailThemeBarebone, "kind": "welcome", "lang": "en", "images": map[string]string{"cover": "/cover.png"}}, "Image URL must use http:// or https://"},
		{"unknown text key", map[string]any{"theme": common.EmailThemeBarebone, "kind": "welcome", "lang": "en", "texts": map[string]string{"email.welcome.unknown": "x"}}, "Invalid email template customization"},
		{"text key not visible for theme", map[string]any{"theme": common.EmailThemeBarebone, "kind": "welcome", "lang": "en", "texts": map[string]string{i18n.MsgEmailWelcomeTopBar: "x"}}, "Invalid email template customization"},
		{"invalid template syntax", map[string]any{"theme": common.EmailThemeBarebone, "kind": "welcome", "lang": "en", "texts": map[string]string{i18n.MsgEmailWelcomeTitle: "{{"}}, "Invalid email template text"},
		{"invalid template variable", map[string]any{"theme": common.EmailThemeBarebone, "kind": "welcome", "lang": "en", "texts": map[string]string{i18n.MsgEmailWelcomeTitle: "{{.Missing}}"}}, "Invalid email template text"},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := putCustomization(test.payload)
			assert.False(t, result.Success)
			assert.Equal(t, test.key, result.MessageKey)
			assert.Equal(t, "", common.OptionMap[common.EmailTemplateCustomizationsOptionKey])
		})
	}

	generic := call(UpdateOption, http.MethodPut, "/api/option/", map[string]any{
		"key":   common.EmailTemplateCustomizationsOptionKey,
		"value": `{"themes":{}}`,
	})
	assert.False(t, generic.Success)
	assert.Equal(t, "Email template customizations must be updated from the Email Theme settings", generic.MessageKey)
	assert.Equal(t, "", common.OptionMap[common.EmailTemplateCustomizationsOptionKey])

	savedProtocol := putCustomization(map[string]any{
		"theme": common.EmailThemeProtocol,
		"kind":  "welcome",
		"lang":  "en",
		"images": map[string]string{
			"logo":   "https://cdn.example.com/protocol-logo.png",
			"dither": "https://cdn.example.com/protocol-dither.png",
		},
		"texts": map[string]string{i18n.MsgEmailWelcomeTitle: "Custom protocol {{.SystemName}}"},
	})
	require.True(t, savedProtocol.Success, savedProtocol.MessageKey)

	enResult, enPreview := preview(common.EmailThemeProtocol, "welcome", "en")
	assert.Equal(t, true, enResult["success"])
	assert.Equal(t, "html", enPreview.Format)
	assert.Contains(t, enPreview.Content, "Custom protocol New API")
	assert.Contains(t, enPreview.Content, `src="https://cdn.example.com/protocol-logo.png"`)
	assert.Contains(t, enPreview.Content, `src="https://cdn.example.com/protocol-dither.png"`)
	assert.NotContains(t, enPreview.Content, "/dither/dither-image-1.png")

	zhResult, zhPreview := preview(common.EmailThemeProtocol, "welcome", "zh-CN")
	assert.Equal(t, true, zhResult["success"])
	assert.Contains(t, zhPreview.Content, "欢迎使用New API")
	assert.NotContains(t, zhPreview.Content, "Custom protocol")
	assert.Contains(t, zhPreview.Content, `src="https://cdn.example.com/protocol-dither.png"`, "image overrides apply to every language")

	plainResult, plainPreview := preview(common.EmailThemePlain, "welcome", "en")
	assert.Equal(t, true, plainResult["success"])
	assert.Equal(t, "text", plainPreview.Format)
	assert.Contains(t, plainPreview.Content, "Welcome to New API")
	assert.NotContains(t, plainPreview.Content, "https://demo.react.email/static")
	assert.NotContains(t, plainPreview.Content, "https://cdn.example.com/")
	assert.NotContains(t, plainPreview.Content, "<img")

	invalidLangResult, _ := preview(common.EmailThemeBarebone, "welcome", "fr")
	assert.Equal(t, false, invalidLangResult["success"])
	assert.Equal(t, "Unsupported email language", invalidLangResult["message_key"])
}
