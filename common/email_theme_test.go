package common

import (
	"html"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setEmailThemeForTest(t *testing.T, theme string) {
	t.Helper()
	OptionMapRWMutex.Lock()
	original := OptionMap
	OptionMap = maps.Clone(original)
	if OptionMap == nil {
		OptionMap = make(map[string]string)
	}
	OptionMap["EmailTheme"] = theme
	OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		OptionMapRWMutex.Lock()
		OptionMap = original
		OptionMapRWMutex.Unlock()
	})
}

func sampleWelcomeCopy() WelcomeEmailCopy {
	return WelcomeEmailCopy{
		TopBar:          "Welcome to New API",
		Eyebrow:         "Welcome aboard",
		Title:           "Welcome to New API",
		Intro:           "Your account is ready.",
		IntroSecondary:  "Manage everything in one place.",
		Tagline:         "Set up in minutes.",
		GetStartedTitle: "Getting started",
		GetStartedBody:  "A few steps to get running.",
		TryFirstLabel:   "Here's what to try first:",
		Tips: []EmailCopyItem{
			{Title: "Create an API key", Body: "Generate a key in the console.", LinkLabel: "Open API keys"},
			{Title: "Connect a channel", Body: "Add an upstream provider.", LinkLabel: "Add a channel"},
			{Title: "Send a request", Body: "Test a model through the gateway.", LinkLabel: "Open playground"},
			{Title: "Review usage", Body: "Track logs and billing.", LinkLabel: "View usage"},
		},
		FeaturesTitle: "Built for your workflow",
		Features: []EmailCopyItem{
			{Title: "One gateway", Body: "Use one API for supported providers."},
			{Title: "Visible usage", Body: "See logs and quota in real time."},
		},
		ClosingTitle:  "Start using New API",
		ClosingBody:   "Manage keys and billing from one console.",
		HelpTitle:     "Need help?",
		HelpBody:      "Read the documentation for setup guides.",
		HelpLinkLabel: "Open documentation",
		OpenLabel:     "Open dashboard",
		ExploreLabel:  "Explore features",
	}
}

func sampleTemplateData(kind EmailTemplateKind) EmailTemplateData {
	data := EmailTemplateData{
		Kind:        kind,
		SystemName:  "New API",
		LogoURL:     "https://example.com/logo.png",
		Subject:     "A sample subject",
		Heading:     "A sample heading",
		BodyHTML:    `<p>Hello,</p><p>This is the body of the email.</p>`,
		NoteHTML:    `<p>This is a footnote.</p>`,
		ActionLabel: "Open dashboard",
		ActionURL:   "https://example.com/dashboard",
		HelpURL:     "https://example.com/docs",
	}
	switch kind {
	case EmailTemplateKindWelcome:
		data.Welcome = sampleWelcomeCopy()
	case EmailTemplateKindActivation:
		data.Subject = "Confirm your email address"
		data.Heading = "Confirm your email address"
		data.BodyHTML = `<p>Your verification code is: <strong>123456</strong></p>`
		data.ActionLabel = "Continue signup"
		data.ActionURL = "https://example.com/sign-up?email=a%40example.com&code=123456"
	case EmailTemplateKindPasswordReset:
		data.Subject = "Reset your password"
		data.Heading = "Reset your password"
		data.BodyHTML = `<p>Use the button below to reset your password.</p>`
		data.ActionLabel = "Reset password"
		data.ActionURL = "https://example.com/reset-password"
	case EmailTemplateKindSubscriptionConfirmation:
		data.Subject = "You're subscribed to New API Pro"
		data.Heading = "You're subscribed"
		data.SummaryRows = []EmailSummaryRow{
			{Label: "Pro plan", Value: "$29.00"},
			{Label: "Next billing", Value: "April 22, 2026"},
			{Label: "Total", Value: "$29.00"},
		}
		data.Welcome = sampleWelcomeCopy()
	case EmailTemplateKindSubscriptionUpdate:
		data.Subject = "Your subscription was updated"
		data.Heading = "Your plan was updated"
		data.SummaryRows = []EmailSummaryRow{
			{Label: "Pro plan", Value: "$29.00"},
			{Label: "Next billing", Value: "April 22, 2026"},
			{Label: "Total", Value: "$29.00"},
		}
	}
	return data
}

