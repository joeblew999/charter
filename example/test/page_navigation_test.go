package test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/joeblew999/charter/app/apptest"
	"github.com/joeblew999/charter/example/env"
	"github.com/joeblew999/charter/example/pages"
	"github.com/joeblew999/charter/example/pages/screens"
	"github.com/joeblew999/charter/example/sdk/go/option"
)

// A link to another page of the app shows it with no page load: the document stays, and the next page's body takes
// the place of this one's (app.Body). What must be a page load still is one.

// marked puts a mark on a page's document, and sameDocument says whether it is still there: a page load makes a new
// document, which has none.
func marked(p *apptest.Page) { p.JS(`(window.__sameDocument = true, "marked")`) }

func sameDocument(p *apptest.Page) bool {
	return p.JS(`String(window.__sameDocument === true)`) == "true"
}

// arrives waits until a page is at path, and fails with where it is when it does not get there.
func arrives(t *testing.T, p *apptest.Page, path string) {
	t.Helper()
	for start := time.Now(); time.Since(start) < 10*time.Second; time.Sleep(100 * time.Millisecond) {
		if p.Path() == path {
			return
		}
	}
	t.Fatalf("the page is at %s, want %s", p.Path(), path)
}

// shown is the link to path that the page shows: the header has each way to a page twice, in itself and in its
// menu's drawer for a window with no room, and main may have one too.
func shown(path string) string {
	return fmt.Sprintf(`:is([data-layout-links], main) a[href=%q]`, path)
}

// follow clicks the link to path that the page shows.
func follow(p *apptest.Page, path string) {
	p.Click(shown(path))
}

func TestALinkShowsTheNextPageWithNoPageLoad(t *testing.T) {
	t.Parallel()
	page := apptest.Browser(t)
	page.Open("/")
	marked(page)
	home := page.JS(`document.title`)

	// To another page of the same layout: the same document, the new page's heading and title, the header's mark
	// on the page it is now.
	built := at(pages.BuiltIndex{})
	follow(page, built)
	arrives(t, page, built)
	if !sameDocument(page) {
		t.Fatal("a link to another page of the app loaded a new document")
	}
	// The page's own title comes with it, once it is in place.
	title := home
	for start := time.Now(); time.Since(start) < 5*time.Second && title == home; time.Sleep(100 * time.Millisecond) {
		title = page.JS(`document.title`)
	}
	if title == home || title == "" {
		t.Errorf("the title after the link is %q, as on the page before", title)
	}
	if current := page.JS(fmt.Sprintf(`document.querySelector('[data-layout-links] a[href=%q]')?.dataset.variant ?? ""`, built)); current != "secondary" {
		t.Errorf("the header marks the page it is on as %q, want secondary", current)
	}

	// Back shows the page that was there, in the same document.
	page.JS(`(history.back(), "back")`)
	arrives(t, page, "/")
	if !sameDocument(page) {
		t.Error("Back loaded a new document")
	}
	page.WaitText("h1", "")

	// To a page of another layout of the app (the docs'), still no page load.
	docs := at(screens.DocsIndex{})
	follow(page, docs)
	arrives(t, page, docs)
	page.WaitText("#doc h1", "")
	if !sameDocument(page) {
		t.Error("a link to the docs loaded a new document")
	}
}

// A page's list keeps itself current when the page was arrived at by a link, as when it was loaded: its stream is
// opened as the page is put in place.
func TestAPageArrivedAtByALinkIsLive(t *testing.T) {
	t.Parallel()
	page := apptest.Browser(t)
	page.Open(at(pages.BuiltIndex{}))
	marked(page)
	follow(page, at(pages.Home{}))
	arrives(t, page, at(pages.Home{}))
	if !sameDocument(page) {
		t.Fatal("the link home loaded a new document")
	}
	body := "after a link at " + time.Now().Format(time.RFC3339Nano)
	write(t, sdk(t, option.WithToken(apptest.Secret(t, env.WRITE_TOKEN))), body)
	page.WaitText(el(pages.Home.List), body)
}

// Signing in is reached as any page is, and keeps the document from the link to the sign-in page to signing out:
// the page's script runs when htmx puts the page in place, and the header after each step is whoever is asking
// then.
func TestSigningInAndOutKeepsTheDocument(t *testing.T) {
	t.Parallel()
	page := apptest.Browser(t)
	page.Open("/")
	marked(page)
	signIn := at(screens.SignInPage{})
	follow(page, signIn)
	arrives(t, page, signIn)
	if !sameDocument(page) {
		t.Fatal("the link to the sign-in page loaded a new document")
	}
	page.SignUp(signIn, "Kept Document")
	if !sameDocument(page) {
		t.Fatal("signing up loaded a new document")
	}
	page.Click("#account-link")
	arrives(t, page, at(screens.AccountPage{}))
	// Signed out, the account page takes its place, and asks to sign in.
	page.Click("#sign-out")
	arrives(t, page, signIn)
	page.WaitText("#sign-in-link", "Sign in")
	if !sameDocument(page) {
		t.Error("the account page or signing out loaded a new document")
	}
}

// Leaving, by the account page's line to the page that deletes it and that page's form, keeps the document too, and
// the header is no one's.
func TestLeavingKeepsTheDocument(t *testing.T) {
	t.Parallel()
	page := apptest.Browser(t)
	page.SignUp(at(screens.SignInPage{}), "Leaves By Its Form")
	marked(page)
	page.Click("#account-link")
	arrives(t, page, at(screens.AccountPage{}))
	page.Click("#account-delete")
	arrives(t, page, at(screens.AccountDelete{}))
	page.Click("#leave button[type=submit]")
	arrives(t, page, at(screens.SignInPage{}))
	page.WaitText("#sign-in-link", "Sign in")
	if !sameDocument(page) {
		t.Error("leaving loaded a new document")
	}
}

