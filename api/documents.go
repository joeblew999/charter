package api

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/joeblew999/charter/app"
	"github.com/joeblew999/charter/internal/letter"
)

// A page of the app as a document (app/document.go): a PDF, or what a message says. Cloudflare's browser draws
// the page at its own address, and is let in as whoever the document is for: it is handed a token that is them for
// a minute (as long as its queue may take, for a message), which it sends as any program sends one. So a page shows in a document exactly what it shows that
// person in their browser, in the language of its address, and a page they may not open is no document either.
// Who may do what is asked once, of the same Auth.
//
// Go does not ask the browser itself. Its answer says what is to be drawn (app.DrawHeader), and the Worker's own
// JavaScript asks: a browser takes a second or more, to draw a page of the app it asks the Worker for that page,
// and nothing long holds a Go runtime.

// DocumentScheme is who vouched for a Caller that is the app's own browser, drawing a page for a person.
const DocumentScheme = "document"

// How long the browser's token is good for, how long a message waits for its page, and how wide the window a
// message is drawn in is.
const (
	documentLasts = time.Minute
	// A message's page is drawn when its queue gets to it, and again when that fails: both last that long.
	letterWaits = 15 * time.Minute
	letterWidth = 640
)

const letterPrefix = "letter:"

// draw is what the Worker's JavaScript is told to have the browser do (worker/go.mjs's drawn): a quick action of
// the binding, with its options as Cloudflare's Browser Run has them
// (https://developers.cloudflare.com/browser-run/quick-actions/), and, for a message, where the page that was
// drawn is handed back and for which message.
type draw struct {
	Binding string         `json:"binding"`
	Action  string         `json:"action"`
	Options map[string]any `json:"options"`
	Then    string         `json:"then,omitempty"`
	Letter  string         `json:"letter,omitempty"`
	// Queue is the queue binding a message's drawing is a job of, "" for an app with none.
	Queue string `json:"queue,omitempty"`
}

// Draws reports whether the app can draw its pages as documents: its People have a Browser.
func (a *Auth) Draws() bool { return a.people != nil && a.people.Browser.Name() != "" }

// PDF answers with the page at a path of the app (with its language's prefix, and its query) as a PDF, for whoever
// asks. It writes the whole answer: a handler returns what it returns.
func (a *Auth) PDF(w http.ResponseWriter, r *http.Request, path string) error {
	what, err := a.drawn(r, path, app.DocumentPDF, documentLasts)
	if err != nil {
		return err
	}
	what.Action = "pdf"
	what.Options["pdfOptions"] = map[string]any{"format": "a4", "printBackground": true, "preferCSSPageSize": true}
	return say(w, what)
}

// say puts what is to be drawn on the answer, for the Worker's JavaScript: as base64, since a header is ASCII
// and a script is not.
func say(w http.ResponseWriter, what draw) error {
	told, err := json.Marshal(what)
	if err != nil {
		return err
	}
	w.Header().Set(app.DrawHeader, base64.StdEncoding.EncodeToString(told))
	w.Header().Set("Cache-Control", "private, no-store")
	return nil
}

// drawn is what the browser is asked: the page's address, how, and as whom.
func (a *Auth) drawn(r *http.Request, path, as string, lasts time.Duration, scripts ...string) (draw, error) {
	if !a.Draws() {
		return draw{}, errors.New("api: this app draws no documents: its People have no Browser (env.BROWSER, wrangler.jsonc's browser binding)")
	}
	// A page of this app, by its path: never an address of somewhere else.
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.ContainsAny(path, "\\\r\n") {
		return draw{}, app.Status(http.StatusUnprocessableEntity, "a document is a page of this app, by its path")
	}
	headers := map[string]string{app.DocumentHeader: as}
	// As the person who asks, for a minute. Nobody is drawn the page anyone is.
	if who, _ := a.Caller(r); who.Subject != "" && (who.Scheme == SessionScheme || who.Scheme == TokenScheme) {
		accounts, err := a.people.Accounts()
		if err != nil {
			return draw{}, err
		}
		token, hash := newToken()
		var narrowed []string
		if who.Scheme == TokenScheme {
			narrowed = app.Words(who.Scopes)
		}
		if err := accounts.Issue(r.Context(), who.Subject, DocumentScheme, "", hash, narrowed, time.Now().Add(lasts)); err != nil {
			return draw{}, err
		}
		headers["Authorization"] = "Bearer " + token
	}
	tags := make([]any, len(scripts))
	for i, script := range scripts {
		tags[i] = map[string]any{"content": script}
	}
	return draw{Binding: a.people.Browser.Name(), Options: map[string]any{
		"url":                 Origin(r) + path,
		"setExtraHTTPHeaders": headers,
		"addScriptTag":        tags,
		// Drawn when the page has loaded and is quiet but for what stays open: a page with a live feed holds one
		// stream open for as long as it is shown.
		"gotoOptions": map[string]any{"waitUntil": "networkidle2"},
	}}, nil
}

