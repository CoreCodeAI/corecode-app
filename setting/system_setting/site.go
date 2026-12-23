package system_setting

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

// Site options say which site a deployment serves when one codebase runs more
// than one: CoreCode at corecode.live, Iskra at iskraapi.com. Every option is
// empty by default, and an empty option keeps CoreCode's behaviour, so a
// deployment that sets none of them serves exactly what it served before.
//
// The console reads the options it needs before its first render from
// attributes RenderSiteBrand writes on the <html> tag, and the rest from
// /api/status.
var (
	// SiteTheme is "" (CoreCode) or "iskra".
	SiteTheme = ""
	// SiteDefaultLanguage, such as "ru", is the console language used when
	// the site's language cookie, the visitor's stored pick and the browser's
	// languages name none the console offers; "" leaves upstream's fallback.
	SiteDefaultLanguage = ""
	// SiteLanguageCookie names the cookie the marketing site writes with the
	// visitor's language, read ahead of the console's own pick; "" reads none.
	SiteLanguageCookie = ""
	// SiteDescription is the console page's meta description; "" keeps the
	// one in index.html. Used only when SiteTheme is set.
	SiteDescription = ""
	// CanvasStudioUrl is the Creation Studio origin the console links to; ""
	// keeps the console's built-in studio.
	CanvasStudioUrl = ""
	// PriceBoardCurrencies is a comma list of currency codes the price board
	// offers, the first being its default; "" keeps CNY, USD and HKD.
	PriceBoardCurrencies = ""
	// ConsoleHiddenSurfaces is a comma list of console surface ids to hide.
	// The console owns the ids; the server passes them through.
	ConsoleHiddenSurfaces = ""
)

// SiteName is the name customer-facing messages give the service: CoreCode
// while no SiteTheme is set, whatever SystemName says, and the deployment's
// SystemName otherwise. Messages to AI clients and stored logs read it, so
// corecode.live's wording never depends on its SystemName option.
func SiteName() string {
	if SiteTheme == "" {
		return "CoreCode"
	}
	return common.SystemName
}

// CanvasStudioOrigin is the one origin a studio sign-in code may be sent to:
// CanvasStudioUrl's, or CoreCode's studio while the option is empty.
func CanvasStudioOrigin() string {
	parsed, err := url.Parse(CanvasStudioUrl)
	if CanvasStudioUrl == "" || err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return "https://canvas.corecode.live"
	}
	return parsed.Scheme + "://" + parsed.Host
}

// SiteURL is the origin customer-facing messages link to: corecode.live while
// no SiteTheme is set, and the deployment's ServerAddress otherwise.
func SiteURL() string {
	if SiteTheme == "" {
		return "https://corecode.live"
	}
	return strings.TrimRight(ServerAddress, "/")
}

// SiteOptionKeys lists the options above in the options table.
var SiteOptionKeys = []string{
	"SiteTheme",
	"SiteDefaultLanguage",
	"SiteLanguageCookie",
	"SiteDescription",
	"CanvasStudioUrl",
	"PriceBoardCurrencies",
	"ConsoleHiddenSurfaces",
}

// siteThemeColors holds each theme's browser chrome colour, written into the
// theme-color meta tag before the console runs.
var siteThemeColors = map[string]string{
	"iskra": "#07060a",
}

// siteLanguageHTMLCodes maps the console's language codes to HTML lang values.
var siteLanguageHTMLCodes = map[string]string{
	"zhCN": "zh-CN",
	"zhTW": "zh-TW",
	"en":   "en",
	"fr":   "fr",
	"ru":   "ru",
	"ja":   "ja",
	"ko":   "ko",
	"vi":   "vi",
}

var siteCookieNamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// sitePriceBoardCurrencies are the currencies the price board can show; it
// drops any other code, and a list without RUB prices in yuan.
var sitePriceBoardCurrencies = []string{"USD", "CNY", "HKD", "RUB"}

// siteConsoleSurfaces are the ids the console's ConsoleSurface type defines
// (web/src/lib/site.ts); an id it does not define would hide nothing.
var siteConsoleSurfaces = []string{"claude_code_banner", "model_trace_banner", "corecode_docs"}

// SetSiteOption stores one site option and reports whether key is one.
func SetSiteOption(key string, value string) bool {
	switch key {
	case "SiteTheme":
		SiteTheme = value
	case "SiteDefaultLanguage":
		SiteDefaultLanguage = value
	case "SiteLanguageCookie":
		SiteLanguageCookie = value
	case "SiteDescription":
		SiteDescription = value
	case "CanvasStudioUrl":
		CanvasStudioUrl = value
	case "PriceBoardCurrencies":
		PriceBoardCurrencies = value
	case "ConsoleHiddenSurfaces":
		ConsoleHiddenSurfaces = value
	default:
		return false
	}
	return true
}

