package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestBuildWelcomeEmailData(t *testing.T) {
	require.NoError(t, i18n.Init())
	subjects := make(map[string]string, 3)
	titles := make(map[string]string, 3)
	for _, lang := range []string{i18n.LangEn, i18n.LangZhCN, i18n.LangZhTW} {
		t.Run(lang, func(t *testing.T) {
			data := BuildWelcomeEmailData(lang, "New API", "https://gateway.example/", "https://docs.example")
			assert.Equal(t, common.EmailTemplateKindWelcome, data.Kind)
			assert.Equal(t, "https://gateway.example/dashboard", data.ActionURL)
			assert.Equal(t, "https://docs.example", data.HelpURL)
			assert.Empty(t, data.SystemName)
			assert.Empty(t, data.LogoURL)
			assert.Empty(t, data.FooterHTML)
			require.NotEmpty(t, data.Subject)
			assert.NotContains(t, data.Subject, "{{")
			assert.Contains(t, data.Subject, "New API")
			assert.Equal(t, data.Welcome.Title, data.Heading)
			assert.Equal(t, data.Welcome.OpenLabel, data.ActionLabel)

			welcome := data.Welcome
			for name, value := range map[string]string{
				"TopBar":          welcome.TopBar,
				"Eyebrow":         welcome.Eyebrow,
				"Title":           welcome.Title,
				"Intro":           welcome.Intro,
				"IntroSecondary":  welcome.IntroSecondary,
				"Tagline":         welcome.Tagline,
				"GetStartedTitle": welcome.GetStartedTitle,
				"GetStartedBody":  welcome.GetStartedBody,
				"TryFirstLabel":   welcome.TryFirstLabel,
				"FeaturesTitle":   welcome.FeaturesTitle,
				"ClosingTitle":    welcome.ClosingTitle,
				"ClosingBody":     welcome.ClosingBody,
				"HelpTitle":       welcome.HelpTitle,
				"HelpBody":        welcome.HelpBody,
				"HelpLinkLabel":   welcome.HelpLinkLabel,
				"OpenLabel":       welcome.OpenLabel,
				"ExploreLabel":    welcome.ExploreLabel,
			} {
				assert.NotEmpty(t, value, name)
				assert.NotContains(t, value, "{{", name)
			}
			require.Len(t, welcome.Tips, 4)
			for index, tip := range welcome.Tips {
				assert.NotEmpty(t, tip.Title, "tip %d title", index)
				assert.NotEmpty(t, tip.Body, "tip %d body", index)
				assert.NotEmpty(t, tip.LinkLabel, "tip %d link label", index)
				assert.NotContains(t, tip.Title+tip.Body+tip.LinkLabel, "{{")
			}
			require.Len(t, welcome.Features, 2)
			for index, feature := range welcome.Features {
				assert.NotEmpty(t, feature.Title, "feature %d title", index)
				assert.NotEmpty(t, feature.Body, "feature %d body", index)
				assert.NotContains(t, feature.Title+feature.Body, "{{")
			}
			subjects[lang] = data.Subject
			titles[lang] = welcome.Title
		})
	}
	assert.NotEqual(t, subjects[i18n.LangEn], subjects[i18n.LangZhCN])
	assert.NotEqual(t, subjects[i18n.LangEn], subjects[i18n.LangZhTW])
	assert.NotEqual(t, subjects[i18n.LangZhCN], subjects[i18n.LangZhTW])
	assert.NotEqual(t, titles[i18n.LangEn], titles[i18n.LangZhCN])
	assert.NotEqual(t, titles[i18n.LangEn], titles[i18n.LangZhTW])
}

