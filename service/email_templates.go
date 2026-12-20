package service

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"golang.org/x/sync/semaphore"
)

// Keep subscription email work off the purchase/reset path. Work is accepted
// only while a slot is free; callers never wait for mail delivery.
const maxPendingEmailDeliveries = 512

var emailDeliverySlots = semaphore.NewWeighted(maxPendingEmailDeliveries)

func init() {
	model.SetSubscriptionEmailNotifier(notifySubscriptionEmail)
}

// WaitForEmailDelivery drains accepted subscription email work. It is used by
// shutdown and tests, mirroring the controller's WaitForAccountEmails.
func WaitForEmailDelivery(ctx context.Context) error {
	if err := emailDeliverySlots.Acquire(ctx, maxPendingEmailDeliveries); err != nil {
		return err
	}
	emailDeliverySlots.Release(maxPendingEmailDeliveries)
	return nil
}

func notifySubscriptionEmail(event model.SubscriptionEmailEvent) {
	if !emailDeliverySlots.TryAcquire(1) {
		common.SysError(common.LogText("Subscription email skipped: too many pending emails (kind %s, user %d)", event.Kind, event.UserId))
		return
	}
	go func() {
		defer emailDeliverySlots.Release(1)
		defer func() {
			if recover() != nil {
				common.SysError(common.LogText("Subscription email worker panicked (kind %s, user %d)", event.Kind, event.UserId))
			}
		}()
		if err := sendSubscriptionEmail(event); err != nil {
			common.SysError(common.LogText("Subscription email delivery failed (kind %s, user %d, error %T)", event.Kind, event.UserId, err))
		}
	}()
}

func sendSubscriptionEmail(event model.SubscriptionEmailEvent) error {
	if event.UserId <= 0 {
		return nil
	}
	user, err := model.GetUserById(event.UserId, false)
	if err != nil {
		return err
	}
	if user == nil {
		return nil
	}
	recipient := strings.TrimSpace(user.Email)
	if recipient == "" {
		return nil
	}
	lang := user.GetSetting().Language
	if strings.TrimSpace(lang) == "" {
		lang = event.StatedLang
	}
	common.OptionMapRWMutex.RLock()
	systemName := common.SystemName
	serverAddress := system_setting.ServerAddress
	common.OptionMapRWMutex.RUnlock()
	docsLink := operation_setting.GetGeneralSetting().DocsLink
	var data common.EmailTemplateData
	switch event.Kind {
	case model.SubscriptionEmailKindConfirmation:
		data = BuildSubscriptionConfirmationEmailData(lang, systemName, serverAddress, docsLink, event)
	case model.SubscriptionEmailKindUpdate:
		data = BuildSubscriptionUpdateEmailData(lang, systemName, serverAddress, docsLink, event)
	default:
		return nil
	}
	return common.SendTemplatedEmail(recipient, data)
}

// normalizeEmailBuilderLanguage maps a builder language to one of the three
// supported email languages. An empty value uses the configured default, then
// falls back to English.
func normalizeEmailBuilderLanguage(lang string) string {
	parse := func(raw string) (string, bool) {
		switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(raw), "_", "-")) {
		case "zhcn":
			return i18n.LangZhCN, true
		case "zhtw":
			return i18n.LangZhTW, true
		}
		return common.ParseEmailLanguage(raw)
	}
	trimmed := strings.TrimSpace(lang)
	if trimmed == "" {
		if normalized, ok := parse(common.DefaultLanguage); ok {
			return normalized
		}
		return i18n.LangEn
	}
	if normalized, ok := parse(trimmed); ok {
		return normalized
	}
	return i18n.LangEn
}

func currentEmailTheme() string {
	common.OptionMapRWMutex.RLock()
	theme := common.OptionMap["EmailTheme"]
	common.OptionMapRWMutex.RUnlock()
	return common.ResolveEmailTheme(theme)
}