func TestRenderEmailThemesAndKinds(t *testing.T) {
	themes := []struct {
		id       string
		usesLogo bool
		markers  []string
	}{
		{
			id:       EmailThemeBarebone,
			usesLogo: true,
			markers:  []string{"background-color:#F3F4F6;", "max-width:640px;background-color:#FFFFFF;"},
		},
		{
			id:       EmailThemeMatte,
			usesLogo: true,
			markers:  []string{"background-color:#FBFCFB;", "border:1px solid #D8E1D4;border-radius:8px;"},
		},
		{
			id:       EmailThemeProtocol,
			usesLogo: true,
			markers:  []string{"background-color:#212121;", "background-color:#131313;", "text-transform:uppercase;"},
		},
		{
			id:       EmailThemeStudio,
			usesLogo: true,
			markers:  []string{"background-color:#F6F6F6;"},
		},
	}
	kinds := []EmailTemplateKind{
		EmailTemplateKindWelcome,
		EmailTemplateKindActivation,
		EmailTemplateKindPasswordReset,
		EmailTemplateKindSubscriptionConfirmation,
		EmailTemplateKindSubscriptionUpdate,
	}
	for _, theme := range themes {
		for _, kind := range kinds {
			t.Run(string(kind)+"/"+theme.id, func(t *testing.T) {
				data := sampleTemplateData(kind)
				format, body := RenderEmail(theme.id, data)
				require.Equal(t, "html", format)
				assert.True(t, strings.HasPrefix(body, "<!DOCTYPE html>"))
				assert.Contains(t, body, `<title>`+html.EscapeString(data.Subject)+`</title>`)
				assert.Contains(t, body, `role="presentation"`)
				assert.Contains(t, body, "&copy; New API")
				assert.Contains(t, body, "https://fonts.gstatic.com/")
				assert.Contains(t, body, "New API")
				if theme.usesLogo && !(theme.id == EmailThemeMatte && kind == EmailTemplateKindWelcome) {
					assert.Contains(t, body, `<img src="https://example.com/logo.png" alt="New API"`)
				}
				for _, marker := range theme.markers {
					assert.Contains(t, body, marker)
				}
				assert.NotContains(t, body, `lang="en"`)
			})
		}
	}
}

func TestRenderEmailKindSpecificAssetsAndCopy(t *testing.T) {
	welcomeAssets := map[string][]string{
		EmailThemeBarebone: {"https://demo.react.email/static/barebones/barebones-image.png"},
		EmailThemeMatte:    {"https://demo.react.email/static/collage/collage-image-5.png", "https://demo.react.email/static/collage/collage-image-4.png", "https://demo.react.email/static/collage/collage-image-9.png"},
		EmailThemeProtocol: {"https://demo.react.email/static/dither/dither-image-1.png"},
		EmailThemeStudio:   {"https://demo.react.email/static/tech/tech-image-5.png", "https://demo.react.email/static/tech/tech-image-6.png"},
	}
	for theme, assets := range welcomeAssets {
		t.Run("welcome "+theme, func(t *testing.T) {
			_, body := RenderEmail(theme, sampleTemplateData(EmailTemplateKindWelcome))
			assert.Contains(t, body, "Welcome to New API")
			if theme != EmailThemeStudio {
				assert.Contains(t, body, "Getting started")
			}
			for _, asset := range assets {
				assert.Contains(t, body, asset)
			}
			if theme == EmailThemeProtocol {
				assert.Contains(t, body, "Open API keys")
				assert.Contains(t, body, "https://example.com/dashboard")
			}
		})
	}

	for _, theme := range []string{EmailThemeBarebone, EmailThemeMatte, EmailThemeProtocol, EmailThemeStudio} {
		t.Run("activation action "+theme, func(t *testing.T) {
			_, body := RenderEmail(theme, sampleTemplateData(EmailTemplateKindActivation))
			assert.Contains(t, body, "Confirm your email address")
			assert.Contains(t, body, "123456")
			assert.Contains(t, body, `class="email-action"`)
			assert.Contains(t, body, `href="https://example.com/sign-up?email=a%40example.com&amp;code=123456"`)
			assert.Contains(t, body, ".email-action a{")
		})
	}

	_, protocolActivation := RenderEmail(EmailThemeProtocol, sampleTemplateData(EmailTemplateKindActivation))
	assert.Contains(t, protocolActivation, "https://demo.react.email/static/dither/dither-image-1.png")
	_, protocolReset := RenderEmail(EmailThemeProtocol, sampleTemplateData(EmailTemplateKindPasswordReset))
	assert.NotContains(t, protocolReset, "https://demo.react.email/static/dither/dither-image-1.png")

	_, matteConfirmation := RenderEmail(EmailThemeMatte, sampleTemplateData(EmailTemplateKindSubscriptionConfirmation))
	assert.Contains(t, matteConfirmation, "Pro plan")
	assert.Contains(t, matteConfirmation, "#D3D9CB")
	assert.Contains(t, matteConfirmation, "Getting started")
	_, protocolConfirmation := RenderEmail(EmailThemeProtocol, sampleTemplateData(EmailTemplateKindSubscriptionConfirmation))
	assert.Contains(t, protocolConfirmation, "https://demo.react.email/static/dither/dither-image-1.png")
	assert.Contains(t, protocolConfirmation, "Getting started")
	_, studioConfirmation := RenderEmail(EmailThemeStudio, sampleTemplateData(EmailTemplateKindSubscriptionConfirmation))
	assert.Contains(t, studioConfirmation, "Pro plan")
	assert.NotContains(t, studioConfirmation, "https://demo.react.email/static/dither/dither-image-1.png")
}

