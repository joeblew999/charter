package test

import (
	"fmt"
	"testing"

	"github.com/joeblew999/charter/app/apptest"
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
}
