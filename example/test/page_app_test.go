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

// In the app's own phone app (Hotwire Native, which says so in its user agent) a page has no header and no footer:
// the app's own bars take their place. What a reader chooses of the app itself (Around's Settings) is on the page
// the app's last tab shows, the sign-in page or the account page. In a browser, nothing of that changes.
func TestInThePhoneAppTheBarsAreTheApps(t *testing.T) {
	t.Parallel()
	settings := "[data-layout-in-app] nav"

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
	// Light or dark is the phone's in the app: a reader's choice kept in the web view (the browser's switch) does not
	// make the page dark under the app's light bars.
	app.JS(`(localStorage.setItem("theme", "dark"), "")`)
	app.Open("/")
	if got := app.Attr("html", "class"); strings.Contains(got, "dark") {
		t.Errorf("the page in the app is dark on a light phone, from a choice kept in the web view: <html class=%q>", got)
	}
	// The app drives the pages through Turbo's contract, which charter/native gives htmx's boost.
	if got := app.JS(`typeof window.Turbo?.registerAdapter`); got != "function" {
		t.Errorf("the page in the app has no window.Turbo for Hotwire Native: %s", got)
	}
	signIn := at(screens.SignInPage{})
	app.Open(signIn)
	if !seen(app, settings) {
		t.Error("the sign-in page in the app has no languages to choose")
	}
	app.SignUp(signIn, "In The App")
	app.Open(at(screens.AccountPage{}))
	if !seen(app, settings) {
		t.Error("the account page in the app has no languages to choose")
	}

	web := apptest.Browser(t)
	web.Open(signIn)
	if !seen(web, "[data-layout-header]") || seen(web, settings) {
		t.Error("in a browser the sign-in page has no header, or shows what is only the app's")
	}
	if got := web.JS(`typeof window.Turbo`); got != "undefined" {
		t.Errorf("in a browser the page has window.Turbo (%s): charter/native is for the app only", got)
	}
}

// The apps ask the Worker for their path configuration as they start, in their language: their tabs (each a page of
// the tree, named in that language), the app's languages, and how an address is shown (a page that must be a page
// load opens as a modal).
func TestTheAppsAskTheWorkerForTheirTabs(t *testing.T) {
	t.Parallel()
	type config struct {
		Settings struct {
			Tabs      []struct{ Title, URL, Symbol string }
			Languages []struct{ ID, URL string }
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
	if len(en.Settings.Tabs) != 4 || en.Settings.Tabs[0].URL != at(pages.Home{}) || en.Settings.Tabs[3].URL != at(screens.AccountPage{}) {
		t.Errorf("the tabs in English are %+v", en.Settings.Tabs)
	}
	if len(de.Settings.Tabs) != 4 || de.Settings.Tabs[0].URL != "/de"+at(pages.Home{}) || de.Settings.Tabs[0].Title == en.Settings.Tabs[0].Title {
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
}