func TestRenderEmailLogoHasNoBackgroundOrPadding(t *testing.T) {
	for _, theme := range []string{EmailThemeBarebone, EmailThemeMatte, EmailThemeProtocol, EmailThemeStudio} {
		t.Run(theme, func(t *testing.T) {
			_, body := RenderEmail(theme, sampleTemplateData(EmailTemplateKindPasswordReset))
			start := strings.Index(body, `<img src="https://example.com/logo.png"`)
			require.NotEqual(t, -1, start)
			end := strings.Index(body[start:], ">")
			require.NotEqual(t, -1, end)
			tag := body[start : start+end+1]
			assert.NotContains(t, tag, "background-color")
			assert.NotContains(t, tag, "padding")
		})
	}
}

func TestRenderEmailThemesWithoutLogoUseBrandInitial(t *testing.T) {
	for _, theme := range []string{EmailThemeBarebone, EmailThemeMatte, EmailThemeProtocol, EmailThemeStudio} {
		t.Run(theme, func(t *testing.T) {
			data := sampleTemplateData(EmailTemplateKindActivation)
			data.LogoURL = ""
			_, body := RenderEmail(theme, data)
			assert.Contains(t, body, ">N</span>")
		})
	}
}

func TestRenderEmailFooterUsesConfiguredFooter(t *testing.T) {
	for _, theme := range []string{EmailThemeBarebone, EmailThemeMatte, EmailThemeProtocol, EmailThemeStudio} {
		t.Run(theme, func(t *testing.T) {
			data := sampleTemplateData(EmailTemplateKindPasswordReset)
			data.FooterHTML = `<p>Custom footer for <a href="https://example.com/">New API</a></p>`
			format, body := RenderEmail(theme, data)
			require.Equal(t, "html", format)
			assert.Contains(t, body, `Custom footer for <a href="https://example.com/">New API</a>`)
			assert.NotContains(t, body, "&copy; New API")

			plainFormat, plainBody := RenderEmail(EmailThemePlain, data)
			require.Equal(t, "text", plainFormat)
			assert.Contains(t, plainBody, "Custom footer for New API (https://example.com/)")
		})
	}
}

func TestRenderEmailPlainUsesTemplateCopy(t *testing.T) {
	for _, kind := range []EmailTemplateKind{
		EmailTemplateKindActivation,
		EmailTemplateKindPasswordReset,
		EmailTemplateKindSubscriptionConfirmation,
		EmailTemplateKindWelcome,
	} {
		t.Run(string(kind), func(t *testing.T) {
			data := sampleTemplateData(kind)
			format, body := RenderEmail(EmailThemePlain, data)
			require.Equal(t, "text", format)
			assert.False(t, strings.Contains(body, "<p>"))
			assert.NotContains(t, body, "email-preheader")
			if kind == EmailTemplateKindWelcome {
				assert.Contains(t, body, data.Welcome.Title)
			} else {
				assert.Contains(t, body, data.Heading)
			}
			if kind == EmailTemplateKindActivation {
				assert.Contains(t, body, "Continue signup (https://example.com/sign-up?email=a%40example.com&code=123456)")
			}
			if kind == EmailTemplateKindPasswordReset {
				assert.Contains(t, body, "Reset password (https://example.com/reset-password)")
			}
		})
	}
}

