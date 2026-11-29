package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/joeblew999/charter/cloud"
)

type sentMail struct{ from, to, raw string }

type fakeMail struct{ sent []sentMail }

func (m *fakeMail) Send(from, to string, raw []byte) error {
	m.sent = append(m.sent, sentMail{from, to, string(raw)})
	return nil
}

// drawsAsAda is an Auth that lets everyone in, has the app's browser ask as Ada, and keeps a note of what the app
// writes.
type drawsAsAda struct {
	asked time.Duration
	notes []Sent
}

func (*drawsAsAda) Allow(*http.Request, ...Scope) error { return nil }
func (d *drawsAsAda) DrawAs(_ *http.Request, lasts time.Duration) (string, error) {
	d.asked = lasts
	return "Bearer ch_ada", nil
}
func (d *drawsAsAda) Noted(_ *http.Request, sent Sent) int64 {
	d.notes = append(d.notes, sent)
	return int64(len(d.notes))
}
func (d *drawsAsAda) Ended(_ *http.Request, id int64, outcome, detail string) {
	d.notes[id-1].Outcome, d.notes[id-1].Detail = outcome, detail
}

// asked is a request to an app, as a page's handler has it: the app it is of is in its context.
func asked(a *App, method, address, body string) *http.Request {
	r := httptest.NewRequest(method, address, strings.NewReader(body))
	return r.WithContext(context.WithValue(r.Context(), key{}, page{site: a, r: r}))
}

// drawOf is what an answer says the Worker's JavaScript is to have the browser draw.
func drawOf(t *testing.T, w *httptest.ResponseRecorder) draw {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(w.Header().Get(DrawHeader))
	var what draw
	if err != nil || json.Unmarshal(raw, &what) != nil || what.Binding == "" {
		t.Fatalf("the answer does not say what to draw: %q", w.Header().Get(DrawHeader))
	}
	return what
}

// part is one part of a message as it was written: what its header names, decoded.
func part(raw, kind string) string {
	_, rest, found := strings.Cut(raw, "Content-Type: "+kind)
	if !found {
		return ""
	}
	_, body, _ := strings.Cut(rest, "\r\n\r\n")
	body, _, _ = strings.Cut(body, "\r\n--")
	out, _ := base64.StdEncoding.DecodeString(strings.ReplaceAll(body, "\r\n", ""))
	return string(out)
}

// A message that is its words goes at once, from the app's own address, written as mail is: no line too long,
// its subject and words in any language, and none of the marks a page keeps a name's direction apart with.
func TestAMessageOfWords(t *testing.T) {
	mail := &fakeMail{}
	a := &App{Name: "Notes", Mail: mail}
	r := asked(a, "POST", "https://notes.example.com/sign-in/recover", "")
	if !Mails(r) {
		t.Fatal("an app with a mailer, on a domain, says it writes to no one")
	}
	w := httptest.NewRecorder()
	if err := Send(w, r, Message{To: "ada@example.com", Subject: "Zurück zu \u2068Notes\u2069", Text: "Öffnen:\nhttps://notes.example.com/x"}); err != nil {
		t.Fatal(err)
	}
	if len(mail.sent) != 1 || w.Header().Get(DrawHeader) != "" {
		t.Fatalf("%d sent, and to be drawn: %q", len(mail.sent), w.Header().Get(DrawHeader))
	}
	got := mail.sent[0]
	if got.from != "sign-in@notes.example.com" || got.to != "ada@example.com" {
		t.Errorf("sent from %q to %q", got.from, got.to)
	}
	head, _, _ := strings.Cut(got.raw, "\r\n\r\n")
	if text := part(got.raw, "text/plain"); !strings.Contains(text, "Öffnen:\r\nhttps://notes.example.com/x") {
		t.Errorf("the words: %q", text)
	}
	if !strings.Contains(head, "Subject: =?utf-8?B?"+base64.StdEncoding.EncodeToString([]byte("Zurück zu Notes"))+"?=") || !strings.Contains(head, "<sign-in@notes.example.com>") {
		t.Errorf("the message's head:\n%s", head)
	}
	for _, line := range strings.Split(got.raw, "\r\n") {
		if len(line) > 78 && !strings.HasPrefix(line, "Subject:") && !strings.HasPrefix(line, "From:") {
			t.Errorf("a line of %d characters: %s", len(line), line)
		}
	}
}

