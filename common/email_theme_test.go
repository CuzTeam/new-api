package common

import (
	"maps"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setEmailThemeForTest(t *testing.T, theme string) {
	t.Helper()
	OptionMapRWMutex.Lock()
	original := OptionMap
	OptionMap = maps.Clone(original)
	if OptionMap == nil {
		OptionMap = make(map[string]string)
	}
	OptionMap["EmailTheme"] = theme
	OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		OptionMapRWMutex.Lock()
		OptionMap = original
		OptionMapRWMutex.Unlock()
	})
}

func TestRenderEmailThemes(t *testing.T) {
	const subject = "Verify your email"
	const content = `<p>Hello,</p><p>Your verification code is <strong>123456</strong>.</p>`
	themes := []struct {
		id      string
		markers []string
	}{
		{EmailThemeBarebone, []string{"background-color:#F3F4F6;", "max-width:640px;background-color:#FFFFFF;", "padding:48px 40px 56px 40px;", "font-size:28px;", "background-color:#14171E;color:#FFFFFF;", "border-radius:8px;"}},
		{EmailThemeMatte, []string{"background-color:#FBFCFB;", "border:1px solid #D8E1D4;border-radius:8px;", "font-size:48px;", "background-color:#103B05;color:#FFFFFF;", "padding:14px 20px;"}},
		{EmailThemeProtocol, []string{"background-color:#212121;", "background-color:#131313;", "font-size:52px;", "text-transform:uppercase;", "background-color:#FFFFFF;color:#131313;", "border-top:1px solid #2B2B2B;"}},
		{EmailThemeStudio, []string{"background-color:#F6F6F6;", "font-size:40px;", "background-color:#FFFFFF;color:#1F2222;", "border:1px solid #E8E9E9;", "padding:80px 24px;"}},
	}
	rendered := make(map[string]string, len(themes))
	for _, theme := range themes {
		t.Run(theme.id, func(t *testing.T) {
			format, body := RenderEmail(theme.id, subject, content, "New API", "https://example.com/logo.png")
			require.Equal(t, "html", format)
			assert.True(t, strings.HasPrefix(body, "<!DOCTYPE html>"))
			assert.Contains(t, body, `<title>Verify your email</title>`)
			assert.Contains(t, body, content)
			assert.Contains(t, body, `role="presentation"`)
			assert.Contains(t, body, "New API")
			assert.Contains(t, body, "<img ")
			assert.Contains(t, body, "https://example.com/logo.png")
			assert.Contains(t, body, "&copy; New API")
			assert.Contains(t, body, ".email-action a{")
			for _, marker := range theme.markers {
				assert.Contains(t, body, marker)
			}
			assert.NotContains(t, body, `lang="en"`)
			assert.NotContains(t, body, "All rights reserved")
			assert.NotContains(t, body, "This email was sent")
			rendered[theme.id] = body
		})
	}
	require.Len(t, rendered, len(themes))
	seen := make(map[string]string, len(rendered))
	for theme, body := range rendered {
		if other, exists := seen[body]; exists {
			t.Errorf("themes %s and %s render the same document", theme, other)
		}
		seen[body] = theme
	}
}

func TestRenderEmailThemesWithoutLogoUseBrandInitial(t *testing.T) {
	for _, theme := range []string{EmailThemeBarebone, EmailThemeMatte, EmailThemeProtocol, EmailThemeStudio} {
		t.Run(theme, func(t *testing.T) {
			_, body := RenderEmail(theme, "Subject", "<p>Body</p>", "New API", "")
			assert.NotContains(t, body, "<img")
			assert.Contains(t, body, ">N</span>")
		})
	}
}

