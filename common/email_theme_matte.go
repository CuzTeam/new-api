package common

import (
	"html"
	"strings"
)

const matteEmailCSS = `
@font-face{font-family:Inter;font-style:normal;font-weight:300;src:url('https://fonts.gstatic.com/s/inter/v20/UcCO3FwrK3iLTeHuS_nVMrMxCp50SjIw2boKoduKmMEVuOKfMZg.ttf') format('truetype');}
@font-face{font-family:Inter;font-style:normal;font-weight:400;src:url('https://fonts.gstatic.com/s/inter/v20/UcCO3FwrK3iLTeHuS_nVMrMxCp50SjIa1ZL7W0Q5nw.woff2') format('woff2');}
@font-face{font-family:Inter;font-style:normal;font-weight:500;src:url('https://fonts.gstatic.com/s/inter/v20/UcCO3FwrK3iLTeHuS_nVMrMxCp50SjIw2boKoduKmMEVuI6fMZg.ttf') format('truetype');}
body,table,td,a{-webkit-text-size-adjust:100%;-ms-text-size-adjust:100%;}
table{border-collapse:collapse;}
img{border:0;outline:none;text-decoration:none;}
p{margin:0;}
a{color:#103B05;text-decoration:underline;}
strong{font-size:20px;letter-spacing:1px;color:#103B05;}
.email-body p{margin:0 0 14px 0;}
.email-body p:last-child{margin-bottom:0;}
.email-notes{font-size:13px;line-height:19.5px;color:#869C7F;}
.email-notes p{margin:0 0 10px 0;font-size:13px;line-height:19.5px;color:#869C7F;}
.email-notes p:last-child{margin-bottom:0;}
.email-muted{font-size:13px;line-height:19.5px;color:#869C7F;margin:0 0 10px 0;}
.email-action{margin:28px 0 0 0;text-align:left;}
.email-action a{display:inline-block;background-color:#103B05;color:#FBFFF9;text-decoration:none;font-family:Inter,Arial,Helvetica,sans-serif;font-size:15px;line-height:22.5px;font-weight:500;padding:14px 20px;border:none;text-align:center;}
`

const matteBodyFont = "Inter,Arial,Helvetica,sans-serif"
const matteHeadingFont = "Arial,Helvetica,sans-serif"

func renderMatteEmail(data EmailTemplateData) string {
	if data.Kind == EmailTemplateKindWelcome {
		return renderMatteWelcome(data)
	}
	return renderMatteTransactional(data)
}

func matteBrandMark(data EmailTemplateData) string {
	name := strings.TrimSpace(data.SystemName)
	return emailBrandLockup(
		data.LogoURL, name, 56,
		"display:block;width:auto;max-width:180px;max-height:111px;border:0;outline:none;text-decoration:none;",
		"margin-left:14px;font-family:Arial,Helvetica,sans-serif;font-size:14px;line-height:20px;font-weight:700;letter-spacing:1.5px;text-transform:uppercase;color:#194A07;",
		"#103B05", "#FFFFFF", "0", "none",
	)
}

