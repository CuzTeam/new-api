package service

import (
	"sort"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
)

// EmailTemplateImageField is one editable image slot in the customizer.
type EmailTemplateImageField struct {
	Key        string `json:"key"`
	Label      string `json:"label"`
	Value      string `json:"value"`
	Default    string `json:"default"`
	Overridden bool   `json:"overridden"`
}

// EmailTemplateTextField is one editable localized copy field.
type EmailTemplateTextField struct {
	Key        string `json:"key"`
	Label      string `json:"label"`
	Value      string `json:"value"`
	Default    string `json:"default"`
	Overridden bool   `json:"overridden"`
	Multiline  bool   `json:"multiline"`
}

// EmailThemeCustomizationResponse is the GET/PUT payload for one theme, kind
// and email language.
type EmailThemeCustomizationResponse struct {
	Theme  string                    `json:"theme"`
	Kind   string                    `json:"kind"`
	Lang   string                    `json:"lang"`
	Images []EmailTemplateImageField `json:"images"`
	Texts  []EmailTemplateTextField  `json:"texts"`
}

type emailImageSlotSpec struct {
	Label    string
	Relative string
	IsLogo   bool
}

var emailImageSlotSpecs = map[string]emailImageSlotSpec{
	"logo":   {Label: "Logo", IsLogo: true},
	"cover":  {Label: "Cover image", Relative: "/barebones/barebones-image.png"},
	"top":    {Label: "Top image", Relative: "/collage/collage-image-5.png"},
	"bottom": {Label: "Bottom image", Relative: "/collage/collage-image-4.png"},
	"arrow":  {Label: "Arrow icon", Relative: "/collage/collage-image-9.png"},
	"dither": {Label: "Dither image", Relative: "/dither/dither-image-1.png"},
	"hero":   {Label: "Hero image", Relative: "/tech/tech-image-5.png"},
	"detail": {Label: "Detail image", Relative: "/tech/tech-image-6.png"},
}

