package controller

import (
	"fmt"
	"html"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
)

type emailThemePreview struct {
	Theme   string `json:"theme"`
	Format  string `json:"format"`
	Content string `json:"content"`
}

// GetEmailThemePreview renders a sample email for a theme and template kind
// without sending anything.
func GetEmailThemePreview(c *gin.Context) {
	theme := c.Query("theme")
	if !common.IsValidEmailTheme(theme) {
		common.ApiError(c, common.NewMessage("Unsupported email theme"))
		return
	}
	kind, ok := common.ParsePreviewEmailTemplateKind(c.Query("kind"))
	if !ok {
		common.ApiError(c, common.NewMessage("Unsupported email template"))
		return
	}
	common.OptionMapRWMutex.RLock()
	systemName := common.SystemName
	logo := common.Logo
	footer := common.Footer
	common.OptionMapRWMutex.RUnlock()
	data := previewEmailTemplateData(kind, systemName)
	data.SystemName = systemName
	data.LogoURL = logo
	data.FooterHTML = footer
	format, rendered := common.RenderEmail(theme, data)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": emailThemePreview{
			Theme:   theme,
			Format:  format,
			Content: rendered,
		},
	})
}

// previewWelcomeCopy mirrors the English email.welcome.* copy so the preview
// shows the same wording as a real Welcome email.
func previewWelcomeCopy(systemName string) common.WelcomeEmailCopy {
	return common.WelcomeEmailCopy{
		TopBar:          systemName + " · API Gateway",
		Eyebrow:         "Welcome aboard",
		Title:           "Welcome to " + systemName,
		Intro:           systemName + " gives you one API gateway for the models you use, with channels, keys, usage, and billing in a single place.",
		IntroSecondary:  "Create an API key, connect a channel, and send your first request in minutes.",
		Tagline:         "One endpoint. Every model. Clear usage.",
		GetStartedTitle: "Get started in four steps",
		GetStartedBody:  "From your first key to your first successful response, here is the shortest path.",
		TryFirstLabel:   "Try these first",
		Tips: []common.EmailCopyItem{
			{
				Title:     "Create an API key",
				Body:      "Generate a key in the dashboard and keep it safe—use it to authenticate every request.",
				LinkLabel: "Create a key",
			},
			{
				Title:     "Connect a channel",
				Body:      "Add an upstream provider or channel so " + systemName + " can route your requests.",
				LinkLabel: "Add a channel",
			},
			{
				Title:     "Send your first request",
				Body:      "Point your client at the gateway endpoint with your key and a model name.",
				LinkLabel: "View API docs",
			},
			{
				Title:     "Track usage and billing",
				Body:      "Watch quota, token usage, and cost from the usage dashboard.",
				LinkLabel: "View usage",
			},
		},
		FeaturesTitle: "Built for an API gateway",
		Features: []common.EmailCopyItem{
			{
				Title: "One gateway, every model",
				Body:  "Route requests across providers through a single OpenAI-compatible API with automatic channel selection and retries.",
			},
			{
				Title: "Usage you can understand",
				Body:  "See token usage, quota, and billing in one place, with per-token and per-request pricing under your control.",
			},
		},
		ClosingTitle:  "Ready when you are",
		ClosingBody:   "Sign in to " + systemName + ", create your first API key, and send a request in minutes.",
		HelpTitle:     "Need a hand?",
		HelpBody:      "Browse setup guides, API references, and troubleshooting tips in the documentation.",
		HelpLinkLabel: "Read the docs",
		OpenLabel:     "Open dashboard",
		ExploreLabel:  "Explore models",
	}
}

func subscriptionPreviewSummaryRows() []common.EmailSummaryRow {
	return []common.EmailSummaryRow{
		{Label: "Plan", Value: "Pro"},
		{Label: "Price", Value: "$29.00"},
		{Label: "Duration", Value: "1 month(s)"},
		{Label: "Valid until", Value: "2026-04-22"},
		{Label: "Next reset", Value: "2026-05-22"},
	}
}

func previewEmailTemplateData(kind common.EmailTemplateKind, systemName string) common.EmailTemplateData {
	escapedName := html.EscapeString(systemName)
	data := common.EmailTemplateData{
		Kind:       kind,
		SystemName: systemName,
		ActionURL:  "https://example.com/dashboard",
		HelpURL:    "https://example.com/docs",
	}
	switch kind {
	case common.EmailTemplateKindWelcome:
		data.Subject = "Welcome to " + systemName
		data.Heading = "Welcome to " + systemName
		data.ActionLabel = "Open dashboard"
		data.Welcome = previewWelcomeCopy(systemName)
	case common.EmailTemplateKindActivation:
		data.Subject = systemName + " email verification"
		data.Heading = "Confirm your email address"
		data.BodyHTML = fmt.Sprintf(`<p>Hello, you are verifying your email address for %s.</p><p>Your verification code is: <strong>123456</strong></p>`, escapedName)
		data.NoteHTML = `<p>The verification code is valid for 10 minutes. If you did not request it, please ignore this email.</p>`
		data.ActionLabel = "Continue signup"
		data.ActionURL = "https://example.com/sign-up?email=alex%40example.com&code=123456"
	case common.EmailTemplateKindPasswordReset:
		data.Subject = systemName + " password reset"
		data.Heading = "Reset your password"
		data.BodyHTML = fmt.Sprintf(`<p>Hello, you are resetting your password for %s.</p><p>Use the button below to reset your password.</p>`, escapedName)
		data.NoteHTML = `<p>If the button does not work, copy the link below into your browser:<br> https://example.com/reset-password</p><p>The reset link is valid for 10 minutes. If you did not request it, please ignore this email.</p>`
		data.ActionLabel = "Reset password"
		data.ActionURL = "https://example.com/reset-password"
	case common.EmailTemplateKindSubscriptionConfirmation:
		data.Subject = "You're subscribed to Pro on " + systemName
		data.Heading = "You're subscribed"
		data.BodyHTML = `<p>Hello,</p><p>Your Pro subscription is active and ready to use.</p><p>Your plan is Pro at $29.00 for 1 month(s), valid until 2026-04-22.</p>`
		data.SummaryRows = subscriptionPreviewSummaryRows()
		data.NoteHTML = `<p>You can review your subscription and billing from the wallet page at any time. If you did not make this purchase, contact your administrator.</p>`
		data.ActionLabel = "Manage subscription"
		data.ActionURL = "https://example.com/wallet"
		data.Welcome = previewWelcomeCopy(systemName)
	case common.EmailTemplateKindSubscriptionUpdate:
		data.Subject = "Your Pro subscription on " + systemName + " was updated"
		data.Heading = "Your subscription was updated"
		data.BodyHTML = `<p>Hello,</p><p>The usage on your Pro subscription has been reset, and your plan is ready to use again.</p><p>Your plan is Pro at $29.00 for 1 month(s), valid until 2026-04-22.</p>`
		data.SummaryRows = subscriptionPreviewSummaryRows()
		data.NoteHTML = `<p>You can review your subscription and usage from the wallet page at any time.</p>`
		data.ActionLabel = "Manage subscription"
		data.ActionURL = "https://example.com/wallet"
	}
	return data
}
