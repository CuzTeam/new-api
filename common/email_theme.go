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
	switch ResolveEmailTheme(theme) {
	case EmailThemeBarebone:
		return renderBareboneEmail(escapedSubject, content, systemName, logo)
	case EmailThemeMatte:
		return renderMatteEmail(escapedSubject, content, systemName, logo)
	case EmailThemeProtocol:
		return renderProtocolEmail(escapedSubject, content, systemName, logo)
	case EmailThemeStudio:
		return renderStudioEmail(escapedSubject, content, systemName, logo)
	default:
		return renderBareboneEmail(escapedSubject, content, systemName, logo)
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

func emailDocumentHead(subject, css string) string {
	return `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="X-UA-Compatible" content="IE=edge">
<title>` + subject + `</title>
<style>` + css + `</style>
</head>`
}

func emailPreviewText(subject string) string {
	return `<div style="display:none;max-height:0;overflow:hidden;opacity:0;mso-hide:all;">` + subject + `</div>`
}

// The layouts follow the password-reset emails of the react.email theme
// gallery: Barebone (light centered card), Matte (green editorial card),
// Protocol (dark technical panel), Studio (centered light editorial panel).
func renderBareboneEmail(subject, content, systemName, logo string) string {
	name := html.EscapeString(systemName)
	headerMark := emailBrandIcon(
		logo, systemName, 24,
		"display:block;width:auto;max-width:140px;max-height:28px;border:0;outline:none;text-decoration:none;",
		"#14171E", "#FFFFFF", "6px", "none",
	)
	contentMark := emailBrandIcon(
		logo, systemName, 48,
		"display:block;width:auto;max-width:180px;max-height:64px;margin:0 auto;border:0;outline:none;text-decoration:none;",
		"#14171E", "#FFFFFF", "12px", "none",
	)
	css := `
body,table,td,a{-webkit-text-size-adjust:100%;-ms-text-size-adjust:100%;}
table{border-collapse:collapse;}
img{border:0;outline:none;text-decoration:none;}
p{margin:0 0 18px 0;}
a{color:#14171E;text-decoration:underline;}
strong{font-size:20px;letter-spacing:2px;color:#14171E;}
.email-action{margin:28px 0 28px 0;}
.email-action a{display:inline-block;background-color:#14171E;color:#FFFFFF;text-decoration:none;font-family:Inter,Arial,Helvetica,sans-serif;font-size:16px;line-height:24px;font-weight:600;padding:14px 28px;border-radius:8px;}
.email-muted{font-size:13px;line-height:20px;color:#7B7D81;margin:0 0 12px 0;}
`
	return emailDocumentHead(subject, css) + `
<body style="margin:0;padding:0;background-color:#F3F4F6;color:#14171E;font-family:Inter,-apple-system,BlinkMacSystemFont,'Segoe UI',Arial,sans-serif;">
` + emailPreviewText(subject) + `
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#F3F4F6;">
<tr>
<td align="center" style="padding:32px 16px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:640px;background-color:#FFFFFF;">
<tr>
<td style="padding:16px 24px 14px 24px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0">
<tr>
<td align="left" valign="middle">` + headerMark + `</td>
<td align="right" valign="middle" style="font-size:13px;line-height:20px;color:#7B7D81;">` + name + `</td>
</tr>
</table>
</td>
</tr>
<tr>
<td style="padding:0 20px 24px 20px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#F3F4F6;border-radius:8px;">
<tr>
<td align="center" style="padding:48px 40px 56px 40px;">
` + contentMark + `
<div style="height:20px;line-height:20px;font-size:0;">&nbsp;</div>
<h1 style="margin:0 0 20px 0;font-family:Inter,-apple-system,BlinkMacSystemFont,'Segoe UI',Arial,sans-serif;font-size:28px;line-height:36px;font-weight:600;letter-spacing:-0.08px;color:#14171E;">` + subject + `</h1>
<div style="font-family:Inter,-apple-system,BlinkMacSystemFont,'Segoe UI',Arial,sans-serif;font-size:16px;line-height:26px;color:#43454B;text-align:center;">` + content + `</div>
</td>
</tr>
</table>
</td>
</tr>
<tr>
<td align="center" style="padding:4px 24px 28px 24px;font-size:12px;line-height:18px;color:#7B7D81;">&copy; ` + name + `</td>
</tr>
</table>
</td>
</tr>
</table>
</body>
</html>`
}

func renderMatteEmail(subject, content, systemName, logo string) string {
	name := html.EscapeString(systemName)
	mark := emailBrandLockup(
		logo, systemName, 52,
		"display:block;width:auto;max-width:180px;max-height:112px;border:0;outline:none;text-decoration:none;",
		"margin-left:14px;font-family:Arial,Helvetica,sans-serif;font-size:13px;line-height:18px;font-weight:700;letter-spacing:1.5px;text-transform:uppercase;color:#194A07;",
		"#103B05", "#FFFFFF", "0", "none",
	)
	css := `
body,table,td,a{-webkit-text-size-adjust:100%;-ms-text-size-adjust:100%;}
table{border-collapse:collapse;}
img{border:0;outline:none;text-decoration:none;}
p{margin:0 0 16px 0;}
a{color:#103B05;text-decoration:underline;}
strong{font-size:22px;letter-spacing:1px;color:#103B05;}
.email-action{margin:28px 0 26px 0;}
.email-action a{display:inline-block;background-color:#103B05;color:#FFFFFF;text-decoration:none;font-family:Arial,Helvetica,sans-serif;font-size:15px;line-height:24px;font-weight:500;padding:14px 20px;border-radius:0;}
.email-muted{font-size:12px;line-height:18px;color:#869C7F;margin:0 0 10px 0;}
`
	return emailDocumentHead(subject, css) + `
<body style="margin:0;padding:0;background-color:#FBFCFB;color:#194A07;font-family:Arial,Helvetica,sans-serif;">
` + emailPreviewText(subject) + `
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#FBFCFB;">
<tr>
<td align="center" style="padding:64px 16px 24px 16px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:640px;background-color:#FFFFFF;border:1px solid #D8E1D4;border-radius:8px;box-shadow:0px 27px 16px 0px rgba(193,195,193,0.05),0px 12px 12px 0px rgba(193,195,193,0.09),0px 3px 7px 0px rgba(193,195,193,0.10);">
<tr>
<td style="padding:56px 40px 0 40px;">` + mark + `</td>
</tr>
<tr>
<td style="padding:32px 40px 0 40px;">
<h1 style="margin:0;font-family:Arial,Helvetica,sans-serif;font-size:48px;line-height:52px;font-weight:400;letter-spacing:-1.44px;color:#103B05;">` + subject + `</h1>
</td>
</tr>
<tr>
<td style="padding:18px 40px 56px 40px;font-size:14px;line-height:22px;color:#194A07;">` + content + `</td>
</tr>
<tr>
<td style="padding:28px 40px 40px 40px;border-top:1px solid #D8E1D4;font-size:12px;line-height:18px;color:#869C7F;">&copy; ` + name + `</td>
</tr>
</table>
</td>
</tr>
</table>
</body>
</html>`
}

func renderProtocolEmail(subject, content, systemName, logo string) string {
	name := html.EscapeString(systemName)
	headerMark := emailBrandLockup(
		logo, systemName, 32,
		"display:block;width:auto;max-width:160px;max-height:44px;background-color:#FFFFFF;padding:6px;border:0;outline:none;text-decoration:none;",
		"margin-left:14px;font-family:Inter,Arial,Helvetica,sans-serif;font-size:12px;line-height:16px;font-weight:500;letter-spacing:1.5px;text-transform:uppercase;color:#FFFFFF;",
		"#131313", "#FFFFFF", "0", "1px solid #4A4A4A",
	)
	css := `
body,table,td,a{-webkit-text-size-adjust:100%;-ms-text-size-adjust:100%;}
table{border-collapse:collapse;}
img{border:0;outline:none;text-decoration:none;}
p{margin:0 0 18px 0;}
a{color:#FFFFFF;text-decoration:underline;}
strong{font-size:22px;letter-spacing:2px;color:#FFFFFF;}
.email-action{margin:32px 0 0 0;}
.email-action a{display:inline-block;background-color:#FFFFFF;color:#131313;text-decoration:none;font-family:Inter,Arial,Helvetica,sans-serif;font-size:15px;line-height:24px;font-weight:500;padding:14px 20px;border-radius:0;}
.email-muted{font-size:13px;line-height:20px;color:#818181;margin:18px 0 0 0;}
`
	return emailDocumentHead(subject, css) + `
<body style="margin:0;padding:0;background-color:#212121;color:#C4C4C4;font-family:Inter,Arial,Helvetica,sans-serif;">
` + emailPreviewText(subject) + `
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#212121;">
<tr>
<td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:640px;background-color:#131313;">
<tr>
<td style="padding:24px 24px 0 24px;">` + headerMark + `</td>
</tr>
<tr>
<td style="padding:64px 24px 0 24px;">
<h1 style="margin:0;font-family:'IBM Plex Sans Condensed','Arial Narrow',Arial,sans-serif;font-size:52px;line-height:52px;font-weight:500;letter-spacing:0.4px;color:#FFFFFF;text-transform:uppercase;">` + subject + `</h1>
</td>
</tr>
<tr>
<td style="padding:28px 24px 56px 24px;font-size:14px;line-height:22px;color:#C4C4C4;">` + content + `</td>
</tr>
<tr>
<td style="padding:24px 24px 40px 24px;border-top:1px solid #2B2B2B;font-size:12px;line-height:18px;color:#818181;">
<div style="margin:0 0 8px 0;font-size:11px;line-height:16px;letter-spacing:1.5px;text-transform:uppercase;color:#FFFFFF;">` + name + `</div>
&copy; ` + name + `
</td>
</tr>
</table>
</td>
</tr>
</table>
</body>
</html>`
}

func renderStudioEmail(subject, content, systemName, logo string) string {
	name := html.EscapeString(systemName)
	headerMark := emailBrandLockup(
		logo, systemName, 36,
		"display:block;width:auto;max-width:180px;max-height:56px;border:0;outline:none;text-decoration:none;",
		"margin-left:12px;font-family:Geist,Inter,Arial,Helvetica,sans-serif;font-size:18px;line-height:24px;font-weight:500;letter-spacing:-0.4px;color:#332C2C;",
		"#FFFFFF", "#332C2C", "999px", "1px solid #E8E9E9",
	)
	css := `
body,table,td,a{-webkit-text-size-adjust:100%;-ms-text-size-adjust:100%;}
table{border-collapse:collapse;}
img{border:0;outline:none;text-decoration:none;}
p{margin:0 0 16px 0;}
a{color:#332C2C;text-decoration:underline;}
strong{font-size:20px;letter-spacing:1px;color:#332C2C;}
.email-action{margin:28px 0 0 0;}
.email-action a{display:inline-block;background-color:#FFFFFF;color:#1F2222;text-decoration:none;font-family:Inter,Arial,Helvetica,sans-serif;font-size:15px;line-height:24px;font-weight:500;padding:12px 20px;border:1px solid #E8E9E9;border-radius:8px;box-shadow:0px 7px 2px 0px rgba(22,29,29,0),0px 5px 2px 0px rgba(22,29,29,0.01),0px 3px 2px 0px rgba(22,29,29,0.05),0px 1px 1px 0px rgba(22,29,29,0.09),0px 0px 1px 0px rgba(22,29,29,0.10);}
.email-muted{font-size:12px;line-height:18px;color:#726A6A;margin:0 0 10px 0;}
`
	return emailDocumentHead(subject, css) + `
<body style="margin:0;padding:0;background-color:#FFFFFF;color:#332C2C;font-family:Inter,Geist,Arial,Helvetica,sans-serif;">
` + emailPreviewText(subject) + `
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#FFFFFF;">
<tr>
<td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:640px;background-color:#FFFFFF;">
<tr>
<td align="center" style="padding:56px 24px 0 24px;background-color:#F6F6F6;">` + headerMark + `</td>
</tr>
<tr>
<td align="center" style="padding:32px 24px 72px 24px;background-color:#F6F6F6;">
<h1 style="margin:0 0 24px 0;font-family:Geist,Inter,Arial,Helvetica,sans-serif;font-size:40px;line-height:48px;font-weight:700;letter-spacing:-0.8px;color:#332C2C;">` + subject + `</h1>
<div style="font-family:Inter,Arial,Helvetica,sans-serif;font-size:14px;line-height:22px;color:#726A6A;text-align:center;">` + content + `</div>
</td>
</tr>
<tr>
<td align="center" style="padding:80px 24px;background-color:#FFFFFF;font-size:13px;line-height:20px;color:#726A6A;">&copy; ` + name + `</td>
</tr>
</table>
</td>
</tr>
</table>
</body>
</html>`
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
