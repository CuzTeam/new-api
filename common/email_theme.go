package common

import (
	"fmt"
	"html"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"
)

const (
	EmailThemePlain    = "plain"
	EmailThemeBarebone = "barebone"
	EmailThemeMatte    = "matte"
	EmailThemeProtocol = "protocol"
	EmailThemeStudio   = "studio"

	DefaultEmailTheme = EmailThemePlain

	// emailAssetBaseURL is the original static asset root used by the
	// react.email template gallery. These assets are referenced directly by
	// the Welcome and Activation emails so the templates keep their original
	// decorative artwork.
	emailAssetBaseURL = "https://demo.react.email/static"
)

var emailThemeIDs = []string{
	EmailThemePlain,
	EmailThemeBarebone,
	EmailThemeMatte,
	EmailThemeProtocol,
	EmailThemeStudio,
}

// IsValidEmailTheme reports whether theme is a supported EmailTheme option.
func IsValidEmailTheme(theme string) bool {
	return slices.Contains(emailThemeIDs, theme)
}

// ResolveEmailTheme returns the stored theme when supported, otherwise plain.
func ResolveEmailTheme(theme string) string {
	if IsValidEmailTheme(theme) {
		return theme
	}
	return DefaultEmailTheme
}

// RenderEmail renders an email using the selected theme and template kind.
// Plain returns the plain-text form of the rendered template.
func RenderEmail(theme string, data EmailTemplateData) (format string, body string) {
	if strings.TrimSpace(data.Subject) == "" {
		data.Subject = data.Heading
	}
	if strings.TrimSpace(data.Heading) == "" {
		data.Heading = data.Subject
	}
	switch ResolveEmailTheme(theme) {
	case EmailThemeBarebone:
		return "html", renderBareboneEmail(data)
	case EmailThemeMatte:
		return "html", renderMatteEmail(data)
	case EmailThemeProtocol:
		return "html", renderProtocolEmail(data)
	case EmailThemeStudio:
		return "html", renderStudioEmail(data)
	default:
		return "text", emailHTMLToPlainText(renderBareboneEmail(data))
	}
}

func sanitizedEmailLogoURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return ""
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ""
	}
	return parsed.String()
}

func emailLogoImage(logo, alt, style string) string {
	logoURL := sanitizedEmailLogoURL(logo)
	if logoURL == "" {
		return ""
	}
	return `<img src="` + html.EscapeString(logoURL) + `" alt="` + html.EscapeString(alt) + `" style="` + style + `">`
}

func emailInitialMark(name string, size int, background, color, radius, border string) string {
	initial := "•"
	trimmed := strings.TrimSpace(name)
	if trimmed != "" {
		if r, _ := utf8.DecodeRuneInString(trimmed); r != utf8.RuneError {
			initial = strings.ToUpper(string(r))
		}
	}
	fontSize := max(12, size/2)
	return fmt.Sprintf(
		`<span style="display:inline-block;width:%dpx;height:%dpx;line-height:%dpx;text-align:center;vertical-align:middle;background-color:%s;color:%s;border-radius:%s;border:%s;font-family:Arial,Helvetica,sans-serif;font-size:%dpx;font-weight:700;text-decoration:none;">%s</span>`,
		size, size, size, background, color, radius, border, fontSize, html.EscapeString(initial),
	)
}

func emailBrandIcon(logo, systemName string, size int, imageStyle, background, color, radius, border string) string {
	if image := emailLogoImage(logo, systemName, imageStyle); image != "" {
		return image
	}
	return emailInitialMark(systemName, size, background, color, radius, border)
}

func emailBrandLockup(logo, systemName string, size int, imageStyle, textStyle, background, color, radius, border string) string {
	if image := emailLogoImage(logo, systemName, imageStyle); image != "" {
		return image
	}
	return emailInitialMark(systemName, size, background, color, radius, border) +
		`<span style="` + textStyle + `">` + html.EscapeString(systemName) + `</span>`
}

func emailHref(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	switch strings.ToLower(parsed.Scheme) {
	case "":
		if parsed.Host != "" {
			return ""
		}
	case "http", "https", "mailto":
	default:
		return ""
	}
	return html.EscapeString(raw)
}

// emailActionBlock renders the primary CTA when both copy and a safe target
// are present. The per-theme CSS styles .email-action a.
func emailActionBlock(label, target, style string) string {
	href := emailHref(target)
	label = strings.TrimSpace(label)
	if href == "" || label == "" {
		return ""
	}
	if style == "" {
		style = "margin:28px 0 0 0;"
	}
	return `<p class="email-action" style="` + style + `"><a class="email-action-link" href="` + href + `">` + html.EscapeString(label) + `</a></p>`
}

func emailTextLink(label, target, style string) string {
	href := emailHref(target)
	label = strings.TrimSpace(label)
	if href == "" || label == "" {
		return ""
	}
	return `<a href="` + href + `" style="` + style + `">` + html.EscapeString(label) + `</a>`
}

