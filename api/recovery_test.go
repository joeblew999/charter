package api

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/joeblew999/charter/app"
	"github.com/joeblew999/charter/cloud"
)

type sent struct{ from, to, raw string }

type fakeMail struct{ sent []sent }

func (m *fakeMail) Send(from, to string, raw []byte) error {
	m.sent = append(m.sent, sent{from, to, string(raw)})
	return nil
}

// signedInAs is an app with one person, and a request that is their session, at an address.
func signedInAs(t *testing.T, at string) (*Auth, *fakeAccounts, *fakeMail, *http.Request) {
	t.Helper()
	accounts, mail := newFakeAccounts(), &fakeMail{}
	auth := NewAuth(func(string) string { return "" },
		People{Name: "Notes", Accounts: func() (Accounts, error) { return accounts, nil },
			Roles: map[string][]Scope{"member": {read}}, Role: "member", Mail: mail})
	accounts.Create(t.Context(), Person{ID: "ada", Name: "Ada", Role: "member"})
	session, hash := newToken()
	accounts.Issue(t.Context(), "ada", SessionScheme, "", hash, nil, time.Time{})
	r := httptest.NewRequest("POST", at, nil)
	r.AddCookie(&http.Cookie{Name: SessionCookie, Value: session})
	return auth, accounts, mail, r
}

// An address is kept once its mailbox answered, and the app then sends a way back in there: once in a while, to
// that address alone, and with nothing to tell a stranger whose address is known.
func TestAnAddressGetsSomeoneBackIn(t *testing.T) {
	auth, accounts, mail, ada := signedInAs(t, "https://notes.example.com/account")
	if _, _, _, err := auth.EmailBegin(ada, "not an address"); err == nil {
		t.Error("something that is no address was taken as one")
	}
	if _, _, _, err := auth.EmailBegin(ada, "Ada <ada@example.com>"); err == nil {
		t.Error("a name with an address was taken as an address")
	}
	to, code, ok, err := auth.EmailBegin(ada, " Ada@Example.com ")
	if err != nil || !ok || to != "ada@example.com" {
		t.Fatalf("giving an address: %q %v %v", to, ok, err)
	}
	if kept, _ := auth.Email(ada); kept != "" {
		t.Errorf("the address %q is kept before its mailbox answered", kept)
	}
	if _, _, again, _ := auth.EmailBegin(ada, "ada@example.com"); again {
		t.Error("a second message would go to the same address a moment after the first")
	}
	stranger := httptest.NewRequest("GET", "https://notes.example.com/sign-in", nil)
	if who, ok := auth.EmailConfirm(stranger, code); !ok || who.Name != "Ada" {
		t.Fatalf("confirming: %+v %v", who, ok)
	}
	if _, ok := auth.EmailConfirm(stranger, code); ok {
		t.Error("a confirmation worked twice")
	}
	if kept, _ := auth.Email(ada); kept != "ada@example.com" {
		t.Fatalf("the address kept is %q", kept)
	}

	if _, ways, err := auth.Recover(stranger, "nobody@example.com"); err != nil || len(ways) != 0 {
		t.Errorf("an address nobody gave: %v %v", ways, err)
	}
	to, ways, err := auth.Recover(stranger, "ADA@example.com")
	if err != nil || len(ways) != 1 || ways[0].Person.Name != "Ada" || to != "ada@example.com" {
		t.Fatalf("recovering: %q %+v %v", to, ways, err)
	}
	if who, ok := auth.Linked(stranger, ways[0].Code); !ok || who.ID != "ada" {
		t.Errorf("what was made is no device link for Ada: %+v %v", who, ok)
	}
	// Asked again a moment later: nothing more is sent there.
	if _, ways, _ := auth.Recover(stranger, "ada@example.com"); len(ways) != 0 {
		t.Error("a second way back in was made a moment after the first went there")
	}

	if err := auth.Send(httptest.NewRecorder(), stranger, to, "Zurück zu Notes", "Öffnen:\nhttps://notes.example.com/x", ""); err != nil {
		t.Fatal(err)
	}
	got := mail.sent[0]
	if got.from != "sign-in@notes.example.com" || got.to != "ada@example.com" {
		t.Errorf("sent from %q to %q", got.from, got.to)
	}
	head, body, _ := strings.Cut(got.raw, "\r\n\r\n")
	text, _ := base64.StdEncoding.DecodeString(strings.ReplaceAll(body, "\r\n", ""))
	if !strings.Contains(string(text), "Öffnen:\r\nhttps://notes.example.com/x") || !strings.Contains(head, "Subject: =?utf-8?B?") || !strings.Contains(head, "<sign-in@notes.example.com>") {
		t.Errorf("the message:\n%s\n\n%s", head, text)
	}
	for _, line := range strings.Split(got.raw, "\r\n") {
		if len(line) > 78 && !strings.HasPrefix(line, "Subject:") && !strings.HasPrefix(line, "From:") {
			t.Errorf("a line of %d characters: %s", len(line), line)
		}
	}

	if err := auth.EmailRemove(ada); err != nil {
		t.Fatal(err)
	}
	delete(accounts.started, sentPrefix+"recover:"+hashOf("ada@example.com"))
	if _, ways, _ := auth.Recover(stranger, "ada@example.com"); len(ways) != 0 {
		t.Error("an address that was taken away still gets someone in")
	}
}

