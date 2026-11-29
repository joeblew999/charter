package app

import (
	"context"
	"errors"
	"net/http"
)

// A page as a document. Anything an app shows as a page can also be a PDF, or what a message says: Cloudflare's
// browser (the app's browser binding) draws the page itself, at its own address, so it is in the language of that
// address, with what its reader may see, made of the app's own components. Nothing is written twice.
//
// The browser says what it is drawing for (DocumentHeader), and the layout screen then leaves out what is around a
// page (the header, the footer, the ways to other pages) and sets the page in one column: a page says nothing of
// this itself. Such an answer is its asker's alone, and is never kept (shared.go).

// DocumentHeader is the request header that says a page is asked for as a document, and as which.
const DocumentHeader = "X-Charter-Document"

// A browser takes a second or more to draw a page, and nothing long holds a Go runtime. So Go does not ask the
// browser: its answer says what is to be drawn (DrawHeader), and the Worker's own JavaScript, which has the answer
// next, asks (worker/go.mjs). A PDF is then the answer itself. What a message shows is drawn after the reader was
// answered, and handed back to Go, which sends it (LetterPath, with the message's name in LetterHeader).
const (
	// DrawHeader is the answer header that says what the Worker's JavaScript is to have the browser draw.
	DrawHeader = "X-Charter-Draw"
	// LetterPath is where a page that was drawn for a message is handed back, and LetterHeader names the message.
	LetterPath   = "/__charter/letter"
	LetterHeader = "X-Charter-Letter"
)

// Letters is an Auth that sends what was drawn for a message: api.Auth. ErrNoLetter is its answer for a page that
// names no message that waits (one that went already, or none at all); any other error is a message that is
// still to go.
type Letters interface {
	// sheet gives the text of a stylesheet of the app, by the address a page links to it at ("" for one the app
	// has not got): what the page's styles are written onto its elements from.
	Deliver(r *http.Request, sheet func(href string) string) error
}

// ErrNoLetter is a page handed back for no message that waits.
var ErrNoLetter = errors.New("no such letter")

// What a page is drawn as: a PDF, or what a message says.
const (
	DocumentPDF    = "pdf"
	DocumentLetter = "letter"
)

// Document is what the page being rendered is drawn as (DocumentPDF, DocumentLetter), "" for a page in a
// reader's browser: what the layout screen asks.
func Document(ctx context.Context) string {
	return documentOf(Request(ctx))
}

func documentOf(r *http.Request) string {
	if r == nil {
		return ""
	}
	switch as := r.Header.Get(DocumentHeader); as {
	case DocumentPDF, DocumentLetter:
		return as
	}
	return ""
}