// Under workers.dev an app has no address to write from, and says so; on a developer's machine it has.
func TestAnAppWithoutADomainWritesToNoOne(t *testing.T) {
	mail := &fakeMail{}
	a := &App{Name: "Notes", Mail: mail}
	r := asked(a, "GET", "https://notes.someone.workers.dev/sign-in", "")
	if Mails(r) {
		t.Error("an app under workers.dev says it writes to people")
	}
	if err := Send(httptest.NewRecorder(), r, Message{To: "ada@example.com", Subject: "s", Text: "t"}); err == nil || len(mail.sent) != 0 {
		t.Error("an app under workers.dev sent mail")
	}
	if !Mails(asked(a, "GET", "http://localhost:8787/sign-in", "")) {
		t.Error("an app on a developer's machine says it writes to no one")
	}
	if Mails(asked(&App{Name: "Notes"}, "GET", "https://notes.example.com/", "")) {
		t.Error("an app with no mailer says it writes to people")
	}
}

// A page as a PDF is drawn by the app's browser at the page's own address, as whoever asks, and Go only says so
// on its answer. A path that is no page of the app is no document.
func TestAPageAsAPDF(t *testing.T) {
	who := &drawsAsAda{}
	a := &App{Name: "Notes", Auth: who}
	r := asked(a, "GET", "https://notes.example.com/documents", "")
	if err := PDF(httptest.NewRecorder(), r, "/de/notes"); err == nil || Draws(r) {
		t.Error("an app with no browser drew a document")
	}
	a.Browser = cloud.BoundBrowser("BROWSER")
	for _, elsewhere := range []string{"https://evil.example/", "//evil.example/", "notes", "/a\\b"} {
		if err := PDF(httptest.NewRecorder(), r, elsewhere); err == nil {
			t.Errorf("%q, which is no path of the app, was drawn", elsewhere)
		}
	}
	w := httptest.NewRecorder()
	if err := PDF(w, r, "/de/notes?open=1"); err != nil {
		t.Fatal(err)
	}
	what := drawOf(t, w)
	headers, _ := what.Options["setExtraHTTPHeaders"].(map[string]any)
	if what.Binding != "BROWSER" || what.Action != "pdf" || what.Queue != "" || what.Letter != "" || what.Options["url"] != "https://notes.example.com/de/notes?open=1" || headers[DocumentHeader] != DocumentPDF || headers["Authorization"] != "Bearer ch_ada" {
		t.Fatalf("what is to be drawn: %+v", what)
	}
	if who.asked != documentLasts {
		t.Errorf("the browser asks as its reader for %s", who.asked)
	}
	// An app with no people draws the page anyone is drawn.
	a.Auth = nil
	w = httptest.NewRecorder()
	PDF(w, r, "/")
	if headers, _ := drawOf(t, w).Options["setExtraHTTPHeaders"].(map[string]any); headers["Authorization"] != nil {
		t.Errorf("with no people the browser is handed %v", headers)
	}
}

