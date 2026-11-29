package api

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/joeblew999/charter/app"
)

// Getting back in. A passkey is on a device, and a device is lost, sold or dropped in a river. Someone with another
// device still signed in makes a device link there (passkeys.go). Someone with none has two ways: an admin makes
// the link for them, or, when they gave an address while they could, the app sends the link there. The address is
// for nothing else: it is no name to sign in with, it is shown to no one, and the sign-in page never asks for it
// first.
//
// An app sends that mail from its own address: sign-in@ the host it is served under. So an app has this once it
// is on a domain of its own, which charter deploy has Cloudflare send for (Email Sending); under workers.dev there
// is no such address, and the pages do not offer what they cannot do.

// Sender sends one message, raw as RFC 5322 has it: an app's send_email binding (env.MAIL, a cloud.Mailer).
type Sender interface {
	Send(from, to string, raw []byte) error
}

// Recovery is a way back in to one account: the device link's code, for the person it is for.
type Recovery struct {
	Person Person
	Code   string
}

// Passkey is one of someone's passkeys as their account page lists it: never the key.
type Passkey struct {
	ID string
	// Name is the browser and the system that made it ("Chrome, Windows"): what its owner knows it by.
	Name string
	// Created is when it was made, and Used when it last signed in (zero: not since it was made).
	Created, Used time.Time
}

// How long after a message another may go to the same address, and how long a new address may be confirmed.
const (
	mailRests    = 5 * time.Minute
	confirmLasts = time.Hour
)

const (
	emailPrefix = "email:"
	sentPrefix  = "sent:"
)