// Under workers.dev an app has no address to write from, and offers none of this; on a developer's machine it does.
func TestAnAppWithoutADomainSendsNothing(t *testing.T) {
	auth, _, mail, _ := signedInAs(t, "https://notes.someone.workers.dev/account")
	r := httptest.NewRequest("GET", "https://notes.someone.workers.dev/sign-in", nil)
	if auth.Mails(r) {
		t.Error("an app under workers.dev says it sends mail")
	}
	if err := auth.Send(httptest.NewRecorder(), r, "ada@example.com", "s", "t", ""); err == nil || len(mail.sent) != 0 {
		t.Error("an app under workers.dev sent mail")
	}
	if !auth.Mails(httptest.NewRequest("GET", "http://localhost:8787/sign-in", nil)) {
		t.Error("an app on a developer's machine does not say it sends mail")
	}
}

// Someone's passkeys are theirs to list and to take away, down to the last, which stays.
func TestTheLastPasskeyStays(t *testing.T) {
	auth, accounts, _, ada := signedInAs(t, "https://notes.example.com/account")
	accounts.AddPasskey(t.Context(), "ada", "one", "{}", "Chrome, Windows")
	if err := auth.RemovePasskey(ada, "one"); err == nil {
		t.Error("someone's only passkey was taken away")
	}
	accounts.AddPasskey(t.Context(), "ada", "two", "{}", "Safari, iPhone")
	if err := auth.RemovePasskey(ada, "nobody's"); err == nil {
		t.Error("a passkey that is not theirs was taken away")
	}
	if err := auth.RemovePasskey(ada, "one"); err != nil {
		t.Fatal(err)
	}
	if kept, _ := auth.Passkeys(ada); len(kept) != 1 || kept[0].Name != "Safari, iPhone" {
		t.Errorf("what is left: %+v", kept)
	}
}

func TestADeviceIsNamedByItsBrowserAndSystem(t *testing.T) {
	for agent, want := range map[string]string{
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36":                         "Chrome, Windows",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36 Edg/142.0.0.0":           "Edge, Windows",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 19_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.1 Mobile/15E148 Safari/604.1": "Safari, iPhone",
		"Mozilla/5.0 (Linux; Android 16; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Mobile Safari/537.36":                   "Chrome, Android",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:145.0) Gecko/20100101 Firefox/145.0":                                                    "Firefox, Mac",
		"curl/8.7.1": "",
	} {
		if got := deviceName(agent); got != want {
			t.Errorf("%s\n\tis %q, want %q", agent, got, want)
		}
	}
}

// told is what an answer says the Worker's JavaScript is to have the browser draw.
func told(t *testing.T, w *httptest.ResponseRecorder) draw {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(w.Header().Get(app.DrawHeader))
	var what draw
	if err != nil || json.Unmarshal(raw, &what) != nil || what.Binding == "" {
		t.Fatalf("the answer does not say what to draw: %q", w.Header().Get(app.DrawHeader))
	}
	return what
}

