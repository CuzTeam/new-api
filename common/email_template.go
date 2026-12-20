package common

// EmailTemplateKind names the transactional email template used for a
// message. The Welcome, Activation, Password reset, Subscription
// confirmation, and Subscription update templates follow the matching
// react.email template gallery designs.
type EmailTemplateKind string

const (
	EmailTemplateKindGeneric                  EmailTemplateKind = ""
	EmailTemplateKindWelcome                  EmailTemplateKind = "welcome"
	EmailTemplateKindActivation               EmailTemplateKind = "activation"
	EmailTemplateKindPasswordReset            EmailTemplateKind = "password_reset"
	EmailTemplateKindSubscriptionConfirmation EmailTemplateKind = "subscription_confirmation"
	EmailTemplateKindSubscriptionUpdate       EmailTemplateKind = "subscription_update"
)

var previewEmailTemplateKinds = []EmailTemplateKind{
	EmailTemplateKindWelcome,
	EmailTemplateKindActivation,
	EmailTemplateKindPasswordReset,
	EmailTemplateKindSubscriptionConfirmation,
	EmailTemplateKindSubscriptionUpdate,
}

func IsPreviewEmailTemplateKind(kind EmailTemplateKind) bool {
	for _, candidate := range previewEmailTemplateKinds {
		if candidate == kind {
			return true
		}
	}
	return false
}

// ParsePreviewEmailTemplateKind resolves the optional preview kind. An empty
// value keeps the pre-existing password reset preview.
func ParsePreviewEmailTemplateKind(raw string) (EmailTemplateKind, bool) {
	if raw == "" {
		return EmailTemplateKindPasswordReset, true
	}
	kind := EmailTemplateKind(raw)
	return kind, IsPreviewEmailTemplateKind(kind)
}

// EmailCopyItem is one item in a copy list. LinkLabel is optional.
type EmailCopyItem struct {
	Title     string
	Body      string
	LinkLabel string
}

// WelcomeEmailCopy is the localized copy consumed by the four Welcome
// layouts. Each layout uses the fields that belong to its own template.
type WelcomeEmailCopy struct {
	TopBar          string
	Eyebrow         string
	Title           string
	Intro           string
	IntroSecondary  string
	Tagline         string
	GetStartedTitle string
	GetStartedBody  string
	TryFirstLabel   string
	Tips            []EmailCopyItem
	FeaturesTitle   string
	Features        []EmailCopyItem
	ClosingTitle    string
	ClosingBody     string
	HelpTitle       string
	HelpBody        string
	HelpLinkLabel   string
	OpenLabel       string
	ExploreLabel    string
}

// EmailSummaryRow is one label/value row in a subscription summary.
type EmailSummaryRow struct {
	Label string
	Value string
}

// EmailTemplateData is the input to a themed email render. HTML fields are
// trusted markup; plain-text fields are escaped by the renderer.
type EmailTemplateData struct {
	Kind        EmailTemplateKind
	Subject     string
	Heading     string
	BodyHTML    string
	SummaryRows []EmailSummaryRow
	NoteHTML    string
	ActionLabel string
	ActionURL   string
	HelpURL     string
	Welcome     WelcomeEmailCopy
	SystemName  string
	LogoURL     string
	FooterHTML  string
	// Images holds decorative image slot overrides keyed by slot name.
	Images map[string]string
}
