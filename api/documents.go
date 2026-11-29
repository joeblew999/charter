package api

import (
	"net/http"
	"time"

	"github.com/joeblew999/charter/app"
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
