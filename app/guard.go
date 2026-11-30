package app

import (
	"net/http"
	"slices"
	"strings"

	"github.com/jackielii/structpages"
)

// guard says how a page was asked for, on every page of the tree: as a whole page by a link (htmx's boost), as a
// part of a page (htmx, with a target), or as a document. A part of a page is never kept by a cache, and a page that
// must be a page load (FullLoad) is sent there as one when a link asks for it.
func guard(next http.Handler, pn *structpages.PageNode) http.Handler {
	if _, hasPage := pn.Components["Page"]; !hasPage {
		return next // what a page calls, a stream, a download
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		addVary(w.Header(), "HX-Request", "HX-Target", "HX-Request-Type", "HX-Boosted", "Sec-Fetch-Mode", "Sec-Fetch-Dest", "Cookie")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		wants := wanted(r)
		// A page that must be a page load (its type has FullLoad): a boosted link to it is sent there as a
		// navigation, which htmx does when told so (HX-Redirect).
		if wants == wholePage && fullLoad(pn) {
			w.Header().Set("HX-Redirect", r.URL.RequestURI())
			return
		}
		if wants == partOfAPage {
			w.Header().Set("Cache-Control", "private, no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// fullLoad is whether a page says it must be a page load: one whose scripts run as a document loads, or whose
// document is not the app's own.
func fullLoad(pn *structpages.PageNode) bool {
	own, ok := pn.Value.Interface().(interface{ FullLoad() bool })
	return ok && own.FullLoad()
}

// sheet is whether a page says it is a sheet in the app's own phone app (Sheet() bool): shown over the screen it was
// opened from, and closed when it leads somewhere else, as a phone's own apps show signing in. In a browser it is a
// page like any other.
func sheet(pn *structpages.PageNode) bool {
	own, ok := pn.Value.Interface().(interface{ Sheet() bool })
	return ok && own.Sheet()
}

type want int

const (
	document    want = iota // a browser's navigation, curl, a test
	wholePage               // an htmx request that swaps the whole body (a boosted link)
	partOfAPage             // an htmx request for part of a page
)

// wanted reads what a GET is for. Anything that is no htmx request wants a document. htmx 4's HX-Request-Type: full
// is not read as a page load: htmx sends it for any hx-select swap too; the target says what is replaced.
func wanted(r *http.Request) want {
	switch r.Header.Get("Sec-Fetch-Dest") {
	case "document", "iframe", "frame":
		return document
	}
	if r.Header.Get("Sec-Fetch-Mode") == "navigate" || r.Header.Get("HX-Request") != "true" {
		return document
	}
	if tag, _, _ := strings.Cut(r.Header.Get("HX-Target"), "#"); tag == "body" {
		return wholePage
	}
	return partOfAPage
}

// addVary adds tokens to the Vary header once each, keeping what is there.
func addVary(h http.Header, tokens ...string) {
	var all []string
	for _, v := range h.Values("Vary") {
		for _, t := range strings.Split(v, ",") {
			if t = strings.TrimSpace(t); t != "" {
				all = append(all, t)
			}
		}
	}
	for _, t := range tokens {
		if !slices.ContainsFunc(all, func(s string) bool { return strings.EqualFold(s, t) }) {
			all = append(all, t)
		}
	}
	h.Set("Vary", strings.Join(all, ", "))
}