// A message with a page is a job on the app's queue, and the job is the whole message: nothing is sent until the
// page comes back with it, and then it goes with its words and the page, its styles on its elements. A page that
// goes as a PDF comes back as the file. What comes back with no message is nothing.
func TestAMessageWithAPage(t *testing.T) {
	mail := &fakeMail{}
	who := &drawsAsAda{}
	a := &App{Name: "Notes", Mail: mail, Browser: cloud.BoundBrowser("BROWSER"), Queue: cloud.BoundQueue("DOCUMENTS"), Auth: who}
	r := asked(a, "POST", "https://notes.example.com/de/sign-in/recover", "")
	w := httptest.NewRecorder()
	if err := Send(w, r, Message{To: "ada@example.com", Subject: "Hallo", Text: "Die Worte", Page: "/de/sign-in/letter?code=1"}); err != nil {
		t.Fatal(err)
	}
	what := drawOf(t, w)
	if len(mail.sent) != 0 || what.Action != "content" || what.Queue != "DOCUMENTS" || what.Then != LetterPath || what.Letter == "" || who.asked != letterLasts {
		t.Fatalf("a message with a page: %d sent, the browser asks as its reader for %s, and to be drawn: %+v", len(mail.sent), who.asked, what)
	}
	back := func(letter, body string) error {
		r := asked(a, "POST", "https://notes.example.com"+LetterPath, body)
		r.Header.Set(LetterHeader, letter)
		return a.deliver(r)
	}
	for _, none := range []string{"", "not base64", base64.StdEncoding.EncodeToString([]byte(`{"From":"","To":""}`))} {
		if err := back(none, "<p>x</p>"); !errors.Is(err, errNoLetter) || len(mail.sent) != 0 {
			t.Errorf("a page handed back with %q for its message: %v, %d sent", none, err, len(mail.sent))
		}
	}
	page := `<html lang="de"><head><style>@layer base{p{color:oklch(14.5% 0 0);padding-inline:calc(.25rem * 4)}}</style><script>x()</script></head><body><p class="a">Hallo</p></body></html>`
	if err := back(what.Letter, page); err != nil {
		t.Fatal(err)
	}
	raw := mail.sent[0].raw
	plain, drawn := strings.Index(raw, "Content-Type: text/plain"), strings.Index(raw, "Content-Type: text/html")
	if mail.sent[0].to != "ada@example.com" || mail.sent[0].from != "sign-in@notes.example.com" || !strings.Contains(raw, "multipart/alternative") || plain < 0 || drawn < plain {
		t.Errorf("the message has not its words and then its page:\n%s", raw)
	}
	if part(raw, "text/plain") != "Die Worte" {
		t.Errorf("the words: %q", part(raw, "text/plain"))
	}
	if html := part(raw, "text/html"); !strings.Contains(html, `<p style="color: rgb(10, 10, 10); padding-left: 16px; padding-right: 16px">Hallo</p>`) || strings.Contains(html, "<script") || strings.Contains(html, "<style") {
		t.Errorf("the page is not a message's:\n%s", html)
	}
	// A page that could not be drawn comes back empty: the message goes as its words.
	if err := back(what.Letter, ""); err != nil || strings.Contains(mail.sent[1].raw, "multipart") || part(mail.sent[1].raw, "text/plain") != "Die Worte" {
		t.Errorf("a message whose page was not drawn: %v\n%s", err, mail.sent[len(mail.sent)-1].raw)
	}

	// The page as a PDF that goes with the message, under a file's name.
	w = httptest.NewRecorder()
	if err := Send(w, r, Message{To: "ada@example.com", Subject: "Notizen", Text: "Im Anhang", Page: "/de/notes", File: `no"tes`}); err != nil {
		t.Fatal(err)
	}
	what = drawOf(t, w)
	headers, _ := what.Options["setExtraHTTPHeaders"].(map[string]any)
	if what.Action != "pdf" || what.Queue != "DOCUMENTS" || headers[DocumentHeader] != DocumentPDF {
		t.Fatalf("a message with a PDF is to be drawn: %+v", what)
	}
	if err := back(what.Letter, "%PDF-1.4 and the rest"); err != nil {
		t.Fatal(err)
	}
	raw = mail.sent[len(mail.sent)-1].raw
	if !strings.Contains(raw, "multipart/mixed") || !strings.Contains(raw, `filename="no-tes.pdf"`) || part(raw, "application/pdf") != "%PDF-1.4 and the rest" {
		t.Errorf("the message has not its PDF:\n%s", raw)
	}

	// Each was noted as it set out, and then how it ended: with its page, as its words when its page was not
	// drawn (the same message came back twice here), and with its PDF. Of whom it went to, enough to know it by.
	if len(who.notes) != 2 || who.notes[0] != (Sent{To: "a…@example.com", Subject: "Hallo", Kind: KindLetter, Outcome: OutcomeWords, Detail: "its page was not drawn"}) || who.notes[1] != (Sent{To: "a…@example.com", Subject: "Notizen", Kind: KindPDF, Outcome: OutcomeSent}) {
		t.Errorf("what was noted: %+v", who.notes)
	}

	// An app with no queue for the job sends the words, at once.
	a.Queue = cloud.Queue{}
	sent := len(mail.sent)
	w = httptest.NewRecorder()
	if err := Send(w, r, Message{To: "ada@example.com", Subject: "Hallo", Text: "Die Worte", Page: "/de/x"}); err != nil || len(mail.sent) != sent+1 || w.Header().Get(DrawHeader) != "" {
		t.Errorf("with no queue: %v, %d sent, to be drawn %q", err, len(mail.sent)-sent, w.Header().Get(DrawHeader))
	}
}
