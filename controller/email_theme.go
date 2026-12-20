package controller

import (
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
	const subject = "Verify your email address"
	const content = `<p>Hello,</p><p>Please use the verification code below to verify your email address:</p><p><strong>123456</strong></p><p>This code expires in 10 minutes. If you did not request this email, you can ignore it.</p><p><a href="https://example.com/">Open the console</a></p>`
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