func matteSummaryRows(data EmailTemplateData) string {
	if len(data.SummaryRows) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<div style="margin:24px 0 0 0;">`)
	for i, row := range data.SummaryRows {
		background := "#EDF0E9"
		if i == len(data.SummaryRows)-1 {
			background = "#D3D9CB"
		}
		b.WriteString(`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="margin:0 0 3px 0;background-color:` + background + `;">
<tr>
<td style="padding:12px;font-family:` + matteBodyFont + `;font-size:14px;line-height:21px;font-weight:400;color:#103B05;text-align:left;">` + html.EscapeString(row.Label) + `</td>
<td align="right" style="padding:12px;font-family:` + matteBodyFont + `;font-size:14px;line-height:21px;font-weight:400;color:#103B05;text-align:right;">` + html.EscapeString(row.Value) + `</td>
</tr>
</table>`)
	}
	b.WriteString(`</div>`)
	return b.String()
}

func matteGetStartedSection(data EmailTemplateData) string {
	welcome := data.Welcome
	if strings.TrimSpace(welcome.GetStartedTitle) == "" && len(welcome.Tips) == 0 {
		return ""
	}
	helpURL := data.HelpURL
	if strings.TrimSpace(helpURL) == "" {
		helpURL = data.ActionURL
	}
	var b strings.Builder
	b.WriteString(`<div style="margin:64px 0 0 0;max-width:490px;text-align:left;">`)
	b.WriteString(`<p style="margin:0;font-family:` + matteHeadingFont + `;font-size:32px;line-height:38.4px;font-weight:400;color:#103B05;text-align:left;">` + html.EscapeString(welcome.GetStartedTitle) + `</p>`)
	for i := range min(2, len(welcome.Tips)) {
		tip := welcome.Tips[i]
		b.WriteString(`<div style="border-bottom:1px solid #D8E1D4;padding:40px 0;">`)
		b.WriteString(`<p style="margin:0;font-family:` + matteHeadingFont + `;font-size:20px;line-height:24px;font-weight:500;color:#103B05;text-align:left;">` + html.EscapeString(tip.Title) + `</p>`)
		b.WriteString(`<p style="margin:12px 0;font-family:` + matteBodyFont + `;font-size:14px;line-height:21px;font-weight:400;color:#194A07;text-align:left;">` + html.EscapeString(tip.Body) + `</p>`)
		linkStyle := "font-family:" + matteBodyFont + ";font-size:15px;line-height:22.5px;font-weight:500;color:#103B05;text-decoration:underline;"
		b.WriteString(emailTextLink(tip.LinkLabel, data.ActionURL, linkStyle))
		b.WriteString(`</div>`)
	}
	b.WriteString(`<div style="padding:40px 0 0 0;">`)
	b.WriteString(`<p style="margin:0;font-family:` + matteBodyFont + `;font-size:15px;line-height:22.5px;font-weight:500;color:#103B05;text-align:left;">` + html.EscapeString(welcome.HelpTitle) + `</p>`)
	helpStyle := "font-family:" + matteBodyFont + ";font-size:14px;line-height:21px;font-weight:400;color:#194A07;text-decoration:underline;"
	b.WriteString(`<p style="margin:4px 0 0 0;font-family:` + matteBodyFont + `;font-size:14px;line-height:21px;font-weight:400;color:#194A07;text-align:left;">` + html.EscapeString(welcome.HelpBody) + ` ` + emailTextLink(welcome.HelpLinkLabel, helpURL, helpStyle) + `</p>`)
	b.WriteString(`</div></div>`)
	return b.String()
}

func renderMatteTransactional(data EmailTemplateData) string {
	body := emailBodyBlock(data, "margin:0;font-family:"+matteBodyFont+";font-size:14px;line-height:21px;font-weight:400;color:#194A07;text-align:left;")
	summary := matteSummaryRows(data)
	action := emailActionBlock(data.ActionLabel, data.ActionURL, "margin:28px 0 0 0;text-align:left;")
	notes := emailNotesBlock(data, "margin:48px 0 0 0;")
	getStarted := ""
	if data.Kind == EmailTemplateKindSubscriptionConfirmation {
		getStarted = matteGetStartedSection(data)
	}
	footer := emailFooterContent(data)
	return emailDocumentHead(data.Subject, matteEmailCSS) + `
<body style="margin:0;padding:0;background-color:#FBFCFB;color:#194A07;font-family:` + matteBodyFont + `;text-align:left;">
` + emailPreviewText(data.Subject) + `
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#FBFCFB;">
<tr>
<td align="center" style="padding:64px 16px 24px 16px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:608px;background-color:#FFFFFF;border:1px solid #D8E1D4;border-radius:8px;overflow:hidden;box-shadow:0px 76px 21px 0px rgba(193,195,193,0),0px 49px 19px 0px rgba(193,195,193,0.01),0px 27px 16px 0px rgba(193,195,193,0.05),0px 12px 12px 0px rgba(193,195,193,0.09),0px 3px 7px 0px rgba(193,195,193,0.10);">
<tr>
<td style="padding:64px 40px 0 40px;">` + matteBrandMark(data) + `</td>
</tr>
<tr>
<td style="padding:32px 40px 56px 40px;text-align:left;">
<h1 style="margin:0 0 18px 0;font-family:` + matteHeadingFont + `;font-size:48px;line-height:48px;font-weight:400;letter-spacing:-1.44px;color:#103B05;text-align:left;">` + html.EscapeString(data.Heading) + `</h1>
` + body + `
` + summary + `
` + action + `
` + notes + `
` + getStarted + `
</td>
</tr>
<tr>
<td style="padding:64px 40px;border-top:1px solid #D8E1D4;font-family:` + matteBodyFont + `;font-size:13px;line-height:19.5px;font-weight:400;color:#869C7F;text-align:left;">` + footer + `</td>
</tr>
</table>
</td>
</tr>
</table>
</body>
</html>`
}

func matteTipRow(data EmailTemplateData, item EmailCopyItem) string {
	arrow := emailTemplateImage(data, "arrow", "/collage/collage-image-9.png")
	return `<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="border-bottom:1px solid #D8E1D4;">
<tr>
<td width="92%" valign="top" style="padding:24px 0;text-align:left;">
<p style="margin:0;font-family:` + matteBodyFont + `;font-size:20px;line-height:24px;font-weight:400;color:#103B05;text-align:left;">` + html.EscapeString(item.Title) + `</p>
<p style="margin:4px 0 0 0;max-width:380px;font-family:` + matteBodyFont + `;font-size:14px;line-height:21px;font-weight:400;color:#194A07;text-align:left;">` + html.EscapeString(item.Body) + `</p>
</td>
<td width="8%" align="right" valign="middle" style="padding:24px 0;"><img src="` + arrow + `" width="12" height="12" alt="" style="display:inline-block;width:12px;height:12px;border:0;outline:none;text-decoration:none;"></td>
</tr>
</table>`
}

func renderMatteWelcome(data EmailTemplateData) string {
	welcome := data.Welcome
	topImage := emailTemplateImage(data, "top", "/collage/collage-image-5.png")
	bottomImage := emailTemplateImage(data, "bottom", "/collage/collage-image-4.png")
	intro := `<p style="margin:18px 0 0 0;font-family:` + matteBodyFont + `;font-size:14px;line-height:21px;font-weight:400;color:#194A07;text-align:left;">` + html.EscapeString(welcome.Intro) + `</p>`
	action := emailActionBlock(welcome.OpenLabel, data.ActionURL, "margin:28px 0 0 0;text-align:left;")
	footer := emailFooterContent(data)
	tips := strings.Builder{}
	for i := range min(3, len(welcome.Tips)) {
		tips.WriteString(matteTipRow(data, welcome.Tips[i]))
	}
	return emailDocumentHead(data.Subject, matteEmailCSS) + `
<body style="margin:0;padding:0;background-color:#FBFCFB;color:#194A07;font-family:` + matteBodyFont + `;text-align:left;">
` + emailPreviewText(data.Subject) + `
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#FBFCFB;">
<tr>
<td align="center" style="padding:64px 16px 24px 16px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:608px;background-color:#FFFFFF;border:1px solid #D8E1D4;border-radius:8px;overflow:hidden;box-shadow:0px 76px 21px 0px rgba(193,195,193,0),0px 49px 19px 0px rgba(193,195,193,0.01),0px 27px 16px 0px rgba(193,195,193,0.05),0px 12px 12px 0px rgba(193,195,193,0.09),0px 3px 7px 0px rgba(193,195,193,0.10);">
<tr>
<td style="padding:0;"><img src="` + topImage + `" width="608" alt="" style="display:block;width:100%;max-width:608px;height:auto;border:0;outline:none;text-decoration:none;"></td>
</tr>
<tr>
<td style="padding:80px 40px 56px 40px;text-align:left;">
<h1 style="margin:0;font-family:` + matteHeadingFont + `;font-size:48px;line-height:48px;font-weight:400;letter-spacing:-1.44px;color:#103B05;text-align:left;">` + html.EscapeString(welcome.Title) + `</h1>
` + intro + `
<p style="margin:0;font-family:` + matteBodyFont + `;font-size:14px;line-height:21px;font-weight:400;color:#194A07;text-align:left;">` + html.EscapeString(welcome.IntroSecondary) + `</p>
` + action + `
</td>
</tr>
<tr>
<td style="padding:80px 24px;background-color:#FBFCFB;text-align:left;">
<p style="margin:0;max-width:400px;font-family:` + matteHeadingFont + `;font-size:48px;line-height:48px;font-weight:400;letter-spacing:-1.44px;color:#103B05;text-align:left;">` + html.EscapeString(welcome.GetStartedTitle) + `</p>
<p style="margin:18px 0 0 0;max-width:479px;font-family:` + matteBodyFont + `;font-size:14px;line-height:21px;font-weight:400;color:#194A07;text-align:left;">` + html.EscapeString(welcome.GetStartedBody) + `</p>
<p style="margin:56px 0 0 0;font-family:` + matteBodyFont + `;font-size:15px;line-height:22.5px;font-weight:400;color:#103B05;text-align:left;">` + html.EscapeString(welcome.TryFirstLabel) + `</p>
<div style="margin:0;padding:0 24px;">` + tips.String() + `</div>
</td>
</tr>
<tr>
<td style="padding:0;"><img src="` + bottomImage + `" width="608" alt="" style="display:block;width:100%;max-width:608px;height:auto;border:0;outline:none;text-decoration:none;"></td>
</tr>
<tr>
<td style="padding:64px 40px;border-top:1px solid #D8E1D4;font-family:` + matteBodyFont + `;font-size:13px;line-height:19.5px;font-weight:400;color:#869C7F;text-align:left;">` + footer + `</td>
</tr>
</table>
</td>
</tr>
</table>
</body>
</html>`
}
