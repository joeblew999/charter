package app

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/joeblew999/charter/internal/letter"
)

// What an app writes to people, and its pages as documents. An app says once what it does it with (App's Mail,
// Browser and Queue, three bindings of wrangler.jsonc), and then:
//
//	app.PDF(w, r, "/de/notes")                                               the page, as the answer
//	app.Send(w, r, app.Message{To: to, Subject: s, Text: t})                 words
//	app.Send(w, r, app.Message{To: to, Subject: s, Text: t, Page: "/de/…"})  words, and the page as what it shows
//	app.Send(w, r, app.Message{…, Page: "/de/…", File: "notes.pdf"})        words, and the page as a PDF with it
//
// A page is drawn by Cloudflare's browser at its own address (document.go), so it is in the language of that
// address and shows what its reader may see. It asks as whoever the document is for when the app has people (its
// Auth says who: Drawer).
//
// How it goes, and why. A browser takes a second or more, and to draw a page of the app it asks the Worker for
// that page; nothing long holds a Go runtime. So Go never asks the browser. For a PDF that is the answer, Go's
// answer says what is to be drawn and the Worker's own JavaScript, which has the answer next, asks (DrawHeader).
// A message with a page is a job on the app's queue, and the job is the whole message: its reader is answered at
// once, the queue's consumer (worker/go.mjs) has the page drawn and hands it back with the message (LetterPath),
// and Go makes the page a message's (internal/letter) and sends it. How long a drawing takes holds nobody up, and
// one that fails is given again.

// Sender sends one message, raw as RFC 5322 has it: an app's send_email binding (env.MAIL, a cloud.Mailer).
type Sender interface {
	Send(from, to string, raw []byte) error
}

// Drawer is an Auth that says who the app's browser asks as, when it draws a page for whoever makes a request:
// the value of an Authorization header that is them for as long as lasts, "" for nobody. api.Auth is one.
type Drawer interface {
	DrawAs(r *http.Request, lasts time.Duration) (authorization string, err error)
}

// Recorder is an Auth that keeps a note of what the app writes to people, for whoever runs it (the admin screen's
// messages): Noted is a message as it sets out, with the note's id (0: none is kept), and Ended is how it ended,
// or how far it has got. api.Auth is one, for an app with people. What a message said is never noted, and of
// whom it went to only enough to know it by.
type Recorder interface {
	Noted(r *http.Request, sent Sent) int64
	Ended(r *http.Request, id int64, outcome, detail string)
}

// Sent is a message as it is noted.
type Sent struct {
	// To is whom it went to, shortened (Short): "g…@example.org".
	To, Subject string
	// Kind is what it is (KindWords, KindLetter, KindPDF), and Outcome how it stands (the Outcome… values).
	Kind, Outcome, Detail string
}

// What a message is: its words, its words and a page it shows, or its words and a page that goes with it as a
// PDF.
const (
	KindWords  = "words"
	KindLetter = "letter"
	KindPDF    = "pdf"
)

// How a message stands: it waits for its page to be drawn, it was sent, it was sent as its words because its page
// could not be drawn or made a message's, or it was not sent.
const (
	OutcomeQueued = "queued"
	OutcomeSent   = "sent"
	OutcomeWords  = "words"
	OutcomeFailed = "failed"
)

// Short is an address with the first letter of its name and its domain: enough to know it by on a page other
// people see.
func Short(address string) string {
	name, domain, found := strings.Cut(address, "@")
	if !found || name == "" {
		return address
	}
	first := []rune(name)[0]
	return string(first) + "…@" + domain
}

// Ability is whether an app can do one of the things here, and when it cannot, why (the Without… values).
type Ability struct {
	Can bool
	Why string
}

// Why an app cannot: it has no mailer, it has no address to write from (it is under workers.dev), it has no
// browser, it has no queue for the job.
const (
	WithoutMail    = "mail"
	WithoutDomain  = "domain"
	WithoutBrowser = "browser"
	WithoutQueue   = "queue"
)

// Abilities is what the app answering r can do: write to people (and from which address), draw its pages as
// PDFs, and send a page as what a message shows or as a PDF with it.
func Abilities(r *http.Request) (writes Ability, from string, draws, letters Ability) {
	a := siteOf(r)
	if a == nil {
		return Ability{Why: WithoutMail}, "", Ability{Why: WithoutBrowser}, Ability{Why: WithoutMail}
	}
	from = sender(r)
	switch {
	case a.Mail == nil:
		writes.Why = WithoutMail
	case from == "":
		writes.Why = WithoutDomain
	default:
		writes.Can = true
	}
	if draws.Can = a.Browser.Name() != ""; !draws.Can {
		draws.Why = WithoutBrowser
	}
	switch {
	case !writes.Can:
		letters.Why = writes.Why
	case !draws.Can:
		letters.Why = WithoutBrowser
	case a.Queue.Name() == "":
		letters.Why = WithoutQueue
	default:
		letters.Can = true
	}
	return writes, from, draws, letters
}

