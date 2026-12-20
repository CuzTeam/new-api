package common

import (
	"html"
	"strings"
)

const bareboneEmailCSS = `
@font-face{font-family:Inter;font-style:normal;font-weight:400;src:url('https://fonts.gstatic.com/s/inter/v20/UcCO3FwrK3iLTeHuS_nVMrMxCp50SjIw2boKoduKmMEVuOKfMZg.ttf') format('truetype');}
@font-face{font-family:Inter;font-style:normal;font-weight:500;src:url('https://fonts.gstatic.com/s/inter/v20/UcCO3FwrK3iLTeHuS_nVMrMxCp50SjIw2boKoduKmMEVuI6fMZg.ttf') format('truetype');}
@font-face{font-family:Inter;font-style:normal;font-weight:600;src:url('https://fonts.gstatic.com/s/inter/v20/UcCO3FwrK3iLTeHuS_nVMrMxCp50SjIw2boKoduKmMEVuGKYMZg.ttf') format('truetype');}
body,table,td,a{-webkit-text-size-adjust:100%;-ms-text-size-adjust:100%;}
table{border-collapse:collapse;}
img{border:0;outline:none;text-decoration:none;}
p{margin:0;}
a{color:#14171E;text-decoration:underline;}
strong{font-size:20px;letter-spacing:2px;color:#14171E;}
.email-body p{margin:0 0 16px 0;}
.email-body p:last-child{margin-bottom:0;}
.email-notes{font-size:13px;line-height:19.5px;color:#7B7D81;}
.email-notes p{margin:0 0 10px 0;font-size:13px;line-height:19.5px;color:#7B7D81;}
.email-notes p:last-child{margin-bottom:0;}
.email-muted{font-size:13px;line-height:19.5px;color:#7B7D81;margin:0 0 10px 0;}
.email-action{margin:28px 0 0 0;text-align:center;}
.email-action a{display:inline-block;background-color:#14171E;color:#FFFFFF;text-decoration:none;font-family:Inter,system-ui,Arial,sans-serif;font-size:16px;line-height:24px;font-weight:420;padding:16px 28px;border-radius:8px;text-align:center;}
`

const bareboneSans = "Inter,system-ui,Arial,Helvetica,sans-serif"

func renderBareboneEmail(data EmailTemplateData) string {
	if data.Kind == EmailTemplateKindWelcome {
		return renderBareboneWelcome(data)
	}
	return renderBareboneTransactional(data)
}

func bareboneHeaderRow(data EmailTemplateData) string {
	name := strings.TrimSpace(data.SystemName)
	mark := emailBrandIcon(
		data.LogoURL, name, 24,
		"display:block;width:auto;max-width:140px;max-height:28px;border:0;outline:none;text-decoration:none;",
		"#14171E", "#FFFFFF", "6px", "none",
	)
	return `<tr>
<td style="padding:0 24px 12px 24px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0">
<tr>
<td align="left" valign="middle" style="padding:7px 0;">` + mark + `</td>
<td align="right" valign="middle" style="padding:7px 0;font-family:` + bareboneSans + `;font-size:13px;line-height:19.5px;font-weight:400;color:#7B7D81;">` + html.EscapeString(name) + `</td>
</tr>
</table>
</td>
</tr>`
}