func TestBuildActivationEmailData(t *testing.T) {
	require.NoError(t, i18n.Init())
	data := BuildActivationEmailData(i18n.LangEn, "New API", "https://gateway.example/", "user+tag@example.com", "abc123", 10)
	assert.Equal(t, common.EmailTemplateKindActivation, data.Kind)
	assert.Equal(t, "New API email verification", data.Subject)
	assert.Equal(t, "Confirm your email address", data.Heading)
	assert.Equal(t, "Continue signup", data.ActionLabel)
	assert.Equal(t, "https://gateway.example/sign-up?email=user%2Btag%40example.com&code=abc123", data.ActionURL)
	assert.Contains(t, data.BodyHTML, "Hello, you are verifying your email address for New API.")
	assert.Contains(t, data.BodyHTML, "<strong>abc123</strong>")
	assert.Contains(t, data.NoteHTML, "valid for 10 minutes")
	assert.Empty(t, data.Welcome.Tips)

	localized := BuildActivationEmailData(i18n.LangZhCN, "New API", "https://gateway.example", "user@example.com", "abc123", 10)
	assert.Equal(t, "确认您的邮箱地址", localized.Heading)
	assert.Equal(t, "继续注册", localized.ActionLabel)
	assert.Contains(t, localized.Subject, "New API")
	assert.NotEqual(t, data.Heading, localized.Heading)
}

func TestBuildPasswordResetEmailData(t *testing.T) {
	require.NoError(t, i18n.Init())
	const link = "https://gateway.example/user/reset?email=user%2Btag%40example.com&token=abc123"
	data := BuildPasswordResetEmailData(i18n.LangEn, "New API", link, 15)
	assert.Equal(t, common.EmailTemplateKindPasswordReset, data.Kind)
	assert.Equal(t, "New API password reset", data.Subject)
	assert.Equal(t, "Reset your password", data.Heading)
	assert.Equal(t, "Reset password", data.ActionLabel)
	assert.Equal(t, link, data.ActionURL)
	assert.Contains(t, data.BodyHTML, "Hello, you are resetting your password for New API.")
	assert.Contains(t, data.BodyHTML, "Use the button below to reset your password.")
	assert.Contains(t, data.NoteHTML, link)
	assert.Contains(t, data.NoteHTML, "valid for 15 minutes")

	localized := BuildPasswordResetEmailData(i18n.LangZhTW, "New API", link, 15)
	assert.Equal(t, "重設您的密碼", localized.Heading)
	assert.Equal(t, "重設密碼", localized.ActionLabel)
	assert.NotEqual(t, data.Heading, localized.Heading)
}

type subscriptionEmailTransport func(*http.Request) (*http.Response, error)