// noted has the app's Auth note a message, where it keeps notes.
func (a *App) noted(r *http.Request, m Message, kind, outcome, detail string) int64 {
	notes, ok := a.Auth.(Recorder)
	if !ok {
		return 0
	}
	return notes.Noted(r, Sent{To: Short(m.To), Subject: m.Subject, Kind: kind, Outcome: outcome, Detail: detail})
}

func (a *App) ended(r *http.Request, id int64, outcome, detail string) {
	if notes, ok := a.Auth.(Recorder); ok && id != 0 {
		notes.Ended(r, id, outcome, detail)
	}
}

// Message is what an app writes to someone.
type Message struct {
	To, Subject string
	// Text is its words: always there, for a mail program that shows no HTML and a reader who chose so.
	Text string
	// Page is a page of the app, by its path (with its language's prefix and its query), that the message shows.
	// "" for a message that is its words.
	Page string
	// File is the name of a file the page goes with the message as, in place of being what it shows: a PDF
	// ("notes.pdf").
	File string
}

// How long the browser's leave to ask as someone lasts: for a PDF that is the answer, and for a message, which is
// drawn when its queue gets to it and again when that fails. And how wide the window a message is drawn in is.
const (
	documentLasts = time.Minute
	letterLasts   = 15 * time.Minute
	letterWidth   = 640
)

// Mails reports whether the app answering r can write to people: it has a binding to send through (App's Mail)
// and an address of its own to send from, which is a domain, or a developer's machine, where wrangler keeps what
// is sent as files.
func Mails(r *http.Request) bool {
	a := siteOf(r)
	return a != nil && a.Mail != nil && sender(r) != ""
}

// Draws reports whether the app answering r can draw its pages as documents: it has a browser to draw with
// (App's Browser).
func Draws(r *http.Request) bool {
	a := siteOf(r)
	return a != nil && a.Browser.Name() != ""
}

// Send sends a message from the app's own address. With a page it is a job on the app's queue, and w is the
// answer the job leaves with: the reader is answered at once, and the message goes when its page has been drawn.
// An app that draws no pages, or has no queue for the job, sends the message's words.
func Send(w http.ResponseWriter, r *http.Request, m Message) error {
	a := siteOf(r)
	if a == nil || !Mails(r) {
		return errors.New("app: this app sends no mail: it has no Mail (env.MAIL, wrangler.jsonc's send_email binding), or it is served under workers.dev, where it has no address to write from")
	}
	from := sender(r)
	if m.Page == "" || a.Browser.Name() == "" || a.Queue.Name() == "" {
		err := a.Mail.Send(from, m.To, composed(a.Name, from, m.Subject, m, "", nil, time.Now()))
		if err != nil {
			a.noted(r, m, KindWords, OutcomeFailed, err.Error())
			return err
		}
		a.noted(r, m, KindWords, OutcomeSent, "")
		return nil
	}
	as, kind := DocumentLetter, KindLetter
	if m.File != "" {
		as, kind, m.File = DocumentPDF, KindPDF, fileName(m.File)
	}
	what, err := a.drawn(r, m.Page, as, letterLasts)
	if err != nil {
		return err
	}
	// The job is the whole message: what is to be drawn, and what goes with it when it has been.
	carried, err := json.Marshal(letterOf{From: from, Note: a.noted(r, m, kind, OutcomeQueued, ""), Message: m})
	if err != nil {
		return err
	}
	what.Action, what.Queue, what.Then, what.Letter = "content", a.Queue.Name(), LetterPath, base64.StdEncoding.EncodeToString(carried)
	if m.File != "" {
		what.Action = "pdf"
		what.Options["pdfOptions"] = onPaper
	} else {
		what.Options["viewport"] = map[string]any{"width": letterWidth, "height": 900}
	}
	return told(w, what)
}

// PDF answers with the page at a path of the app (with its language's prefix, and its query) as a PDF, for
// whoever asks. It leaves the whole answer: a handler returns what it returns.
func PDF(w http.ResponseWriter, r *http.Request, path string) error {
	a := siteOf(r)
	if a == nil {
		return errors.New("app: a PDF is of a page of an app, asked for of the app")
	}
	what, err := a.drawn(r, path, DocumentPDF, documentLasts)
	if err != nil {
		return err
	}
	what.Action = "pdf"
	what.Options["pdfOptions"] = onPaper
	return told(w, what)
}