func emailNotesBlock(data EmailTemplateData, style string) string {
	if strings.TrimSpace(data.NoteHTML) == "" {
		return ""
	}
	if style == "" {
		style = "margin:32px 0 0 0;"
	}
	return `<div class="email-notes" style="` + style + `">` + data.NoteHTML + `</div>`
}

func emailBodyBlock(data EmailTemplateData, style string) string {
	if strings.TrimSpace(data.BodyHTML) == "" {
		return ""
	}
	return `<div class="email-body" style="` + style + `">` + data.BodyHTML + `</div>`
}

func emailFooterContent(data EmailTemplateData) string {
	if strings.TrimSpace(data.FooterHTML) != "" {
		return data.FooterHTML
	}
	return "&copy; " + html.EscapeString(data.SystemName)
}

func emailDocumentHead(subject, css string) string {
	return `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="X-UA-Compatible" content="IE=edge">
<title>` + html.EscapeString(subject) + `</title>
<style>` + css + `</style>
</head>`
}

func emailPreviewText(subject string) string {
	return `<div class="email-preheader" style="display:none;max-height:0;overflow:hidden;opacity:0;mso-hide:all;">` + html.EscapeString(subject) + `</div>`
}

func emailCopyItem(items []EmailCopyItem, index int) EmailCopyItem {
	if index < 0 || index >= len(items) {
		return EmailCopyItem{}
	}
	return items[index]
}

// EmailTemplateAssetURL resolves a decorative template asset path against the
// react.email gallery static root.
func EmailTemplateAssetURL(relative string) string {
	return emailAssetBaseURL + relative
}

func emailHTMLToPlainText(content string) string {
	nodes, err := xhtml.ParseFragment(strings.NewReader(content), nil)
	if err != nil {
		return ""
	}
	out := make([]byte, 0, len(content))
	var walk func(*xhtml.Node)
	walk = func(node *xhtml.Node) {
		switch node.Type {
		case xhtml.TextNode:
			out = writePlainText(out, node.Data)
		case xhtml.ElementNode:
			tag := strings.ToLower(node.Data)
			if hasHTMLClass(node, "email-preheader") {
				return
			}
			switch tag {
			case "script", "style", "title":
				return
			case "br":
				out = ensurePlainNewlines(out, 1)
				return
			case "p", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote":
				out = ensurePlainNewlines(out, 1)
				for child := node.FirstChild; child != nil; child = child.NextSibling {
					walk(child)
				}
				out = ensurePlainNewlines(out, 2)
				return
			case "div", "li", "tr", "table", "hr":
				out = ensurePlainNewlines(out, 1)
				for child := node.FirstChild; child != nil; child = child.NextSibling {
					walk(child)
				}
				out = ensurePlainNewlines(out, 1)
				return
			case "td", "th":
				walkChildren(node, walk)
				if node.NextSibling != nil {
					out = writePlainText(out, " ")
				}
				return
			case "a":
				href := ""
				for _, attr := range node.Attr {
					if strings.EqualFold(attr.Key, "href") {
						href = strings.TrimSpace(attr.Val)
						break
					}
				}
				labelStart := len(out)
				walkChildren(node, walk)
				if href != "" {
					label := strings.TrimSpace(string(out[min(labelStart, len(out)):]))
					if label == "" {
						out = writePlainText(out, href)
					} else if !strings.Contains(label, href) {
						out = writePlainText(out, " ("+href+")")
					}
				}
				return
			}
		}
		walkChildren(node, walk)
	}
	for _, node := range nodes {
		walk(node)
	}
	return strings.TrimSpace(string(out))
}

func walkChildren(node *xhtml.Node, walk func(*xhtml.Node)) {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		walk(child)
	}
}

func hasHTMLClass(node *xhtml.Node, class string) bool {
	for _, attr := range node.Attr {
		if !strings.EqualFold(attr.Key, "class") {
			continue
		}
		for token := range strings.FieldsSeq(attr.Val) {
			if token == class {
				return true
			}
		}
	}
	return false
}

func writePlainText(out []byte, text string) []byte {
	for _, r := range text {
		if unicode.IsSpace(r) {
			if len(out) > 0 {
				last := out[len(out)-1]
				if last != ' ' && last != '\n' {
					out = append(out, ' ')
				}
			}
			continue
		}
		out = utf8.AppendRune(out, r)
	}
	return out
}

func ensurePlainNewlines(out []byte, count int) []byte {
	for len(out) > 0 && out[len(out)-1] == ' ' {
		out = out[:len(out)-1]
	}
	if len(out) == 0 {
		return out
	}
	trailing := 0
	for i := len(out) - 1; i >= 0 && out[i] == '\n'; i-- {
		trailing++
	}
	for trailing < count {
		out = append(out, '\n')
		trailing++
	}
	return out
}