var emailTextLabels = map[string]string{
	i18n.MsgEmailWelcomeSubject:                   "Subject",
	i18n.MsgEmailWelcomeTopBar:                    "Top bar",
	i18n.MsgEmailWelcomeEyebrow:                   "Eyebrow",
	i18n.MsgEmailWelcomeTitle:                     "Title",
	i18n.MsgEmailWelcomeIntro:                     "Intro",
	i18n.MsgEmailWelcomeIntroSecondary:            "Intro secondary",
	i18n.MsgEmailWelcomeTagline:                   "Tagline",
	i18n.MsgEmailWelcomeGetStartedTitle:           "Get started title",
	i18n.MsgEmailWelcomeGetStartedBody:            "Get started body",
	i18n.MsgEmailWelcomeTryFirstLabel:             "Try first label",
	i18n.MsgEmailWelcomeTip1Title:                 "Tip 1 title",
	i18n.MsgEmailWelcomeTip1Body:                  "Tip 1 body",
	i18n.MsgEmailWelcomeTip1LinkLabel:             "Tip 1 link label",
	i18n.MsgEmailWelcomeTip2Title:                 "Tip 2 title",
	i18n.MsgEmailWelcomeTip2Body:                  "Tip 2 body",
	i18n.MsgEmailWelcomeTip2LinkLabel:             "Tip 2 link label",
	i18n.MsgEmailWelcomeTip3Title:                 "Tip 3 title",
	i18n.MsgEmailWelcomeTip3Body:                  "Tip 3 body",
	i18n.MsgEmailWelcomeTip3LinkLabel:             "Tip 3 link label",
	i18n.MsgEmailWelcomeTip4Title:                 "Tip 4 title",
	i18n.MsgEmailWelcomeTip4Body:                  "Tip 4 body",
	i18n.MsgEmailWelcomeTip4LinkLabel:             "Tip 4 link label",
	i18n.MsgEmailWelcomeFeaturesTitle:             "Features title",
	i18n.MsgEmailWelcomeFeature1Title:             "Feature 1 title",
	i18n.MsgEmailWelcomeFeature1Body:              "Feature 1 body",
	i18n.MsgEmailWelcomeFeature2Title:             "Feature 2 title",
	i18n.MsgEmailWelcomeFeature2Body:              "Feature 2 body",
	i18n.MsgEmailWelcomeClosingTitle:              "Closing title",
	i18n.MsgEmailWelcomeClosingBody:               "Closing body",
	i18n.MsgEmailWelcomeHelpTitle:                 "Help title",
	i18n.MsgEmailWelcomeHelpBody:                  "Help body",
	i18n.MsgEmailWelcomeHelpLinkLabel:             "Help link label",
	i18n.MsgEmailWelcomeOpenLabel:                 "Open button",
	i18n.MsgEmailWelcomeExploreLabel:              "Explore button",
	i18n.MsgEmailVerificationSubject:              "Subject",
	i18n.MsgEmailActivationHeading:                "Heading",
	i18n.MsgEmailVerificationGreeting:             "Greeting",
	i18n.MsgEmailVerificationCode:                 "Verification code message",
	i18n.MsgEmailActivationAction:                 "Action label",
	i18n.MsgEmailVerificationValidity:             "Validity",
	i18n.MsgEmailPasswordResetSubject:             "Subject",
	i18n.MsgEmailPasswordResetHeading:             "Heading",
	i18n.MsgEmailPasswordResetGreeting:            "Greeting",
	i18n.MsgEmailPasswordResetLink:                "Link text",
	i18n.MsgEmailPasswordResetAction:              "Action label",
	i18n.MsgEmailPasswordResetLinkFallback:        "Fallback link",
	i18n.MsgEmailPasswordResetValidity:            "Validity",
	i18n.MsgEmailSubscriptionConfirmationSubject:  "Subject",
	i18n.MsgEmailSubscriptionConfirmationHeading:  "Heading",
	i18n.MsgEmailSubscriptionConfirmationGreeting: "Greeting",
	i18n.MsgEmailSubscriptionConfirmationActive:   "Active subscription message",
	i18n.MsgEmailSubscriptionConfirmationDetails:  "Subscription details",
	i18n.MsgEmailSubscriptionConfirmationNote:     "Note",
	i18n.MsgEmailSubscriptionUpdateSubject:        "Subject",
	i18n.MsgEmailSubscriptionUpdateHeading:        "Heading",
	i18n.MsgEmailSubscriptionUpdateGreeting:       "Greeting",
	i18n.MsgEmailSubscriptionUpdateBody:           "Body",
	i18n.MsgEmailSubscriptionUpdateDetails:        "Subscription details",
	i18n.MsgEmailSubscriptionUpdateNote:           "Note",
	i18n.MsgEmailSubscriptionManageAction:         "Action label",
	i18n.MsgEmailSubscriptionPlanLabel:            "Plan label",
	i18n.MsgEmailSubscriptionPriceLabel:           "Price label",
	i18n.MsgEmailSubscriptionDurationLabel:        "Duration label",
	i18n.MsgEmailSubscriptionValidUntilLabel:      "Valid until label",
	i18n.MsgEmailSubscriptionNextResetLabel:       "Next reset label",
	i18n.MsgEmailSubscriptionDurationYear:         "Duration in years",
	i18n.MsgEmailSubscriptionDurationMonth:        "Duration in months",
	i18n.MsgEmailSubscriptionDurationDay:          "Duration in days",
	i18n.MsgEmailSubscriptionDurationHour:         "Duration in hours",
	i18n.MsgEmailSubscriptionDurationSeconds:      "Duration in seconds",
}