type emailTextResolver struct {
	theme     string
	kind      common.EmailTemplateKind
	lang      string
	overrides map[string]string
}

func newEmailTextResolver(theme string, kind common.EmailTemplateKind, lang string) emailTextResolver {
	_ = i18n.Init()
	theme = common.ResolveEmailTheme(theme)
	lang = normalizeEmailBuilderLanguage(lang)
	overrides := make(map[string]string)
	if customization, err := common.LoadEmailTemplateCustomization(theme, kind); err == nil {
		for key, value := range customization.Text[lang] {
			if emailTextFieldVisible(theme, kind, key) {
				overrides[key] = value
			}
		}
	}
	return emailTextResolver{theme: theme, kind: kind, lang: lang, overrides: overrides}
}

// text resolves visible localized copy for this theme+kind+language. A stored
// override that cannot execute falls back to the built-in translation.
func (r emailTextResolver) text(key string, args map[string]any) string {
	if raw, ok := r.overrides[key]; ok {
		if rendered, err := common.RenderEmailTextTemplate(raw, args); err == nil {
			return rendered
		}
	}
	if raw, ok := i18n.Raw(r.lang, key); ok {
		if rendered, err := common.RenderEmailTextTemplate(raw, args); err == nil {
			return rendered
		}
	}
	return i18n.Translate(r.lang, key, args)
}

func welcomeEmailCopy(r emailTextResolver, args map[string]any) common.WelcomeEmailCopy {
	tips := []common.EmailCopyItem{
		{Title: r.text(i18n.MsgEmailWelcomeTip1Title, args), Body: r.text(i18n.MsgEmailWelcomeTip1Body, args), LinkLabel: r.text(i18n.MsgEmailWelcomeTip1LinkLabel, args)},
		{Title: r.text(i18n.MsgEmailWelcomeTip2Title, args), Body: r.text(i18n.MsgEmailWelcomeTip2Body, args), LinkLabel: r.text(i18n.MsgEmailWelcomeTip2LinkLabel, args)},
		{Title: r.text(i18n.MsgEmailWelcomeTip3Title, args), Body: r.text(i18n.MsgEmailWelcomeTip3Body, args), LinkLabel: r.text(i18n.MsgEmailWelcomeTip3LinkLabel, args)},
		{Title: r.text(i18n.MsgEmailWelcomeTip4Title, args), Body: r.text(i18n.MsgEmailWelcomeTip4Body, args), LinkLabel: r.text(i18n.MsgEmailWelcomeTip4LinkLabel, args)},
	}
	features := []common.EmailCopyItem{
		{Title: r.text(i18n.MsgEmailWelcomeFeature1Title, args), Body: r.text(i18n.MsgEmailWelcomeFeature1Body, args)},
		{Title: r.text(i18n.MsgEmailWelcomeFeature2Title, args), Body: r.text(i18n.MsgEmailWelcomeFeature2Body, args)},
	}
	return common.WelcomeEmailCopy{
		TopBar:          r.text(i18n.MsgEmailWelcomeTopBar, args),
		Eyebrow:         r.text(i18n.MsgEmailWelcomeEyebrow, args),
		Title:           r.text(i18n.MsgEmailWelcomeTitle, args),
		Intro:           r.text(i18n.MsgEmailWelcomeIntro, args),
		IntroSecondary:  r.text(i18n.MsgEmailWelcomeIntroSecondary, args),
		Tagline:         r.text(i18n.MsgEmailWelcomeTagline, args),
		GetStartedTitle: r.text(i18n.MsgEmailWelcomeGetStartedTitle, args),
		GetStartedBody:  r.text(i18n.MsgEmailWelcomeGetStartedBody, args),
		TryFirstLabel:   r.text(i18n.MsgEmailWelcomeTryFirstLabel, args),
		Tips:            tips,
		FeaturesTitle:   r.text(i18n.MsgEmailWelcomeFeaturesTitle, args),
		Features:        features,
		ClosingTitle:    r.text(i18n.MsgEmailWelcomeClosingTitle, args),
		ClosingBody:     r.text(i18n.MsgEmailWelcomeClosingBody, args),
		HelpTitle:       r.text(i18n.MsgEmailWelcomeHelpTitle, args),
		HelpBody:        r.text(i18n.MsgEmailWelcomeHelpBody, args),
		HelpLinkLabel:   r.text(i18n.MsgEmailWelcomeHelpLinkLabel, args),
		OpenLabel:       r.text(i18n.MsgEmailWelcomeOpenLabel, args),
		ExploreLabel:    r.text(i18n.MsgEmailWelcomeExploreLabel, args),
	}
}