func TestSendTemplatedEmailUsesLiveBrandingAndFooter(t *testing.T) {
	server := newFakeSMTPServer(t)
	defer server.close()
	withSMTPSettings(t)
	SMTPServer, SMTPPort = server.host, server.port
	SMTPSSLEnabled, SMTPStartTLSEnabled, SMTPInsecureSkipVerify, SMTPForceAuthLogin = false, false, false, false
	SMTPAccount, SMTPFrom, SMTPToken = "sender@example.com", "sender@example.com", "secret"
	setEmailThemeForTest(t, EmailThemeProtocol)
	OptionMapRWMutex.Lock()
	OptionMap["EmailProvider"] = "smtp"
	OptionMapRWMutex.Unlock()

	previousName, previousLogo, previousFooter := SystemName, Logo, Footer
	SystemName, Logo, Footer = "Branded API", "https://cdn.example.com/brand.png", "<p>Footer from settings</p>"
	t.Cleanup(func() { SystemName, Logo, Footer = previousName, previousLogo, previousFooter })

	data := sampleTemplateData(EmailTemplateKindPasswordReset)
	data.SystemName, data.LogoURL, data.FooterHTML = "", "", ""
	data.BodyHTML = "<p>Body only from the caller.</p>"
	require.NoError(t, SendTemplatedEmail("receiver@example.com", data))
	select {
	case message := <-server.messages:
		require.Contains(t, message, "Content-Type: text/html; charset=UTF-8")
		assert.Contains(t, message, "Branded API")
		assert.Contains(t, message, `<img src="https://cdn.example.com/brand.png" alt="Branded API"`)
		assert.Contains(t, message, "<p>Footer from settings</p>")
		assert.Contains(t, message, "Body only from the caller.")
		assert.NotContains(t, message, "&copy; Branded API")
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for SMTP DATA")
	}
}

func TestEmailHTMLToPlainTextPreservesTextBreaksAndLinks(t *testing.T) {
	content := `<style>.hidden{color:red}</style><script>alert("script text")</script>` +
		`<div class="email-preheader">Hidden preheader</div>` +
		`<p>First &amp; second<br>line two</p>` +
		`<p>Visit <a href="https://example.com/a?x=1&amp;y=2">the site</a>.</p>` +
		`<p>Same <a href="https://example.com/same">https://example.com/same</a></p>`
	body := emailHTMLToPlainText(content)
	assert.Equal(t, "First & second\nline two\n\nVisit the site (https://example.com/a?x=1&y=2).\n\nSame https://example.com/same", body)
	for _, forbidden := range []string{"<p", "<a ", "<style", "<script", "alert(", "color:red", "Hidden preheader", "<!DOCTYPE", "logo.png"} {
		assert.NotContains(t, body, forbidden)
	}
}