var emailTextMultiline = map[string]bool{
	i18n.MsgEmailWelcomeIntro:                    true,
	i18n.MsgEmailWelcomeIntroSecondary:           true,
	i18n.MsgEmailWelcomeGetStartedBody:           true,
	i18n.MsgEmailWelcomeTip1Body:                 true,
	i18n.MsgEmailWelcomeTip2Body:                 true,
	i18n.MsgEmailWelcomeTip3Body:                 true,
	i18n.MsgEmailWelcomeTip4Body:                 true,
	i18n.MsgEmailWelcomeFeature1Body:             true,
	i18n.MsgEmailWelcomeFeature2Body:             true,
	i18n.MsgEmailWelcomeClosingBody:              true,
	i18n.MsgEmailWelcomeHelpBody:                 true,
	i18n.MsgEmailVerificationCode:                true,
	i18n.MsgEmailPasswordResetLinkFallback:       true,
	i18n.MsgEmailSubscriptionConfirmationDetails: true,
	i18n.MsgEmailSubscriptionConfirmationNote:    true,
	i18n.MsgEmailSubscriptionUpdateBody:          true,
	i18n.MsgEmailSubscriptionUpdateDetails:       true,
	i18n.MsgEmailSubscriptionUpdateNote:          true,
}

func isTransactionalEmailKind(kind common.EmailTemplateKind) bool {
	switch kind {
	case common.EmailTemplateKindActivation, common.EmailTemplateKindPasswordReset,
		common.EmailTemplateKindSubscriptionConfirmation, common.EmailTemplateKindSubscriptionUpdate:
		return true
	default:
		return false
	}
}

func emailImageSlotKeys(theme string, kind common.EmailTemplateKind) []string {
	if !common.IsValidEmailTheme(theme) || theme == common.EmailThemePlain {
		return nil
	}
	switch theme {
	case common.EmailThemeBarebone:
		if kind == common.EmailTemplateKindWelcome {
			return []string{"logo", "cover"}
		}
		if isTransactionalEmailKind(kind) {
			return []string{"logo"}
		}
	case common.EmailThemeMatte:
		if kind == common.EmailTemplateKindWelcome {
			return []string{"top", "bottom", "arrow"}
		}
		if isTransactionalEmailKind(kind) {
			return []string{"logo"}
		}
	case common.EmailThemeProtocol:
		switch kind {
		case common.EmailTemplateKindWelcome, common.EmailTemplateKindActivation:
			return []string{"logo", "dither"}
		case common.EmailTemplateKindPasswordReset, common.EmailTemplateKindSubscriptionUpdate:
			return []string{"logo"}
		case common.EmailTemplateKindSubscriptionConfirmation:
			return []string{"logo", "dither"}
		}
	case common.EmailThemeStudio:
		if kind == common.EmailTemplateKindWelcome {
			return []string{"logo", "hero", "detail"}
		}
		if isTransactionalEmailKind(kind) {
			return []string{"logo"}
		}
	}
	return nil
}

func emailImageSlotDefault(slot, logo string) string {
	spec, ok := emailImageSlotSpecs[slot]
	if !ok {
		return ""
	}
	if spec.IsLogo {
		return logo
	}
	return common.EmailTemplateAssetURL(spec.Relative)
}

func emailSubscriptionLabelKeys() []string {
	return []string{
		i18n.MsgEmailSubscriptionPlanLabel,
		i18n.MsgEmailSubscriptionPriceLabel,
		i18n.MsgEmailSubscriptionDurationLabel,
		i18n.MsgEmailSubscriptionValidUntilLabel,
		i18n.MsgEmailSubscriptionNextResetLabel,
	}
}

func emailSubscriptionDurationKeys() []string {
	return []string{
		i18n.MsgEmailSubscriptionDurationYear,
		i18n.MsgEmailSubscriptionDurationMonth,
		i18n.MsgEmailSubscriptionDurationDay,
		i18n.MsgEmailSubscriptionDurationHour,
		i18n.MsgEmailSubscriptionDurationSeconds,
	}
}

