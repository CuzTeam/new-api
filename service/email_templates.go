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

func welcomeEmailCopy(lang, systemName string) common.WelcomeEmailCopy {
	args := map[string]any{"SystemName": systemName}
	text := func(key string) string {
		return i18n.Translate(lang, key, args)
	}
	tips := []common.EmailCopyItem{
		{Title: text(i18n.MsgEmailWelcomeTip1Title), Body: text(i18n.MsgEmailWelcomeTip1Body), LinkLabel: text(i18n.MsgEmailWelcomeTip1LinkLabel)},
		{Title: text(i18n.MsgEmailWelcomeTip2Title), Body: text(i18n.MsgEmailWelcomeTip2Body), LinkLabel: text(i18n.MsgEmailWelcomeTip2LinkLabel)},
		{Title: text(i18n.MsgEmailWelcomeTip3Title), Body: text(i18n.MsgEmailWelcomeTip3Body), LinkLabel: text(i18n.MsgEmailWelcomeTip3LinkLabel)},
		{Title: text(i18n.MsgEmailWelcomeTip4Title), Body: text(i18n.MsgEmailWelcomeTip4Body), LinkLabel: text(i18n.MsgEmailWelcomeTip4LinkLabel)},
	}
	features := []common.EmailCopyItem{
		{Title: text(i18n.MsgEmailWelcomeFeature1Title), Body: text(i18n.MsgEmailWelcomeFeature1Body)},
		{Title: text(i18n.MsgEmailWelcomeFeature2Title), Body: text(i18n.MsgEmailWelcomeFeature2Body)},
	}
	return common.WelcomeEmailCopy{
		TopBar:          text(i18n.MsgEmailWelcomeTopBar),
		Eyebrow:         text(i18n.MsgEmailWelcomeEyebrow),
		Title:           text(i18n.MsgEmailWelcomeTitle),
		Intro:           text(i18n.MsgEmailWelcomeIntro),
		IntroSecondary:  text(i18n.MsgEmailWelcomeIntroSecondary),
		Tagline:         text(i18n.MsgEmailWelcomeTagline),
		GetStartedTitle: text(i18n.MsgEmailWelcomeGetStartedTitle),
		GetStartedBody:  text(i18n.MsgEmailWelcomeGetStartedBody),
		TryFirstLabel:   text(i18n.MsgEmailWelcomeTryFirstLabel),
		Tips:            tips,
		FeaturesTitle:   text(i18n.MsgEmailWelcomeFeaturesTitle),
		Features:        features,
		ClosingTitle:    text(i18n.MsgEmailWelcomeClosingTitle),
		ClosingBody:     text(i18n.MsgEmailWelcomeClosingBody),
		HelpTitle:       text(i18n.MsgEmailWelcomeHelpTitle),
		HelpBody:        text(i18n.MsgEmailWelcomeHelpBody),
		HelpLinkLabel:   text(i18n.MsgEmailWelcomeHelpLinkLabel),
		OpenLabel:       text(i18n.MsgEmailWelcomeOpenLabel),
		ExploreLabel:    text(i18n.MsgEmailWelcomeExploreLabel),
	}
}

// BuildWelcomeEmailData assembles the localized Welcome email copy. Branding
// (SystemName, Logo, Footer) is filled by common.SendTemplatedEmail.
func BuildWelcomeEmailData(lang, systemName, serverAddress, docsLink string) common.EmailTemplateData {
	args := map[string]any{"SystemName": systemName}
	welcome := welcomeEmailCopy(lang, systemName)
	return common.EmailTemplateData{
		Kind:        common.EmailTemplateKindWelcome,
		Subject:     i18n.Translate(lang, i18n.MsgEmailWelcomeSubject, args),
		Heading:     welcome.Title,
		ActionLabel: welcome.OpenLabel,
		ActionURL:   strings.TrimRight(serverAddress, "/") + "/dashboard",
		HelpURL:     docsLink,
		Welcome:     welcome,
	}
}

