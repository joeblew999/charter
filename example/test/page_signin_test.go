package test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/joeblew999/charter/app"
	"github.com/joeblew999/charter/app/apptest"
	"github.com/joeblew999/charter/cloud"
	"github.com/joeblew999/charter/example/env"
	"github.com/joeblew999/charter/example/pages"
	"github.com/joeblew999/charter/example/pages/screens"
	notes "github.com/joeblew999/charter/example/sdk/go"
	"github.com/joeblew999/charter/example/sdk/go/option"
)

// Who may do what is one rule for the pages and for the API: writing a note needs someone who may write. A reader
// signs in with a passkey (the browser's virtual authenticator here, a finger or a face otherwise); a program
// carries a token that person made.

// Nobody is offered the way to sign in where the form would be; signed up, they have the form, their note is kept,
// and the header says who they are. Signed out, they are nobody again, and their passkey signs them back in.
func TestSigningInOnThePage(t *testing.T) {
	t.Parallel()
	page := apptest.Browser(t)
	page.Open(at(pages.Home{}))
	page.WaitText("#sign-in-to-write", "Sign in")
	page.SignUp(at(screens.SignInPage{}), "Ada")
	page.Open(at(pages.Home{}))
	page.WaitText("#account-link", "Ada")
	body := "by Ada at " + time.Now().Format(time.RFC3339Nano)
	page.Type(el(pages.Home.Form)+` input[name=body]`, body)
	page.Click(el(pages.Home.Form) + ` button[type=submit]`)
	page.WaitText(el(pages.Home.List), body)

	page.Open(at(screens.AccountPage{}))
	page.WaitText("#account-name", "Ada")
	// Signed out, the account page asks to sign in again, and the header is no one's.
	page.Click("#sign-out")
	page.WaitText("#sign-in-link", "Sign in")
	page.SignIn(at(screens.SignInPage{}))
	page.Open(at(pages.Home{}))
	page.WaitText("#account-link", "Ada")
}

// What is someone's own is nobody else's: the account page sends whoever is not signed in to sign in, and brings
// them back to it afterwards.
func TestTheAccountPageNeedsSomeoneSignedIn(t *testing.T) {
	t.Parallel()
	page := apptest.Browser(t)
	page.Open(at(screens.AccountPage{}))
	if path := page.Path(); path != at(screens.SignInPage{}) {
		t.Fatalf("nobody opening the account page is at %s", path)
	}
	page.Type("#sign-up-name", "Grace")
	page.Click(`#sign-up button[type=submit]`)
	page.WaitText("#account-name", "Grace")
	page.Leave(at(screens.SignInPage{}))
	if path := page.Path(); path != at(screens.AccountPage{}) {
		t.Errorf("after signing in, at %s", path)
	}
}

// The same rule on both sides, for each kind of caller. Nobody: the page's form is refused, and so is the API's
// createNote. Someone signed in: both are let through. And the token that person makes on their account page is
// them, through the API's own SDK.
func TestThePageAndTheAPIAgreeOnWhoMayWrite(t *testing.T) {
	t.Parallel()
	base := apptest.Base(t)
	form := func(client *http.Client) int {
		res, err := client.PostForm(base+at(pages.PostNote{}), url.Values{"body": {"a note"}})
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
		return res.StatusCode
	}
	create := func(options ...option.RequestOption) error {
		_, err := sdk(t, options...).Notes.Create(t.Context(), &notes.CreateNotesRequest{Body: "a note"})
		return err
	}
	// Nobody.
	plain := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if code := form(plain); code != http.StatusSeeOther {
		t.Errorf("nobody posting the page's form: HTTP %d, want a redirect to sign in", code)
	}
	if err := create(); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("nobody calling createNote: %v, want 401", err)
	}
	// Someone signed in: a token of theirs, made on the account's API tokens page.
	page := apptest.Browser(t)
	page.SignUp(at(screens.SignInPage{}), "Lin")
	page.Open(at(screens.AccountTokens{}))
	page.Type(el(screens.AccountTokens.Tokens)+` input[name=name]`, "a test")
	page.Click(el(screens.AccountTokens.Tokens) + ` button[type=submit]`)
	page.WaitText("#token-made", "ch_")
	token := strings.TrimSpace(page.Text("#token-made"))
	if err := create(option.WithToken(token)); err != nil {
		t.Errorf("createNote with a token made on the API tokens page: %v", err)
	}
	// Revoked, it is nobody's.
	page.Click(el(screens.AccountTokens.Tokens) + ` li button`)
	page.WaitText(el(screens.AccountTokens.Tokens), "Make a token")
	for start := time.Now(); ; time.Sleep(200 * time.Millisecond) {
		if err := create(option.WithToken(token)); err != nil && strings.Contains(err.Error(), "401") {
			break
		}
		if time.Since(start) > 10*time.Second {
			t.Fatal("the token still writes after it was revoked")
		}
	}
}