func emailTextFieldKeys(theme string, kind common.EmailTemplateKind) []string {
	switch kind {
	case common.EmailTemplateKindWelcome:
		switch theme {
		case common.EmailThemePlain, common.EmailThemeBarebone:
			return []string{
				i18n.MsgEmailWelcomeSubject, i18n.MsgEmailWelcomeEyebrow, i18n.MsgEmailWelcomeTitle,
				i18n.MsgEmailWelcomeIntro, i18n.MsgEmailWelcomeGetStartedTitle,
				i18n.MsgEmailWelcomeTip1Body, i18n.MsgEmailWelcomeTip2Body,
				i18n.MsgEmailWelcomeTip3Body, i18n.MsgEmailWelcomeTip4Body,
				i18n.MsgEmailWelcomeFeaturesTitle,
				i18n.MsgEmailWelcomeFeature1Title, i18n.MsgEmailWelcomeFeature1Body,
				i18n.MsgEmailWelcomeFeature2Title, i18n.MsgEmailWelcomeFeature2Body,
				i18n.MsgEmailWelcomeClosingTitle, i18n.MsgEmailWelcomeClosingBody,
				i18n.MsgEmailWelcomeOpenLabel, i18n.MsgEmailWelcomeExploreLabel,
			}
		case common.EmailThemeMatte:
			return []string{
				i18n.MsgEmailWelcomeSubject, i18n.MsgEmailWelcomeTitle, i18n.MsgEmailWelcomeIntro,
				i18n.MsgEmailWelcomeIntroSecondary, i18n.MsgEmailWelcomeGetStartedTitle,
				i18n.MsgEmailWelcomeGetStartedBody, i18n.MsgEmailWelcomeTryFirstLabel,
				i18n.MsgEmailWelcomeTip1Title, i18n.MsgEmailWelcomeTip1Body,
				i18n.MsgEmailWelcomeTip2Title, i18n.MsgEmailWelcomeTip2Body,
				i18n.MsgEmailWelcomeTip3Title, i18n.MsgEmailWelcomeTip3Body,
				i18n.MsgEmailWelcomeOpenLabel,
			}
		case common.EmailThemeProtocol:
			return []string{
				i18n.MsgEmailWelcomeSubject, i18n.MsgEmailWelcomeTitle, i18n.MsgEmailWelcomeIntro,
				i18n.MsgEmailWelcomeGetStartedTitle,
				i18n.MsgEmailWelcomeTip1Title, i18n.MsgEmailWelcomeTip1Body, i18n.MsgEmailWelcomeTip1LinkLabel,
				i18n.MsgEmailWelcomeTip2Title, i18n.MsgEmailWelcomeTip2Body, i18n.MsgEmailWelcomeTip2LinkLabel,
				i18n.MsgEmailWelcomeHelpTitle, i18n.MsgEmailWelcomeHelpBody, i18n.MsgEmailWelcomeHelpLinkLabel,
			}
		case common.EmailThemeStudio:
			return []string{
				i18n.MsgEmailWelcomeSubject, i18n.MsgEmailWelcomeTopBar, i18n.MsgEmailWelcomeTitle,
				i18n.MsgEmailWelcomeOpenLabel, i18n.MsgEmailWelcomeTagline,
				i18n.MsgEmailWelcomeFeaturesTitle, i18n.MsgEmailWelcomeIntroSecondary,
				i18n.MsgEmailWelcomeFeature1Body, i18n.MsgEmailWelcomeFeature2Body,
				i18n.MsgEmailWelcomeExploreLabel,
			}
		}
	case common.EmailTemplateKindActivation:
		return []string{
			i18n.MsgEmailVerificationSubject, i18n.MsgEmailActivationHeading,
			i18n.MsgEmailVerificationGreeting, i18n.MsgEmailVerificationCode,
			i18n.MsgEmailActivationAction, i18n.MsgEmailVerificationValidity,
		}
	case common.EmailTemplateKindPasswordReset:
		return []string{
			i18n.MsgEmailPasswordResetSubject, i18n.MsgEmailPasswordResetHeading,
			i18n.MsgEmailPasswordResetGreeting, i18n.MsgEmailPasswordResetLink,
			i18n.MsgEmailPasswordResetAction, i18n.MsgEmailPasswordResetLinkFallback,
			i18n.MsgEmailPasswordResetValidity,
		}
	case common.EmailTemplateKindSubscriptionConfirmation:
		keys := []string{
			i18n.MsgEmailSubscriptionConfirmationSubject, i18n.MsgEmailSubscriptionConfirmationHeading,
			i18n.MsgEmailSubscriptionConfirmationGreeting, i18n.MsgEmailSubscriptionConfirmationActive,
			i18n.MsgEmailSubscriptionConfirmationDetails,
		}
		if theme == common.EmailThemeMatte || theme == common.EmailThemeStudio {
			keys = append(keys, emailSubscriptionLabelKeys()...)
		}
		keys = append(keys, i18n.MsgEmailSubscriptionManageAction, i18n.MsgEmailSubscriptionConfirmationNote)
		if theme == common.EmailThemeMatte || theme == common.EmailThemeProtocol {
			keys = append(keys,
				i18n.MsgEmailWelcomeGetStartedTitle,
				i18n.MsgEmailWelcomeTip1Title, i18n.MsgEmailWelcomeTip1Body, i18n.MsgEmailWelcomeTip1LinkLabel,
				i18n.MsgEmailWelcomeTip2Title, i18n.MsgEmailWelcomeTip2Body, i18n.MsgEmailWelcomeTip2LinkLabel,
				i18n.MsgEmailWelcomeHelpTitle, i18n.MsgEmailWelcomeHelpBody, i18n.MsgEmailWelcomeHelpLinkLabel,
			)
		}
		keys = append(keys, emailSubscriptionDurationKeys()...)
		return keys
	case common.EmailTemplateKindSubscriptionUpdate:
		keys := []string{
			i18n.MsgEmailSubscriptionUpdateSubject, i18n.MsgEmailSubscriptionUpdateHeading,
			i18n.MsgEmailSubscriptionUpdateGreeting, i18n.MsgEmailSubscriptionUpdateBody,
			i18n.MsgEmailSubscriptionUpdateDetails,
		}
		if theme == common.EmailThemeMatte || theme == common.EmailThemeStudio {
			keys = append(keys, emailSubscriptionLabelKeys()...)
		}
		keys = append(keys, i18n.MsgEmailSubscriptionManageAction, i18n.MsgEmailSubscriptionUpdateNote)
		keys = append(keys, emailSubscriptionDurationKeys()...)
		return keys
	}
	return nil
}

