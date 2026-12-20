package common

import (
	"html"
	"net/url"
	"strings"
	"text/template"
)

const EmailTemplateCustomizationsOptionKey = "EmailTemplateCustomizations"

// EmailTemplateCustomization holds saved overrides for one theme+kind. Images
// are shared by every email language; Text is keyed by language then message
// key.
type EmailTemplateCustomization struct {
	Images map[string]string            `json:"images,omitempty"`
	Text   map[string]map[string]string `json:"text,omitempty"`
}

// EmailTemplateCustomizationStore is the JSON value stored in the
// EmailTemplateCustomizations option.
type EmailTemplateCustomizationStore struct {
	Themes map[string]map[string]EmailTemplateCustomization `json:"themes,omitempty"`
}

// ParseEmailLanguage resolves an email language parameter. An empty value
// defaults to English; only the three supported email languages are accepted.
func ParseEmailLanguage(raw string) (string, bool) {
	trimmed := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(raw), "_", "-"))
	if trimmed == "" {
		return "en", true
	}
	switch {
	case strings.HasPrefix(trimmed, "en"):
		return "en", true
	case strings.HasPrefix(trimmed, "zh-tw"), strings.HasPrefix(trimmed, "zh-hant"),
		strings.HasPrefix(trimmed, "zh-hk"), strings.HasPrefix(trimmed, "zh-mo"):
		return "zh-TW", true
	case trimmed == "zh", strings.HasPrefix(trimmed, "zh-cn"), strings.HasPrefix(trimmed, "zh-hans"):
		return "zh-CN", true
	default:
		return "", false
	}
}

// RenderEmailTextTemplate executes a text/template with strict missing-key
// handling so an invalid admin override can be rejected or fall back safely.
func RenderEmailTextTemplate(raw string, args map[string]any) (string, error) {
	tmpl, err := template.New("email-text").Option("missingkey=error").Parse(raw)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if err := tmpl.Execute(&b, args); err != nil {
		return "", err
	}
	return b.String(), nil
}

func validEmailImageURL(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" {
		return "", false
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", false
	}
	return parsed.String(), true
}

// IsValidEmailTemplateImageURL reports whether raw is an absolute http(s) URL.
func IsValidEmailTemplateImageURL(raw string) bool {
	_, ok := validEmailImageURL(raw)
	return ok
}

// ParseEmailTemplateCustomizations parses the stored JSON option. An empty
// value is the empty store.
func ParseEmailTemplateCustomizations(raw string) (*EmailTemplateCustomizationStore, error) {
	store := &EmailTemplateCustomizationStore{Themes: make(map[string]map[string]EmailTemplateCustomization)}
	if strings.TrimSpace(raw) == "" {
		return store, nil
	}
	if err := UnmarshalJsonStr(raw, store); err != nil {
		return nil, err
	}
	if store.Themes == nil {
		store.Themes = make(map[string]map[string]EmailTemplateCustomization)
	}
	return store, nil
}

// EncodeEmailTemplateCustomizations serializes only real overrides. When no
// overrides remain it returns the empty option value.
func EncodeEmailTemplateCustomizations(store *EmailTemplateCustomizationStore) (string, error) {
	pruned := &EmailTemplateCustomizationStore{Themes: make(map[string]map[string]EmailTemplateCustomization)}
	if store != nil {
		for theme, kinds := range store.Themes {
			prunedKinds := make(map[string]EmailTemplateCustomization)
			for kind, customization := range kinds {
				entry := EmailTemplateCustomization{}
				if len(customization.Images) > 0 {
					entry.Images = make(map[string]string, len(customization.Images))
					for slot, value := range customization.Images {
						if strings.TrimSpace(value) != "" {
							entry.Images[slot] = value
						}
					}
				}
				if len(customization.Text) > 0 {
					entry.Text = make(map[string]map[string]string, len(customization.Text))
					for lang, values := range customization.Text {
						if len(values) == 0 {
							continue
						}
						copied := make(map[string]string, len(values))
						for key, value := range values {
							copied[key] = value
						}
						entry.Text[lang] = copied
					}
				}
				if len(entry.Images) > 0 || len(entry.Text) > 0 {
					prunedKinds[kind] = entry
				}
			}
			if len(prunedKinds) > 0 {
				pruned.Themes[theme] = prunedKinds
			}
		}
	}
	if len(pruned.Themes) == 0 {
		return "", nil
	}
	encoded, err := Marshal(pruned)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

// LoadEmailTemplateCustomizations reads and parses the live option value.
func LoadEmailTemplateCustomizations() (*EmailTemplateCustomizationStore, error) {
	OptionMapRWMutex.RLock()
	raw := OptionMap[EmailTemplateCustomizationsOptionKey]
	OptionMapRWMutex.RUnlock()
	return ParseEmailTemplateCustomizations(raw)
}

// LoadEmailTemplateCustomization returns the saved entry for one theme+kind.
func LoadEmailTemplateCustomization(theme string, kind EmailTemplateKind) (EmailTemplateCustomization, error) {
	store, err := LoadEmailTemplateCustomizations()
	if err != nil {
		return EmailTemplateCustomization{}, err
	}
	if store.Themes == nil {
		return EmailTemplateCustomization{}, nil
	}
	kinds := store.Themes[theme]
	if kinds == nil {
		return EmailTemplateCustomization{}, nil
	}
	return kinds[string(kind)], nil
}

// ApplyEmailTemplateImageOverrides applies saved image overrides to a render
// payload. A valid logo override replaces the system logo; decorative slots
// are copied into data.Images. Invalid stored URLs are ignored so the
// renderer falls back to its built-in asset.
func ApplyEmailTemplateImageOverrides(theme string, data *EmailTemplateData) {
	if data == nil {
		return
	}
	customization, err := LoadEmailTemplateCustomization(ResolveEmailTheme(theme), data.Kind)
	if err != nil || len(customization.Images) == 0 {
		return
	}
	if raw, ok := customization.Images["logo"]; ok {
		if sanitized, ok := validEmailImageURL(raw); ok {
			data.LogoURL = sanitized
		}
	}
	for slot, raw := range customization.Images {
		if slot == "logo" {
			continue
		}
		sanitized, ok := validEmailImageURL(raw)
		if !ok {
			continue
		}
		if data.Images == nil {
			data.Images = make(map[string]string)
		}
		data.Images[slot] = sanitized
	}
}

// emailTemplateImage returns an HTML-escaped image URL for a decorative slot,
// preferring a valid override and falling back to the built-in static asset.
func emailTemplateImage(data EmailTemplateData, slot, fallbackRelative string) string {
	if raw, ok := data.Images[slot]; ok {
		if sanitized, valid := validEmailImageURL(raw); valid {
			return html.EscapeString(sanitized)
		}
	}
	return html.EscapeString(EmailTemplateAssetURL(fallbackRelative))
}