func renderBareboneTransactional(data EmailTemplateData) string {
	name := strings.TrimSpace(data.SystemName)
	contentMark := emailBrandIcon(
		data.LogoURL, name, 48,
		"display:block;width:auto;max-width:180px;max-height:64px;margin:0 auto 20px auto;border:0;outline:none;text-decoration:none;",
		"#14171E", "#FFFFFF", "10px", "none",
	)
	body := emailBodyBlock(data, "max-width:380px;margin:16px auto 0 auto;font-family:"+bareboneSans+";font-size:16px;line-height:24px;color:#43454B;text-align:center;")
	action := emailActionBlock(data.ActionLabel, data.ActionURL, "margin:24px 0 0 0;text-align:center;")
	notesStyle := "margin:32px auto 0 auto;max-width:400px;text-align:center;"
	if action == "" {
		notesStyle = "margin:16px auto 0 auto;max-width:400px;text-align:center;"
	}
	notes := emailNotesBlock(data, notesStyle)
	footer := emailFooterContent(data)
	return emailDocumentHead(data.Subject, bareboneEmailCSS) + `
<body style="margin:0;padding:0;background-color:#F3F4F6;color:#14171E;font-family:` + bareboneSans + `;text-align:center;">
` + emailPreviewText(data.Subject) + `
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#F3F4F6;">
<tr>
<td align="center" style="padding:32px 0 0 0;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:640px;background-color:#FFFFFF;">
<tr>
<td style="padding:16px 24px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0">
` + bareboneHeaderRow(data) + `
<tr>
<td style="padding-bottom:24px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#F3F4F6;border-radius:8px;">
<tr>
<td align="center" style="padding:64px 40px;text-align:center;">
` + contentMark + `
<h1 style="margin:0 0 16px 0;font-family:` + bareboneSans + `;font-size:28px;line-height:36px;font-weight:600;letter-spacing:-0.084px;color:#14171E;text-align:center;">` + html.EscapeString(data.Heading) + `</h1>
` + body + `
` + action + `
` + notes + `
</td>
</tr>
</table>
</td>
</tr>
<tr>
<td align="center" style="padding:40px 24px;font-family:` + bareboneSans + `;font-size:13px;line-height:19.5px;color:#7B7D81;text-align:center;">` + footer + `</td>
</tr>
</table>
</td>
</tr>
</table>
</td>
</tr>
</table>
</body>
</html>`
}

func bareboneTipCell(item EmailCopyItem, right bool) string {
	text := strings.TrimSpace(item.Body)
	if text == "" {
		text = item.Title
	}
	padding := "padding:0 32px 36px 0;"
	if right {
		padding = "padding:0 0 36px 0;"
	}
	return `<td width="50%" valign="top" style="` + padding + `text-align:left;">
<div style="width:24px;height:24px;border:1px solid #E4E4E7;border-radius:999px;margin:0 0 20px 0;">&nbsp;</div>
<p style="margin:0;font-family:` + bareboneSans + `;font-size:16px;line-height:24px;font-weight:400;color:#43454B;text-align:left;">` + html.EscapeString(text) + `</p>
</td>`
}

func bareboneFeatureCell(item EmailCopyItem, right bool) string {
	padding := "padding:0 10px;"
	if right {
		padding = "padding:0 10px;"
	}
	image := emailAsset("/barebones/barebones-image.png")
	return `<td width="50%" valign="top" style="` + padding + `text-align:left;">
<img src="` + image + `" width="280" alt="" style="display:block;width:100%;max-width:280px;height:auto;margin:0 auto 24px auto;border:0;border-radius:12px;outline:none;text-decoration:none;">
<p style="margin:0 0 4px 0;padding-left:4px;font-family:` + bareboneSans + `;font-size:16px;line-height:24px;font-weight:400;color:#14171E;text-align:left;">` + html.EscapeString(item.Title) + `</p>
<p style="margin:0;padding:0 32px 0 4px;font-family:` + bareboneSans + `;font-size:16px;line-height:24px;font-weight:400;color:#43454B;text-align:left;">` + html.EscapeString(item.Body) + `</p>
</td>`
}