func emailTextFieldVisible(theme string, kind common.EmailTemplateKind, key string) bool {
	for _, candidate := range emailTextFieldKeys(theme, kind) {
		if candidate == key {
			return true
		}
	}
	return false
}

func emailTextSampleArgs(kind common.EmailTemplateKind) map[string]any {
	switch kind {
	case common.EmailTemplateKindWelcome:
		return map[string]any{"SystemName": "New API"}
	case common.EmailTemplateKindActivation:
		return map[string]any{"SystemName": "New API", "Code": "123456", "Minutes": 10}
	case common.EmailTemplateKindPasswordReset:
		return map[string]any{"SystemName": "New API", "Link": "https://example.com/reset-password", "Minutes": 10}
	case common.EmailTemplateKindSubscriptionConfirmation, common.EmailTemplateKindSubscriptionUpdate:
		return map[string]any{
			"SystemName": "New API", "Plan": "Pro", "Price": "$29.00",
			"Duration": "1 month(s)", "ValidUntil": "2026-01-01", "Count": 1,
		}
	default:
		return map[string]any{"SystemName": "New API"}
	}
}

func validateEmailCustomizationSelector(theme string, kind common.EmailTemplateKind, lang string) (string, error) {
	if !common.IsValidEmailTheme(theme) {
		return "", common.NewMessage("Unsupported email theme")
	}
	if !common.IsPreviewEmailTemplateKind(kind) {
		return "", common.NewMessage("Unsupported email template")
	}
	normalized, ok := common.ParseEmailLanguage(lang)
	if !ok {
		return "", common.NewMessage("Unsupported email language")
	}
	return normalized, nil
}