// onPaper is how a page is set on paper: A4, with its backgrounds, at the size its own print styles say.
var onPaper = map[string]any{"format": "a4", "printBackground": true, "preferCSSPageSize": true}

// siteOf is the app answering r.
func siteOf(r *http.Request) *App {
	p, _ := r.Context().Value(key{}).(page)
	return p.site
}

// sender is the address the app writes from: sign-in@ its host. None under workers.dev, where no mail is sent
// from.
func sender(r *http.Request) string {
	at, err := url.Parse(Origin(r))
	if err != nil || at.Hostname() == "" || strings.HasSuffix(at.Hostname(), ".workers.dev") {
		return ""
	}
	return "sign-in@" + at.Hostname()
}

// draw is what the Worker's JavaScript is told to have the browser do (worker/go.mjs's drawn): a quick action of
// the binding, with its options as Cloudflare's Browser Run has them
// (https://developers.cloudflare.com/browser-run/quick-actions/). For a message it is a job: Queue is the binding
// it is put on, Then where the page that was drawn is handed back, and Letter the message itself, which the
// JavaScript carries and never reads.
type draw struct {
	Binding string         `json:"binding"`
	Action  string         `json:"action"`
	Options map[string]any `json:"options"`
	Queue   string         `json:"queue,omitempty"`
	Then    string         `json:"then,omitempty"`
	Letter  string         `json:"letter,omitempty"`
}

// letterOf is a message as its job carries it: whom it is from, the note that was made of it, and the message.
type letterOf struct {
	From string
	Note int64
	Message
}

// told puts what is to be drawn on the answer, for the Worker's JavaScript: as base64, since a header is ASCII
// and a message is not.
func told(w http.ResponseWriter, what draw) error {
	said, err := json.Marshal(what)
	if err != nil {
		return err
	}
	w.Header().Set(DrawHeader, base64.StdEncoding.EncodeToString(said))
	w.Header().Set("Cache-Control", "private, no-store")
	return nil
}

// drawn is what the browser is asked: the page's address, how, and as whom.
func (a *App) drawn(r *http.Request, path, as string, lasts time.Duration) (draw, error) {
	if a.Browser.Name() == "" {
		return draw{}, errors.New("app: this app draws no documents: it has no Browser (env.BROWSER, wrangler.jsonc's browser binding)")
	}
	// A page of this app, by its path: never an address of somewhere else.
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.ContainsAny(path, "\\\r\n") {
		return draw{}, Status(http.StatusUnprocessableEntity, "a document is a page of this app, by its path")
	}
	headers := map[string]string{DocumentHeader: as}
	// As whoever asks, where the app has people: nobody is drawn the page anyone is.
	if who, ok := a.Auth.(Drawer); ok {
		authorization, err := who.DrawAs(r, lasts)
		if err != nil {
			return draw{}, err
		}
		if authorization != "" {
			headers["Authorization"] = authorization
		}
	}
	return draw{Binding: a.Browser.Name(), Options: map[string]any{
		"url":                 Origin(r) + path,
		"setExtraHTTPHeaders": headers,
		// Drawn when the page has loaded and is quiet but for what stays open: a page with a live feed holds one
		// stream open for as long as it is shown.
		"gotoOptions": map[string]any{"waitUntil": "networkidle2"},
	}}, nil
}

// deliver sends the message a drawn page was handed back with (LetterPath): the request's body is the page as
// the browser drew it, or the PDF, empty when it could not be drawn, and its header is the message as its job
// carried it. Only the Worker's own JavaScript comes here: a request from anywhere else never reaches Go
// (worker/go.mjs answers it 404).
func (a *App) deliver(r *http.Request) error {
	if a.Mail == nil {
		return errNoLetter
	}
	carried, err := base64.StdEncoding.DecodeString(r.Header.Get(LetterHeader))
	if err != nil || len(carried) == 0 {
		return errNoLetter
	}
	var m letterOf
	if err := json.Unmarshal(carried, &m); err != nil || m.To == "" || m.From == "" {
		return errNoLetter
	}
	drawn, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		return err
	}
	html, file := "", []byte(nil)
	// How it ends when it is sent: with its page, or as its words, and then why.
	outcome, detail := OutcomeSent, ""
	switch {
	case len(drawn) == 0:
		outcome, detail = OutcomeWords, "its page was not drawn"
	case m.File != "":
		file = drawn
	default:
		// The page as the browser drew it, with its own stylesheet written onto its elements in the CSS a mail
		// program reads. One that cannot be made so goes as the message's words.
		if html, err = letter.Inline(string(drawn), Origin(r)+m.Page, a.sheet); err != nil {
			log.Printf("app: a message's page is not made a message's, and it goes as its words: %v", err)
			html, outcome, detail = "", OutcomeWords, err.Error()
		}
	}
	if err := a.Mail.Send(m.From, m.To, composed(a.Name, m.From, m.Subject, m.Message, html, file, time.Now())); err != nil {
		// Its job is given again: until then this is how it stands.
		a.ended(r, m.Note, OutcomeFailed, err.Error())
		return fmt.Errorf("to be sent from %s (%d bytes drawn): %w", m.From, len(drawn), err)
	}
	a.ended(r, m.Note, outcome, detail)
	return nil
}