// A page is drawn as a document by the app's browser, which asks as whoever the document is for: with a token
// that is them, as a caller that is no session, for a minute. Go only says so, on its answer. A message with a
// page is kept until its page comes back, and then goes with its words and the page.
func TestAPageIsDrawnForItsReader(t *testing.T) {
	auth, _, mail, ada := signedInAs(t, "https://notes.example.com/account")
	if err := auth.PDF(httptest.NewRecorder(), ada, "/de/notes"); err == nil {
		t.Error("an app with no browser drew a document")
	}
	auth.people.Browser, auth.people.Queue = cloud.BoundBrowser("BROWSER"), cloud.BoundQueue("QUEUE")
	for _, elsewhere := range []string{"https://evil.example/", "//evil.example/", "notes"} {
		if err := auth.PDF(httptest.NewRecorder(), ada, elsewhere); err == nil {
			t.Errorf("%q, which is no path of the app, was drawn", elsewhere)
		}
	}
	w := httptest.NewRecorder()
	if err := auth.PDF(w, ada, "/de/notes?open=1"); err != nil {
		t.Fatal(err)
	}
	what := told(t, w)
	headers, _ := what.Options["setExtraHTTPHeaders"].(map[string]any)
	token, _ := headers["Authorization"].(string)
	if what.Binding != "BROWSER" || what.Action != "pdf" || what.Options["url"] != "https://notes.example.com/de/notes?open=1" || headers[app.DocumentHeader] != app.DocumentPDF || !strings.HasPrefix(token, "Bearer "+tokenPrefix) {
		t.Fatalf("what is to be drawn: %+v", what)
	}
	// What the browser is handed is Ada, and no session of hers: it opens her pages and changes nothing of her
	// account.
	as := httptest.NewRequest("GET", "https://notes.example.com/de/notes", nil)
	as.Header.Set("Authorization", token)
	who, _ := auth.Caller(as)
	if who.Person != "Ada" || who.Scheme != DocumentScheme {
		t.Errorf("the browser's caller: %+v", who)
	}
	if _, err := auth.Device(as); err == nil {
		t.Error("the app's browser made a device link as if it were a person signed in")
	}
	// Nobody is drawn the page anyone is: no token.
	stranger := httptest.NewRequest("GET", "https://notes.example.com/", nil)
	w = httptest.NewRecorder()
	auth.PDF(w, stranger, "/")
	if headers, _ := told(t, w).Options["setExtraHTTPHeaders"].(map[string]any); headers["Authorization"] != nil {
		t.Errorf("for nobody the browser is handed a token: %v", headers)
	}

	// A message with a page: nothing is sent until the page comes back, under the name the answer gave, once.
	w = httptest.NewRecorder()
	if err := auth.Send(w, stranger, "ada@example.com", "Hallo", "Die Worte", "/de/sign-in/letter"); err != nil {
		t.Fatal(err)
	}
	what = told(t, w)
	if len(mail.sent) != 0 || what.Action != "content" || what.Then != app.LetterPath || what.Letter == "" || what.Queue != "QUEUE" {
		t.Fatalf("a message with a page: %d sent, and to be drawn: %+v", len(mail.sent), what)
	}
	back := func(name string) error {
		r := httptest.NewRequest("POST", "https://notes.example.com"+app.LetterPath, strings.NewReader("<p style=\"color: rgb(0, 0, 0)\">Hallo</p>"))
		r.Header.Set(app.LetterHeader, name)
		return auth.Deliver(r, nil)
	}
	if err := back("ch_made_up"); err == nil || len(mail.sent) != 0 {
		t.Error("a page handed back for no message sent one")
	}
	if err := back(what.Letter); err != nil {
		t.Fatal(err)
	}
	if err := back(what.Letter); err == nil || len(mail.sent) != 1 {
		t.Errorf("a message went %d times", len(mail.sent))
	}
	raw := mail.sent[0].raw
	plain, page := strings.Index(raw, "Content-Type: text/plain"), strings.Index(raw, "Content-Type: text/html")
	if mail.sent[0].to != "ada@example.com" || !strings.Contains(raw, "multipart/alternative") || plain < 0 || page < plain {
		t.Errorf("the message has not its words and then its page:\n%s", raw)
	}
	_, part, _ := strings.Cut(raw, "Content-Type: text/html")
	_, part, _ = strings.Cut(part, "\r\n\r\n")
	part, _, _ = strings.Cut(part, "\r\n--")
	drawn, _ := base64.StdEncoding.DecodeString(strings.ReplaceAll(part, "\r\n", ""))
	if !strings.Contains(string(drawn), `<p style="color: rgb(0, 0, 0)">Hallo</p>`) {
		t.Errorf("the page drawn is not in the message:\n%s", drawn)
	}

	// A page that goes with a message as a PDF: the same job, and what comes back is the file.
	w = httptest.NewRecorder()
	if err := auth.SendPDF(w, stranger, "ada@example.com", "Notizen", "Im Anhang", "/de/notes", `no"tes`); err != nil {
		t.Fatal(err)
	}
	what = told(t, w)
	if what.Action != "pdf" || what.Letter == "" || what.Queue != "QUEUE" {
		t.Fatalf("a message with a PDF is to be drawn: %+v", what)
	}
	r := httptest.NewRequest("POST", "https://notes.example.com"+app.LetterPath, strings.NewReader("%PDF-1.4 and the rest"))
	r.Header.Set(app.LetterHeader, what.Letter)
	if err := auth.Deliver(r, nil); err != nil {
		t.Fatal(err)
	}
	raw = mail.sent[len(mail.sent)-1].raw
	if !strings.Contains(raw, "multipart/mixed") || !strings.Contains(raw, `filename="no-tes.pdf"`) || !strings.Contains(raw, base64.StdEncoding.EncodeToString([]byte("%PDF-1.4 and the rest"))) {
		t.Errorf("the message has not its PDF:\n%s", raw)
	}
}