// Roles are one rule too. A member's note: another member may not take it away, on the page (no button) or through
// the API (403); made a moderator by an admin, the same person may, through both. What they are changes at once:
// in the session they have open, and for the token they made before.
func TestRolesDecideWhoMayRemoveANote(t *testing.T) {
	t.Parallel()
	admin := sdk(t, option.WithToken(apptest.Secret(t, env.ADMIN_TOKEN)))
	// Ada writes a note.
	ada := apptest.Browser(t)
	ada.SignUp(at(screens.SignInPage{}), "Ada the writer")
	ada.Open(at(pages.Home{}))
	body := "Ada's, at " + time.Now().Format(time.RFC3339Nano)
	ada.Type(el(pages.Home.Form)+` input[name=body]`, body)
	ada.Click(el(pages.Home.Form) + ` button[type=submit]`)
	ada.WaitText(el(pages.Home.List), body)

	// Mo, another member, with a token for a program of theirs.
	mo := apptest.Browser(t)
	name := "Mo " + time.Now().Format("150405.000000")
	mo.SignUp(at(screens.SignInPage{}), name)
	mo.Open(at(screens.AccountPage{}))
	mo.WaitText("#role", "member")
	mo.Open(at(screens.AccountTokens{}))
	mo.Type(el(screens.AccountTokens.Tokens)+` input[name=name]`, "Mo's program")
	mo.Click(el(screens.AccountTokens.Tokens) + ` button[type=submit]`)
	mo.WaitText("#token-made", "ch_")
	program := sdk(t, option.WithToken(strings.TrimSpace(mo.Text("#token-made"))))

	// Ada's note, as the API has it, and as Mo's page shows it: with no way to take it away.
	list, err := program.Notes.List(t.Context(), &notes.ListNotesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	var note int64
	for _, n := range list.Results {
		if n.Body == body {
			note = n.ID
		}
	}
	if note == 0 {
		t.Fatalf("Ada's note is not in the list")
	}
	row := row(note)
	mo.Open(at(pages.Home{}))
	mo.WaitText(row, body)
	if mo.Has(row + ` [data-remove]`) {
		t.Error("a member's page has the button for another's note")
	}
	if err := program.Notes.Delete(t.Context(), &notes.DeleteNotesRequest{ID: note}); err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("a member removing another's note through the API: %v, want 403", err)
	}
	// Nor may Mo say who is what.
	if _, err := program.People.List(t.Context()); err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("a member listing people: %v, want 403", err)
	}

	// An admin makes Mo a moderator.
	people, err := admin.People.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var id string
	for _, p := range people.Data {
		if p.Name != nil && *p.Name == name {
			id = p.ID
		}
	}
	if id == "" {
		t.Fatalf("%s is not among the people", name)
	}
	if _, err := admin.People.SetRole(t.Context(), &notes.SetRolePeopleRequest{ID: id, Role: notes.SetRolePeopleRequestRoleModerator}); err != nil {
		t.Fatal(err)
	}

	// Now Mo may: the page they open has the button, in the session they had; and it takes the note away.
	mo.Open(at(screens.AccountPage{}))
	mo.WaitText("#role", "moderator")
	mo.Open(at(pages.Home{}))
	mo.WaitText(row, body)
	mo.Click(row + ` [data-remove]`)
	for start := time.Now(); strings.Contains(mo.Text(el(pages.Home.List)), body); time.Sleep(100 * time.Millisecond) {
		if time.Since(start) > 10*time.Second {
			t.Fatal("the moderator's button did not take the note away")
		}
	}
	// And so may the token Mo made before, through the API: on another note of Ada's.
	body2 := body + ", again"
	ada.Open(at(pages.Home{}))
	ada.Type(el(pages.Home.Form)+` input[name=body]`, body2)
	ada.Click(el(pages.Home.Form) + ` button[type=submit]`)
	ada.WaitText(el(pages.Home.List), body2)
	list, err = program.Notes.List(t.Context(), &notes.ListNotesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range list.Results {
		if n.Body == body2 {
			if err := program.Notes.Delete(t.Context(), &notes.DeleteNotesRequest{ID: n.ID}); err != nil {
				t.Errorf("a moderator's token removing another's note through the API: %v", err)
			}
		}
	}
}

