package common

import (
	"html"
	"strings"
)

const studioEmailCSS = `
@font-face{font-family:Geist;font-style:normal;font-weight:400;src:url('https://fonts.gstatic.com/s/geist/v4/gyByhwUxId8gMEwcGFU.woff2') format('woff2');}
@font-face{font-family:Geist;font-style:normal;font-weight:450;src:url('https://fonts.gstatic.com/s/geist/v4/gyByhwUxId8gMEwcGFU.woff2') format('woff2');}
@font-face{font-family:Geist;font-style:normal;font-weight:500;src:url('https://fonts.gstatic.com/s/geist/v4/gyByhwUxId8gMEwcGFU.woff2') format('woff2');}
@font-face{font-family:Geist;font-style:normal;font-weight:600;src:url('https://fonts.gstatic.com/s/geist/v4/gyByhwUxId8gMEwcGFU.woff2') format('woff2');}
@font-face{font-family:Geist;font-style:normal;font-weight:700;src:url('https://fonts.gstatic.com/s/geist/v4/gyByhwUxId8gMEwcGFU.woff2') format('woff2');}
@font-face{font-family:Inter;font-style:normal;font-weight:400;src:url('https://fonts.gstatic.com/s/inter/v20/UcCO3FwrK3iLTeHuS_nVMrMxCp50SjIw2boKoduKmMEVuOKfMZg.ttf') format('truetype');}
@font-face{font-family:Inter;font-style:normal;font-weight:450;src:url('https://fonts.gstatic.com/s/inter/v20/UcCO3FwrK3iLTeHuS_nVMrMxCp50SjIw2boKoduKmMEVuOKfMZg.ttf') format('truetype');}
@font-face{font-family:Inter;font-style:normal;font-weight:500;src:url('https://fonts.gstatic.com/s/inter/v20/UcCO3FwrK3iLTeHuS_nVMrMxCp50SjIw2boKoduKmMEVuI6fMZg.ttf') format('truetype');}
@font-face{font-family:Inter;font-style:normal;font-weight:600;src:url('https://fonts.gstatic.com/s/inter/v20/UcCO3FwrK3iLTeHuS_nVMrMxCp50SjIw2boKoduKmMEVuGKYMZg.ttf') format('truetype');}
body,table,td,a{-webkit-text-size-adjust:100%;-ms-text-size-adjust:100%;}
table{border-collapse:collapse;}
img{border:0;outline:none;text-decoration:none;}
p{margin:0;}
a{color:#726A6A;text-decoration:underline;}
strong{font-size:20px;letter-spacing:1px;color:#332C2C;}
.email-body p{margin:0 0 16px 0;}
.email-body p:last-child{margin-bottom:0;}
.email-notes{font-size:12px;line-height:19.5px;color:#726A6A;}
.email-notes p{margin:0 0 10px 0;font-size:12px;line-height:18px;color:#726A6A;}
.email-notes p:last-child{margin-bottom:0;}
.email-muted{font-size:12px;line-height:18px;color:#726A6A;margin:0 0 10px 0;}
.email-action{margin:28px 0 0 0;text-align:center;}
.email-action a{display:inline-block;background-color:#FFFFFF;color:#332C2C;text-decoration:none;font-family:Inter,Arial,Helvetica,sans-serif;font-size:15px;line-height:22.5px;font-weight:500;padding:12px 20px;border:1px solid #E8E9E9;border-radius:8px;text-align:center;}
`

const studioBodyFont = "Inter,Arial,Helvetica,sans-serif"
const studioHeadingFont = "Geist,Inter,Arial,Helvetica,sans-serif"

func renderStudioEmail(data EmailTemplateData) string {
	if data.Kind == EmailTemplateKindWelcome {
		return renderStudioWelcome(data)
	}
	return renderStudioTransactional(data)
}

func studioBrandMark(data EmailTemplateData) string {
	name := strings.TrimSpace(data.SystemName)
	return emailBrandLockup(
		data.LogoURL, name, 36,
		"display:inline-block;width:auto;max-width:180px;max-height:32px;vertical-align:middle;border:0;outline:none;text-decoration:none;",
		"margin-left:10px;font-family:Geist,Inter,Arial,Helvetica,sans-serif;font-size:18px;line-height:24px;font-weight:500;letter-spacing:-0.11px;color:#332C2C;vertical-align:middle;",
		"#FFFFFF", "#332C2C", "999px", "1px solid #E8E9E9",
	)
}