func TestRenderEmailEscapesAdminFieldsAndOnlyEmitsHTTPLogos(t *testing.T) {
	data := sampleTemplateData(EmailTemplateKindPasswordReset)
	data.Subject = `<script>alert("subject")</script>`
	data.Heading = data.Subject
	data.SystemName = `<b>Shop & Co</b>`
	data.LogoURL = `https://example.com/logo.png?a=1&b=2"'`
	for _, theme := range []string{EmailThemeBarebone, EmailThemeMatte, EmailThemeProtocol, EmailThemeStudio} {
		t.Run(theme, func(t *testing.T) {
			format, body := RenderEmail(theme, data)
			require.Equal(t, "html", format)
			assert.Contains(t, body, "&lt;script&gt;alert(&#34;subject&#34;)&lt;/script&gt;")
			assert.NotContains(t, body, data.Subject)
			assert.Contains(t, body, "&lt;b&gt;Shop &amp; Co&lt;/b&gt;")
			assert.NotContains(t, body, data.SystemName)
			assert.Contains(t, body, `alt="&lt;b&gt;Shop &amp; Co&lt;/b&gt;"`)
			assert.NotContains(t, body, "&amp;lt;b&amp;gt;")
			assert.Contains(t, body, "&copy; &lt;b&gt;Shop &amp; Co&lt;/b&gt;")
			assert.Contains(t, body, `<img src="https://example.com/logo.png?a=1&amp;b=2&#34;&#39;"`)
		})
	}

	for _, invalidLogo := range []string{
		"",
		"javascript:alert(1)",
		"data:image/png;base64,AAAA",
		"//example.com/logo.png",
		"ftp://example.com/logo.png",
		"https://",
		"not a url",
	} {
		t.Run("invalid logo "+invalidLogo, func(t *testing.T) {
			data.LogoURL = invalidLogo
			_, body := RenderEmail(EmailThemeProtocol, data)
			assert.NotContains(t, body, `<img src="`+invalidLogo+`"`)
		})
	}
	for _, validLogo := range []string{"http://example.com/logo.png", "https://cdn.example.com/logo.png"} {
		t.Run("valid logo "+validLogo, func(t *testing.T) {
			data.LogoURL = validLogo
			_, body := RenderEmail(EmailThemeProtocol, data)
			assert.Contains(t, body, `<img src="`+validLogo+`"`)
		})
	}
}

func TestEmailThemeValidationAndFallback(t *testing.T) {
	for _, theme := range []string{EmailThemePlain, EmailThemeBarebone, EmailThemeMatte, EmailThemeProtocol, EmailThemeStudio} {
		assert.True(t, IsValidEmailTheme(theme), theme)
	}
	for _, theme := range []string{"", "Plain", "unknown", "plain ", "html"} {
		assert.False(t, IsValidEmailTheme(theme), theme)
		assert.Equal(t, EmailThemePlain, ResolveEmailTheme(theme))
	}

	format, body := RenderEmail("unknown", sampleTemplateData(EmailTemplateKindPasswordReset))
	assert.Equal(t, "text", format)
	assert.Contains(t, body, "Reset your password")
}

func TestParsePreviewEmailTemplateKind(t *testing.T) {
	kind, ok := ParsePreviewEmailTemplateKind("")
	require.True(t, ok)
	assert.Equal(t, EmailTemplateKindPasswordReset, kind)
	for _, candidate := range []string{"welcome", "activation", "password_reset", "subscription_confirmation", "subscription_update"} {
		kind, ok := ParsePreviewEmailTemplateKind(candidate)
		require.True(t, ok, candidate)
		assert.Equal(t, EmailTemplateKind(candidate), kind)
	}
	for _, invalid := range []string{"generic", "Welcome", "unknown"} {
		_, ok := ParsePreviewEmailTemplateKind(invalid)
		assert.False(t, ok, invalid)
	}
}

func setEmailTemplateCustomizationsForTest(t *testing.T, raw string) {
	t.Helper()
	OptionMapRWMutex.Lock()
	original := OptionMap
	OptionMap = maps.Clone(original)
	if OptionMap == nil {
		OptionMap = make(map[string]string)
	}
	OptionMap[EmailTemplateCustomizationsOptionKey] = raw
	OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		OptionMapRWMutex.Lock()
		OptionMap = original
		OptionMapRWMutex.Unlock()
	})
}

func TestParseEmailLanguageAndTextTemplate(t *testing.T) {
	tests := []struct {
		raw, want string
		ok        bool
	}{
		{"", "en", true},
		{"en", "en", true},
		{"en-US", "en", true},
		{"EN_us", "en", true},
		{"zh", "zh-CN", true},
		{"zh-CN", "zh-CN", true},
		{"zh-Hans", "zh-CN", true},
		{"zh_CN", "zh-CN", true},
		{"zh-TW", "zh-TW", true},
		{"zh-Hant", "zh-TW", true},
		{"zh-Hant-TW", "zh-TW", true},
		{"zh-HK", "zh-TW", true},
		{"zh-MO", "zh-TW", true},
		{"fr", "", false},
		{"ja", "", false},
		{"zh-SG", "", false},
		{"es", "", false},
	}
	for _, test := range tests {
		got, ok := ParseEmailLanguage(test.raw)
		assert.Equal(t, test.ok, ok, test.raw)
		assert.Equal(t, test.want, got, test.raw)
	}

	rendered, err := RenderEmailTextTemplate("Hello {{.Name}}", map[string]any{"Name": "New API"})
	require.NoError(t, err)
	assert.Equal(t, "Hello New API", rendered)
	rendered, err = RenderEmailTextTemplate("Literal text", nil)
	require.NoError(t, err)
	assert.Equal(t, "Literal text", rendered)
	_, err = RenderEmailTextTemplate("Hello {{.Missing}}", map[string]any{"Name": "New API"})
	assert.Error(t, err)
	_, err = RenderEmailTextTemplate("Hello {{", nil)
	assert.Error(t, err)

	for _, valid := range []string{"http://example.com/a.png", "https://cdn.example.com/a.png?x=1&y=2"} {
		assert.True(t, IsValidEmailTemplateImageURL(valid), valid)
	}
	for _, invalid := range []string{"", "   ", "/logo.png", "//example.com/logo.png", "ftp://example.com/a.png", "javascript:alert(1)", "data:image/png;base64,AAAA"} {
		assert.False(t, IsValidEmailTemplateImageURL(invalid), invalid)
	}
}