// Who is what is an admin's to say, on a page: a member gets a 403 there; made an admin (by the operator's token,
// which is how the first one is), they see everyone and give someone a role by choosing it.
func TestAnAdminGivesRolesOnThePeoplePage(t *testing.T) {
	t.Parallel()
	operator := sdk(t, option.WithToken(apptest.Secret(t, env.ADMIN_TOKEN)))
	boss := apptest.Browser(t)
	name := "Boss " + time.Now().Format("150405.000000")
	boss.SignUp(at(screens.SignInPage{}), name)
	res, err := http.Get(apptest.Base(t) + at(screens.PeoplePage{}))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	boss.Open(at(screens.AccountPage{}))
	if boss.Has("#people-link") {
		t.Error("a member is offered the people page")
	}
	people, err := operator.People.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var id string
	for _, p := range people.Data {
		if p.Name != nil && *p.Name == name {
			id = p.ID
		}
	}
	if _, err := operator.People.SetRole(t.Context(), &notes.SetRolePeopleRequest{ID: id, Role: notes.SetRolePeopleRequestRoleAdmin}); err != nil {
		t.Fatal(err)
	}
	boss.Open(at(screens.AccountPage{}))
	boss.Click("#people-link")
	boss.WaitText("#people", name)
	// Their own row: an admin makes themselves a moderator, and the page says so.
	row := el(screens.PeoplePage.Person) + "--" + id
	boss.Select(row+` select`, "moderator")
	for start := time.Now(); ; time.Sleep(100 * time.Millisecond) {
		after, err := operator.People.List(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		done := false
		for _, p := range after.Data {
			done = done || (p.ID == id && p.Role == notes.PersonRoleModerator)
		}
		if done {
			break
		}
		if time.Since(start) > 10*time.Second {
			t.Fatal("choosing a role on the people page did not give it")
		}
	}
	// No longer an admin, the page is no longer theirs.
	boss.Open(at(screens.AccountPage{}))
	if boss.Has("#people-link") {
		t.Error("a moderator is offered the people page")
	}
}

// Deleting an account is its person's to do, on their account page, asked twice. With it goes what they wrote:
// the page no longer has their note, and they are nobody again.
func TestAnAccountIsDeletedWithWhatItWrote(t *testing.T) {
	t.Parallel()
	page := apptest.Browser(t)
	page.SignUp(at(screens.SignInPage{}), "Leaver")
	page.Open(at(pages.Home{}))
	body := "left behind at " + time.Now().Format(time.RFC3339Nano)
	page.Type(el(pages.Home.Form)+` input[name=body]`, body)
	page.Click(el(pages.Home.Form) + ` button[type=submit]`)
	page.WaitText(el(pages.Home.List), body)

	page.Open(at(screens.AccountDelete{}))
	page.Click(`#leave button[type=submit]`)
	page.WaitText("#sign-in-link", "Sign in")
	if strings.Contains(apptest.Get(t, at(pages.Home{})), body) {
		t.Error("the note is still on the page after its writer deleted their account")
	}
}

// A passkey the device still has after its account was deleted is said so, in the reader's words (the screen's own
// message, not the passkey library's), and the device is told to forget it.
func TestAPasskeyWhoseAccountIsGoneIsSaidSo(t *testing.T) {
	t.Parallel()
	page := apptest.Browser(t)
	page.SignUp(at(screens.SignInPage{}), "Gone")
	page.Open(at(screens.AccountDelete{}))
	page.Click(`#leave button[type=submit]`)
	page.WaitText("#sign-in-link", "Sign in")

	page.Open(at(screens.SignInPage{}))
	page.Press("#sign-in-passkey")
	page.WaitText("#sign-in-error", page.Attr("#sign-in", "data-unknown"))
}

// An invitation makes whoever signs up through it what it says, once: how an app gets its first admin (go tool
// charter run people:invite admin makes the same thing), and how an admin brings in another on the people page.
// Whoever may not manage people makes none.
func TestAnInvitationMakesAnAdmin(t *testing.T) {
	t.Parallel()
	form := "application/x-www-form-urlencoded"
	if res := as(t, env.WRITE_TOKEN, "POST", at(screens.PeopleInvite{}), form, strings.NewReader("role=admin")); res.StatusCode != http.StatusForbidden {
		t.Errorf("a writer making an invitation: HTTP %d, want 403", res.StatusCode)
	}
	res := as(t, env.ADMIN_TOKEN, "POST", at(screens.PeopleInvite{}), form, strings.NewReader("role=admin"))
	html, _ := io.ReadAll(res.Body)
	res.Body.Close()
	link := regexp.MustCompile(`/__charter/invite\?code=([A-Za-z0-9_-]+)`).FindStringSubmatch(string(html))
	if res.StatusCode != http.StatusOK || link == nil {
		t.Fatalf("making an invitation: HTTP %d\n%s", res.StatusCode, html)
	}
	// The link leads to the sign-in page, with its code.
	door := as(t, cloud.Variable{}, "GET", link[0], "", nil)
	door.Body.Close()
	signIn := at(screens.SignInPage{}) + "?invite=" + link[1]
	if to := door.Header.Get("Location"); door.StatusCode != http.StatusSeeOther || to != signIn {
		t.Fatalf("the invitation's link: HTTP %d to %q, want %q", door.StatusCode, to, signIn)
	}
	page := apptest.Browser(t)
	page.SignUp(signIn, "Invited")
	page.Open(at(screens.AccountPage{}))
	page.WaitText("#role", "admin")
	if !page.Has("#people-link") {
		t.Error("someone invited as an admin has no way to the people page")
	}
	// Once: the same link makes nobody else anything.
	again := as(t, cloud.Variable{}, "POST", at(screens.SignUpBegin{}), "application/json", strings.NewReader(`{"name":"Second","invite":"`+link[1]+`"}`))
	again.Body.Close()
	if again.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("signing up with an invitation that was used: HTTP %d, want 422", again.StatusCode)
	}
}