func studioSummaryRows(data EmailTemplateData) string {
	if len(data.SummaryRows) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<div style="max-width:448px;margin:24px auto 0 auto;">`)
	for i, row := range data.SummaryRows {
		background := "#F0F0F0"
		if i == len(data.SummaryRows)-1 {
			background = "#E8E9E9"
		}
		b.WriteString(`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="margin:0 0 3px 0;background-color:` + background + `;border-radius:8px;">
<tr>
<td style="padding:12px;font-family:` + studioBodyFont + `;font-size:14px;line-height:22.4px;font-weight:450;color:#726A6A;text-align:left;">` + html.EscapeString(row.Label) + `</td>
<td align="right" style="padding:12px;font-family:` + studioBodyFont + `;font-size:14px;line-height:22.4px;font-weight:450;color:#332C2C;text-align:right;">` + html.EscapeString(row.Value) + `</td>
</tr>
</table>`)
	}
	b.WriteString(`</div>`)
	return b.String()
}

func renderStudioTransactional(data EmailTemplateData) string {
	body := emailBodyBlock(data, "max-width:448px;margin:24px auto 0 auto;font-family:"+studioBodyFont+";font-size:14px;line-height:22.4px;font-weight:450;color:#726A6A;text-align:center;")
	summary := studioSummaryRows(data)
	action := emailActionBlock(data.ActionLabel, data.ActionURL, "margin:32px 0 0 0;text-align:center;")
	notes := emailNotesBlock(data, "max-width:448px;margin:24px auto 0 auto;text-align:center;")
	footer := emailFooterContent(data)
	return emailDocumentHead(data.Subject, studioEmailCSS) + `
<body style="margin:0;padding:0;background-color:#FFFFFF;color:#332C2C;font-family:` + studioBodyFont + `;text-align:center;">
` + emailPreviewText(data.Subject) + `
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#FFFFFF;">
<tr>
<td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:640px;background-color:#FFFFFF;">
<tr>
<td align="center" style="background-color:#F6F6F6;padding:56px 24px 72px 24px;text-align:center;">
<div style="text-align:center;">` + studioBrandMark(data) + `</div>
<h1 style="margin:32px auto 0 auto;max-width:448px;font-family:` + studioHeadingFont + `;font-size:40px;line-height:48px;font-weight:700;letter-spacing:-0.8px;color:#332C2C;text-align:center;">` + html.EscapeString(data.Heading) + `</h1>
` + body + `
` + summary + `
` + action + `
` + notes + `
</td>
</tr>
<tr>
<td align="center" style="background-color:#FFFFFF;padding:80px 24px;font-family:` + studioBodyFont + `;font-size:13px;line-height:19.5px;font-weight:400;color:#726A6A;text-align:center;">` + footer + `</td>
</tr>
</table>
</td>
</tr>
</table>
</body>
</html>`
}

func renderStudioWelcome(data EmailTemplateData) string {
	welcome := data.Welcome
	topBar := html.EscapeString(welcome.TopBar)
	openAction := emailActionBlock(welcome.OpenLabel, data.ActionURL, "margin:0;text-align:center;")
	exploreAction := emailActionBlock(welcome.ExploreLabel, data.ActionURL, "margin:32px 0 0 0;text-align:center;")
	featureOne := emailCopyItem(welcome.Features, 0)
	featureTwo := emailCopyItem(welcome.Features, 1)
	paragraph := func(text string) string {
		if strings.TrimSpace(text) == "" {
			return ""
		}
		return `<p style="margin:20px 0 0 0;font-family:` + studioBodyFont + `;font-size:14px;line-height:22.4px;font-weight:450;color:#726A6A;text-align:center;">` + html.EscapeString(text) + `</p>`
	}
	footer := emailFooterContent(data)
	return emailDocumentHead(data.Subject, studioEmailCSS) + `
<body style="margin:0;padding:0;background-color:#F6F6F6;color:#332C2C;font-family:` + studioBodyFont + `;text-align:center;">
` + emailPreviewText(data.Subject) + `
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#F6F6F6;">
<tr>
<td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:640px;background-color:#F6F6F6;">
<tr>
<td align="center" style="background-color:#332C2C;padding:16px 8px;font-family:` + studioBodyFont + `;font-size:14px;line-height:22.4px;font-weight:450;color:#F6F6F6;text-align:center;">` + topBar + `</td>
</tr>
<tr>
<td style="padding:0;background-color:#E8E8E8;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#E8E8E8;">
<tr>
<td align="center" style="padding:40px 0 48px 0;text-align:center;">
<div style="text-align:center;">` + studioBrandMark(data) + `</div>
<h1 style="margin:32px auto 0 auto;max-width:440px;font-family:` + studioHeadingFont + `;font-size:48px;line-height:55.2px;font-weight:700;letter-spacing:-0.96px;color:#332C2C;text-align:center;">` + html.EscapeString(welcome.Title) + `</h1>
</td>
</tr>
<tr>
<td style="padding:32px 0 0 0;font-size:0;line-height:0;"><img src="` + emailTemplateImage(data, "hero", "/tech/tech-image-5.png") + `" width="608" alt="" style="display:block;width:100%;max-width:640px;height:auto;border:0;outline:none;text-decoration:none;"></td>
</tr>
<tr>
<td align="center" style="background-color:#FFFFFF;padding:40px 24px 0 24px;text-align:center;">
` + openAction + `
<p style="margin:16px 0 0 0;font-family:` + studioBodyFont + `;font-size:11px;line-height:16.5px;font-weight:400;color:#726A6A;text-align:center;">` + html.EscapeString(welcome.Tagline) + `</p>
</td>
</tr>
<tr>
<td style="background-color:#FFFFFF;padding:24px 0 0 0;font-size:0;line-height:0;"><img src="` + emailTemplateImage(data, "detail", "/tech/tech-image-6.png") + `" width="608" alt="" style="display:block;width:100%;max-width:640px;height:auto;border:0;outline:none;text-decoration:none;"></td>
</tr>
</table>
</td>
</tr>
<tr>
<td align="center" style="background-color:#F6F6F6;padding:32px 32px 96px 32px;text-align:center;">
<div style="max-width:468px;margin:0 auto;text-align:center;">
<p style="margin:0;font-family:` + studioHeadingFont + `;font-size:32px;line-height:38.4px;font-weight:500;letter-spacing:-0.64px;color:#332C2C;text-align:center;">` + html.EscapeString(welcome.FeaturesTitle) + `</p>
` + paragraph(welcome.IntroSecondary) + `
` + paragraph(featureOne.Body) + `
` + paragraph(featureTwo.Body) + `
` + exploreAction + `
</div>
</td>
</tr>
<tr>
<td align="center" style="background-color:#F6F6F6;padding:0 24px 80px 24px;font-family:` + studioBodyFont + `;font-size:13px;line-height:19.5px;font-weight:400;color:#726A6A;text-align:center;">` + footer + `</td>
</tr>
</table>
</td>
</tr>
</table>
</body>
</html>`
}