func TestEmailTemplateCustomizationStore(t *testing.T) {
	store, err := ParseEmailTemplateCustomizations("")
	require.NoError(t, err)
	assert.Empty(t, store.Themes)
	encoded, err := EncodeEmailTemplateCustomizations(store)
	require.NoError(t, err)
	assert.Equal(t, "", encoded)

	raw := `{
		"themes": {
			"protocol": {
				"welcome": {
					"images": {"logo": "https://cdn.example.com/logo.png", "dither": "https://cdn.example.com/dither.png"},
					"text": {
						"en": {"email.welcome.title": "Custom {{.SystemName}}", "email.welcome.intro": ""},
						"zh-CN": {"email.welcome.title": "自定义 {{.SystemName}}"}
					}
				}
			}
		}
	}`
	_, err = ParseEmailTemplateCustomizations(raw)
	require.NoError(t, err)
	customization, err := LoadEmailTemplateCustomization(EmailThemeProtocol, EmailTemplateKindWelcome)
	require.NoError(t, err)
	assert.Empty(t, customization.Images)

	setEmailTemplateCustomizationsForTest(t, raw)
	customization, err = LoadEmailTemplateCustomization(EmailThemeProtocol, EmailTemplateKindWelcome)
	require.NoError(t, err)
	assert.Equal(t, "https://cdn.example.com/logo.png", customization.Images["logo"])
	assert.Equal(t, "Custom {{.SystemName}}", customization.Text["en"]["email.welcome.title"])
	assert.Contains(t, customization.Text["en"], "email.welcome.intro")

	store = &EmailTemplateCustomizationStore{Themes: map[string]map[string]EmailTemplateCustomization{
		"barebone": {
			"welcome": {
				Images: map[string]string{"logo": "  ", "cover": "https://cdn.example.com/cover.png"},
				Text:   map[string]map[string]string{"en": {"email.welcome.intro": ""}, "zh-CN": {}},
			},
		},
	}}
	encoded, err = EncodeEmailTemplateCustomizations(store)
	require.NoError(t, err)
	assert.Contains(t, encoded, "https://cdn.example.com/cover.png")
	assert.NotContains(t, encoded, `"logo"`)
	assert.NotContains(t, encoded, "zh-CN")
	assert.Contains(t, encoded, `"email.welcome.intro":""`)
	assert.NotContains(t, encoded, "{{")

	_, err = ParseEmailTemplateCustomizations("{not json")
	assert.Error(t, err)
}