func buildWelcomeEmailData(theme, lang, systemName, serverAddress, docsLink string) common.EmailTemplateData {
	theme = common.ResolveEmailTheme(theme)
	lang = normalizeEmailBuilderLanguage(lang)
	r := newEmailTextResolver(theme, common.EmailTemplateKindWelcome, lang)
	args := map[string]any{"SystemName": systemName}
	welcome := welcomeEmailCopy(r, args)
	return common.EmailTemplateData{
		Kind:        common.EmailTemplateKindWelcome,
		Subject:     r.text(i18n.MsgEmailWelcomeSubject, args),
		Heading:     welcome.Title,
		ActionLabel: welcome.OpenLabel,
		ActionURL:   strings.TrimRight(serverAddress, "/") + "/dashboard",
		HelpURL:     docsLink,
		Welcome:     welcome,
	}
}

// BuildWelcomeEmailData assembles the localized Welcome email copy for the
// currently configured theme. Branding is filled by SendTemplatedEmail.
func BuildWelcomeEmailData(lang, systemName, serverAddress, docsLink string) common.EmailTemplateData {
	return buildWelcomeEmailData(currentEmailTheme(), lang, systemName, serverAddress, docsLink)
}

func buildActivationEmailData(theme, lang, systemName, serverAddress, email, code string, validityMinutes int) common.EmailTemplateData {
	theme = common.ResolveEmailTheme(theme)
	lang = normalizeEmailBuilderLanguage(lang)
	r := newEmailTextResolver(theme, common.EmailTemplateKindActivation, lang)
	rawArgs := map[string]any{"SystemName": systemName, "Code": code, "Minutes": validityMinutes}
	bodyArgs := map[string]any{"SystemName": html.EscapeString(systemName), "Code": code, "Minutes": validityMinutes}
	greeting := r.text(i18n.MsgEmailVerificationGreeting, bodyArgs)
	codeHTML := r.text(i18n.MsgEmailVerificationCode, bodyArgs)
	validity := r.text(i18n.MsgEmailVerificationValidity, bodyArgs)
	return common.EmailTemplateData{
		Kind:        common.EmailTemplateKindActivation,
		Subject:     r.text(i18n.MsgEmailVerificationSubject, rawArgs),
		Heading:     r.text(i18n.MsgEmailActivationHeading, rawArgs),
		BodyHTML:    fmt.Sprintf("<p>%s</p><p>%s</p>", greeting, codeHTML),
		NoteHTML:    fmt.Sprintf("<p>%s</p>", validity),
		ActionLabel: r.text(i18n.MsgEmailActivationAction, rawArgs),
		ActionURL:   strings.TrimRight(serverAddress, "/") + "/sign-up?email=" + url.QueryEscape(email) + "&code=" + url.QueryEscape(code),
	}
}

// BuildActivationEmailData assembles the registration activation email for the
// currently configured theme.
func BuildActivationEmailData(lang, systemName, serverAddress, email, code string, validityMinutes int) common.EmailTemplateData {
	return buildActivationEmailData(currentEmailTheme(), lang, systemName, serverAddress, email, code, validityMinutes)
}