// Mails reports whether the app can send someone a way back in: it has a binding to send through, and an address
// of its own to send from (a domain, or a developer's machine, where wrangler keeps what is sent in a file).
func (a *Auth) Mails(r *http.Request) bool {
	return a.people != nil && a.people.Mail != nil && sender(r) != ""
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

// address is an address as it is kept and compared: one mailbox, in lower case. "" for anything else.
func address(typed string) string {
	typed = strings.TrimSpace(typed)
	parsed, err := mail.ParseAddress(typed)
	if err != nil || parsed.Name != "" || parsed.Address != typed || len(typed) > 254 || !strings.Contains(typed[strings.LastIndex(typed, "@")+1:], ".") {
		return ""
	}
	return strings.ToLower(typed)
}

// rested reports whether a message of a kind may go to an address now, and notes that one does: at most one in a
// while, so that nobody fills another's inbox from here.
func rested(ctx context.Context, accounts Accounts, kind, to string) bool {
	id := sentPrefix + kind + hashOf(to)
	if _, err := accounts.Look(ctx, id); err == nil {
		return false
	}
	return accounts.Begin(ctx, id, "", time.Now().Add(mailRests)) == nil
}

// Send sends one message from the app's address: its words, and, when page is a path of the app and the app draws
// documents (People's Browser), that page as what the message shows. The words are always there: a mail program
// that shows no HTML, and a reader who chose so, read them. The sign-in screen writes both, in its reader's
// language, and hands them here.
//
// With a page the message goes a moment after the answer does: the page is drawn once the reader has been
// answered, and the message is sent when it comes back (documents.go). So the answer takes as long whether or not
// anything is sent, and w is the answer it rides on.
func (a *Auth) Send(w http.ResponseWriter, r *http.Request, to, subject, text, page string) error {
	if !a.Mails(r) {
		return errors.New("api: this app sends no mail: its People have no Mail, or it is served under workers.dev")
	}
	from := sender(r)
	if page != "" && a.Draws() {
		return a.lettered(w, r, waiting{From: from, To: to, Subject: subject, Text: text}, page)
	}
	return a.people.Mail.Send(from, to, composed(a.people.Name, from, to, subject, text, "", "", nil, time.Now()))
}

// SendPDF sends one message from the app's address with a page of the app as a PDF that goes with it, under a
// file's name ("notes.pdf"). It is a job on the app's queue, as a message with a page is: the reader is answered
// at once, and the message goes when its PDF has been drawn. An app that draws no documents sends the words.
func (a *Auth) SendPDF(w http.ResponseWriter, r *http.Request, to, subject, text, page, file string) error {
	if !a.Mails(r) {
		return errors.New("api: this app sends no mail: its People have no Mail, or it is served under workers.dev")
	}
	from := sender(r)
	if !a.Draws() {
		return a.people.Mail.Send(from, to, composed(a.people.Name, from, to, subject, text, "", "", nil, time.Now()))
	}
	// A file's name is a name: nothing that would end the header it is written in.
	file = strings.Map(func(c rune) rune {
		if c == '"' || c == '\\' || c == '/' || c < ' ' {
			return '-'
		}
		return c
	}, file)
	if !strings.HasSuffix(strings.ToLower(file), ".pdf") {
		file += ".pdf"
	}
	return a.attached(w, r, waiting{From: from, To: to, Subject: subject, Text: text, File: file}, page)
}

// composed is a message as RFC 5322 has it, its subject and text in UTF-8: its words, and with html the same as a
// page, of which a mail program shows the one it can (multipart/alternative, the richer last). With a file, that
// goes with it (multipart/mixed): a PDF.
func composed(name, from, to, subject, text, html, fileName string, file []byte, now time.Time) []byte {
	word := func(s string) string { return "=?utf-8?B?" + base64.StdEncoding.EncodeToString([]byte(s)) + "?=" }
	// A subject is one line in one direction: the marks that keep a name's direction apart inside a sentence
	// (intl's isolates) are for a page, and show as boxes in a list of messages.
	subject = strings.NewReplacer("\u2068", "", "\u2069", "", "\u2066", "", "\u2067", "").Replace(subject)
	part := func(b *strings.Builder, kind, content string) {
		b.WriteString("Content-Type: " + kind + "; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
		body := base64.StdEncoding.EncodeToString([]byte(strings.ReplaceAll(strings.ReplaceAll(content, "\r\n", "\n"), "\n", "\r\n")))
		for ; len(body) > 76; body = body[76:] {
			b.WriteString(body[:76] + "\r\n")
		}
		b.WriteString(body + "\r\n")
	}
	var b strings.Builder
	b.WriteString("From: " + word(name) + " <" + from + ">\r\n")
	b.WriteString("To: <" + to + ">\r\n")
	b.WriteString("Subject: " + word(subject) + "\r\n")
	b.WriteString("Date: " + now.UTC().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("Message-ID: <" + strconv.FormatInt(now.UnixNano(), 36) + "." + randomID() + from[strings.LastIndex(from, "@"):] + ">\r\n")
	// Sent by a program, to be answered by no one.
	b.WriteString("Auto-Submitted: auto-generated\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	if len(file) > 0 {
		boundary := "charter-" + randomID()
		b.WriteString("Content-Type: multipart/mixed; boundary=\"" + boundary + "\"\r\n\r\n")
		b.WriteString("--" + boundary + "\r\n")
		part(&b, "text/plain", text)
		b.WriteString("--" + boundary + "\r\n")
		b.WriteString("Content-Type: application/pdf; name=\"" + fileName + "\"\r\nContent-Disposition: attachment; filename=\"" + fileName + "\"\r\nContent-Transfer-Encoding: base64\r\n\r\n")
		for body := base64.StdEncoding.EncodeToString(file); len(body) > 0; {
			n := min(76, len(body))
			b.WriteString(body[:n] + "\r\n")
			body = body[n:]
		}
		b.WriteString("--" + boundary + "--\r\n")
		return []byte(b.String())
	}
	if html == "" {
		part(&b, "text/plain", text)
		return []byte(b.String())
	}
	boundary := "charter-" + randomID()
	b.WriteString("Content-Type: multipart/alternative; boundary=\"" + boundary + "\"\r\n\r\n")
	b.WriteString("--" + boundary + "\r\n")
	part(&b, "text/plain", text)
	b.WriteString("--" + boundary + "\r\n")
	part(&b, "text/html", html)
	b.WriteString("--" + boundary + "--\r\n")
	return []byte(b.String())
}

// Email is the address the person signed in gets back in by, "" when they gave none.
func (a *Auth) Email(r *http.Request) (string, error) {
	who, accounts, err := a.signedIn(r)
	if err != nil {
		return "", err
	}
	return accounts.Email(r.Context(), who.Subject)
}

// EmailBegin starts giving the person signed in an address to get back in by: it answers a code, which the screen
// sends to that address in a link. The address is kept once the link is opened, which shows the mailbox is
// theirs: an address mistyped would otherwise be someone else's way in. ok is false when a message went there a
// moment ago.
func (a *Auth) EmailBegin(r *http.Request, typed string) (to, code string, ok bool, err error) {
	who, accounts, err := a.signedIn(r)
	if err != nil {
		return "", "", false, err
	}
	if to = address(typed); to == "" {
		return "", "", false, app.Status(http.StatusUnprocessableEntity, "that is not an email address")
	}
	if !rested(r.Context(), accounts, "confirm:", to) {
		return to, "", false, nil
	}
	code, _ = newToken()
	return to, code, true, accounts.Begin(r.Context(), emailPrefix+hashOf(code), who.Subject+"\n"+to, time.Now().Add(confirmLasts))
}

// EmailConfirm keeps the address a confirmation's code is for, once, and says whose it is now.
func (a *Auth) EmailConfirm(r *http.Request, code string) (who Person, ok bool) {
	if a.people == nil || code == "" {
		return who, false
	}
	accounts, err := a.people.Accounts()
	if err != nil {
		return who, false
	}
	data, err := accounts.Take(r.Context(), emailPrefix+hashOf(code))
	if err != nil {
		return who, false
	}
	id, to, _ := strings.Cut(data, "\n")
	if who, err = accounts.Person(r.Context(), id); err != nil {
		return who, false
	}
	return who, accounts.SetEmail(r.Context(), id, to) == nil
}

// Confirming is whose address a confirmation's code is for, left where it is: what the message that carries it
// says.
func (a *Auth) Confirming(r *http.Request, code string) (who Person, ok bool) {
	if a.people == nil || code == "" {
		return who, false
	}
	accounts, err := a.people.Accounts()
	if err != nil {
		return who, false
	}
	data, err := accounts.Look(r.Context(), emailPrefix+hashOf(code))
	if err != nil {
		return who, false
	}
	id, _, _ := strings.Cut(data, "\n")
	who, err = accounts.Person(r.Context(), id)
	return who, err == nil
}

// EmailRemove forgets the address the person signed in gets back in by.
func (a *Auth) EmailRemove(r *http.Request) error {
	who, accounts, err := a.signedIn(r)
	if err != nil {
		return err
	}
	return accounts.SetEmail(r.Context(), who.Subject, "")
}

// Recover makes a device link for each account that gets back in by an address, for the screen to send there.
// None when no account does, or when a message went there a moment ago: the screen answers the same either way,
// so nobody learns from it whose address is known here.
func (a *Auth) Recover(r *http.Request, typed string) (to string, ways []Recovery, err error) {
	if !a.Mails(r) {
		return "", nil, app.NotFound("this app sends no mail")
	}
	accounts, err := a.people.Accounts()
	if err != nil {
		return "", nil, err
	}
	if to = address(typed); to == "" {
		return "", nil, nil
	}
	people, err := accounts.ByEmail(r.Context(), to)
	if err != nil || len(people) == 0 || !rested(r.Context(), accounts, "recover:", to) {
		return to, nil, err
	}
	for _, who := range people {
		code, err := device(r.Context(), accounts, who.ID)
		if err != nil {
			return to, nil, err
		}
		ways = append(ways, Recovery{Person: who, Code: code})
	}
	return to, ways, nil
}

// Passkeys are the passkeys of the person signed in, the first made first.
func (a *Auth) Passkeys(r *http.Request) ([]Passkey, error) {
	who, accounts, err := a.signedIn(r)
	if err != nil {
		return nil, err
	}
	return accounts.PasskeyList(r.Context(), who.Subject)
}

// RemovePasskey takes one of them away: the one on a device that is gone. The last one stays, since without it
// there is no signing in: an account is deleted as a whole.
func (a *Auth) RemovePasskey(r *http.Request, id string) error {
	who, accounts, err := a.signedIn(r)
	if err != nil {
		return err
	}
	kept, err := accounts.PasskeyList(r.Context(), who.Subject)
	if err != nil {
		return err
	}
	if len(kept) < 2 {
		return app.Status(http.StatusUnprocessableEntity, "this is your only passkey: add another device first")
	}
	return accounts.RemovePasskey(r.Context(), who.Subject, id)
}

// deviceName is what a passkey is known by: the browser and the system that asked for it, from what the browser
// says of itself. It is a label for its owner and decides nothing.
func deviceName(agent string) string {
	pick := func(marks ...string) string {
		for i := 0; i+1 < len(marks); i += 2 {
			if strings.Contains(agent, marks[i]) {
				return marks[i+1]
			}
		}
		return ""
	}
	browser := pick("Edg/", "Edge", "EdgA/", "Edge", "EdgiOS/", "Edge", "OPR/", "Opera", "SamsungBrowser/", "Samsung Internet",
		"Firefox/", "Firefox", "FxiOS/", "Firefox", "CriOS/", "Chrome", "Chrome/", "Chrome", "Safari/", "Safari")
	system := pick("iPhone", "iPhone", "iPad", "iPad", "Android", "Android", "Windows", "Windows", "CrOS", "ChromeOS",
		"Macintosh", "Mac", "Mac OS X", "Mac", "Linux", "Linux")
	switch {
	case browser != "" && system != "":
		return browser + ", " + system
	case browser != "":
		return browser
	}
	return system
}