func TestApplyEmailTemplateImageOverridesAndRenderers(t *testing.T) {
	raw := `{"themes":{"barebone":{"welcome":{"images":{"logo":"https://cdn.example.com/new-logo.png","cover":"https://cdn.example.com/cover.png"}}},"matte":{"welcome":{"images":{"top":"https://cdn.example.com/top.png","bottom":"https://cdn.example.com/bottom.png","arrow":"https://cdn.example.com/arrow.png"}}},"protocol":{"welcome":{"images":{"dither":"https://cdn.example.com/dither.png"}},"activation":{"images":{"dither":"https://cdn.example.com/activation-dither.png"}}},"studio":{"welcome":{"images":{"hero":"https://cdn.example.com/hero.png","detail":"https://cdn.example.com/detail.png"}}}}}`
	setEmailTemplateCustomizationsForTest(t, raw)

	data := sampleTemplateData(EmailTemplateKindWelcome)
	data.LogoURL = "https://example.com/system-logo.png"
	ApplyEmailTemplateImageOverrides(EmailThemeBarebone, &data)
	assert.Equal(t, "https://cdn.example.com/new-logo.png", data.LogoURL)
	assert.Equal(t, "https://cdn.example.com/cover.png", data.Images["cover"])

	plain := sampleTemplateData(EmailTemplateKindWelcome)
	plain.LogoURL = "https://example.com/system-logo.png"
	ApplyEmailTemplateImageOverrides(EmailThemePlain, &plain)
	assert.Equal(t, "https://example.com/system-logo.png", plain.LogoURL)
	assert.Empty(t, plain.Images)

	// Invalid stored URLs are ignored and leave the default in place.
	invalid := `{"themes":{"barebone":{"welcome":{"images":{"logo":"javascript:alert(1)","cover":"ftp://example.com/c.png"}}}}}`
	setEmailTemplateCustomizationsForTest(t, invalid)
	data = sampleTemplateData(EmailTemplateKindWelcome)
	data.LogoURL = "https://example.com/system-logo.png"
	ApplyEmailTemplateImageOverrides(EmailThemeBarebone, &data)
	assert.Equal(t, "https://example.com/system-logo.png", data.LogoURL)
	assert.Empty(t, data.Images["cover"])

	setEmailTemplateCustomizationsForTest(t, raw)
	tests := []struct {
		name   string
		theme  string
		kind   EmailTemplateKind
		images map[string]string
		want   []string
		absent []string
	}{
		{"barebone cover", EmailThemeBarebone, EmailTemplateKindWelcome, map[string]string{"cover": "https://cdn.example.com/cover.png"}, []string{`src="https://cdn.example.com/cover.png"`}, []string{"/barebones/barebones-image.png"}},
		{"matte images", EmailThemeMatte, EmailTemplateKindWelcome, map[string]string{"top": "https://cdn.example.com/top.png", "bottom": "https://cdn.example.com/bottom.png", "arrow": "https://cdn.example.com/arrow.png"}, []string{`src="https://cdn.example.com/top.png"`, `src="https://cdn.example.com/bottom.png"`, `src="https://cdn.example.com/arrow.png"`}, []string{"/collage/collage-image-5.png", "/collage/collage-image-4.png", "/collage/collage-image-9.png"}},
		{"protocol dither", EmailThemeProtocol, EmailTemplateKindWelcome, map[string]string{"dither": "https://cdn.example.com/dither.png"}, []string{`src="https://cdn.example.com/dither.png"`}, []string{"/dither/dither-image-1.png"}},
		{"studio hero detail", EmailThemeStudio, EmailTemplateKindWelcome, map[string]string{"hero": "https://cdn.example.com/hero.png", "detail": "https://cdn.example.com/detail.png"}, []string{`src="https://cdn.example.com/hero.png"`, `src="https://cdn.example.com/detail.png"`}, []string{"/tech/tech-image-5.png", "/tech/tech-image-6.png"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			data := sampleTemplateData(test.kind)
			data.Images = test.images
			_, body := RenderEmail(test.theme, data)
			for _, expected := range test.want {
				assert.Contains(t, body, expected)
			}
			for _, excluded := range test.absent {
				assert.NotContains(t, body, excluded)
			}
		})
	}

	// Protocol activation uses the dither slot, while password reset does not.
	protocolDither := map[string]string{"dither": "https://cdn.example.com/protocol-dither.png"}
	activation := sampleTemplateData(EmailTemplateKindActivation)
	activation.Images = protocolDither
	_, activationBody := RenderEmail(EmailThemeProtocol, activation)
	assert.Contains(t, activationBody, `src="https://cdn.example.com/protocol-dither.png"`)

	plainData := sampleTemplateData(EmailTemplateKindWelcome)
	plainData.Images = map[string]string{"cover": "https://cdn.example.com/cover.png"}
	format, plainBody := RenderEmail(EmailThemePlain, plainData)
	assert.Equal(t, "text", format)
	assert.NotContains(t, plainBody, "https://cdn.example.com/cover.png")
	assert.NotContains(t, plainBody, "<img")
}