// Someone who has an account already opens an invitation's link and accepts it: they are what it says, at once.
func TestAnInvitationIsAcceptedBySomeoneSignedIn(t *testing.T) {
	t.Parallel()
	page := apptest.Browser(t)
	page.SignUp(at(screens.SignInPage{}), "Here already")
	res := as(t, env.ADMIN_TOKEN, "POST", at(screens.PeopleInvite{}), "application/x-www-form-urlencoded", strings.NewReader("role=moderator"))
	html, _ := io.ReadAll(res.Body)
	res.Body.Close()
	link := regexp.MustCompile(`/__charter/invite\?code=[A-Za-z0-9_-]+`).FindString(string(html))
	if link == "" {
		t.Fatalf("making an invitation: HTTP %d\n%s", res.StatusCode, html)
	}
	page.Open(link)
	page.Click("#accept button")
	page.WaitText("#role", "moderator")
}

// The same link for someone who has an account and is signed out: the page says what the invitation is to, they
// sign in with their passkey, and they are that, on their account page. A link that is spent says so.
func TestAnInvitationSurvivesSigningIn(t *testing.T) {
	t.Parallel()
	page := apptest.Browser(t)
	page.SignUp(at(screens.SignInPage{}), "Back again")
	page.Open(at(screens.AccountPage{}))
	page.Click("#sign-out")
	page.WaitText("#sign-in-link", "Sign in")

	res := as(t, env.ADMIN_TOKEN, "POST", at(screens.PeopleInvite{}), "application/x-www-form-urlencoded", strings.NewReader("role=admin"))
	html, _ := io.ReadAll(res.Body)
	res.Body.Close()
	code := regexp.MustCompile(`/__charter/invite\?code=([A-Za-z0-9_-]+)`).FindStringSubmatch(string(html))
	if code == nil {
		t.Fatalf("making an invitation: HTTP %d\n%s", res.StatusCode, html)
	}
	link := at(screens.SignInPage{}) + "?invite=" + code[1]
	page.Open(link)
	page.WaitText("#heading", "admin")
	page.SignIn(link)
	page.WaitText("#role", "admin")
	if path := page.Path(); path != at(screens.AccountPage{}) {
		t.Errorf("after signing in by an invitation, at %s", path)
	}
	// Spent: whoever opens it now is told, before they do anything.
	if !strings.Contains(apptest.Get(t, link), `id="invite-gone"`) {
		t.Error("a spent invitation's page does not say so")
	}
}

// The name someone gives is shown to everyone beside what they write, so an email address is refused as one: the
// field says what it is for, and the Worker does not take an address whoever typed it.
func TestANameIsNotAnEmailAddress(t *testing.T) {
	res := as(t, cloud.Variable{}, "POST", at(screens.SignUpBegin{}), "application/json", strings.NewReader(`{"name":"someone@example.com"}`))
	res.Body.Close()
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("signing up with an email address as the name: HTTP %d, want 422", res.StatusCode)
	}
	html := apptest.Get(t, at(screens.SignInPage{}))
	if !strings.Contains(html, `id="sign-up-name-hint"`) || !strings.Contains(html, `autocomplete="nickname"`) || !strings.Contains(html, `placeholder="Display name"`) {
		t.Error("the sign-up field does not say what the name is for")
	}
}