// BuildActivationEmailData assembles the registration activation email. The
// action opens the sign-up page with the address and code prefilled.
func BuildActivationEmailData(lang, systemName, serverAddress, email, code string, validityMinutes int) common.EmailTemplateData {
	args := map[string]any{"SystemName": systemName}
	greeting := i18n.Translate(lang, i18n.MsgEmailVerificationGreeting, args)
	codeHTML := i18n.Translate(lang, i18n.MsgEmailVerificationCode, map[string]any{"Code": code})
	validity := i18n.Translate(lang, i18n.MsgEmailVerificationValidity, map[string]any{"Minutes": validityMinutes})
	return common.EmailTemplateData{
		Kind:        common.EmailTemplateKindActivation,
		Subject:     i18n.Translate(lang, i18n.MsgEmailVerificationSubject, args),
		Heading:     i18n.Translate(lang, i18n.MsgEmailActivationHeading, args),
		BodyHTML:    fmt.Sprintf("<p>%s</p><p>%s</p>", greeting, codeHTML),
		NoteHTML:    fmt.Sprintf("<p>%s</p>", validity),
		ActionLabel: i18n.Translate(lang, i18n.MsgEmailActivationAction, args),
		ActionURL:   strings.TrimRight(serverAddress, "/") + "/sign-up?email=" + url.QueryEscape(email) + "&code=" + url.QueryEscape(code),
	}
}

// BuildPasswordResetEmailData assembles the password reset email around the
// reset link built by the caller.
func BuildPasswordResetEmailData(lang, systemName, link string, validityMinutes int) common.EmailTemplateData {
	args := map[string]any{"SystemName": systemName}
	greeting := i18n.Translate(lang, i18n.MsgEmailPasswordResetGreeting, args)
	linkText := i18n.Translate(lang, i18n.MsgEmailPasswordResetLink, args)
	fallback := i18n.Translate(lang, i18n.MsgEmailPasswordResetLinkFallback, map[string]any{"Link": link})
	validity := i18n.Translate(lang, i18n.MsgEmailPasswordResetValidity, map[string]any{"Minutes": validityMinutes})
	return common.EmailTemplateData{
		Kind:        common.EmailTemplateKindPasswordReset,
		Subject:     i18n.Translate(lang, i18n.MsgEmailPasswordResetSubject, args),
		Heading:     i18n.Translate(lang, i18n.MsgEmailPasswordResetHeading, args),
		BodyHTML:    fmt.Sprintf("<p>%s</p><p>%s</p>", greeting, linkText),
		NoteHTML:    fmt.Sprintf("<p>%s</p><p>%s</p>", fallback, validity),
		ActionLabel: i18n.Translate(lang, i18n.MsgEmailPasswordResetAction, args),
		ActionURL:   link,
	}
}

func formatSubscriptionPrice(amount float64, currency string) string {
	code := strings.ToUpper(strings.TrimSpace(currency))
	if code == "" || code == "USD" {
		return fmt.Sprintf("$%.2f", amount)
	}
	return fmt.Sprintf("%s %.2f", code, amount)
}

func formatSubscriptionDuration(lang string, event model.SubscriptionEmailEvent) string {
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
	return i18n.Translate(lang, key, map[string]any{"Count": count})
}

func formatSubscriptionTime(unix int64) string {
	if unix <= 0 {
		return ""
	}
	return time.Unix(unix, 0).UTC().Format("2006-01-02")
}

