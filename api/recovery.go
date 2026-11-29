package api

import (
	"context"
	"net/http"
	"net/mail"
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
// The app sends that mail itself (app's mail.go), from its own address: so an app has this once it is on a domain
// of its own, and the sign-in screen offers it where the app can do it (app.Mails).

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

// Recover makes a device link for each account that gets back in by an address, for the screen to send there
// (app.Send).
// None when no account does, or when a message went there a moment ago: the screen answers the same either way,
// so nobody learns from it whose address is known here.
func (a *Auth) Recover(r *http.Request, typed string) (to string, ways []Recovery, err error) {
	if a.people == nil {
		return "", nil, app.NotFound("this app has no people")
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
