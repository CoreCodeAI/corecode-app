package system_setting

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setSiteOptions(t *testing.T, values map[string]string) {
	t.Helper()
	for _, key := range SiteOptionKeys {
		require.True(t, SetSiteOption(key, values[key]))
	}
	t.Cleanup(func() {
		for _, key := range SiteOptionKeys {
			SetSiteOption(key, "")
		}
	})
}

// corecode.live sets no site option, so its console page must leave the
// renderer exactly as it arrived. The real index.html is the input, so a
// change there that a pattern would rewrite also fails this test.
func TestRenderSiteBrandLeavesThePageUnchangedWithoutSiteOptions(t *testing.T) {
	page, err := os.ReadFile("../../web/index.html")
	require.NoError(t, err)
	setSiteOptions(t, map[string]string{
		"SiteDescription":       "ignored without a theme",
		"CanvasStudioUrl":       "https://canvas.example.com",
		"PriceBoardCurrencies":  "RUB,USD",
		"ConsoleHiddenSurfaces": "corecode_docs",
	})

	assert.Equal(t, string(page), string(RenderSiteBrand(page, "CoreCode")))
}

func TestRenderSiteBrandWritesTheIskraBrand(t *testing.T) {
	page, err := os.ReadFile("../../web/index.html")
	require.NoError(t, err)
	setSiteOptions(t, map[string]string{
		"SiteTheme":           "iskra",
		"SiteDefaultLanguage": "ru",
		"SiteLanguageCookie":  "iskra_lang",
		"SiteDescription":     `Личный кабинет "Искра" & $1`,
	})

	out := string(RenderSiteBrand(page, "Искра <API>"))

	assert.Contains(t, out, `<html lang="ru" data-site-theme="iskra" data-site-default-language="ru" data-site-language-cookie="iskra_lang">`)
	assert.Contains(t, out, `<title>Искра &lt;API&gt;</title>`)
	assert.Contains(t, out, `<meta name="title" content="Искра &lt;API&gt;" />`)
	assert.Contains(t, out, `content="Личный кабинет &#34;Искра&#34; &amp; $1"`)
	assert.Contains(t, out, `<meta name="theme-color" content="#07060a" />`)
	assert.NotContains(t, out, "<title>CoreCode</title>")
	// Only the page's own tag is marked, whatever its comments say about <html>.
	assert.Equal(t, 1, strings.Count(out, `data-site-theme="iskra"`))
}

// The console's theme boot script mentions "<html>" in a comment; only the
// page's own tag is marked.
func TestRenderSiteBrandMarksOnlyThePageTag(t *testing.T) {
	page := []byte("<html lang=\"zh-CN\">\n<script>\n// A site theme the server writes on <html> (data-site-theme) is\n</script>")
	setSiteOptions(t, map[string]string{"SiteTheme": "iskra"})

	assert.Equal(t,
		"<html lang=\"zh-CN\" data-site-theme=\"iskra\">\n<script>\n// A site theme the server writes on <html> (data-site-theme) is\n</script>",
		string(RenderSiteBrand(page, "Iskra")))
}

// A language or cookie alone marks the <html> tag and leaves CoreCode's
// title, description and colour, which only a theme replaces.
func TestRenderSiteBrandWithoutThemeOnlyMarksTheHTMLTag(t *testing.T) {
	page := []byte("<html lang=\"zh-CN\">\n<title>CoreCode</title>\n<meta name=\"theme-color\" content=\"#faf9f5\" />")
	setSiteOptions(t, map[string]string{"SiteLanguageCookie": "iskra_lang"})

	assert.Equal(t,
		"<html lang=\"zh-CN\" data-site-language-cookie=\"iskra_lang\">\n<title>CoreCode</title>\n<meta name=\"theme-color\" content=\"#faf9f5\" />",
		string(RenderSiteBrand(page, "Iskra")))
}

// Every value reaches every console page or the status every visitor reads,
// so anything that could leave an attribute or name an unknown value is refused.
func TestValidateSiteOption(t *testing.T) {
	cases := []struct {
		key, value string
		valid      bool
	}{
		{"SiteTheme", "", true},
		{"SiteTheme", "iskra", true},
		{"SiteTheme", "dark", false},
		{"SiteDefaultLanguage", "ru", true},
		{"SiteDefaultLanguage", "zhCN", true},
		{"SiteDefaultLanguage", "zh-CN", false},
		{"SiteLanguageCookie", "iskra_lang", true},
		{"SiteLanguageCookie", "a=b; path=/", false},
		{"SiteDescription", "Личный кабинет", true},
		{"SiteDescription", "two\nlines", false},
		{"SiteDescription", strings.Repeat("a", 301), false},
		{"CanvasStudioUrl", "https://canvas.iskraapi.com", true},
		{"CanvasStudioUrl", "http://canvas.iskraapi.com", false},
		{"CanvasStudioUrl", "https://canvas.iskraapi.com/\"onload=\"x", false},
		{"PriceBoardCurrencies", "RUB, usd", true},
		{"PriceBoardCurrencies", ",", false},
		{"PriceBoardCurrencies", "RUBLE", false},
		{"PriceBoardCurrencies", "RUB,EUR", false},
		{"ConsoleHiddenSurfaces", "claude_code_banner, model_trace_banner,corecode_docs", true},
		{"ConsoleHiddenSurfaces", "claude_code_banner,enterprise", false},
		{"SystemName", "anything", true},
	}
	for _, tc := range cases {
		err := ValidateSiteOption(tc.key, tc.value)
		if tc.valid {
			assert.NoError(t, err, "%s=%q", tc.key, tc.value)
		} else {
			assert.Error(t, err, "%s=%q", tc.key, tc.value)
		}
	}
}

func TestSiteListsAreTrimmedAndEmptyWhenUnset(t *testing.T) {
	setSiteOptions(t, map[string]string{})
	assert.Equal(t, []string{}, PriceBoardCurrencyList())
	assert.Equal(t, []string{}, ConsoleHiddenSurfaceList())

	setSiteOptions(t, map[string]string{"PriceBoardCurrencies": " rub ,USD,", "ConsoleHiddenSurfaces": " corecode_docs ,, claude_code_banner"})
	assert.Equal(t, []string{"RUB", "USD"}, PriceBoardCurrencyList())
	assert.Equal(t, []string{"corecode_docs", "claude_code_banner"}, ConsoleHiddenSurfaceList())
}
