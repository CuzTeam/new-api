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
