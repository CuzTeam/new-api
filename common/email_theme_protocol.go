package common

import (
	"html"
	"strings"
)

const protocolEmailCSS = `
@font-face{font-family:'IBM Plex Sans Condensed';font-style:normal;font-weight:500;src:url('https://fonts.gstatic.com/s/ibmplexsanscondensed/v15/Gg8gN4UfRSqiPg7Jn2ZI12V4DCEwkj1E4LVeHY5a64vr.ttf') format('truetype');}
@font-face{font-family:Inter;font-style:normal;font-weight:300;src:url('https://fonts.gstatic.com/s/inter/v20/UcCO3FwrK3iLTeHuS_nVMrMxCp50SjIw2boKoduKmMEVuOKfMZg.ttf') format('truetype');}
@font-face{font-family:Inter;font-style:normal;font-weight:400;src:url('https://fonts.gstatic.com/s/inter/v20/UcCO3FwrK3iLTeHuS_nVMrMxCp50SjIa1ZL7W0Q5nw.woff2') format('woff2');}
@font-face{font-family:Inter;font-style:normal;font-weight:500;src:url('https://fonts.gstatic.com/s/inter/v20/UcCO3FwrK3iLTeHuS_nVMrMxCp50SjIw2boKoduKmMEVuI6fMZg.ttf') format('truetype');}
body,table,td,a{-webkit-text-size-adjust:100%;-ms-text-size-adjust:100%;}
table{border-collapse:collapse;}
img{border:0;outline:none;text-decoration:none;}
p{margin:0;}
a{color:#FFFFFF;text-decoration:underline;}
strong{font-size:22px;letter-spacing:2px;color:#FFFFFF;}
.email-body p{margin:0 0 16px 0;}
.email-body p:last-child{margin-bottom:0;}
.email-notes{font-size:13px;line-height:19.5px;color:#818181;}
.email-notes p{margin:0 0 12px 0;font-size:13px;line-height:19.5px;color:#818181;}
.email-notes p:last-child{margin-bottom:0;}
.email-muted{font-size:13px;line-height:19.5px;color:#818181;margin:0 0 10px 0;}
.email-action{margin:32px 0 0 0;text-align:left;}
.email-action a{display:inline-block;background-color:#FFFFFF;color:#131313;text-decoration:none;font-family:Inter,Arial,Helvetica,sans-serif;font-size:15px;line-height:22.5px;font-weight:450;padding:14px 20px;border-radius:0;text-align:center;}
`

const protocolBodyFont = "Inter,Arial,Helvetica,sans-serif"
const protocolHeadingFont = "'IBM Plex Sans Condensed','Arial Narrow',Arial,sans-serif"

func renderProtocolEmail(data EmailTemplateData) string {
	if data.Kind == EmailTemplateKindWelcome {
		return renderProtocolWelcome(data)
	}
	return renderProtocolTransactional(data)
}

func protocolHeaderMark(data EmailTemplateData) string {
	name := strings.TrimSpace(data.SystemName)
	return emailBrandIcon(
		data.LogoURL, name, 32,
		"display:block;width:auto;max-width:160px;max-height:32px;border:0;outline:none;text-decoration:none;",
		"#131313", "#FFFFFF", "0", "1px solid #4A4A4A",
	)
}

func protocolDitherImage(data EmailTemplateData) string {
	return `<img src="` + emailTemplateImage(data, "dither", "/dither/dither-image-1.png") + `" width="592" alt="" style="display:block;width:100%;max-width:592px;height:auto;border:0;outline:none;text-decoration:none;">`
}

func protocolGetStartedSection(data EmailTemplateData, afterImage bool) string {
	welcome := data.Welcome
	if strings.TrimSpace(welcome.GetStartedTitle) == "" && len(welcome.Tips) == 0 {
		return ""
	}
	helpURL := data.HelpURL
	if strings.TrimSpace(helpURL) == "" {
		helpURL = data.ActionURL
	}
	padding := "0 24px 56px 24px"
	if afterImage {
		padding = "64px 24px 56px 24px"
	}
	var b strings.Builder
	b.WriteString(`<tr><td style="padding:` + padding + `;text-align:left;">`)
	b.WriteString(`<p style="margin:0;font-family:` + protocolHeadingFont + `;font-size:32px;line-height:38.4px;font-weight:500;color:#FFFFFF;text-align:left;text-transform:uppercase;">` + html.EscapeString(welcome.GetStartedTitle) + `</p>`)
	for i := range min(2, len(welcome.Tips)) {
		tip := welcome.Tips[i]
		b.WriteString(`<div style="border-bottom:1px solid #2B2B2B;padding:40px 0;text-align:left;">`)
		b.WriteString(`<p style="margin:0 0 16px 0;font-family:` + protocolHeadingFont + `;font-size:20px;line-height:24px;font-weight:500;color:#FFFFFF;text-align:left;">` + html.EscapeString(tip.Title) + `</p>`)
		b.WriteString(`<p style="margin:12px 0;font-family:` + protocolBodyFont + `;font-size:14px;line-height:21px;font-weight:400;color:#C4C4C4;text-align:left;">` + html.EscapeString(tip.Body) + `</p>`)
		linkStyle := "font-family:" + protocolBodyFont + ";font-size:15px;line-height:22.5px;font-weight:400;color:#FFFFFF;text-decoration:underline;"
		b.WriteString(emailTextLink(tip.LinkLabel, data.ActionURL, linkStyle))
		b.WriteString(`</div>`)
	}
	b.WriteString(`<div style="padding:56px 0 0 0;text-align:left;">`)
	b.WriteString(`<p style="margin:0;font-family:` + protocolBodyFont + `;font-size:15px;line-height:22.5px;font-weight:400;color:#FFFFFF;text-align:left;">` + html.EscapeString(welcome.HelpTitle) + `</p>`)
	helpStyle := "font-family:" + protocolBodyFont + ";font-size:13px;line-height:19.5px;font-weight:400;color:#C4C4C4;text-decoration:underline;"
	b.WriteString(`<p style="margin:4px 0 0 0;font-family:` + protocolBodyFont + `;font-size:13px;line-height:19.5px;font-weight:400;color:#C4C4C4;text-align:left;">` + html.EscapeString(welcome.HelpBody) + ` ` + emailTextLink(welcome.HelpLinkLabel, helpURL, helpStyle) + `</p>`)
	b.WriteString(`</div></td></tr>`)
	return b.String()
}

