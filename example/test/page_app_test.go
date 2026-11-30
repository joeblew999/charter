package test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/joeblew999/charter/app"
	"github.com/joeblew999/charter/app/apptest"
	"github.com/joeblew999/charter/example/pages"
	"github.com/joeblew999/charter/example/pages/screens"
)

// seen is whether the element a CSS selector names is on the page as a reader sees it.
func seen(p *apptest.Page, selector string) bool {
	return p.JS(fmt.Sprintf(`String(!!document.querySelector(%q)?.checkVisibility())`, selector)) == "true"
}

// In the app's own phone app (Hotwire Native, which says so in its user agent) a page has no header, no footer and
// no heading: the app's own bars take their place, and its title is the page's heading. What a reader chooses of the
// app itself (Around's Settings) is on the page the app's last tab shows, the sign-in page or the account page, and
// its language is the phone's: the settings name it and lead to where the phone chooses it. In a browser, nothing of
// that changes.
func TestInThePhoneAppTheBarsAreTheApps(t *testing.T) {
	t.Parallel()
	settings := `[data-layout-in-app] a[href="app-settings:"]`

	app := apptest.Browser(t)
	app.Phone()
	app.InApp()
	app.Open("/")
	if got := app.Attr("html", "data-bridge-platform"); got != "ios" {
		t.Fatalf("the page in the app says data-bridge-platform %q, want ios", got)
	}
	if seen(app, "[data-layout-header]") || seen(app, "[data-layout-footer]") {
		t.Error("the page in the app shows the header or the footer under the app's own bars")
	}
	// The app's bar shows the page's title, which is its heading there, so the page leaves the heading out.
	if seen(app, "h1") {
		t.Error("the page in the app shows its heading under the app's bar, which has it")
	}
	if got, want := app.JS(`document.title`), strings.TrimSpace(app.Text("h1")); got != want {
		t.Errorf("the page in the app is titled %q for the app's bar, want its heading %q", got, want)
	}
	// A language the web view kept from a page viewed before (which the bare "/" follows) does not overrule the
	// phone's: a tab's address says its language, and lands on the page in it at its clean address.
	app.Open("/de" + at(pages.Home{}))
	app.Open(at(pages.Home{}) + "?locale=en")
	if lang, path := app.Attr("html", "lang"), app.Path(); lang != "en" || path != at(pages.Home{}) {
		t.Errorf("the English tab, after a German page, is %s at %s", lang, path)
	}
	// The docs' front page lists their pages, as a tab of the app opens on it: the list at the side is in the
	// header's drawer, which the app has not.
	pagesOfDocs := "[data-layout-in-app] li a"
	app.Open(at(screens.DocsIndex{}))
	if !seen(app, pagesOfDocs) {
		t.Error("the docs' front page in the app lists none of their pages")
	}
	// Light or dark is the phone's in the app: a reader's choice kept in the web view (the browser's switch), the
	// other one from the phone's, does not make the page differ from the app's bars. The phone is the machine the
	// test runs on, light or dark.
	phone := app.JS(`matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light"`)
	kept := map[string]string{"dark": "light", "light": "dark"}[phone]
	app.JS(fmt.Sprintf(`(localStorage.setItem("theme", %q), "")`, kept))
	app.Open("/")
	if got := app.JS(`document.documentElement.classList.contains("dark") ? "dark" : "light"`); got != phone {
		t.Errorf("the page in the app is %s on a %s phone, from a choice kept in the web view", got, phone)
	}
	// The app drives the pages through Turbo's contract, which charter/native gives htmx's boost.
	if got := app.JS(`typeof window.Turbo?.registerAdapter`); got != "function" {
		t.Errorf("the page in the app has no window.Turbo for Hotwire Native: %s", got)
	}
	signIn := at(screens.SignInPage{})
	app.Open(signIn)
	if !seen(app, settings) {
		t.Error("the sign-in page in the app has no way to its language")
	}
	app.SignUp(signIn, "In The App")
	app.Open(at(screens.AccountPage{}))
	if !seen(app, settings) {
		t.Error("the account page in the app has no way to its language")
	}

	web := apptest.Browser(t)
	web.Open(signIn)
	if !seen(web, "[data-layout-header]") || seen(web, settings) {
		t.Error("in a browser the sign-in page has no header, or shows what is only the app's")
	}
	if got := web.JS(`typeof window.Turbo`); got != "undefined" {
		t.Errorf("in a browser the page has window.Turbo (%s): charter/native is for the app only", got)
	}
	web.Open(at(screens.DocsIndex{}))
	if !seen(web, "h1") || seen(web, pagesOfDocs) {
		t.Error("in a browser the docs' front page has no heading, or lists their pages as the app does")
	}
}

// The apps ask the Worker for their path configuration as they start, in their language: their tabs (each a page of
// the tree, named in that language), the app's languages, and how an address is shown (a page that must be a page
// load opens as a modal).
func TestTheAppsAskTheWorkerForTheirTabs(t *testing.T) {
	t.Parallel()
	type config struct {
		Settings struct {
			Tabs          []struct{ Title, URL, Symbol string }
			Languages     []struct{ ID, URL string }
			SessionCookie string `json:"session_cookie"`
		}
		Rules []struct {
			Patterns   []string
			Properties map[string]any
		}
	}
	ask := func(path string) config {
		t.Helper()
		var c config
		if err := json.Unmarshal([]byte(apptest.Get(t, path)), &c); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return c
	}
	en, de := ask(app.NativeConfigPath), ask("/de"+app.NativeConfigPath)
	// Each tab says its language, so its first load keeps the phone's.
	if len(en.Settings.Tabs) != 4 || en.Settings.Tabs[0].URL != at(pages.Home{})+"?locale=en" || en.Settings.Tabs[3].URL != at(screens.AccountPage{})+"?locale=en" {
		t.Errorf("the tabs in English are %+v", en.Settings.Tabs)
	}
	if len(de.Settings.Tabs) != 4 || de.Settings.Tabs[0].URL != "/de"+at(pages.Home{})+"?locale=de" || de.Settings.Tabs[0].Title == en.Settings.Tabs[0].Title {
		t.Errorf("the tabs in German are %+v, in English %+v", de.Settings.Tabs, en.Settings.Tabs)
	}
	if len(en.Settings.Languages) < 2 || en.Settings.Languages[0].URL != "/" {
		t.Errorf("the languages are %+v", en.Settings.Languages)
	}
	modal := false
	for _, r := range en.Rules {
		if slices.Contains(r.Patterns, at(screens.Theme{})+"$") && r.Properties["context"] == "modal" {
			modal = true
		}
	}
	if !modal {
		t.Errorf("the theme editor, a page that must be a page load, is not a modal: %+v", en.Rules)
	}
	// The session's cookie, which the apps watch to show every tab again when someone signs in or out.
	if en.Settings.SessionCookie != app.SessionCookie {
		t.Errorf("the apps are told the session's cookie is %q, want %q", en.Settings.SessionCookie, app.SessionCookie)
	}
	// A page is one screen whatever its query says, so a tab's address with its language is the page it lands on.
	if len(en.Rules) == 0 || en.Rules[0].Properties["query_string_presentation"] != "replace" {
		t.Errorf("a page and its query are two screens in the apps: %+v", en.Rules)
	}
	// Signing in is a sheet over the screen it was opened from.
	sheet := false
	for _, r := range en.Rules {
		if slices.Contains(r.Patterns, at(screens.SignInPage{})+"$") && r.Properties["context"] == "modal" {
			sheet = true
		}
	}
	if !sheet {
		t.Errorf("signing in is not a sheet in the apps: %+v", en.Rules)
	}
}