func buildPasswordResetEmailData(theme, lang, systemName, link string, validityMinutes int) common.EmailTemplateData {
	theme = common.ResolveEmailTheme(theme)
	lang = normalizeEmailBuilderLanguage(lang)
	r := newEmailTextResolver(theme, common.EmailTemplateKindPasswordReset, lang)
	rawArgs := map[string]any{"SystemName": systemName, "Link": link, "Minutes": validityMinutes}
	bodyArgs := map[string]any{"SystemName": html.EscapeString(systemName), "Link": link, "Minutes": validityMinutes}
	greeting := r.text(i18n.MsgEmailPasswordResetGreeting, bodyArgs)
	linkText := r.text(i18n.MsgEmailPasswordResetLink, bodyArgs)
	fallback := r.text(i18n.MsgEmailPasswordResetLinkFallback, bodyArgs)
	validity := r.text(i18n.MsgEmailPasswordResetValidity, bodyArgs)
	return common.EmailTemplateData{
		Kind:        common.EmailTemplateKindPasswordReset,
		Subject:     r.text(i18n.MsgEmailPasswordResetSubject, rawArgs),
		Heading:     r.text(i18n.MsgEmailPasswordResetHeading, rawArgs),
		BodyHTML:    fmt.Sprintf("<p>%s</p><p>%s</p>", greeting, linkText),
		NoteHTML:    fmt.Sprintf("<p>%s</p><p>%s</p>", fallback, validity),
		ActionLabel: r.text(i18n.MsgEmailPasswordResetAction, rawArgs),
		ActionURL:   link,
	}
}

// BuildPasswordResetEmailData assembles the password reset email around the
// reset link built by the caller for the currently configured theme.
func BuildPasswordResetEmailData(lang, systemName, link string, validityMinutes int) common.EmailTemplateData {
	return buildPasswordResetEmailData(currentEmailTheme(), lang, systemName, link, validityMinutes)
}

func formatSubscriptionPrice(amount float64, currency string) string {
	code := strings.ToUpper(strings.TrimSpace(currency))
	if code == "" || code == "USD" {
		return fmt.Sprintf("$%.2f", amount)
	}
	return fmt.Sprintf("%s %.2f", code, amount)
}

func formatSubscriptionDuration(r emailTextResolver, event model.SubscriptionEmailEvent, systemName, price, validUntil string) string {
	key := ""
	count := int64(event.DurationValue)
	switch strings.ToLower(strings.TrimSpace(event.DurationUnit)) {
	case model.SubscriptionDurationYear:
		key = i18n.MsgEmailSubscriptionDurationYear
	case model.SubscriptionDurationMonth:
		key = i18n.MsgEmailSubscriptionDurationMonth
	case model.SubscriptionDurationDay:
		key = i18n.MsgEmailSubscriptionDurationDay
	case model.SubscriptionDurationHour:
		key = i18n.MsgEmailSubscriptionDurationHour
	case model.SubscriptionDurationCustom:
		key = i18n.MsgEmailSubscriptionDurationSeconds
		count = event.CustomSeconds
	default:
		if event.CustomSeconds > 0 {
			key = i18n.MsgEmailSubscriptionDurationSeconds
			count = event.CustomSeconds
		}
	}
	if key == "" || count <= 0 {
		return ""
	}
	args := map[string]any{
		"SystemName": systemName,
		"Plan":       event.PlanTitle,
		"Price":      price,
		"ValidUntil": validUntil,
		"Count":      count,
	}
	return r.text(key, args)
}

func formatSubscriptionTime(unix int64) string {
	if unix <= 0 {
		return ""
	}
	return time.Unix(unix, 0).UTC().Format("2006-01-02")
}