func renderProtocolTransactional(data EmailTemplateData) string {
	includeDither := data.Kind == EmailTemplateKindActivation || data.Kind == EmailTemplateKindSubscriptionConfirmation
	ditherRow := ""
	if includeDither {
		ditherRow = `<tr><td style="padding:0 24px;">` + protocolDitherImage(data) + `</td></tr>`
	}
	body := emailBodyBlock(data, "margin:32px 0 0 0;max-width:490px;font-family:"+protocolBodyFont+";font-size:14px;line-height:21px;font-weight:400;color:#C4C4C4;text-align:left;")
	action := emailActionBlock(data.ActionLabel, data.ActionURL, "margin:32px 0 0 0;text-align:left;")
	notes := emailNotesBlock(data, "margin:32px 0 0 0;max-width:490px;")
	getStarted := ""
	if data.Kind == EmailTemplateKindSubscriptionConfirmation {
		getStarted = protocolGetStartedSection(data, false)
	}
	footer := emailFooterContent(data)
	return emailDocumentHead(data.Subject, protocolEmailCSS) + `
<body style="margin:0;padding:0;background-color:#212121;color:#C4C4C4;font-family:` + protocolBodyFont + `;text-align:left;">
` + emailPreviewText(data.Subject) + `
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#212121;">
<tr>
<td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:640px;background-color:#131313;">
<tr>
<td style="padding:24px;">` + protocolHeaderMark(data) + `</td>
</tr>
` + ditherRow + `
<tr>
<td style="padding:64px 24px 56px 24px;text-align:left;">
<div style="max-width:490px;">
<h1 style="margin:0;font-family:` + protocolHeadingFont + `;font-size:56px;line-height:56px;font-weight:500;letter-spacing:-1.68px;color:#FFFFFF;text-align:left;text-transform:uppercase;">` + html.EscapeString(data.Heading) + `</h1>
` + body + `
` + action + `
` + notes + `
</div>
</td>
</tr>
` + getStarted + `
<tr>
<td style="padding:64px 24px;border-top:1px solid #2B2B2B;font-family:` + protocolBodyFont + `;font-size:13px;line-height:19.5px;font-weight:400;color:#C4C4C4;text-align:left;">` + footer + `</td>
</tr>
</table>
</td>
</tr>
</table>
</body>
</html>`
}

func renderProtocolWelcome(data EmailTemplateData) string {
	welcome := data.Welcome
	getStarted := protocolGetStartedSection(data, true)
	footer := emailFooterContent(data)
	return emailDocumentHead(data.Subject, protocolEmailCSS) + `
<body style="margin:0;padding:0;background-color:#212121;color:#C4C4C4;font-family:` + protocolBodyFont + `;text-align:left;">
` + emailPreviewText(data.Subject) + `
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#212121;">
<tr>
<td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:640px;background-color:#131313;">
<tr>
<td style="padding:24px;">` + protocolHeaderMark(data) + `</td>
</tr>
<tr>
<td style="padding:64px 24px 48px 24px;text-align:left;">
<div style="max-width:490px;text-align:left;">
<h1 style="margin:0;max-width:490px;font-family:` + protocolHeadingFont + `;font-size:56px;line-height:56px;font-weight:500;letter-spacing:-1.68px;color:#FFFFFF;text-align:left;text-transform:uppercase;">` + html.EscapeString(welcome.Title) + `</h1>
<p style="margin:40px 0 0 0;max-width:490px;font-family:` + protocolBodyFont + `;font-size:14px;line-height:21px;font-weight:400;color:#C4C4C4;text-align:left;">` + html.EscapeString(welcome.Intro) + `</p>
</div>
</td>
</tr>
<tr>
<td style="padding:0 24px;">` + protocolDitherImage(data) + `</td>
</tr>
` + getStarted + `
<tr>
<td style="padding:64px 24px;border-top:1px solid #2B2B2B;font-family:` + protocolBodyFont + `;font-size:13px;line-height:19.5px;font-weight:400;color:#C4C4C4;text-align:left;">` + footer + `</td>
</tr>
</table>
</td>
</tr>
</table>
</body>
</html>`
}