// Someone with an account makes a link on their account page and opens it on another device, which has no passkey
// of theirs: that device makes one of its own for the same account, is signed in, and signs in with it from then
// on. The link works once.
func TestAnAccountComesToAnotherDevice(t *testing.T) {
	t.Parallel()
	first := apptest.Browser(t)
	first.SignUp(at(screens.SignInPage{}), "Two devices")
	first.Open(at(screens.AccountPasskeys{}))
	first.Click(el(screens.AccountPasskeys.Devices) + ` button[type=submit]`)
	first.WaitText("#device-link", "/__charter/invite?code=")
	link := regexp.MustCompile(`/__charter/invite\?code=([A-Za-z0-9_-]+)`).FindStringSubmatch(first.Text("#device-link"))
	if link == nil {
		t.Fatalf("the passkeys page shows no link: %q", first.Text("#device-link"))
	}
	// Another browser, with an authenticator of its own: it has never been here.
	second := apptest.Browser(t)
	second.Open(link[0])
	second.WaitText("h1", "Two devices")
	second.Click("#sign-up button[type=submit]")
	second.WaitText("#role", "member")
	// Its own passkey signs it in: the account's second.
	second.Click("#sign-out")
	second.WaitText("#sign-in-link", "Sign in")
	second.SignIn(at(screens.SignInPage{}))
	second.Open(at(pages.Home{}))
	second.WaitText("#account-link", "Two devices")
	if !strings.Contains(apptest.Get(t, at(screens.SignInPage{})+"?invite="+link[1]), `id="invite-gone"`) {
		t.Error("a device link that was used does not say so")
	}
}

// Someone with no device left is given a link by an admin, on their row of the people page: nobody else may make
// one, and whoever opens it is that person.
func TestAnAdminGivesSomeoneAWayBackIn(t *testing.T) {
	t.Parallel()
	lost := apptest.Browser(t)
	lost.SignUp(at(screens.SignInPage{}), "Lost my phone")
	people, err := sdk(t, option.WithToken(apptest.Secret(t, env.ADMIN_TOKEN))).People.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	id := ""
	for _, p := range people.Data {
		if p.Name != nil && *p.Name == "Lost my phone" {
			id = p.ID
		}
	}
	if id == "" {
		t.Fatal("the person who signed up is not among the people")
	}
	if !strings.Contains(apptest.Get(t, at(screens.PeoplePage{}), "Authorization", "Bearer "+apptest.Secret(t, env.ADMIN_TOKEN)), "data-device") {
		t.Error("the people page has no button that makes a way back in")
	}
	to := at(screens.PersonDevice{}, "person", id)
	if res := as(t, env.WRITE_TOKEN, "POST", to, "", nil); res.StatusCode != http.StatusForbidden {
		t.Errorf("someone who may only write made a link into another's account: HTTP %d", res.StatusCode)
	}
	res := as(t, env.ADMIN_TOKEN, "POST", to, "", nil)
	html, _ := io.ReadAll(res.Body)
	res.Body.Close()
	link := regexp.MustCompile(`/__charter/invite\?code=[A-Za-z0-9_-]+`).FindString(string(html))
	if link == "" {
		t.Fatalf("making a device link: HTTP %d\n%s", res.StatusCode, html)
	}
	found := apptest.Browser(t)
	found.Open(link)
	found.WaitText("h1", "Lost my phone")
	found.Click("#sign-up button[type=submit]")
	found.WaitText("#role", "member")
}