func emailCustomizationEntry(store *common.EmailTemplateCustomizationStore, theme string, kind common.EmailTemplateKind) common.EmailTemplateCustomization {
	if store.Themes == nil {
		store.Themes = make(map[string]map[string]common.EmailTemplateCustomization)
	}
	kinds := store.Themes[theme]
	if kinds == nil {
		kinds = make(map[string]common.EmailTemplateCustomization)
		store.Themes[theme] = kinds
	}
	return kinds[string(kind)]
}

func setEmailCustomizationEntry(store *common.EmailTemplateCustomizationStore, theme string, kind common.EmailTemplateKind, entry common.EmailTemplateCustomization) {
	if len(entry.Images) == 0 {
		entry.Images = nil
	}
	if len(entry.Text) == 0 {
		entry.Text = nil
	}
	if len(entry.Images) == 0 && len(entry.Text) == 0 {
		if kinds := store.Themes[theme]; kinds != nil {
			delete(kinds, string(kind))
			if len(kinds) == 0 {
				delete(store.Themes, theme)
			}
		}
		return
	}
	if store.Themes == nil {
		store.Themes = make(map[string]map[string]common.EmailTemplateCustomization)
	}
	if store.Themes[theme] == nil {
		store.Themes[theme] = make(map[string]common.EmailTemplateCustomization)
	}
	store.Themes[theme][string(kind)] = entry
}

func buildEmailThemeCustomizationResponse(theme string, kind common.EmailTemplateKind, lang, logo string, store *common.EmailTemplateCustomizationStore) EmailThemeCustomizationResponse {
	entry := emailCustomizationEntry(store, theme, kind)
	images := make([]EmailTemplateImageField, 0, len(emailImageSlotKeys(theme, kind)))
	for _, slot := range emailImageSlotKeys(theme, kind) {
		spec := emailImageSlotSpecs[slot]
		def := emailImageSlotDefault(slot, logo)
		value, overridden := def, false
		if raw, ok := entry.Images[slot]; ok {
			value, overridden = raw, true
		}
		images = append(images, EmailTemplateImageField{
			Key: slot, Label: spec.Label, Value: value, Default: def, Overridden: overridden,
		})
	}
	texts := make([]EmailTemplateTextField, 0, len(emailTextFieldKeys(theme, kind)))
	langOverrides := entry.Text[lang]
	for _, key := range emailTextFieldKeys(theme, kind) {
		def, ok := i18n.Raw(lang, key)
		if !ok {
			def, _ = i18n.Raw(i18n.LangEn, key)
		}
		value, overridden := def, false
		if raw, ok := langOverrides[key]; ok {
			value, overridden = raw, true
		}
		texts = append(texts, EmailTemplateTextField{
			Key: key, Label: emailTextLabels[key], Value: value, Default: def,
			Overridden: overridden, Multiline: emailTextMultiline[key],
		})
	}
	return EmailThemeCustomizationResponse{
		Theme: theme, Kind: string(kind), Lang: lang, Images: images, Texts: texts,
	}
}

// BuildEmailThemeCustomizationResponse returns the GET payload for one theme,
// template kind and email language.
func BuildEmailThemeCustomizationResponse(theme string, kind common.EmailTemplateKind, lang, logo string) (EmailThemeCustomizationResponse, error) {
	_ = i18n.Init()
	normalizedLang, err := validateEmailCustomizationSelector(theme, kind, lang)
	if err != nil {
		return EmailThemeCustomizationResponse{}, err
	}
	store, err := common.LoadEmailTemplateCustomizations()
	if err != nil {
		return EmailThemeCustomizationResponse{}, common.NewMessage("Invalid email template customization")
	}
	return buildEmailThemeCustomizationResponse(theme, kind, normalizedLang, logo, store), nil
}