// becomes waits until a JavaScript expression on the page says want, and fails with what it says when it does not:
// the address changes as htmx starts to put a page in place, and what the page is follows.
func becomes(t *testing.T, p *apptest.Page, expression, want string) {
	t.Helper()
	got := ""
	for start := time.Now(); time.Since(start) < 10*time.Second; time.Sleep(100 * time.Millisecond) {
		if got = p.JS(expression); got == want {
			return
		}
	}
	t.Fatalf("%s is %q, want %q", expression, got, want)
}

// A page reached by a link is as that page loaded would be, down to the document's own elements: <body>'s
// attributes (its layout) and <html>'s (its language and direction), however htmx put it in place.
func TestAPageReachedByALinkIsAsItLoads(t *testing.T) {
	t.Parallel()
	page := apptest.Browser(t)
	const body = `document.body.dataset.layout + " " + document.body.className`
	const html = `document.documentElement.lang + " " + document.documentElement.dir`
	built := at(pages.BuiltIndex{})
	page.Open(built)
	loaded := page.JS(body)

	// From the theme screen, whose body is a workspace's: the height of the window, and nothing seen past it.
	page.Open(at(screens.Theme{}))
	marked(page)
	follow(page, built)
	arrives(t, page, built)
	becomes(t, page, body, loaded)

	// In another language, put in place by htmx as a redirect has it (HX-Location), and as a shell that drives
	// the pages will: the page is in that language and its direction. From a tab that has seen no other language,
	// whose "/" is the source language's.
	page.Open("/")
	english := page.JS(html)
	marked(page)
	page.JS(`(htmx.ajax("GET", "/ar/", { push: "true" }), "")`)
	arrives(t, page, "/ar/")
	becomes(t, page, html, "ar rtl")
	if !sameDocument(page) {
		t.Error("htmx putting the page in place loaded a new document")
	}
	if english == "ar rtl" {
		t.Error("the tab began in Arabic: the page put in place showed nothing")
	}
}

// What must be a page load is one: a link to another language, since following one chooses it.
func TestWhatMustBeAPageLoadIsOne(t *testing.T) {
	t.Parallel()
	page := apptest.Browser(t)
	// The language chosen is kept, and every link after it is that language's.
	page.Open("/")
	marked(page)
	page.Click(`footer a[hreflang=de]`)
	arrives(t, page, "/de/")
	if sameDocument(page) {
		t.Error("a link to another language kept the document: a press on it would have chosen the language")
	}
	if lang := page.Attr("html", "lang"); lang != "de" {
		t.Errorf("<html lang> is %q after the link to German", lang)
	}
}

// asked is how many times a page has asked for path since it loaded, as the browser counts its requests.
func askedFor(p *apptest.Page, path string) string {
	return p.JS(fmt.Sprintf(`String(performance.getEntriesByType("resource").filter(e => new URL(e.name).pathname === %q).length)`, path))
}

// press presses a link without letting go: what a pointer does before a click is done.
func press(p *apptest.Page, selector string) {
	p.JS(fmt.Sprintf(`(document.querySelector(%q).dispatchEvent(new MouseEvent("mousedown", {bubbles: true, cancelable: true, button: 0})), "pressed")`, selector))
}

// The next page is asked for when its link is pressed, before the click is done, and the click uses that answer:
// one request, not two. A link to another language is not asked for on a press: following one chooses the language.
func TestAPressedLinkIsAskedForOnce(t *testing.T) {
	t.Parallel()
	page := apptest.Browser(t)
	page.Open("/")
	built := at(pages.BuiltIndex{})
	link := shown(built)

	press(page, `footer a[hreflang=de]`)
	press(page, link)
	// Until the answer to the press is in: how long that is is the Worker's to say (a new instance takes a second).
	n := askedFor(page, built)
	for start := time.Now(); n == "0" && time.Since(start) < 20*time.Second; n = askedFor(page, built) {
		time.Sleep(100 * time.Millisecond)
	}
	if n != "1" {
		t.Fatalf("pressing the link asked for %s %s times, want once", built, n)
	}
	if n := askedFor(page, "/de/"); n != "0" {
		t.Errorf("pressing the link to German asked for it %s times: it must not be asked for until it is followed", n)
	}
	if page.Path() != "/" {
		t.Fatalf("a press alone went to %s", page.Path())
	}
	page.Click(link)
	arrives(t, page, built)
	time.Sleep(500 * time.Millisecond)
	if n := askedFor(page, built); n != "1" {
		t.Errorf("after the click %s was asked for %s times, want the once of the press", built, n)
	}
}

// An address nothing answers, and a page someone may not open, are pages of the app for a reader: in its layout,
// with its header, saying what happened. A program that asks is told in the API's own words.
func TestAnErrorIsAPageOfTheApp(t *testing.T) {
	t.Parallel()
	page := apptest.Browser(t)
	page.Open("/no-such-page")
	page.WaitText("#heading", "Not Found")
	if !page.Has("[data-layout-header] [data-layout-links] a") {
		t.Error("the page for an address that is not there has no header of the app's")
	}
	page.Fits()
	page.SignUp(at(screens.SignInPage{}), "Not An Admin")
	page.Open(at(screens.AdminOverview{}))
	page.WaitText("#heading", "Forbidden")
	page.WaitText("#about", "admin")
	res, err := http.Get(apptest.Base(t) + "/no-such-page")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if kind := res.Header.Get("Content-Type"); res.StatusCode != http.StatusNotFound || strings.Contains(kind, "text/html") {
		t.Errorf("a program asking for an address that is not there got HTTP %d as %s", res.StatusCode, kind)
	}
}