// Someone gives an address to get back in by, which is kept once its mailbox answered. With no device left they ask
// for a link on the sign-in page, open it on a new device, and are in: that device has a passkey of the account,
// and the one that is gone is taken away. An address nobody gave is answered the same, and sent nothing.
func TestAnAddressGetsSomeoneBackIn(t *testing.T) {
	t.Parallel()
	if !apptest.Local() {
		t.Skip("what the app sends is read where wrangler dev keeps it")
	}
	name := "No phone left"
	address := fmt.Sprintf("no-phone-%d@example.com", time.Now().UnixNano())
	first := apptest.Browser(t)
	first.SignUp(at(screens.SignInPage{}), name)
	first.Open(at(screens.AccountRecovery{}))
	first.Type(el(screens.AccountRecovery.Recovery)+` input[name=email]`, address)
	first.Click(el(screens.AccountRecovery.Recovery) + ` button[type=submit]`)
	first.WaitText("#recovery-pending", address)
	confirm := apptest.Mailed(t, address, time.Time{})
	first.Open(at(screens.AccountRecovery{}))
	if strings.Contains(first.Text(el(screens.AccountRecovery.Recovery)), address) {
		t.Error("an address is kept before its mailbox answered")
	}
	first.Open(confirm)
	first.WaitText("#email-confirmed", name)
	first.Open(at(screens.AccountRecovery{}))
	first.WaitText("#recovery-email", address)
	// The account page's line says it.
	first.Open(at(screens.AccountPage{}))
	first.WaitText("#account-recovery", address)

	// What it was sent is a page of the app, drawn by the app's browser: every style on the element it is of, and
	// nothing a mail program drops.
	if page := apptest.MailedPage(t, address, time.Time{}); !strings.Contains(page, `style="`) || strings.Contains(page, "<script") || strings.Contains(page, "<link") || strings.Contains(page, `class="`) {
		t.Errorf("the confirmation is no page a mail program shows as the app does (%d styles, %d classes):\n%.900s", strings.Count(page, `style="`), strings.Count(page, `class="`), page)
	} else if !strings.Contains(page, name) || strings.Contains(page, "data-layout-header") {
		t.Errorf("the confirmation's page does not say whose address it is, or has the app's header around it:\n%.600s", page)
	}

	// The notes go to them as a PDF: a job on the app's queue, as a message with a page is.
	posted := time.Now()
	first.Open(at(pages.Home{}))
	first.Click("#notes-send")
	first.WaitText("#sent", address)
	if file := apptest.MailedFile(t, address, posted); !bytes.HasPrefix(file, []byte("%PDF-")) || len(file) < 5000 {
		t.Errorf("a page sent as a PDF came with %d bytes that begin %.8q", len(file), file)
	}

	// Whoever runs the app sees both on the admin's page of messages: what each was and how it ended, and of whom
	// it went to only enough to know it by.
	said := apptest.Get(t, at(screens.AdminMessages{}), "Authorization", "Bearer "+apptest.Secret(t, env.ADMIN_TOKEN))
	if !strings.Contains(said, "n…@example.com") || strings.Contains(said, address) || !strings.Contains(said, "Confirm your address for") || !strings.Contains(said, "a PDF") {
		t.Errorf("the admin's page of messages does not say what was sent, or says whom to in full:\n%.1500s", said[strings.Index(said, `id="admin-messages"`)+1:])
	}

	// Another browser, with an authenticator of its own and no passkey of theirs.
	second := apptest.Browser(t)
	second.Open(at(screens.SignInPage{}))
	second.Type(el(screens.SignInPage.Recover)+` input[name=email]`, "nobody-"+address)
	second.Click(el(screens.SignInPage.Recover) + ` button[type=submit]`)
	answered := second.Text("#recover-sent")
	asked := time.Now()
	second.Open(at(screens.SignInPage{}))
	second.Type(el(screens.SignInPage.Recover)+` input[name=email]`, address)
	second.Click(el(screens.SignInPage.Recover) + ` button[type=submit]`)
	if again := second.Text("#recover-sent"); again != answered {
		t.Errorf("the page tells whose address is known: %q for one nobody gave, %q for one someone did", answered, again)
	}
	link := apptest.Mailed(t, address, asked)
	if link == confirm {
		t.Fatal("no way back in was sent")
	}
	second.Open(link)
	second.WaitText("h1", name)
	second.Click("#sign-up button[type=submit]")
	second.WaitText("#role", "member")

	// Two passkeys now, each named by the browser that made it; the one on the device that is gone is taken away,
	// and the last one stays.
	second.Open(at(screens.AccountPasskeys{}))
	second.WaitText("#passkeys", "Chrome")
	if n := second.JS(`String(document.querySelectorAll("#passkeys [data-remove]").length)`); n != "2" {
		t.Fatalf("the account lists %s passkeys that can be taken away, want 2", n)
	}
	second.JS(`(window.confirm = function () { return true }, "")`)
	second.Click("#passkeys [data-remove]")
	for start := time.Now(); second.JS(`String(document.querySelectorAll("#passkeys li").length)`) != "1"; time.Sleep(50 * time.Millisecond) {
		if time.Since(start) > 10*time.Second {
			t.Fatal("the passkey was not taken away")
		}
	}
	if n := second.JS(`String(document.querySelectorAll("#passkeys [data-remove]").length)`); n != "0" {
		t.Error("someone's last passkey can be taken away")
	}
	// The account is the second browser's to delete now: the first one's passkey is gone.
	second.Leave(at(screens.SignInPage{}))
}

// Whoever runs the app sees whether it can write to people and draw its pages, and tries a page as a PDF there:
// nobody else does.
func TestAnAdminSeesWhatTheAppCanSend(t *testing.T) {
	t.Parallel()
	if res := as(t, env.WRITE_TOKEN, "GET", at(screens.AdminMessages{}), "", nil); res.StatusCode != http.StatusForbidden {
		t.Errorf("someone who may only write opened the admin's page of messages: HTTP %d", res.StatusCode)
	}
	page := apptest.Get(t, at(screens.AdminMessages{}), "Authorization", "Bearer "+apptest.Secret(t, env.ADMIN_TOKEN))
	// The address the app writes from is its own: sign-in@ the name it is served under.
	if !strings.Contains(page, `id="admin-abilities"`) || !strings.Contains(page, "sign-in@") {
		t.Errorf("the admin's page of messages does not say whether the app writes to people, and as whom:\n%.800s", page)
	}
	res := as(t, env.ADMIN_TOKEN, "GET", at(screens.AdminTryPDF{})+"?page="+url.QueryEscape(at(pages.BuiltIndex{})), "", nil)
	file, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(file, []byte("%PDF-")) {
		t.Errorf("a page tried as a PDF: HTTP %d, %s, %d bytes that begin %.8q", res.StatusCode, res.Header.Get("Content-Type"), len(file), file)
	}
}