func buildSubscriptionEmailData(kind common.EmailTemplateKind, lang, systemName, serverAddress, docsLink string, event model.SubscriptionEmailEvent) common.EmailTemplateData {
	args := map[string]any{"SystemName": systemName, "Plan": event.PlanTitle}
	text := func(key string) string {
		return i18n.Translate(lang, key, args)
	}
	price := formatSubscriptionPrice(event.PriceAmount, event.Currency)
	duration := formatSubscriptionDuration(lang, event)
	validUntil := formatSubscriptionTime(event.EndTime)
	rows := []common.EmailSummaryRow{
		{Label: text(i18n.MsgEmailSubscriptionPlanLabel), Value: event.PlanTitle},
		{Label: text(i18n.MsgEmailSubscriptionPriceLabel), Value: price},
	}
	if duration != "" {
		rows = append(rows, common.EmailSummaryRow{Label: text(i18n.MsgEmailSubscriptionDurationLabel), Value: duration})
	}
	if validUntil != "" {
		rows = append(rows, common.EmailSummaryRow{Label: text(i18n.MsgEmailSubscriptionValidUntilLabel), Value: validUntil})
	}
	if event.NextResetTime > 0 {
		rows = append(rows, common.EmailSummaryRow{Label: text(i18n.MsgEmailSubscriptionNextResetLabel), Value: formatSubscriptionTime(event.NextResetTime)})
	}
	bodyArgs := map[string]any{
		"SystemName": html.EscapeString(systemName),
		"Plan":       html.EscapeString(event.PlanTitle),
		"Price":      html.EscapeString(price),
		"Duration":   html.EscapeString(duration),
		"ValidUntil": html.EscapeString(validUntil),
	}
	actionURL := strings.TrimRight(serverAddress, "/") + "/wallet"
	if kind == common.EmailTemplateKindSubscriptionUpdate {
		body := fmt.Sprintf("<p>%s</p><p>%s</p><p>%s</p>",
			html.EscapeString(text(i18n.MsgEmailSubscriptionUpdateGreeting)),
			i18n.Translate(lang, i18n.MsgEmailSubscriptionUpdateBody, bodyArgs),
			i18n.Translate(lang, i18n.MsgEmailSubscriptionUpdateDetails, bodyArgs))
		return common.EmailTemplateData{
			Kind:        common.EmailTemplateKindSubscriptionUpdate,
			Subject:     text(i18n.MsgEmailSubscriptionUpdateSubject),
			Heading:     text(i18n.MsgEmailSubscriptionUpdateHeading),
			BodyHTML:    body,
			SummaryRows: rows,
			NoteHTML:    "<p>" + html.EscapeString(text(i18n.MsgEmailSubscriptionUpdateNote)) + "</p>",
			ActionLabel: text(i18n.MsgEmailSubscriptionManageAction),
			ActionURL:   actionURL,
			HelpURL:     docsLink,
		}
	}
	body := fmt.Sprintf("<p>%s</p><p>%s</p><p>%s</p>",
		html.EscapeString(text(i18n.MsgEmailSubscriptionConfirmationGreeting)),
		i18n.Translate(lang, i18n.MsgEmailSubscriptionConfirmationActive, bodyArgs),
		i18n.Translate(lang, i18n.MsgEmailSubscriptionConfirmationDetails, bodyArgs))
	return common.EmailTemplateData{
		Kind:        common.EmailTemplateKindSubscriptionConfirmation,
		Subject:     text(i18n.MsgEmailSubscriptionConfirmationSubject),
		Heading:     text(i18n.MsgEmailSubscriptionConfirmationHeading),
		BodyHTML:    body,
		SummaryRows: rows,
		NoteHTML:    "<p>" + html.EscapeString(text(i18n.MsgEmailSubscriptionConfirmationNote)) + "</p>",
		ActionLabel: text(i18n.MsgEmailSubscriptionManageAction),
		ActionURL:   actionURL,
		HelpURL:     docsLink,
		Welcome:     welcomeEmailCopy(lang, systemName),
	}
}

// BuildSubscriptionConfirmationEmailData builds the email sent once after a
// successful paid or balance-funded subscription purchase.
func BuildSubscriptionConfirmationEmailData(lang, systemName, serverAddress, docsLink string, event model.SubscriptionEmailEvent) common.EmailTemplateData {
	return buildSubscriptionEmailData(common.EmailTemplateKindSubscriptionConfirmation, lang, systemName, serverAddress, docsLink, event)
}

// BuildSubscriptionUpdateEmailData builds the email sent when an existing
// subscription is reset/renewed.
func BuildSubscriptionUpdateEmailData(lang, systemName, serverAddress, docsLink string, event model.SubscriptionEmailEvent) common.EmailTemplateData {
	return buildSubscriptionEmailData(common.EmailTemplateKindSubscriptionUpdate, lang, systemName, serverAddress, docsLink, event)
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