func (transport subscriptionEmailTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

type deliveredSubscriptionEmail struct {
	To      []string
	Subject string
	Text    string
}

func setupSubscriptionEmailTables(t *testing.T) {
	t.Helper()
	previousDB, previousLogDB := model.DB, model.LOG_DB
	previousMain, previousLog := common.MainDatabaseType(), common.LogDatabaseType()
	dsn := fmt.Sprintf("file:subscription_email_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	// Subscription creation reads the DB timestamp through a second connection
	// inside its transaction, so this isolated DB must allow more than one.
	sqlDB.SetMaxOpenConns(4)
	model.DB, model.LOG_DB = db, db
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	require.NoError(t, db.AutoMigrate(
		&model.User{},
		&model.Log{},
		&model.TopUp{},
		&model.UserSubscription{},
		&model.SubscriptionPlan{},
		&model.SubscriptionOrder{},
		&model.SubscriptionPreConsumeRecord{},
		&model.SystemTask{},
		&model.SystemTaskLock{},
	))
	t.Cleanup(func() {
		_ = model.PurgeSubscriptionPlanCache()
		_ = sqlDB.Close()
		model.DB, model.LOG_DB = previousDB, previousLogDB
		common.SetDatabaseTypes(previousMain, previousLog)
	})
}

func configureSubscriptionEmailTest(t *testing.T) *[]deliveredSubscriptionEmail {
	t.Helper()
	common.OptionMapRWMutex.Lock()
	previousOptions := common.OptionMap
	options := maps.Clone(previousOptions)
	if options == nil {
		options = make(map[string]string)
	}
	options["EmailProvider"] = "resend"
	options["ResendApiKey"] = "test-key"
	options["ResendFrom"] = "sender@example.com"
	options["EmailTheme"] = common.EmailThemePlain
	common.OptionMap = options
	common.OptionMapRWMutex.Unlock()

	previousTransport := http.DefaultTransport
	previousName, previousServer := common.SystemName, system_setting.ServerAddress
	previousDefaultLanguage := common.DefaultLanguage
	common.SystemName = "New API"
	system_setting.ServerAddress = "https://gateway.example"
	common.DefaultLanguage = ""

	delivered := make([]deliveredSubscriptionEmail, 0)
	http.DefaultTransport = subscriptionEmailTransport(func(request *http.Request) (*http.Response, error) {
		var body struct {
			To      []string `json:"to"`
			Subject string   `json:"subject"`
			HTML    *string  `json:"html"`
			Text    *string  `json:"text"`
		}
		if err := common.DecodeJson(request.Body, &body); err != nil {
			return nil, err
		}
		if body.HTML != nil || body.Text == nil {
			return nil, errors.New("expected a plain text email")
		}
		delivered = append(delivered, deliveredSubscriptionEmail{To: body.To, Subject: body.Subject, Text: *body.Text})
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"id":"subscription-email"}`)), Header: make(http.Header)}, nil
	})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = WaitForEmailDelivery(ctx)
		http.DefaultTransport = previousTransport
		common.SystemName, system_setting.ServerAddress = previousName, previousServer
		common.DefaultLanguage = previousDefaultLanguage
		common.OptionMapRWMutex.Lock()
		common.OptionMap = previousOptions
		common.OptionMapRWMutex.Unlock()
	})
	return &delivered
}

func createSubscriptionEmailUser(t *testing.T, id int, email, lang string) *model.User {
	t.Helper()
	user := &model.User{
		Id:       id,
		Username: fmt.Sprintf("sub_email_%d", id),
		Email:    email,
		Quota:    100_000_000,
		Status:   common.UserStatusEnabled,
		Role:     common.RoleCommonUser,
		AffCode:  fmt.Sprintf("subaff%d", id),
		Group:    "default",
	}
	if lang != "" {
		settingBytes, err := common.Marshal(dto.UserSetting{Language: lang})
		require.NoError(t, err)
		user.Setting = string(settingBytes)
	}
	require.NoError(t, model.DB.Create(user).Error)
	return user
}

func createSubscriptionEmailPlan(t *testing.T, title string, price float64, resetPeriod string) *model.SubscriptionPlan {
	t.Helper()
	plan := &model.SubscriptionPlan{
		Title:            title,
		PriceAmount:      price,
		Currency:         "USD",
		DurationUnit:     model.SubscriptionDurationMonth,
		DurationValue:    1,
		TotalAmount:      1000,
		Enabled:          true,
		QuotaResetPeriod: resetPeriod,
	}
	require.NoError(t, model.DB.Create(plan).Error)
	return plan
}

func createSubscriptionEmailSubscription(t *testing.T, user *model.User, plan *model.SubscriptionPlan, amountUsed, nextResetTime int64) *model.UserSubscription {
	t.Helper()
	now := model.GetDBTimestamp()
	sub := &model.UserSubscription{
		UserId:        user.Id,
		PlanId:        plan.Id,
		AmountTotal:   1000,
		AmountUsed:    amountUsed,
		StartTime:     now - 3600,
		EndTime:       now + 30*24*3600,
		Status:        "active",
		LastResetTime: now - 2*24*3600,
		NextResetTime: nextResetTime,
	}
	require.NoError(t, model.DB.Create(sub).Error)
	return sub
}

func createPendingSubscriptionOrder(t *testing.T, user *model.User, plan *model.SubscriptionPlan, tradeNo, provider string) {
	t.Helper()
	order := &model.SubscriptionOrder{
		UserId:          user.Id,
		PlanId:          plan.Id,
		Money:           plan.PriceAmount,
		TradeNo:         tradeNo,
		PaymentMethod:   "alipay",
		PaymentProvider: provider,
		Status:          common.TopUpStatusPending,
		CreateTime:      model.GetDBTimestamp(),
	}
	require.NoError(t, order.Insert())
}

func TestBuildSubscriptionEmailData(t *testing.T) {
	require.NoError(t, i18n.Init())
	start := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	event := model.SubscriptionEmailEvent{
		PlanTitle:     "Pro",
		PriceAmount:   29,
		Currency:      "USD",
		DurationUnit:  model.SubscriptionDurationMonth,
		DurationValue: 1,
		StartTime:     start.Unix(),
		EndTime:       start.Add(30 * 24 * time.Hour).Unix(),
		NextResetTime: start.Add(7 * 24 * time.Hour).Unix(),
	}
	headings := map[string]string{
		i18n.LangEn:   "You're subscribed",
		i18n.LangZhCN: "订阅成功",
		i18n.LangZhTW: "訂閱成功",
	}
	updateHeadings := map[string]string{
		i18n.LangEn:   "Your subscription was updated",
		i18n.LangZhCN: "您的订阅已更新",
		i18n.LangZhTW: "您的訂閱已更新",
	}
	durations := map[string]string{
		i18n.LangEn:   "1 month(s)",
		i18n.LangZhCN: "1 个月",
		i18n.LangZhTW: "1 個月",
	}
	actions := map[string]string{
		i18n.LangEn:   "Manage subscription",
		i18n.LangZhCN: "管理订阅",
		i18n.LangZhTW: "管理訂閱",
	}
	for _, lang := range []string{i18n.LangEn, i18n.LangZhCN, i18n.LangZhTW} {
		t.Run(lang, func(t *testing.T) {
			confirmation := BuildSubscriptionConfirmationEmailData(lang, "New API", "https://gateway.example/", "https://docs.example", event)
			assert.Equal(t, common.EmailTemplateKindSubscriptionConfirmation, confirmation.Kind)
			assert.Contains(t, confirmation.Subject, "New API")
			assert.Contains(t, confirmation.Subject, "Pro")
			assert.NotContains(t, confirmation.Subject, "{{")
			assert.Equal(t, headings[lang], confirmation.Heading)
			assert.Contains(t, confirmation.BodyHTML, "Pro")
			assert.Contains(t, confirmation.BodyHTML, "$29.00")
			assert.Contains(t, confirmation.BodyHTML, durations[lang])
			assert.Contains(t, confirmation.BodyHTML, "2027-01-19")
			assert.NotContains(t, confirmation.BodyHTML, "{{")
			assert.Equal(t, "https://gateway.example/wallet", confirmation.ActionURL)
			assert.Equal(t, "https://docs.example", confirmation.HelpURL)
			assert.Equal(t, actions[lang], confirmation.ActionLabel)
			assert.NotEmpty(t, confirmation.NoteHTML)
			require.Len(t, confirmation.SummaryRows, 5)
			assert.Equal(t, []string{"Pro", "$29.00", durations[lang], "2027-01-19", "2026-12-27"}, []string{
				confirmation.SummaryRows[0].Value,
				confirmation.SummaryRows[1].Value,
				confirmation.SummaryRows[2].Value,
				confirmation.SummaryRows[3].Value,
				confirmation.SummaryRows[4].Value,
			})
			for _, row := range confirmation.SummaryRows {
				assert.NotEmpty(t, row.Label)
				assert.NotContains(t, row.Label, "{{")
			}
			assert.NotEmpty(t, confirmation.Welcome.GetStartedTitle)
			assert.Len(t, confirmation.Welcome.Tips, 4)
			assert.Len(t, confirmation.Welcome.Features, 2)

			update := BuildSubscriptionUpdateEmailData(lang, "New API", "https://gateway.example/", "https://docs.example", event)
			assert.Equal(t, common.EmailTemplateKindSubscriptionUpdate, update.Kind)
			assert.Contains(t, update.Subject, "New API")
			assert.Contains(t, update.Subject, "Pro")
			assert.Equal(t, updateHeadings[lang], update.Heading)
			assert.Contains(t, update.BodyHTML, "Pro")
			assert.Contains(t, update.BodyHTML, "$29.00")
			assert.Contains(t, update.BodyHTML, durations[lang])
			assert.Contains(t, update.BodyHTML, "2027-01-19")
			assert.Equal(t, confirmation.ActionURL, update.ActionURL)
			assert.Equal(t, confirmation.HelpURL, update.HelpURL)
			assert.Equal(t, actions[lang], update.ActionLabel)
			assert.NotEmpty(t, update.NoteHTML)
			assert.Len(t, update.SummaryRows, 5)
			assert.Empty(t, update.Welcome.Tips)
		})
	}

	custom := event
	custom.DurationUnit = model.SubscriptionDurationCustom
	custom.CustomSeconds = 3600
	custom.NextResetTime = 0
	data := BuildSubscriptionConfirmationEmailData(i18n.LangEn, "New API", "https://gateway.example", "https://docs.example", custom)
	assert.Len(t, data.SummaryRows, 4)
	assert.Equal(t, "3600 seconds", data.SummaryRows[2].Value)
	assert.Contains(t, data.BodyHTML, "3600 seconds")
}

func TestSubscriptionConfirmationEmailTriggers(t *testing.T) {
	t.Run("wallet purchase sends one email in the saved language", func(t *testing.T) {
		setupSubscriptionEmailTables(t)
		emails := configureSubscriptionEmailTest(t)
		user := createSubscriptionEmailUser(t, 701, "wallet@example.com", "zhCN")
		plan := createSubscriptionEmailPlan(t, "Pro", 29, model.SubscriptionResetDaily)
		require.NoError(t, model.PurchaseSubscriptionWithBalance(user.Id, plan.Id, "en"))
		require.NoError(t, WaitForEmailDelivery(t.Context()))
		require.Len(t, *emails, 1)
		email := (*emails)[0]
		assert.Equal(t, []string{"wallet@example.com"}, email.To)
		assert.Equal(t, i18n.Translate(i18n.LangZhCN, i18n.MsgEmailSubscriptionConfirmationSubject, map[string]any{"SystemName": "New API", "Plan": "Pro"}), email.Subject)
		assert.Contains(t, email.Text, "Pro")
		assert.Contains(t, email.Text, "$29.00")
		assert.Contains(t, email.Text, "订阅成功")
	})

	t.Run("failed wallet purchase sends no email", func(t *testing.T) {
		setupSubscriptionEmailTables(t)
		emails := configureSubscriptionEmailTest(t)
		user := createSubscriptionEmailUser(t, 702, "broke@example.com", "en")
		require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", user.Id).Update("quota", 0).Error)
		plan := createSubscriptionEmailPlan(t, "Pro", 29, model.SubscriptionResetDaily)
		require.Error(t, model.PurchaseSubscriptionWithBalance(user.Id, plan.Id, "en"))
		require.NoError(t, WaitForEmailDelivery(t.Context()))
		assert.Empty(t, *emails)
	})

	t.Run("paid order completion is idempotent and failures send no email", func(t *testing.T) {
		setupSubscriptionEmailTables(t)
		emails := configureSubscriptionEmailTest(t)
		user := createSubscriptionEmailUser(t, 703, "order@example.com", "zhTW")
		plan := createSubscriptionEmailPlan(t, "Team", 49, model.SubscriptionResetDaily)
		createPendingSubscriptionOrder(t, user, plan, "sub-email-order-1", model.PaymentProviderEpay)
		require.NoError(t, model.CompleteSubscriptionOrder("sub-email-order-1", `{"paid":true}`, model.PaymentProviderEpay, "alipay"))
		require.NoError(t, WaitForEmailDelivery(t.Context()))
		require.Len(t, *emails, 1)
		email := (*emails)[0]
		assert.Equal(t, []string{"order@example.com"}, email.To)
		assert.Equal(t, i18n.Translate(i18n.LangZhTW, i18n.MsgEmailSubscriptionConfirmationSubject, map[string]any{"SystemName": "New API", "Plan": "Team"}), email.Subject)
		assert.Contains(t, email.Text, "Team")
		assert.Contains(t, email.Text, "$49.00")
		assert.Contains(t, email.Text, "訂閱成功")

		// A retried webhook completes idempotently and must not resend.
		require.NoError(t, model.CompleteSubscriptionOrder("sub-email-order-1", `{"paid":true}`, model.PaymentProviderEpay, "alipay"))
		require.NoError(t, WaitForEmailDelivery(t.Context()))
		assert.Len(t, *emails, 1)

		createPendingSubscriptionOrder(t, user, plan, "sub-email-order-2", model.PaymentProviderEpay)
		require.ErrorIs(t, model.CompleteSubscriptionOrder("sub-email-order-2", `{}`, model.PaymentProviderStripe, ""), model.ErrPaymentMethodMismatch)
		require.NoError(t, WaitForEmailDelivery(t.Context()))
		assert.Len(t, *emails, 1)

		createPendingSubscriptionOrder(t, user, plan, "sub-email-order-3", model.PaymentProviderEpay)
		require.NoError(t, model.ExpireSubscriptionOrder("sub-email-order-3", model.PaymentProviderEpay))
		require.ErrorIs(t, model.CompleteSubscriptionOrder("sub-email-order-3", `{}`, model.PaymentProviderEpay, ""), model.ErrSubscriptionOrderStatusInvalid)
		require.NoError(t, WaitForEmailDelivery(t.Context()))
		assert.Len(t, *emails, 1)
	})

	t.Run("stated language fallback when the user saved none", func(t *testing.T) {
		setupSubscriptionEmailTables(t)
		emails := configureSubscriptionEmailTest(t)
		user := createSubscriptionEmailUser(t, 704, "stated@example.com", "")
		plan := createSubscriptionEmailPlan(t, "Pro", 29, model.SubscriptionResetDaily)
		require.NoError(t, model.PurchaseSubscriptionWithBalance(user.Id, plan.Id, "zh-TW"))
		require.NoError(t, WaitForEmailDelivery(t.Context()))
		require.Len(t, *emails, 1)
		assert.Equal(t, i18n.Translate(i18n.LangZhTW, i18n.MsgEmailSubscriptionConfirmationSubject, map[string]any{"SystemName": "New API", "Plan": "Pro"}), (*emails)[0].Subject)
		assert.Contains(t, (*emails)[0].Text, "訂閱成功")
	})

	t.Run("default language when neither saved nor stated", func(t *testing.T) {
		setupSubscriptionEmailTables(t)
		emails := configureSubscriptionEmailTest(t)
		user := createSubscriptionEmailUser(t, 705, "default@example.com", "")
		plan := createSubscriptionEmailPlan(t, "Pro", 29, model.SubscriptionResetDaily)
		require.NoError(t, model.PurchaseSubscriptionWithBalance(user.Id, plan.Id))
		require.NoError(t, WaitForEmailDelivery(t.Context()))
		require.Len(t, *emails, 1)
		assert.Equal(t, i18n.Translate(i18n.LangEn, i18n.MsgEmailSubscriptionConfirmationSubject, map[string]any{"SystemName": "New API", "Plan": "Pro"}), (*emails)[0].Subject)
	})

	t.Run("admin bind sends no purchase confirmation", func(t *testing.T) {
		setupSubscriptionEmailTables(t)
		emails := configureSubscriptionEmailTest(t)
		user := createSubscriptionEmailUser(t, 706, "admin-bind@example.com", "en")
		plan := createSubscriptionEmailPlan(t, "Pro", 29, model.SubscriptionResetDaily)
		_, err := model.AdminBindSubscription(user.Id, plan.Id, "test")
		require.NoError(t, err)
		require.NoError(t, WaitForEmailDelivery(t.Context()))
		assert.Empty(t, *emails)
	})
}

func TestSubscriptionUpdateEmailTriggers(t *testing.T) {
	t.Run("due reset sends one update email", func(t *testing.T) {
		setupSubscriptionEmailTables(t)
		emails := configureSubscriptionEmailTest(t)
		user := createSubscriptionEmailUser(t, 711, "due@example.com", "en")
		plan := createSubscriptionEmailPlan(t, "Pro", 29, model.SubscriptionResetDaily)
		now := model.GetDBTimestamp()
		sub := createSubscriptionEmailSubscription(t, user, plan, 500, now-10)
		reset, err := model.ResetDueSubscriptions(10)
		require.NoError(t, err)
		assert.Equal(t, 1, reset)
		require.NoError(t, WaitForEmailDelivery(t.Context()))
		require.Len(t, *emails, 1)
		email := (*emails)[0]
		assert.Equal(t, []string{"due@example.com"}, email.To)
		assert.Equal(t, i18n.Translate(i18n.LangEn, i18n.MsgEmailSubscriptionUpdateSubject, map[string]any{"SystemName": "New API", "Plan": "Pro"}), email.Subject)
		assert.Contains(t, email.Text, "Your subscription was updated")
		assert.Contains(t, email.Text, "Pro")
		assert.Contains(t, email.Text, "$29.00")
		var updated model.UserSubscription
		require.NoError(t, model.DB.First(&updated, sub.Id).Error)
		assert.Zero(t, updated.AmountUsed)

		reset, err = model.ResetDueSubscriptions(10)
		require.NoError(t, err)
		assert.Zero(t, reset)
		require.NoError(t, WaitForEmailDelivery(t.Context()))
		assert.Len(t, *emails, 1)
	})

	t.Run("admin user reset sends one email per user while bulk plan reset stays silent", func(t *testing.T) {
		setupSubscriptionEmailTables(t)
		emails := configureSubscriptionEmailTest(t)
		user := createSubscriptionEmailUser(t, 721, "admin-reset@example.com", "en")
		other := createSubscriptionEmailUser(t, 722, "other@example.com", "zhCN")
		plan := createSubscriptionEmailPlan(t, "Pro", 29, model.SubscriptionResetDaily)
		now := model.GetDBTimestamp()
		createSubscriptionEmailSubscription(t, user, plan, 500, now+3600)
		createSubscriptionEmailSubscription(t, user, plan, 600, now+3600)
		createSubscriptionEmailSubscription(t, other, plan, 700, now+3600)

		result, err := model.AdminResetUserSubscriptionsByPlan(user.Id, plan.Id, true)
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.Equal(t, 2, result.ResetCount)
		require.NoError(t, WaitForEmailDelivery(t.Context()))
		require.Len(t, *emails, 1, "multiple subscriptions for one user share one update email")
		email := (*emails)[0]
		assert.Equal(t, []string{"admin-reset@example.com"}, email.To)
		assert.Contains(t, email.Text, "Your subscription was updated")
		assert.Contains(t, email.Text, "Pro")

		result, err = model.AdminResetPlanSubscriptions(plan.Id, true)
		require.NoError(t, err)
		require.NotNil(t, result)
		require.NoError(t, WaitForEmailDelivery(t.Context()))
		assert.Len(t, *emails, 1, "plan-wide bulk resets must not send mass email")
	})

	t.Run("lazy due reset during pre-consume sends one update email", func(t *testing.T) {
		setupSubscriptionEmailTables(t)
		emails := configureSubscriptionEmailTest(t)
		user := createSubscriptionEmailUser(t, 731, "lazy@example.com", "en")
		plan := createSubscriptionEmailPlan(t, "Pro", 29, model.SubscriptionResetDaily)
		now := model.GetDBTimestamp()
		sub := createSubscriptionEmailSubscription(t, user, plan, 900, now-10)
		_, err := model.PreConsumeUserSubscription("req-sub-email-lazy", user.Id, "model", 0, 100)
		require.NoError(t, err)
		require.NoError(t, WaitForEmailDelivery(t.Context()))
		require.Len(t, *emails, 1)
		email := (*emails)[0]
		assert.Equal(t, []string{"lazy@example.com"}, email.To)
		assert.Contains(t, email.Text, "Your subscription was updated")
		var updated model.UserSubscription
		require.NoError(t, model.DB.First(&updated, sub.Id).Error)
		assert.EqualValues(t, 100, updated.AmountUsed)
	})
}