// A page drawn as a document is light on a machine that prefers dark, from the moment it loads: it is never dark
// and then light again, which is what was read as a message's colours part of the way between the two. The same
// page for a reader on that machine is dark.
func TestADocumentIsLightOnADarkMachine(t *testing.T) {
	t.Parallel()
	dark := `String(document.documentElement.classList.contains("dark"))`
	reader := apptest.Browser(t)
	reader.PrefersDark()
	reader.Open(at(pages.BuiltIndex{}))
	if reader.JS(dark) != "true" {
		t.Fatal("a reader whose machine prefers dark is not shown the page dark: the test proves nothing")
	}
	drawing := apptest.Browser(t)
	drawing.PrefersDark()
	drawing.AsDocument(app.DocumentLetter)
	// Told as the page's own script runs, before anything of it is drawn: whether it was ever dark.
	drawing.Open(at(pages.BuiltIndex{}))
	if drawing.JS(dark) != "false" || drawing.JS(`document.documentElement.dataset.document`) != app.DocumentLetter {
		t.Error("a page drawn as a document on a machine that prefers dark is dark")
	}
	// And it looks it at once: its ground is not the dark one the reader on the same machine has.
	ground := `getComputedStyle(document.body).backgroundColor`
	if drawing.JS(ground) == reader.JS(ground) {
		t.Errorf("a document's ground on a machine that prefers dark is the dark one: %s", drawing.JS(ground))
	}
}

// A page of the app is a document: a PDF for whoever is signed in, drawn by Cloudflare's browser as them, and the
// page with nothing around it for the browser that asks for it as one. Nobody is drawn none, and a page that was
// asked for as a document is not what the next reader is given.
func TestAPageIsADocument(t *testing.T) {
	t.Parallel()
	built := at(pages.BuiltIndex{})
	for range 2 {
		if as := apptest.Get(t, built, app.DocumentHeader, app.DocumentPDF, "Accept-Language", "de"); !strings.Contains(as, `data-document="pdf"`) || strings.Contains(as, "data-layout-header") {
			t.Fatal("a page asked for as a document has the app's header around it")
		} else if strings.Contains(as, `hreflang="de" class="underline`) {
			t.Error("a page asked for as a document offers itself in another language")
		}
		if page := apptest.Get(t, built); strings.Contains(page, "data-document") || !strings.Contains(page, "data-layout-header") {
			t.Fatal("a page asked for by a reader came as a document")
		}
	}
	if res := as(t, cloud.Variable{}, "GET", at(pages.NotesPDF{}), "", nil); res.StatusCode == http.StatusOK {
		t.Errorf("nobody was drawn a PDF: HTTP %d", res.StatusCode)
	}
	// Where a drawn page is handed back with its message is the Worker's own to ask: from outside it is no address,
	// so no one has a message sent in the app's name.
	if res := as(t, cloud.Variable{}, "POST", app.LetterPath, "text/html", strings.NewReader("<p>x</p>")); res.StatusCode != http.StatusNotFound {
		t.Errorf("a page handed back from outside: HTTP %d, want 404", res.StatusCode)
	}
	page := apptest.Browser(t)
	page.SignUp(at(screens.SignInPage{}), "Wants it on paper")
	page.Open(at(pages.Home{}))
	page.WaitText("#notes-pdf", "PDF")
	// The file, asked for as the page's reader would by following the link.
	got := page.JS(`(() => { const x = new XMLHttpRequest(); x.open("GET", document.querySelector("#notes-pdf").href, false); x.overrideMimeType("text/plain; charset=x-user-defined"); x.send(); return x.status + " " + x.getResponseHeader("content-type") + " " + x.responseText.slice(0, 5) + " " + (x.responseText.length > 5000) })()`)
	if got != "200 application/pdf %PDF- true" {
		t.Errorf("the PDF of the notes: %s", got)
	}
}

