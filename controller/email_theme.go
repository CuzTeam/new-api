package controller

import (
	"fmt"
	"html"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
)

type emailThemePreview struct {
	Theme   string `json:"theme"`
	Format  string `json:"format"`
	Content string `json:"content"`
}

// GetEmailThemePreview renders the fixed sample verification email for an
// admin-selected theme without sending anything.
func GetEmailThemePreview(c *gin.Context) {
	theme := c.Query("theme")
	if !common.IsValidEmailTheme(theme) {
		common.ApiError(c, common.NewMessage("Unsupported email theme"))
		return
	}
	common.OptionMapRWMutex.RLock()
	systemName := common.SystemName
	logo := common.Logo
	common.OptionMapRWMutex.RUnlock()
	const subject = "Reset your password"
	const resetLink = "https://example.com/reset-password"
	content := fmt.Sprintf(`<p>Hello,</p><p>Someone has requested a link to change your password for your %s account, and you can do this through the button below.</p><p class="email-action"><a class="email-action-link" href="%s">Reset password</a></p><p class="email-muted">If the button does not work, copy this link into your browser:<br> %s</p><p class="email-muted">The reset link is valid for 10 minutes. If you did not request this, please ignore this email.</p>`,
		html.EscapeString(systemName), resetLink, html.EscapeString(resetLink))
	format, rendered := common.RenderEmail(theme, subject, content, systemName, logo)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": emailThemePreview{
			Theme:   theme,
			Format:  format,
			Content: rendered,
		},
	})
}