// ValidateSiteOption checks a site option before it is saved. Values reach
// every console page, so each must have its exact format; "" is always valid.
// It returns nil for keys that are not site options.
func ValidateSiteOption(key string, value string) error {
	if value == "" {
		return nil
	}
	switch key {
	case "SiteTheme":
		if _, ok := siteThemeColors[value]; !ok {
			return fmt.Errorf("SiteTheme must be empty or iskra")
		}
	case "SiteDefaultLanguage":
		if _, ok := siteLanguageHTMLCodes[value]; !ok {
			return fmt.Errorf("SiteDefaultLanguage must be a console language code such as ru, en or zhCN")
		}
	case "SiteLanguageCookie":
		if !siteCookieNamePattern.MatchString(value) {
			return fmt.Errorf("SiteLanguageCookie must be a cookie name of letters, digits, _ and -")
		}
	case "SiteDescription":
		if len([]rune(value)) > 300 || strings.ContainsAny(value, "\r\n") {
			return fmt.Errorf("SiteDescription must be one line of at most 300 characters")
		}
	case "CanvasStudioUrl":
		parsed, err := url.Parse(value)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil ||
			strings.ContainsAny(value, "\"'<>`\\ \t\r\n") {
			return fmt.Errorf("CanvasStudioUrl must be an absolute https URL")
		}
	case "PriceBoardCurrencies":
		codes := splitSiteList(value)
		if len(codes) == 0 {
			return fmt.Errorf("PriceBoardCurrencies must list currency codes such as RUB,USD")
		}
		for _, code := range codes {
			if !slices.Contains(sitePriceBoardCurrencies, strings.ToUpper(code)) {
				return fmt.Errorf("PriceBoardCurrencies: %q is not one of %s", code, strings.Join(sitePriceBoardCurrencies, ", "))
			}
		}
	case "ConsoleHiddenSurfaces":
		for _, id := range splitSiteList(value) {
			if !slices.Contains(siteConsoleSurfaces, id) {
				return fmt.Errorf("ConsoleHiddenSurfaces: %q is not one of %s", id, strings.Join(siteConsoleSurfaces, ", "))
			}
		}
	}
	return nil
}

// PriceBoardCurrencyList returns PriceBoardCurrencies as upper-case codes, or
// an empty list when unset.
func PriceBoardCurrencyList() []string {
	codes := splitSiteList(PriceBoardCurrencies)
	for i, code := range codes {
		codes[i] = strings.ToUpper(code)
	}
	return codes
}

// ConsoleHiddenSurfaceList returns ConsoleHiddenSurfaces as a list, or an
// empty list when unset.
func ConsoleHiddenSurfaceList() []string {
	return splitSiteList(ConsoleHiddenSurfaces)
}

func splitSiteList(value string) []string {
	items := []string{}
	for item := range strings.SplitSeq(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

var (
	htmlTagPattern         = regexp.MustCompile(`<html\b[^>]*>`)
	htmlLangPattern        = regexp.MustCompile(`\slang="[^"]*"`)
	titlePattern           = regexp.MustCompile(`<title>[^<]*</title>`)
	metaTitlePattern       = regexp.MustCompile(`(<meta\s+name="title"\s+content=")[^"]*(")`)
	metaDescriptionPattern = regexp.MustCompile(`(<meta\s+name="description"\s+content=")[^"]*(")`)
	metaThemeColorPattern  = regexp.MustCompile(`(<meta\s+name="theme-color"\s+content=")[^"]*(")`)
)

// RenderSiteBrand writes the site options into a console index.html. With
// every site option empty it returns page unchanged, byte for byte. Otherwise
// it puts data-site-theme, data-site-default-language and
// data-site-language-cookie on the <html> tag for each option set, and lang
// for the default language; with SiteTheme set it also names the page after
// systemName and writes SiteDescription and the theme's colour.
func RenderSiteBrand(page []byte, systemName string) []byte {
	theme, language, cookie := SiteTheme, SiteDefaultLanguage, SiteLanguageCookie
	if theme == "" && language == "" && cookie == "" {
		return page
	}
	// Only the first match is the page's tag: a later "<html>" is text, such
	// as a comment in the theme boot script.
	out := page
	if at := htmlTagPattern.FindIndex(page); at != nil {
		rendered := strings.TrimSuffix(string(page[at[0]:at[1]]), ">")
		if code, ok := siteLanguageHTMLCodes[language]; ok {
			rendered = htmlLangPattern.ReplaceAllString(rendered, "")
			rendered += ` lang="` + code + `"`
		}
		for _, attribute := range []struct{ name, value string }{
			{"data-site-theme", theme},
			{"data-site-default-language", language},
			{"data-site-language-cookie", cookie},
		} {
			if attribute.value != "" {
				rendered += " " + attribute.name + `="` + html.EscapeString(attribute.value) + `"`
			}
		}
		out = slices.Concat(page[:at[0]], []byte(rendered+">"), page[at[1]:])
	}
	if theme == "" {
		return out
	}
	name := html.EscapeString(systemName)
	out = titlePattern.ReplaceAllLiteral(out, []byte("<title>"+name+"</title>"))
	out = replaceMetaContent(out, metaTitlePattern, name)
	if SiteDescription != "" {
		out = replaceMetaContent(out, metaDescriptionPattern, html.EscapeString(SiteDescription))
	}
	if color, ok := siteThemeColors[theme]; ok {
		out = replaceMetaContent(out, metaThemeColorPattern, color)
	}
	return out
}

// replaceMetaContent sets the content of the meta tag pattern matches. The
// value is already escaped and is written literally, so a "$" in it is text.
func replaceMetaContent(page []byte, pattern *regexp.Regexp, value string) []byte {
	return pattern.ReplaceAllFunc(page, func(match []byte) []byte {
		parts := pattern.FindSubmatch(match)
		return append(append(append([]byte{}, parts[1]...), value...), parts[2]...)
	})
}
