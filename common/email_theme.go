package common

import (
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
)

var emailThemeIDs = []string{
	EmailThemePlain,
	EmailThemeBarebone,
	EmailThemeMatte,
	EmailThemeProtocol,
	EmailThemeStudio,
}

// IsValidEmailTheme reports whether theme is one of the supported EmailTheme
// option values. Preview requests reject anything else.
func IsValidEmailTheme(theme string) bool {
	return slices.Contains(emailThemeIDs, theme)
}

// ResolveEmailTheme returns the stored theme when it is supported, otherwise
// plain. Delivery uses this so an old or unknown persisted value still sends.
func ResolveEmailTheme(theme string) string {
	if IsValidEmailTheme(theme) {
		return theme
	}
	return DefaultEmailTheme
}

// RenderEmail renders an outbound email using the selected theme. Plain sends
// the HTML content converted to text; themed values wrap it in a full HTML
// shell. The returned format is "text" or "html".
func RenderEmail(theme, subject, content, systemName, logo string) (format string, body string) {
	if ResolveEmailTheme(theme) == EmailThemePlain {
		return "text", emailHTMLToPlainText(content)
	}
	return "html", renderThemedEmailHTML(theme, subject, content, systemName, logo)
}

func renderThemedEmailHTML(theme, subject, content, systemName, logo string) string {
	escapedSubject := html.EscapeString(subject)
	escapedName := html.EscapeString(systemName)
	switch ResolveEmailTheme(theme) {
	case EmailThemeBarebone:
		return renderBareboneEmail(escapedSubject, content, escapedName, logo)
	case EmailThemeMatte:
		return renderMatteEmail(escapedSubject, content, escapedName, logo)
	case EmailThemeProtocol:
		return renderProtocolEmail(escapedSubject, content, escapedName, logo)
	case EmailThemeStudio:
		return renderStudioEmail(escapedSubject, content, escapedName, logo)
	default:
		return renderBareboneEmail(escapedSubject, content, escapedName, logo)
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

// emailLogoImage renders a logo only for an http/https URL. alt must already be
// HTML-escaped.
func emailLogoImage(logo, alt, style string) string {
	logoURL := sanitizedEmailLogoURL(logo)
	if logoURL == "" {
		return ""
	}
	return `<img src="` + html.EscapeString(logoURL) + `" alt="` + alt + `" style="` + style + `">`
}

// emailBrandMark shows the logo when it is a valid http/https URL, otherwise
// the brand name. systemName must already be HTML-escaped.
func emailBrandMark(logo, systemName, logoStyle, nameStyle string) string {
	if image := emailLogoImage(logo, systemName, logoStyle); image != "" {
		return image
	}
	return `<span style="` + nameStyle + `">` + systemName + `</span>`
}

// Barebone is the minimal white layout: a white shell on a #F3F4F6 page, a
// white header, a rounded #F3F4F6 content panel and a white footer.
func renderBareboneEmail(subject, content, systemName, logo string) string {
	header := emailBrandMark(
		logo,
		systemName,
		"display:block;max-width:160px;height:auto;border:0;outline:none;text-decoration:none;",
		"font-size:20px;font-weight:bold;color:#14171E;text-decoration:none;",
	)
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="X-UA-Compatible" content="IE=edge">
<title>`)
	b.WriteString(subject)
	b.WriteString(`</title>
<style>a,a:link,a:visited{color:#14171E;text-decoration:underline;}</style>
</head>
<body style="margin:0;padding:0;background-color:#F3F4F6;color:#14171E;font-family:Arial,Helvetica,sans-serif;">
<div style="display:none;max-height:0;overflow:hidden;opacity:0;">`)
	b.WriteString(subject)
	b.WriteString(`</div>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#F3F4F6;">
<tr>
<td align="center" style="padding:32px 16px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:640px;background-color:#FFFFFF;border-radius:8px;">
<tr>
<td style="padding:32px 40px;background-color:#FFFFFF;border-bottom:1px solid #F3F4F6;">
`)
	b.WriteString(header)
	b.WriteString(`
</td>
</tr>
<tr>
<td style="padding:24px;background-color:#FFFFFF;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#F3F4F6;border-radius:8px;">
<tr>
<td style="padding:36px 40px;font-size:15px;line-height:26px;color:#43454B;">
`)
	b.WriteString(content)
	b.WriteString(`
</td>
</tr>
</table>
</td>
</tr>
<tr>
<td style="padding:24px 40px;background-color:#FFFFFF;font-size:13px;line-height:20px;color:#43454B;border-radius:0 0 8px 8px;">
&copy; `)
	b.WriteString(systemName)
	b.WriteString(`
</td>
</tr>
</table>
</td>
</tr>
</table>
</body>
</html>`)
	return b.String()
}

// Matte is a quiet light canvas with a white card, a soft green rule and green
// typography.
func renderMatteEmail(subject, content, systemName, logo string) string {
	header := emailBrandMark(
		logo,
		systemName,
		"display:block;max-width:160px;height:auto;border:0;outline:none;text-decoration:none;margin:0 0 20px 0;",
		"font-size:13px;font-weight:bold;letter-spacing:1.5px;text-transform:uppercase;color:#194A07;",
	)
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="X-UA-Compatible" content="IE=edge">
<title>`)
	b.WriteString(subject)
	b.WriteString(`</title>
<style>a,a:link,a:visited{color:#103B05;text-decoration:underline;font-weight:600;}</style>
</head>
<body style="margin:0;padding:0;background-color:#FBFCFB;color:#194A07;font-family:Arial,Helvetica,sans-serif;">
<div style="display:none;max-height:0;overflow:hidden;opacity:0;">`)
	b.WriteString(subject)
	b.WriteString(`</div>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#FBFCFB;">
<tr>
<td align="center" style="padding:48px 20px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:600px;background-color:#FFFFFF;border:1px solid #D8E1D4;border-radius:8px;">
<tr>
<td style="padding:36px 40px 0 40px;background-color:#FFFFFF;">
`)
	b.WriteString(header)
	b.WriteString(`</td>
</tr>
<tr>
<td style="padding:0 40px 8px 40px;background-color:#FFFFFF;font-size:26px;line-height:34px;font-weight:bold;color:#103B05;">
`)
	b.WriteString(subject)
	b.WriteString(`</td>
</tr>
<tr>
<td style="padding:0 40px 32px 40px;background-color:#FFFFFF;">
<div style="height:1px;background-color:#D8E1D4;font-size:0;line-height:0;">&nbsp;</div>
</td>
</tr>
<tr>
<td style="padding:24px 40px 36px 40px;background-color:#FFFFFF;font-size:15px;line-height:26px;color:#194A07;">
`)
	b.WriteString(content)
	b.WriteString(`</td>
</tr>
<tr>
<td style="padding:22px 40px;background-color:#FFFFFF;border-top:1px solid #D8E1D4;border-radius:0 0 8px 8px;font-size:13px;line-height:20px;color:#869C7F;">
&copy; `)
	b.WriteString(systemName)
	b.WriteString(`</td>
</tr>
</table>
</td>
</tr>
</table>
</body>
</html>`)
	return b.String()
}

// Protocol is the dark technical layout: an almost-black canvas and container,
// uppercase letterspaced accents, muted rules and high-contrast type.
func renderProtocolEmail(subject, content, systemName, logo string) string {
	header := emailBrandMark(
		logo,
		systemName,
		"display:block;max-width:160px;height:auto;border:0;outline:none;text-decoration:none;margin:0 0 20px 0;",
		"font-size:12px;font-weight:bold;letter-spacing:2px;text-transform:uppercase;color:#FFFFFF;",
	)
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="X-UA-Compatible" content="IE=edge">
<title>`)
	b.WriteString(subject)
	b.WriteString(`</title>
<style>a,a:link,a:visited{color:#FFFFFF;text-decoration:underline;}</style>
</head>
<body style="margin:0;padding:0;background-color:#212121;color:#C4C4C4;font-family:Arial,Helvetica,sans-serif;">
<div style="display:none;max-height:0;overflow:hidden;opacity:0;">`)
	b.WriteString(subject)
	b.WriteString(`</div>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#212121;">
<tr>
<td align="center" style="padding:40px 16px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:640px;background-color:#131313;border:1px solid #2B2B2B;">
<tr>
<td style="padding:36px 40px 28px 40px;background-color:#131313;">
`)
	b.WriteString(header)
	b.WriteString(`</td>
</tr>
<tr>
<td style="padding:0 40px 28px 40px;background-color:#131313;font-size:24px;line-height:32px;font-weight:bold;letter-spacing:1.5px;text-transform:uppercase;color:#FFFFFF;">
`)
	b.WriteString(subject)
	b.WriteString(`</td>
</tr>
<tr>
<td style="padding:0 40px;background-color:#131313;font-size:0;line-height:0;">
<div style="height:1px;background-color:#2B2B2B;">&nbsp;</div>
</td>
</tr>
<tr>
<td style="padding:32px 40px 36px 40px;background-color:#131313;font-size:14px;line-height:25px;color:#C4C4C4;">
`)
	b.WriteString(content)
	b.WriteString(`</td>
</tr>
<tr>
<td style="padding:0 40px;background-color:#131313;font-size:0;line-height:0;">
<div style="height:1px;background-color:#2B2B2B;">&nbsp;</div>
</td>
</tr>
<tr>
<td style="padding:22px 40px;background-color:#131313;font-size:11px;line-height:18px;letter-spacing:1.5px;text-transform:uppercase;color:#818181;">
&copy; `)
	b.WriteString(systemName)
	b.WriteString(`</td>
</tr>
</table>
</td>
</tr>
</table>
</body>
</html>`)
	return b.String()
}

// Studio is a soft gray-blue editorial layout: a #DCE1E4 canvas, a centered
// #F6F6F6 card with a white content block and neutral sans typography.
func renderStudioEmail(subject, content, systemName, logo string) string {
	header := emailLogoImage(
		logo,
		systemName,
		"display:block;max-width:160px;height:auto;border:0;outline:none;text-decoration:none;margin:0 0 18px 0;",
	) + `<div style="font-size:12px;font-weight:bold;letter-spacing:2px;text-transform:uppercase;color:#726A6A;">` + systemName + `</div>`
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="X-UA-Compatible" content="IE=edge">
<title>`)
	b.WriteString(subject)
	b.WriteString(`</title>
<style>a,a:link,a:visited{color:#332C2C;text-decoration:underline;}</style>
</head>
<body style="margin:0;padding:0;background-color:#DCE1E4;color:#332C2C;font-family:Inter,Geist,Arial,Helvetica,sans-serif;">
<div style="display:none;max-height:0;overflow:hidden;opacity:0;">`)
	b.WriteString(subject)
	b.WriteString(`</div>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#DCE1E4;">
<tr>
<td align="center" style="padding:48px 20px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:640px;background-color:#F6F6F6;border-radius:16px;">
<tr>
<td style="padding:36px 36px 0 36px;background-color:#F6F6F6;">
`)
	b.WriteString(header)
	b.WriteString(`</td>
</tr>
<tr>
<td style="padding:0 36px 24px 36px;background-color:#F6F6F6;font-size:28px;line-height:36px;font-weight:600;letter-spacing:-0.4px;color:#332C2C;">
`)
	b.WriteString(subject)
	b.WriteString(`</td>
</tr>
<tr>
<td style="padding:0 24px 24px 24px;background-color:#F6F6F6;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#FFFFFF;border-radius:8px;">
<tr>
<td style="padding:32px 32px 36px 32px;background-color:#FFFFFF;font-size:16px;line-height:28px;color:#332C2C;">
`)
	b.WriteString(content)
	b.WriteString(`
</td>
</tr>
</table>
</td>
</tr>
<tr>
<td style="padding:0 36px 28px 36px;background-color:#F6F6F6;font-size:12px;line-height:18px;letter-spacing:0.6px;color:#A2A9AA;">
&copy; `)
	b.WriteString(systemName)
	b.WriteString(`</td>
</tr>
</table>
</td>
</tr>
</table>
</body>
</html>`)
	return b.String()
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
			switch tag {
			case "script", "style":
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
			case "a":
				href := ""
				for _, attr := range node.Attr {
					if strings.EqualFold(attr.Key, "href") {
						href = strings.TrimSpace(attr.Val)
						break
					}
				}
				labelStart := len(out)
				for child := node.FirstChild; child != nil; child = child.NextSibling {
					walk(child)
				}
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
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	for _, node := range nodes {
		walk(node)
	}
	return strings.TrimSpace(string(out))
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