func buildSubscriptionEmailData(kind common.EmailTemplateKind, theme, lang, systemName, serverAddress, docsLink string, event model.SubscriptionEmailEvent) common.EmailTemplateData {
	theme = common.ResolveEmailTheme(theme)
	lang = normalizeEmailBuilderLanguage(lang)
	r := newEmailTextResolver(theme, kind, lang)
	rawArgs := map[string]any{"SystemName": systemName, "Plan": event.PlanTitle}
	price := formatSubscriptionPrice(event.PriceAmount, event.Currency)
	validUntil := formatSubscriptionTime(event.EndTime)
	duration := formatSubscriptionDuration(r, event, systemName, price, validUntil)
	rawArgs["Price"] = price
	rawArgs["Duration"] = duration
	rawArgs["ValidUntil"] = validUntil
	rawArgs["Count"] = event.DurationValue
	bodyArgs := map[string]any{
		"SystemName": html.EscapeString(systemName),
		"Plan":       html.EscapeString(event.PlanTitle),
		"Price":      html.EscapeString(price),
		"Duration":   html.EscapeString(duration),
		"ValidUntil": html.EscapeString(validUntil),
		"Count":      event.DurationValue,
	}
	rows := []common.EmailSummaryRow{
		{Label: r.text(i18n.MsgEmailSubscriptionPlanLabel, rawArgs), Value: event.PlanTitle},
		{Label: r.text(i18n.MsgEmailSubscriptionPriceLabel, rawArgs), Value: price},
	}
	if duration != "" {
		rows = append(rows, common.EmailSummaryRow{Label: r.text(i18n.MsgEmailSubscriptionDurationLabel, rawArgs), Value: duration})
	}
	if validUntil != "" {
		rows = append(rows, common.EmailSummaryRow{Label: r.text(i18n.MsgEmailSubscriptionValidUntilLabel, rawArgs), Value: validUntil})
	}
	if event.NextResetTime > 0 {
		rows = append(rows, common.EmailSummaryRow{Label: r.text(i18n.MsgEmailSubscriptionNextResetLabel, rawArgs), Value: formatSubscriptionTime(event.NextResetTime)})
	}
	actionURL := strings.TrimRight(serverAddress, "/") + "/wallet"
	if kind == common.EmailTemplateKindSubscriptionUpdate {
		body := fmt.Sprintf("<p>%s</p><p>%s</p><p>%s</p>",
			r.text(i18n.MsgEmailSubscriptionUpdateGreeting, bodyArgs),
			r.text(i18n.MsgEmailSubscriptionUpdateBody, bodyArgs),
			r.text(i18n.MsgEmailSubscriptionUpdateDetails, bodyArgs))
		return common.EmailTemplateData{
			Kind:        common.EmailTemplateKindSubscriptionUpdate,
			Subject:     r.text(i18n.MsgEmailSubscriptionUpdateSubject, rawArgs),
			Heading:     r.text(i18n.MsgEmailSubscriptionUpdateHeading, rawArgs),
			BodyHTML:    body,
			SummaryRows: rows,
			NoteHTML:    "<p>" + html.EscapeString(r.text(i18n.MsgEmailSubscriptionUpdateNote, rawArgs)) + "</p>",
			ActionLabel: r.text(i18n.MsgEmailSubscriptionManageAction, rawArgs),
			ActionURL:   actionURL,
			HelpURL:     docsLink,
		}
	}
	confirmationBody := fmt.Sprintf("<p>%s</p><p>%s</p><p>%s</p>",
		r.text(i18n.MsgEmailSubscriptionConfirmationGreeting, bodyArgs),
		r.text(i18n.MsgEmailSubscriptionConfirmationActive, bodyArgs),
		r.text(i18n.MsgEmailSubscriptionConfirmationDetails, bodyArgs))
	return common.EmailTemplateData{
		Kind:        common.EmailTemplateKindSubscriptionConfirmation,
		Subject:     r.text(i18n.MsgEmailSubscriptionConfirmationSubject, rawArgs),
		Heading:     r.text(i18n.MsgEmailSubscriptionConfirmationHeading, rawArgs),
		BodyHTML:    confirmationBody,
		SummaryRows: rows,
		NoteHTML:    "<p>" + html.EscapeString(r.text(i18n.MsgEmailSubscriptionConfirmationNote, rawArgs)) + "</p>",
		ActionLabel: r.text(i18n.MsgEmailSubscriptionManageAction, rawArgs),
		ActionURL:   actionURL,
		HelpURL:     docsLink,
		Welcome:     welcomeEmailCopy(r, rawArgs),
	}
}

