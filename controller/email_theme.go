package controller

import (
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
)

type emailThemePreview struct {
	Theme   string `json:"theme"`
	Format  string `json:"format"`
	Content string `json:"content"`
}

type emailThemeCustomizationUpdateRequest struct {
	Theme  string            `json:"theme"`
	Kind   string            `json:"kind"`
	Lang   string            `json:"lang"`
	Images map[string]string `json:"images"`
	Texts  map[string]string `json:"texts"`
}

// GetEmailThemePreview renders a sample email for a theme, template kind and
// email language without sending anything.
func GetEmailThemePreview(c *gin.Context) {
	theme := c.Query("theme")
	if !common.IsValidEmailTheme(theme) {
		common.ApiError(c, common.NewMessage("Unsupported email theme"))
		return
	}
	kind, ok := common.ParsePreviewEmailTemplateKind(c.Query("kind"))
	if !ok {
		common.ApiError(c, common.NewMessage("Unsupported email template"))
		return
	}
	lang, ok := common.ParseEmailLanguage(c.Query("lang"))
	if !ok {
		common.ApiError(c, common.NewMessage("Unsupported email language"))
		return
	}
	common.OptionMapRWMutex.RLock()
	systemName := common.SystemName
	logo := common.Logo
	footer := common.Footer
	serverAddress := system_setting.ServerAddress
	common.OptionMapRWMutex.RUnlock()
	docsLink := operation_setting.GetGeneralSetting().DocsLink
	data := service.BuildEmailThemePreviewData(theme, kind, lang, systemName, serverAddress, docsLink)
	data.SystemName = systemName
	data.LogoURL = logo
	data.FooterHTML = footer
	common.ApplyEmailTemplateImageOverrides(theme, &data)
	format, rendered := common.RenderEmail(theme, data)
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

// GetEmailThemeCustomization returns the editable image/text schema and
// effective values for one theme, template kind and email language.
func GetEmailThemeCustomization(c *gin.Context) {
	theme := c.Query("theme")
	if !common.IsValidEmailTheme(theme) {
		common.ApiError(c, common.NewMessage("Unsupported email theme"))
		return
	}
	kind, ok := common.ParsePreviewEmailTemplateKind(c.Query("kind"))
	if !ok {
		common.ApiError(c, common.NewMessage("Unsupported email template"))
		return
	}
	lang, ok := common.ParseEmailLanguage(c.Query("lang"))
	if !ok {
		common.ApiError(c, common.NewMessage("Unsupported email language"))
		return
	}
	common.OptionMapRWMutex.RLock()
	logo := common.Logo
	common.OptionMapRWMutex.RUnlock()
	payload, err := service.BuildEmailThemeCustomizationResponse(theme, kind, lang, logo)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, payload)
}

// UpdateEmailThemeCustomization validates and persists image/text overrides and
// returns the refreshed GET payload.
func UpdateEmailThemeCustomization(c *gin.Context) {
	var request emailThemeCustomizationUpdateRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
		return
	}
	if !common.IsValidEmailTheme(request.Theme) {
		common.ApiError(c, common.NewMessage("Unsupported email theme"))
		return
	}
	kind, ok := common.ParsePreviewEmailTemplateKind(request.Kind)
	if !ok {
		common.ApiError(c, common.NewMessage("Unsupported email template"))
		return
	}
	lang, ok := common.ParseEmailLanguage(request.Lang)
	if !ok {
		common.ApiError(c, common.NewMessage("Unsupported email language"))
		return
	}
	common.OptionMapRWMutex.RLock()
	logo := common.Logo
	common.OptionMapRWMutex.RUnlock()
	payload, err := service.UpdateEmailThemeCustomization(request.Theme, kind, lang, request.Images, request.Texts, logo)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, payload)
}