func TestRenderPlainEmailPreservesTextBreaksAndLinks(t *testing.T) {
	content := `<style>.hidden{color:red}</style><script>alert("script text")</script>` +
		`<p>First &amp; second<br>line two</p>` +
		`<p>Visit <a href="https://example.com/a?x=1&amp;y=2">the site</a>.</p>` +
		`<p>Same <a href="https://example.com/same">https://example.com/same</a></p>`
	format, body := RenderEmail(EmailThemePlain, "Subject", content, "New API", "https://example.com/logo.png")
	require.Equal(t, "text", format)
	assert.Equal(t, "First & second\nline two\n\nVisit the site (https://example.com/a?x=1&y=2).\n\nSame https://example.com/same", body)
	for _, forbidden := range []string{"<p", "<a ", "<style", "<script", "alert(", "color:red", "<strong", "<!DOCTYPE", "New API", "logo.png"} {
		assert.NotContains(t, body, forbidden)
	}
}

func TestRenderEmailEscapesAdminFieldsAndOnlyEmitsHTTPLogos(t *testing.T) {
	subject := `<script>alert("subject")</script>`
	systemName := `<b>Shop & Co</b>`
	content := `<p>Trusted <strong>content</strong></p>`
	logo := `https://example.com/logo.png?a=1&b=2"'`
	for _, theme := range []string{EmailThemeBarebone, EmailThemeMatte, EmailThemeProtocol, EmailThemeStudio} {
		t.Run(theme, func(t *testing.T) {
			format, body := RenderEmail(theme, subject, content, systemName, logo)
			require.Equal(t, "html", format)
			assert.Contains(t, body, "&lt;script&gt;alert(&#34;subject&#34;)&lt;/script&gt;")
			assert.NotContains(t, body, subject)
			assert.Contains(t, body, "&lt;b&gt;Shop &amp; Co&lt;/b&gt;")
			assert.NotContains(t, body, systemName)
			assert.Contains(t, body, `alt="&lt;b&gt;Shop &amp; Co&lt;/b&gt;"`)
			assert.NotContains(t, body, "&amp;lt;b&amp;gt;")
			assert.Contains(t, body, "&copy; &lt;b&gt;Shop &amp; Co&lt;/b&gt;")
			assert.Contains(t, body, content)
			assert.Contains(t, body, `<img src="https://example.com/logo.png?a=1&amp;b=2&#34;&#39;"`)
		})
	}

	for _, invalidLogo := range []string{
		"",
		"javascript:alert(1)",
		"data:image/png;base64,AAAA",
		"//example.com/logo.png",
		"ftp://example.com/logo.png",
		"https://",
		"not a url",
	} {
		t.Run("invalid logo "+invalidLogo, func(t *testing.T) {
			_, body := RenderEmail(EmailThemeMatte, subject, content, systemName, invalidLogo)
			assert.NotContains(t, body, "<img")
			if invalidLogo != "" {
				assert.NotContains(t, body, invalidLogo)
			}
		})
	}
	for _, validLogo := range []string{"http://example.com/logo.png", "https://cdn.example.com/logo.png"} {
		t.Run("valid logo "+validLogo, func(t *testing.T) {
			_, body := RenderEmail(EmailThemeMatte, subject, content, systemName, validLogo)
			assert.Contains(t, body, `<img src="`+validLogo+`"`)
		})
	}
}

func TestEmailThemeValidationAndFallback(t *testing.T) {
	for _, theme := range []string{EmailThemePlain, EmailThemeBarebone, EmailThemeMatte, EmailThemeProtocol, EmailThemeStudio} {
		assert.True(t, IsValidEmailTheme(theme), theme)
	}
	for _, theme := range []string{"", "Plain", "unknown", "plain ", "html"} {
		assert.False(t, IsValidEmailTheme(theme), theme)
		assert.Equal(t, EmailThemePlain, ResolveEmailTheme(theme))
	}

	for _, theme := range []string{"", "unknown"} {
		format, body := RenderEmail(theme, "Subject", "<p>123456</p>", "New API", "https://example.com/logo.png")
		assert.Equal(t, "text", format)
		assert.Equal(t, "123456", body)
	}
}