// errNoLetter is a page handed back with no message to go with.
var errNoLetter = errors.New("no such letter")

// fileName is a file's name as a message says it: nothing that would end the header it is written in, and what
// it is.
func fileName(name string) string {
	name = strings.Map(func(c rune) rune {
		if c == '"' || c == '\\' || c == '/' || c < ' ' {
			return '-'
		}
		return c
	}, strings.TrimSpace(name))
	if !strings.HasSuffix(strings.ToLower(name), ".pdf") {
		name += ".pdf"
	}
	return name
}

// composed is a message as RFC 5322 has it, its subject and text in UTF-8: its words, and with html the same as a
// page, of which a mail program shows the one it can (multipart/alternative, the richer last). With a file, that
// goes with its words (multipart/mixed): a PDF, under m's File.
func composed(name, from, subject string, m Message, html string, file []byte, now time.Time) []byte {
	word := func(s string) string { return "=?utf-8?B?" + base64.StdEncoding.EncodeToString([]byte(s)) + "?=" }
	// A subject is one line in one direction: the marks that keep a name's direction apart inside a sentence
	// (intl's isolates) are for a page, and show as boxes in a list of messages.
	subject = strings.NewReplacer("⁨", "", "⁩", "", "⁦", "", "⁧", "").Replace(subject)
	lines := func(b *strings.Builder, encoded string) {
		for ; len(encoded) > 76; encoded = encoded[76:] {
			b.WriteString(encoded[:76] + "\r\n")
		}
		b.WriteString(encoded + "\r\n")
	}
	part := func(b *strings.Builder, kind, content string) {
		b.WriteString("Content-Type: " + kind + "; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
		lines(b, base64.StdEncoding.EncodeToString([]byte(strings.ReplaceAll(strings.ReplaceAll(content, "\r\n", "\n"), "\n", "\r\n"))))
	}
	id := make([]byte, 12)
	rand.Read(id)
	var b strings.Builder
	b.WriteString("From: " + word(name) + " <" + from + ">\r\n")
	b.WriteString("To: <" + m.To + ">\r\n")
	b.WriteString("Subject: " + word(subject) + "\r\n")
	b.WriteString("Date: " + now.UTC().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("Message-ID: <" + strconv.FormatInt(now.UnixNano(), 36) + "." + hex.EncodeToString(id) + from[strings.LastIndex(from, "@"):] + ">\r\n")
	// Sent by a program, to be answered by no one.
	b.WriteString("Auto-Submitted: auto-generated\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	boundary := "charter-" + hex.EncodeToString(id)
	switch {
	case len(file) > 0:
		b.WriteString("Content-Type: multipart/mixed; boundary=\"" + boundary + "\"\r\n\r\n")
		b.WriteString("--" + boundary + "\r\n")
		part(&b, "text/plain", m.Text)
		b.WriteString("--" + boundary + "\r\n")
		b.WriteString("Content-Type: application/pdf; name=\"" + m.File + "\"\r\nContent-Disposition: attachment; filename=\"" + m.File + "\"\r\nContent-Transfer-Encoding: base64\r\n\r\n")
		lines(&b, base64.StdEncoding.EncodeToString(file))
		b.WriteString("--" + boundary + "--\r\n")
	case html != "":
		b.WriteString("Content-Type: multipart/alternative; boundary=\"" + boundary + "\"\r\n\r\n")
		b.WriteString("--" + boundary + "\r\n")
		part(&b, "text/plain", m.Text)
		b.WriteString("--" + boundary + "\r\n")
		part(&b, "text/html", html)
		b.WriteString("--" + boundary + "--\r\n")
	default:
		part(&b, "text/plain", m.Text)
	}
	return []byte(b.String())
}
