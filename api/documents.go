package api

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/joeblew999/charter/app"
	"github.com/joeblew999/charter/internal/accounts"
)

// Who the app's own browser asks as. A page of the app is drawn as a document (a PDF, what a message shows:
// app's mail.go) by Cloudflare's browser, at the page's own address, and for an app with people it is let in as
// whoever the document is for: it is handed a token that is them for a while, which it sends as any program sends
// one. So a page shows in a document exactly what it shows that person in their browser, and a page they may not
// open is no document either. Who may do what is asked once, of the same Auth.

// DocumentScheme is who vouched for a Caller that is the app's own browser, drawing a page for a person. It is no
// session: it opens their pages, and changes nothing of their account.
const DocumentScheme = "document"

// DrawAs is the Authorization the app's browser asks with when it draws a page for whoever makes r: a token that
// is them for as long as lasts, and "" for nobody, who is drawn the page anyone is. It is how Auth is an
// app.Drawer.
func (a *Auth) DrawAs(r *http.Request, lasts time.Duration) (string, error) {
	who, _ := a.Caller(r)
	if a.people == nil || who.Subject == "" || (who.Scheme != SessionScheme && who.Scheme != TokenScheme) {
		return "", nil
	}
	accounts, err := a.people.Accounts()
	if err != nil {
		return "", err
	}
	token, hash := newToken()
	// A program's token may do less than its person: so may what is drawn for it.
	var narrowed []string
	if who.Scheme == TokenScheme {
		narrowed = app.Words(who.Scopes)
	}
	if err := accounts.Issue(r.Context(), who.Subject, DocumentScheme, "", hash, narrowed, time.Now().Add(lasts)); err != nil {
		return "", err
	}
	return "Bearer " + token, nil
}

// Message is one the app wrote, as its note has it: never what it said, and of whom it went to only enough to
// know it by.
type Message struct {
	ID int64
	app.Sent
	At time.Time
}

// How many notes are kept: the last of them.
const messagesKept = 500

// Noted and Ended are how Auth is an app.Recorder: what the app writes to people is noted where its people are
// kept, for whoever runs the app. A note that cannot be kept stops no message.
func (a *Auth) Noted(r *http.Request, sent app.Sent) int64 {
	if a.people == nil {
		return 0
	}
	accounts, err := a.people.Accounts()
	if err != nil {
		return 0
	}
	id, err := accounts.RecordMessage(r.Context(), sent)
	if err != nil {
		log.Printf("api: a message was not noted: %v", err)
		return 0
	}
	return id
}

func (a *Auth) Ended(r *http.Request, id int64, outcome, detail string) {
	if a.people == nil {
		return
	}
	accounts, err := a.people.Accounts()
	if err != nil {
		return
	}
	if err := accounts.MessageOutcome(r.Context(), id, outcome, detail); err != nil {
		log.Printf("api: how a message ended was not noted: %v", err)
	}
}

// Messages are the last messages the app wrote, newest first, for whoever may manage people.
func (a *Auth) Messages(r *http.Request) ([]Message, error) {
	accounts, err := a.managing(r)
	if err != nil {
		return nil, err
	}
	return accounts.Messages(r.Context())
}

func (a d1Accounts) RecordMessage(_ context.Context, sent app.Sent) (int64, error) {
	id, err := accounts.RecordMessage(a.db, sent.To, sent.Subject, sent.Kind, sent.Outcome)
	if err != nil {
		return 0, err
	}
	if sent.Detail != "" {
		err = accounts.SetMessageOutcome(a.db, sent.Outcome, sent.Detail, id)
	}
	// The last of them are kept.
	if id > messagesKept && id%50 == 0 {
		accounts.ForgetOldMessages(a.db, id-messagesKept)
	}
	return id, err
}

func (a d1Accounts) MessageOutcome(_ context.Context, id int64, outcome, detail string) error {
	return accounts.SetMessageOutcome(a.db, outcome, detail, id)
}

func (a d1Accounts) Messages(context.Context) ([]Message, error) {
	rows, err := accounts.Messages(a.db)
	out := make([]Message, len(rows))
	for i, row := range rows {
		out[i] = Message{ID: row.ID, Sent: app.Sent{To: row.Recipient, Subject: row.Subject, Kind: row.Kind, Outcome: row.Outcome, Detail: row.Detail}, At: moment(row.CreatedAt)}
	}
	return out, err
}