// waiting is a message that waits for its page. File is the name of the file its page goes as, "" for a page
// that is what the message shows.
type waiting struct{ From, To, Subject, Text, File, Page string }

// lettered keeps a message until the page it shows has been drawn, and says on the answer what is to be drawn: its
// reader is answered at once, and the message goes when its page comes back (Deliver).
func (a *Auth) lettered(w http.ResponseWriter, r *http.Request, m waiting, page string) error {
	m.Page = page
	what, err := a.drawn(r, page, app.DocumentLetter, letterWaits)
	if err != nil {
		return err
	}
	accounts, err := a.people.Accounts()
	if err != nil {
		return err
	}
	kept, err := json.Marshal(m)
	if err != nil {
		return err
	}
	name, _ := newToken()
	if err := accounts.Begin(r.Context(), letterPrefix+hashOf(name), string(kept), time.Now().Add(letterWaits)); err != nil {
		return err
	}
	what.Action, what.Then, what.Letter, what.Queue = "content", app.LetterPath, name, a.people.Queue.Name()
	what.Options["viewport"] = map[string]any{"width": letterWidth, "height": 900}
	return say(w, what)
}

// attached keeps a message until the page that goes with it as a PDF has been drawn: the same job, with a file
// for a page.
func (a *Auth) attached(w http.ResponseWriter, r *http.Request, m waiting, page string) error {
	what, err := a.drawn(r, page, app.DocumentPDF, letterWaits)
	if err != nil {
		return err
	}
	accounts, err := a.people.Accounts()
	if err != nil {
		return err
	}
	kept, err := json.Marshal(m)
	if err != nil {
		return err
	}
	name, _ := newToken()
	if err := accounts.Begin(r.Context(), letterPrefix+hashOf(name), string(kept), time.Now().Add(letterWaits)); err != nil {
		return err
	}
	what.Action, what.Then, what.Letter, what.Queue = "pdf", app.LetterPath, name, a.people.Queue.Name()
	what.Options["pdfOptions"] = map[string]any{"format": "a4", "printBackground": true, "preferCSSPageSize": true}
	return say(w, what)
}

// Deliver sends the message a drawn page was handed back for (app.LetterPath): the request's body is the page,
// empty when it could not be drawn, and its header names the message, once. From anywhere but the Worker's own
// JavaScript it names none.
func (a *Auth) Deliver(r *http.Request, sheet func(href string) string) error {
	if a.people == nil || a.people.Mail == nil {
		return app.ErrNoLetter
	}
	accounts, err := a.people.Accounts()
	if err != nil {
		return err
	}
	// Looked at, and taken only when it has gone: a message that could not be sent waits for its job's next try.
	id := letterPrefix + hashOf(r.Header.Get(app.LetterHeader))
	kept, err := accounts.Look(r.Context(), id)
	if errors.Is(err, ErrNoAccount) {
		return app.ErrNoLetter
	} else if err != nil {
		return err
	}
	var m waiting
	if err := json.Unmarshal([]byte(kept), &m); err != nil {
		return err
	}
	page, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		return err
	}
	// What came back is what the message shows, or the file that goes with it.
	html, file := "", []byte(nil)
	switch {
	case m.File != "":
		file = page
	case len(page) > 0:
		// The page as the browser drew it, with its own stylesheet written onto its elements in the CSS a mail
		// program reads (internal/letter). One that cannot be made so goes as the message's words.
		if html, err = letter.Inline(string(page), Origin(r)+m.Page, sheet); err != nil {
			log.Printf("api: a message's page is not made a message's, and it goes as its words: %v", err)
			html = ""
		}
	}
	if err := a.people.Mail.Send(m.From, m.To, composed(a.people.Name, m.From, m.To, m.Subject, m.Text, html, m.File, file, time.Now())); err != nil {
		return fmt.Errorf("to be sent from %s (%d bytes of page): %w", m.From, len(page), err)
	}
	_, err = accounts.Take(r.Context(), id)
	return err
}