func renderBareboneWelcome(data EmailTemplateData) string {
	name := strings.TrimSpace(data.SystemName)
	welcome := data.Welcome
	heroImage := emailAsset("/barebones/barebones-image.png")
	imageTag := `<img src="` + heroImage + `" width="600" alt="" style="display:block;width:100%;max-width:600px;height:auto;margin:0 auto 40px auto;border:0;border-radius:12px;outline:none;text-decoration:none;">`
	icon := ""
	if img := emailLogoImage(data.LogoURL, name, "display:block;width:auto;max-width:56px;max-height:32px;border:0;outline:none;text-decoration:none;"); img != "" {
		icon = `<span style="display:inline-block;background-color:#000000;border-radius:12px;padding:12px;vertical-align:middle;">` + img + `</span>`
	} else {
		icon = emailInitialMark(name, 56, "#000000", "#FFFFFF", "12px", "none")
	}
	tips := welcome.Tips
	features := welcome.Features
	featureOne := emailCopyItem(features, 0)
	featureTwo := emailCopyItem(features, 1)
	footer := emailFooterContent(data)
	return emailDocumentHead(data.Subject, bareboneEmailCSS) + `
<body style="margin:0;padding:0;background-color:#F3F4F6;color:#14171E;font-family:` + bareboneSans + `;text-align:center;">
` + emailPreviewText(data.Subject) + `
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#F3F4F6;">
<tr>
<td align="center" style="padding:32px 0 0 0;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:640px;background-color:#FFFFFF;">
<tr>
<td style="padding:16px 24px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0">
` + bareboneHeaderRow(data) + `
<tr>
<td style="padding-bottom:24px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#F3F4F6;border-radius:10px;">
<tr>
<td align="center" style="padding:20px 20px 56px 20px;text-align:center;">
` + imageTag + `
<div style="max-width:422px;margin:0 auto;text-align:center;">
<p style="margin:0 0 24px 0;font-family:` + bareboneSans + `;font-size:13px;line-height:19.5px;font-weight:400;color:#7B7D81;text-align:center;">` + html.EscapeString(welcome.Eyebrow) + `</p>
<h1 style="margin:0 0 24px 0;font-family:` + bareboneSans + `;font-size:40px;line-height:44px;font-weight:600;letter-spacing:-0.8px;color:#14171E;text-align:center;">` + html.EscapeString(welcome.Title) + `</h1>
<p style="margin:0;font-family:` + bareboneSans + `;font-size:16px;line-height:24px;font-weight:400;color:#43454B;text-align:center;">` + html.EscapeString(welcome.Intro) + `</p>
</div>
</td>
</tr>
</table>
</td>
</tr>
<tr>
<td style="padding-bottom:24px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#F3F4F6;border-radius:10px;">
<tr>
<td align="center" style="padding:20px 20px 56px 20px;text-align:center;">
` + imageTag + `
<div style="padding:0 24px;text-align:left;">
<h2 style="margin:0 0 40px 0;font-family:` + bareboneSans + `;font-size:32px;line-height:40px;font-weight:600;letter-spacing:-0.64px;color:#14171E;text-align:left;">` + html.EscapeString(welcome.GetStartedTitle) + `</h2>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="margin:0 0 36px 0;">
<tr>` + bareboneTipCell(emailCopyItem(tips, 0), false) + bareboneTipCell(emailCopyItem(tips, 1), true) + `</tr>
<tr>` + bareboneTipCell(emailCopyItem(tips, 2), false) + bareboneTipCell(emailCopyItem(tips, 3), true) + `</tr>
</table>
` + emailActionBlock(welcome.OpenLabel, data.ActionURL, "margin:0;text-align:center;") + `
</div>
</td>
</tr>
</table>
</td>
</tr>
<tr>
<td style="padding-bottom:24px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#F3F4F6;border-radius:10px;">
<tr>
<td style="padding:56px 20px;text-align:center;">
<p style="margin:0 0 64px 0;font-family:` + bareboneSans + `;font-size:32px;line-height:40px;font-weight:600;letter-spacing:-0.64px;color:#14171E;text-align:center;">` + html.EscapeString(welcome.FeaturesTitle) + `</p>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0">
<tr>` + bareboneFeatureCell(featureOne, false) + bareboneFeatureCell(featureTwo, true) + `</tr>
</table>
` + emailActionBlock(welcome.ExploreLabel, data.ActionURL, "margin:36px 0 0 0;text-align:center;") + `
</td>
</tr>
</table>
</td>
</tr>
<tr>
<td style="padding-bottom:24px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#F3F4F6;border-radius:10px;">
<tr>
<td align="center" style="padding:56px 24px;text-align:center;">
<div style="text-align:center;margin:0 0 32px 0;">` + icon + `</div>
<p style="margin:0 0 32px 0;font-family:` + bareboneSans + `;font-size:28px;line-height:36px;font-weight:400;color:#43454B;text-align:center;">` + html.EscapeString(welcome.ClosingTitle) + `<br>` + html.EscapeString(welcome.ClosingBody) + `</p>
` + emailActionBlock(welcome.OpenLabel, data.ActionURL, "margin:0;text-align:center;") + `
</td>
</tr>
</table>
</td>
</tr>
<tr>
<td align="center" style="padding:40px 24px;font-family:` + bareboneSans + `;font-size:13px;line-height:19.5px;color:#7B7D81;text-align:center;">` + footer + `</td>
</tr>
</table>
</td>
</tr>
</table>
</td>
</tr>
</table>
</body>
</html>`
}