// An admin makes an invitation on the people page and shares it: the button hands the link to the device's share
// sheet, which the test stands in for.
func TestAnInvitationIsShared(t *testing.T) {
	t.Parallel()
	res := as(t, env.ADMIN_TOKEN, "POST", at(screens.PeopleInvite{}), "application/x-www-form-urlencoded", strings.NewReader("role=admin"))
	html, _ := io.ReadAll(res.Body)
	res.Body.Close()
	code := regexp.MustCompile(`/__charter/invite\?code=([A-Za-z0-9_-]+)`).FindStringSubmatch(string(html))
	if code == nil {
		t.Fatalf("making an invitation: HTTP %d\n%s", res.StatusCode, html)
	}
	admin := apptest.Browser(t)
	admin.SignUp(at(screens.SignInPage{})+"?invite="+code[1], "Sharer")
	admin.Open(at(screens.PeoplePage{}))
	admin.Click(el(screens.PeoplePage.Invite) + ` button[type=submit]`)
	admin.WaitText("#invite-link", "/__charter/invite?code=")
	link := strings.TrimSpace(admin.Text("#invite-link"))
	admin.JS(`(navigator.share = function (what) { window.shared = what.url; return Promise.resolve(); }, "")`)
	admin.Click("#invite-share")
	if shared := admin.JS(`String(window.shared)`); shared != link {
		t.Errorf("the share sheet was handed %q, want the link %q", shared, link)
	}
}

// An admin takes a person away on the people page, with what they wrote; nobody else may, and the admin's own row
// has no such button.
func TestAnAdminRemovesAPerson(t *testing.T) {
	t.Parallel()
	page := apptest.Browser(t)
	page.SignUp(at(screens.SignInPage{}), "To be removed")
	page.Open(at(pages.Home{}))
	body := "by someone removed at " + time.Now().Format(time.RFC3339Nano)
	page.Type(el(pages.Home.Form)+` input[name=body]`, body)
	page.Click(el(pages.Home.Form) + ` button[type=submit]`)
	page.WaitText(el(pages.Home.List), body)

	people, err := sdk(t, option.WithToken(apptest.Secret(t, env.ADMIN_TOKEN))).People.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	id := ""
	for _, p := range people.Data {
		if p.Name != nil && *p.Name == "To be removed" {
			id = p.ID
		}
	}
	if id == "" {
		t.Fatal("the person who signed up is not among the people")
	}
	remove := at(screens.PersonRemove{}, "person", id)
	if res := as(t, env.WRITE_TOKEN, "POST", remove, "", nil); res.StatusCode != http.StatusForbidden {
		t.Errorf("a writer removing a person: HTTP %d, want 403", res.StatusCode)
	}
	if res := as(t, env.ADMIN_TOKEN, "POST", remove, "", nil); res.StatusCode != http.StatusOK {
		t.Fatalf("an admin removing a person: HTTP %d", res.StatusCode)
	}
	html := apptest.Get(t, at(screens.PeoplePage{}), "Authorization", "Bearer "+apptest.Secret(t, env.ADMIN_TOKEN))
	if strings.Contains(html, "To be removed") {
		t.Error("the person is still on the people page")
	}
	if !strings.Contains(html, "data-remove") {
		t.Error("the people page has no button that removes a person")
	}
	if strings.Contains(apptest.Get(t, at(pages.Home{})), body) {
		t.Error("what the removed person wrote is still on the page")
	}
}

// The Worker names the app's own phone apps to Apple and Google, at the addresses they ask, so that a passkey made
// on the site signs in from them too: as JSON, with no redirect, each naming its one app.
func TestThePhoneAppsMayUseThePasskeys(t *testing.T) {
	t.Parallel()
	ask := func(path string, into any) {
		t.Helper()
		res, err := http.Get(apptest.Base(t) + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "application/json" || json.Unmarshal(body, into) != nil {
			t.Fatalf("%s: HTTP %d as %q: %s", path, res.StatusCode, res.Header.Get("Content-Type"), body)
		}
	}
	var apple struct {
		WebCredentials struct{ Apps []string } `json:"webcredentials"`
	}
	ask("/.well-known/apple-app-site-association", &apple)
	if len(apple.WebCredentials.Apps) != 1 || !regexp.MustCompile(`^[A-Z0-9]{10}\.`).MatchString(apple.WebCredentials.Apps[0]) {
		t.Errorf("Apple's file names %v, want one app as its team ID and bundle ID", apple.WebCredentials.Apps)
	}
	var google []struct {
		Relation []string
		Target   struct {
			Package      string   `json:"package_name"`
			Fingerprints []string `json:"sha256_cert_fingerprints"`
		}
	}
	ask("/.well-known/assetlinks.json", &google)
	if len(google) != 1 || google[0].Target.Package == "" || len(google[0].Target.Fingerprints) == 0 ||
		!slices.Contains(google[0].Relation, "delegate_permission/common.get_login_creds") {
		t.Errorf("Google's file is %+v, want one app that may use the site's passkeys", google)
	}
}