// BuildSubscriptionConfirmationEmailData builds the email sent once after a
// successful paid or balance-funded subscription purchase for the currently
// configured theme.
func BuildSubscriptionConfirmationEmailData(lang, systemName, serverAddress, docsLink string, event model.SubscriptionEmailEvent) common.EmailTemplateData {
	return buildSubscriptionEmailData(common.EmailTemplateKindSubscriptionConfirmation, currentEmailTheme(), lang, systemName, serverAddress, docsLink, event)
}

// BuildSubscriptionUpdateEmailData builds the email sent when an existing
// subscription is reset/renewed for the currently configured theme.
func BuildSubscriptionUpdateEmailData(lang, systemName, serverAddress, docsLink string, event model.SubscriptionEmailEvent) common.EmailTemplateData {
	return buildSubscriptionEmailData(common.EmailTemplateKindSubscriptionUpdate, currentEmailTheme(), lang, systemName, serverAddress, docsLink, event)
}

// BuildEmailThemePreviewData builds a sample email for a theme, kind and email
// language using the same builders as real delivery. Branding (SystemName,
// Logo, Footer) and image overrides are filled by the preview handler.
func BuildEmailThemePreviewData(theme string, kind common.EmailTemplateKind, lang, systemName, serverAddress, docsLink string) common.EmailTemplateData {
	switch kind {
	case common.EmailTemplateKindWelcome:
		return buildWelcomeEmailData(theme, lang, systemName, serverAddress, docsLink)
	case common.EmailTemplateKindActivation:
		return buildActivationEmailData(theme, lang, systemName, serverAddress, "alex@example.com", "123456", common.VerificationValidMinutes)
	case common.EmailTemplateKindPasswordReset:
		link := serverAddress + "/user/reset?email=alex%40example.com&token=preview-token"
		return buildPasswordResetEmailData(theme, lang, systemName, link, common.VerificationValidMinutes)
	case common.EmailTemplateKindSubscriptionConfirmation, common.EmailTemplateKindSubscriptionUpdate:
		now := time.Now().UTC()
		end := now.AddDate(0, 1, 0)
		event := model.SubscriptionEmailEvent{
			PlanTitle:     "Pro",
			PriceAmount:   29,
			Currency:      "USD",
			DurationUnit:  model.SubscriptionDurationMonth,
			DurationValue: 1,
			StartTime:     now.Unix(),
			EndTime:       end.Unix(),
			NextResetTime: end.Unix(),
		}
		return buildSubscriptionEmailData(kind, theme, lang, systemName, serverAddress, docsLink, event)
	default:
		return common.EmailTemplateData{Kind: kind, SystemName: systemName}
	}
}

// SendWelcomeEmail builds a Welcome email from the live branding and docs
// settings and sends it. It uses no request context, so callers may run it in a
// background worker.
func SendWelcomeEmail(recipient, lang string) error {
	recipient = strings.TrimSpace(recipient)
	if recipient == "" {
		return nil
	}
	common.OptionMapRWMutex.RLock()
	systemName := common.SystemName
	serverAddress := system_setting.ServerAddress
	common.OptionMapRWMutex.RUnlock()
	docsLink := operation_setting.GetGeneralSetting().DocsLink
	return common.SendTemplatedEmail(recipient, BuildWelcomeEmailData(lang, systemName, serverAddress, docsLink))
}
