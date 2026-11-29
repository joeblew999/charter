package letter

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// A page of the example as its Worker answers it, and the stylesheet it links to (gsxui's, Tailwind 4): as a
// message it has every style on its elements, in the CSS a mail program reads, and nothing a mail program drops.
func TestAPageOfTheAppAsAMessage(t *testing.T) {
	page, err := os.ReadFile("testdata/page.html")
	if err != nil {
		t.Fatal(err)
	}
	css, err := os.ReadFile("testdata/main.css")
	if err != nil {
		t.Fatal(err)
	}
	asked := ""
	out, err := Inline(string(page), "https://notes.example.com/de/built/", func(href string) string {
		asked = href
		return string(css)
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(asked, "/assets/main-") {
		t.Errorf("the page's stylesheet was asked for as %q", asked)
	}
	for _, left := range []string{"var(", "oklch(", "calc(", "color-mix(", "rem;", "flex", "grid", "gap:", "<script", "<link", "<style", "<svg", "<button", `class="`, ` id="`, "data-", "hx-", "@layer", "--tw-"} {
		if n := strings.Count(out, left); n > 0 {
			at := strings.Index(out, left)
			t.Errorf("%d of %q are left in the message, the first in: %s", n, left, out[max(0, at-120):min(len(out), at+120)])
		}
	}
	if n := strings.Count(out, `style="`); n < 60 {
		t.Errorf("%d elements have their styles, of a page with some 70", n)
	}
	has := func(what, element, declaration string) {
		t.Helper()
		tag := regexp.MustCompile(element).FindString(out)
		if !strings.Contains(tag, declaration) {
			t.Errorf("%s has no %q: %s", what, declaration, tag)
		}
	}
	// What the page looks like, read off a few of its elements: the heading's size and weight, a card's border and
	// corners, a badge's ground, a quieter line's colour, and a link that is whole.
	has("the heading", `<h1[^>]*>`, "font-size: 24px")
	has("the heading", `<h1[^>]*>`, "font-weight: 600")
	has("the page", `<body[^>]*>`, "background-color: rgb(255, 255, 255)")
	has("the page", `<body[^>]*>`, "color: rgb(10, 10, 10)")
	has("a line about the page", `<p[^>]*>Alles`, "color: rgb(115, 115, 115)")
	if !strings.Contains(out, `href="https://notes.example.com/de/built/attachments"`) {
		t.Error("a link of the page is not whole in the message")
	}
	if !regexp.MustCompile(`<span[^>]*background-color: rgb\(245, 245, 245\)[^>]*>R2`).MatchString(out) {
		t.Errorf("a badge has not the light ground of its theme: %s", regexp.MustCompile(`<span[^>]*>R2`).FindString(out))
	}
	if !regexp.MustCompile(`<li[^>]*border-[a-z-]*: 1px[^>]*>`).MatchString(out) && !regexp.MustCompile(`<li[^>]*border-width: 1px[^>]*>`).MatchString(out) {
		t.Errorf("a card has no border: %s", regexp.MustCompile(`<li[^>]*>`).FindString(out))
	}
	if !strings.Contains(out, `<html lang="de" dir="ltr"`) || !strings.Contains(out, "<title>So ist es gebaut</title>") {
		t.Errorf("the message has not the page's language and title: %.300s", out)
	}
	if testing.Verbose() {
		os.WriteFile("testdata/out.html", []byte(out), 0o644)
	}
}

func TestEachStep(t *testing.T) {
	if got := flatten(`@layer theme,base;@layer base{a{color:red}@layer inner{b{color:blue}}}c{color:green}`); got != `a{color:red}b{color:blue}c{color:green}` {
		t.Errorf("layers: %s", got)
	}
	if got := defaults(`@property --tw-border-style{syntax:"*";inherits:false;initial-value:solid}@property --tw-shadow{syntax:"*";inherits:false}`); got != "*{--tw-border-style:solid;}\n" {
		t.Errorf("defaults: %q", got)
	}
	for in, want := range map[string]string{
		"color: oklch(97% 0 0)":                                                     "color: rgb(245, 245, 245)",
		"color: oklch(14.5% 0 0)":                                                   "color: rgb(10, 10, 10)",
		"color: oklch(57.7% .245 27.325)":                                           "color: rgb(231, 0, 11)",
		"border-color: oklch(1 0 0 / 10%)":                                          "border-color: rgba(255, 255, 255, 0.1)",
		"margin-top: calc(.25rem * 4)":                                              "margin-top: 16px",
		"display: flex; flex-direction: column; gap: 1rem; padding: 4px":            "display: block; padding: 4px",
		"line-height: calc(2 / 1.5)":                                                "line-height: 1.333",
		"border-radius: calc(.625rem - 2px)":                                        "border-radius: 8px",
		"width: calc(100% - 2rem)":                                                  "",
		"padding-inline: 1rem":                                                      "padding-left: 16px; padding-right: 16px",
		"min-height: 100svh; color: red":                                            "color: red",
		"display: inline-flex; height: 2rem; line-height: 1.4; align-items: center": "display: inline-block; height: 32px; line-height: 32px",
		"display: inline-flex; gap: 4px":                                            "display: inline-block",
		"margin-inline-start: 4px":                                                  "margin-left: 4px",
		"--tw-shadow: 0 0 #0000; transition: all .15s":                              "",
		"border-style: var(--tw-border-style)":                                      "",
		"font-family: \"Geist Variable\", a;b: c":                                   "font-family: \"Geist Variable\", a; b: c",
		"background-image: url(data:image/png;base64,A)":                            "background-image: url(data:image/png;base64,A)",
	} {
		if got := lowered(in, false); got != want {
			t.Errorf("%s\n\tis %q, want %q", in, got, want)
		}
	}
	if got := lowered("margin-inline-start: 4px", true); got != "margin-right: 4px" {
		t.Errorf("a start in a page written from the right: %q", got)
	}
}
