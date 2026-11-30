package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/joeblew999/charter/app"
)

// signedInAs is an app with one person, and a request that is their session, at an address.
func signedInAs(t *testing.T, at string) (*Auth, *fakeAccounts, *http.Request) {
	t.Helper()
	accounts := newFakeAccounts()
	auth := NewAuth(func(string) string { return "" },
		People{Name: "Notes", Accounts: func() (Accounts, error) { return accounts, nil },
			Roles: map[string][]Scope{"member": {read}}, Role: "member"})
	accounts.Create(t.Context(), Person{ID: "ada", Name: "Ada", Role: "member"})
	session, hash := newToken()
	accounts.Issue(t.Context(), "ada", SessionScheme, "", hash, nil, time.Time{})
	r := httptest.NewRequest("POST", at, nil)
	r.AddCookie(&http.Cookie{Name: app.SessionCookie, Value: session})
	return auth, accounts, r
}

// An address is kept once its mailbox answered, and the app then sends a way back in there: once in a while, to
// that address alone, and with nothing to tell a stranger whose address is known.
func TestAnAddressGetsSomeoneBackIn(t *testing.T) {
	auth, accounts, ada := signedInAs(t, "https://notes.example.com/account")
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

	if err := auth.EmailRemove(ada); err != nil {
		t.Fatal(err)
	}
	delete(accounts.started, sentPrefix+"recover:"+hashOf("ada@example.com"))
	if _, ways, _ := auth.Recover(stranger, "ada@example.com"); len(ways) != 0 {
		t.Error("an address that was taken away still gets someone in")
	}
}

// Someone's passkeys are theirs to list and to take away, down to the last, which stays.
func TestTheLastPasskeyStays(t *testing.T) {
	auth, accounts, ada := signedInAs(t, "https://notes.example.com/account")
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

// The app's own browser asks as whoever a document is for: with a token that is them for a while, as a caller
// that is no session of theirs. For nobody it is handed none.
func TestTheBrowserAsksAsItsReader(t *testing.T) {
	auth, _, ada := signedInAs(t, "https://notes.example.com/account")
	authorization, err := auth.DrawAs(ada, time.Minute)
	if err != nil || !strings.HasPrefix(authorization, "Bearer "+tokenPrefix) {
		t.Fatalf("what the browser is handed: %q %v", authorization, err)
	}
	as := httptest.NewRequest("GET", "https://notes.example.com/de/notes", nil)
	as.Header.Set("Authorization", authorization)
	who, _ := auth.Caller(as)
	if who.Person != "Ada" || who.Scheme != DocumentScheme {
		t.Errorf("the browser's caller: %+v", who)
	}
	// It opens her pages, and changes nothing of her account.
	if _, err := auth.Device(as); err == nil {
		t.Error("the app's browser made a device link as if it were a person signed in")
	}
	// What it was handed is not handed on: a page drawn for the browser draws no other.
	if again, _ := auth.DrawAs(as, time.Minute); again != "" {
		t.Error("the app's browser was handed a token of its own to hand on")
	}
	if authorization, err := auth.DrawAs(httptest.NewRequest("GET", "https://notes.example.com/", nil), time.Minute); err != nil || authorization != "" {
		t.Errorf("for nobody the browser is handed %q %v", authorization, err)
	}
}