var emailCustomizationMu sync.Mutex

// UpdateEmailThemeCustomization merges image/text overrides under one lock,
// removes entries equal to their defaults, persists the option and returns
// the refreshed GET payload. A nil map leaves existing overrides untouched.
func UpdateEmailThemeCustomization(theme string, kind common.EmailTemplateKind, lang string, images map[string]string, texts map[string]string, logo string) (EmailThemeCustomizationResponse, error) {
	_ = i18n.Init()
	normalizedLang, err := validateEmailCustomizationSelector(theme, kind, lang)
	if err != nil {
		return EmailThemeCustomizationResponse{}, err
	}
	emailCustomizationMu.Lock()
	defer emailCustomizationMu.Unlock()
	store, err := common.LoadEmailTemplateCustomizations()
	if err != nil {
		return EmailThemeCustomizationResponse{}, common.NewMessage("Invalid email template customization")
	}
	entry := emailCustomizationEntry(store, theme, kind)

	if images != nil {
		slots := emailImageSlotKeys(theme, kind)
		validSlots := make(map[string]struct{}, len(slots))
		for _, slot := range slots {
			validSlots[slot] = struct{}{}
		}
		keys := make([]string, 0, len(images))
		for key := range images {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if _, ok := validSlots[key]; !ok {
				return EmailThemeCustomizationResponse{}, common.NewMessage("Invalid email template customization")
			}
			value := strings.TrimSpace(images[key])
			def := strings.TrimSpace(emailImageSlotDefault(key, logo))
			if value == "" || value == def {
				if entry.Images != nil {
					delete(entry.Images, key)
				}
				continue
			}
			if !common.IsValidEmailTemplateImageURL(value) {
				return EmailThemeCustomizationResponse{}, common.NewMessage("Image URL must use http:// or https://")
			}
			if entry.Images == nil {
				entry.Images = make(map[string]string)
			}
			entry.Images[key] = value
		}
	}

	if texts != nil {
		keys := make([]string, 0, len(texts))
		for key := range texts {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if !emailTextFieldVisible(theme, kind, key) {
				return EmailThemeCustomizationResponse{}, common.NewMessage("Invalid email template customization")
			}
			def, ok := i18n.Raw(normalizedLang, key)
			if !ok {
				def, _ = i18n.Raw(i18n.LangEn, key)
			}
			value := texts[key]
			if value == def {
				if langText := entry.Text[normalizedLang]; langText != nil {
					delete(langText, key)
					if len(langText) == 0 {
						delete(entry.Text, normalizedLang)
					}
				}
				continue
			}
			if _, err := common.RenderEmailTextTemplate(value, emailTextSampleArgs(kind)); err != nil {
				return EmailThemeCustomizationResponse{}, common.NewMessage("Invalid email template text")
			}
			if entry.Text == nil {
				entry.Text = make(map[string]map[string]string)
			}
			if entry.Text[normalizedLang] == nil {
				entry.Text[normalizedLang] = make(map[string]string)
			}
			entry.Text[normalizedLang][key] = value
		}
	}

	setEmailCustomizationEntry(store, theme, kind, entry)
	encoded, err := common.EncodeEmailTemplateCustomizations(store)
	if err != nil {
		return EmailThemeCustomizationResponse{}, common.NewMessage("Invalid email template customization")
	}
	if err := model.UpdateOption(common.EmailTemplateCustomizationsOptionKey, encoded); err != nil {
		return EmailThemeCustomizationResponse{}, err
	}
	return buildEmailThemeCustomizationResponse(theme, kind, normalizedLang, logo, store), nil
}
