package api

import (
	"context"
	"encoding/json"
	"github.com/joeblew999/charter/app"
	"github.com/joeblew999/charter/cloud"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakeAccounts is Accounts in fakeAccounts: what a test (or an app's own tests) gives People.
type fakeAccounts struct {
	people map[string]Person
	tokens map[string]struct {
		user, kind, name string
		scopes           []string
		id               int64
	}
	next     int64
	started  map[string]string
	passkeys map[string][]Passkey
	emails   map[string]string
	messages []Message
}

func newFakeAccounts() *fakeAccounts {
	return &fakeAccounts{people: map[string]Person{}, tokens: map[string]struct {
		user, kind, name string
		scopes           []string
		id               int64
	}{}, passkeys: map[string][]Passkey{}, emails: map[string]string{}}
}

func (m *fakeAccounts) ByToken(_ context.Context, hash string) (Person, string, []string, error) {
	t, ok := m.tokens[hash]
	if !ok {
		return Person{}, "", nil, ErrNoAccount
	}
	return m.people[t.user], t.kind, t.scopes, nil
}

func (m *fakeAccounts) Everyone(context.Context) (out []Person, err error) {
	for _, p := range m.people {
		out = append(out, p)
	}
	return out, nil
}

func (m *fakeAccounts) SetRole(_ context.Context, id, role string) error {
	p, ok := m.people[id]
	if !ok {
		return ErrNoAccount
	}
	p.Role = role
	m.people[id] = p
	return nil
}
func (m *fakeAccounts) Person(_ context.Context, id string) (Person, error) {
	p, ok := m.people[id]
	if !ok {
		return p, ErrNoAccount
	}
	return p, nil
}
func (m *fakeAccounts) Create(_ context.Context, p Person) error           { m.people[p.ID] = p; return nil }
func (m *fakeAccounts) Passkeys(context.Context, string) ([]string, error) { return nil, nil }
func (m *fakeAccounts) AddPasskey(_ context.Context, userID, id, _, name string) error {
	m.passkeys[userID] = append(m.passkeys[userID], Passkey{ID: id, Name: name})
	return nil
}
func (m *fakeAccounts) PasskeyList(_ context.Context, userID string) ([]Passkey, error) {
	return m.passkeys[userID], nil
}
func (m *fakeAccounts) RemovePasskey(_ context.Context, userID, id string) error {
	for i, k := range m.passkeys[userID] {
		if k.ID == id {
			m.passkeys[userID] = append(m.passkeys[userID][:i:i], m.passkeys[userID][i+1:]...)
			return nil
		}
	}
	return ErrNoAccount
}
func (m *fakeAccounts) RecordMessage(_ context.Context, sent app.Sent) (int64, error) {
	m.messages = append(m.messages, Message{ID: int64(len(m.messages) + 1), Sent: sent})
	return int64(len(m.messages)), nil
}
func (m *fakeAccounts) MessageOutcome(_ context.Context, id int64, outcome, detail string) error {
	m.messages[id-1].Outcome, m.messages[id-1].Detail = outcome, detail
	return nil
}
func (m *fakeAccounts) Messages(context.Context) ([]Message, error) { return m.messages, nil }
func (m *fakeAccounts) Email(_ context.Context, userID string) (string, error) {
	return m.emails[userID], nil
}
func (m *fakeAccounts) SetEmail(_ context.Context, userID, email string) error {
	m.emails[userID] = email
	return nil
}
func (m *fakeAccounts) ByEmail(_ context.Context, email string) (out []Person, err error) {
	for id, kept := range m.emails {
		if kept == email && email != "" {
			out = append(out, m.people[id])
		}
	}
	return out, nil
}
func (m *fakeAccounts) Issue(_ context.Context, userID, kind, name, hash string, scopes []string, _ time.Time) error {
	m.next++
	m.tokens[hash] = struct {
		user, kind, name string
		scopes           []string
		id               int64
	}{userID, kind, name, scopes, m.next}
	return nil
}
func (m *fakeAccounts) Tokens(_ context.Context, userID string) (out []IssuedToken, err error) {
	for _, t := range m.tokens {
		if t.user == userID && t.kind == TokenScheme {
			out = append(out, IssuedToken{ID: t.id, Name: t.name, Scopes: t.scopes})
		}
	}
	return out, nil
}
func (m *fakeAccounts) Revoke(_ context.Context, userID string, id int64, hash string) error {
	for h, t := range m.tokens {
		if t.user == userID && (t.id == id || h == hash) {
			delete(m.tokens, h)
		}
	}
	return nil
}
func (m *fakeAccounts) Remove(_ context.Context, id string) error {
	delete(m.people, id)
	for h, t := range m.tokens {
		if t.user == id {
			delete(m.tokens, h)
		}
	}
	return nil
}
func (m *fakeAccounts) Begin(_ context.Context, id, data string, _ time.Time) error {
	if m.started == nil {
		m.started = map[string]string{}
	}
	m.started[id] = data
	return nil
}
func (m *fakeAccounts) Invitations(context.Context) ([]Invitation, error) {
	var out []Invitation
	for id, role := range m.started {
		if strings.HasPrefix(id, invitePrefix) {
			out = append(out, Invitation{ID: strings.TrimPrefix(id, invitePrefix), Role: role})
		}
	}
	return out, nil
}
func (m *fakeAccounts) Look(_ context.Context, id string) (string, error) {
	data, ok := m.started[id]
	if !ok {
		return "", ErrNoAccount
	}
	return data, nil
}
func (m *fakeAccounts) Take(_ context.Context, id string) (string, error) {
	data, ok := m.started[id]
	if !ok {
		return "", ErrNoAccount
	}
	delete(m.started, id)
	return data, nil
}

// A person's session and the token they make for a program are the same caller: by the cookie, by Authorization:
// Bearer. A token may do less than the person, never more; revoked, it is nobody's; a session that has ended is
// nobody, with no error (a browser keeps cookies).
func TestPeopleAreOneCallerByCookieAndByToken(t *testing.T) {
	accounts := newFakeAccounts()
	ada := Person{ID: "u1", Name: "Ada", Role: "member"}
	accounts.Create(t.Context(), ada)
	roles := map[string][]Scope{"reader": {read}, "member": {read, write}, "admin": {read, write, Admin}}
	auth := NewAuth(nil, People{Name: "Notes", Accounts: func() (Accounts, error) { return accounts, nil }, Roles: roles, Role: "member"},
		Token{Secret: cloud.BoundVariable("ADMIN_TOKEN"), Scopes: []Scope{Admin}})

	session, hash := newToken()
	accounts.Issue(t.Context(), ada.ID, SessionScheme, "", hash, nil, time.Time{})
	page := httptest.NewRequest("GET", "/", nil)
	page.AddCookie(&http.Cookie{Name: app.SessionCookie, Value: session})
	if c, _ := auth.Caller(page); c.Scheme != SessionScheme || c.Person != "Ada" || !c.May(write) {
		t.Fatalf("the session's caller: %+v", c)
	}
	if err := auth.Allow(page, write); err != nil {
		t.Errorf("someone signed in who may write: %v", err)
	}

	made, err := auth.NewToken(page, "a script", "read")
	if err != nil {
		t.Fatal(err)
	}
	program := httptest.NewRequest("GET", "/", nil)
	program.Header.Set("Authorization", "Bearer "+made)
	c, _ := auth.Caller(program)
	if c.Scheme != TokenScheme || c.Subject != "u1" || !c.May(read) || c.May(write) {
		t.Errorf("the token's caller: %+v", c)
	}
	if err := auth.Allow(program, write); err == nil {
		t.Error("a token made to read may write")
	}
	if _, err := auth.NewToken(page, "too much", "admin"); err == nil {
		t.Error("a token was made that may do what its maker may not")
	}
	if _, err := auth.NewToken(program, "by a program"); err == nil {
		t.Error("a program made a token: only someone signed in themselves does")
	}

	tokens, _ := auth.Tokens(page)
	if len(tokens) != 1 {
		t.Fatalf("tokens: %+v", tokens)
	}
	auth.RevokeToken(page, tokens[0].ID)
	if c, _ := auth.Caller(program); c.SignedIn() {
		t.Errorf("a revoked token is still %+v", c)
	}

	// What someone is decides what they may do, at once: in the session they have open.
	if err := auth.SetRole(page, ada.ID, "admin"); err == nil {
		t.Error("a member changed a role")
	}
	accounts.SetRole(t.Context(), ada.ID, "reader")
	if err := auth.Allow(httptestWith(session), write); err == nil {
		t.Error("someone made a reader still writes, in the session they had")
	}
	accounts.SetRole(t.Context(), ada.ID, "admin")
	asAdmin := httptestWith(session)
	if people, err := auth.Everyone(asAdmin); err != nil || len(people) != 1 {
		t.Errorf("an admin's list of people: %v %v", people, err)
	}
	if err := auth.SetRole(asAdmin, ada.ID, "no-such-role"); err == nil {
		t.Error("a role that is none was given")
	}

	gone := httptest.NewRequest("GET", "/", nil)
	gone.AddCookie(&http.Cookie{Name: app.SessionCookie, Value: tokenPrefix + "ended"})
	if c, err := auth.Caller(gone); err != nil || c.SignedIn() {
		t.Errorf("a session that has ended: %+v %v", c, err)
	}
	if err := auth.Allow(gone); err == nil {
		t.Error("nobody passed a check for someone signed in")
	}
}

// httptestWith is a page's request with a session's cookie.
func httptestWith(session string) *http.Request {
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(&http.Cookie{Name: app.SessionCookie, Value: session})
	return r
}

// An account is deleted by its person, signed in: what the app keeps of theirs goes first (Leaving), then they do,
// with their session and the tokens they made. A program with one of their tokens may not.
func TestLeavingTakesTheAccountAndWhatIsTheirs(t *testing.T) {
	accounts := newFakeAccounts()
	ada := Person{ID: "u1", Name: "Ada", Role: "member"}
	accounts.Create(t.Context(), ada)
	var left []string
	auth := NewAuth(nil, People{Name: "Notes", Accounts: func() (Accounts, error) { return accounts, nil },
		Roles: map[string][]Scope{"member": {read, write}}, Role: "member",
		Leaving: func(_ context.Context, who Person) error { left = append(left, who.ID); return nil }})
	session, hash := newToken()
	accounts.Issue(t.Context(), ada.ID, SessionScheme, "", hash, nil, time.Time{})
	made, err := auth.NewToken(httptestWith(session), "a script")
	if err != nil {
		t.Fatal(err)
	}
	program := httptest.NewRequest("POST", "/", nil)
	program.Header.Set("Authorization", "Bearer "+made)
	if err := auth.Leave(httptest.NewRecorder(), program); err == nil || len(left) != 0 {
		t.Fatalf("a program deleted its person's account: %v, %v", err, left)
	}
	w := httptest.NewRecorder()
	if err := auth.Leave(w, httptestWith(session)); err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 || left[0] != ada.ID {
		t.Errorf("the app was told of %v leaving, want %s", left, ada.ID)
	}
	if c, _ := auth.Caller(httptestWith(session)); c.SignedIn() {
		t.Errorf("the session of a deleted account is still %+v", c)
	}
	if c, _ := auth.Caller(program); c.SignedIn() {
		t.Errorf("the token of a deleted account is still %+v", c)
	}
	if cookie := w.Result().Cookies(); len(cookie) != 1 || cookie[0].MaxAge >= 0 {
		t.Errorf("the session's cookie was not taken back: %v", cookie)
	}
}

// A device link is made by whoever may manage people, for a person there is; it is that person's, kept by its hash,
// and no invitation.
func TestADeviceLinkIsOnePersons(t *testing.T) {
	accounts := newFakeAccounts()
	auth := NewAuth(func(name string) string { return map[string]string{"ADMIN_TOKEN": "operator"}[name] },
		People{Name: "Notes", Accounts: func() (Accounts, error) { return accounts, nil },
			Roles: map[string][]Scope{"member": {read}, "admin": {read, Admin}}, Role: "member"},
		Token{Secret: cloud.BoundVariable("ADMIN_TOKEN"), Scopes: []Scope{Admin}})
	accounts.Create(t.Context(), Person{ID: "ada", Name: "Ada", Role: "member"})
	operator := httptest.NewRequest("POST", "/", nil)
	operator.Header.Set("Authorization", "Bearer operator")
	if _, err := auth.DeviceFor(httptest.NewRequest("POST", "/", nil), "ada"); err == nil {
		t.Error("nobody made a link into someone's account")
	}
	if _, err := auth.DeviceFor(operator, "nobody"); err == nil {
		t.Error("a link was made for a person there is not")
	}
	// A program with a token is not the person signed in: a link of one's own is made on a page.
	if _, err := auth.Device(operator); err == nil {
		t.Error("a program made a device link as if it were a person signed in")
	}
	code, err := auth.DeviceFor(operator, "ada")
	if err != nil {
		t.Fatal(err)
	}
	if _, kept := accounts.started[code]; kept {
		t.Error("the link is kept by its code, which whoever reads the table could use")
	}
	if who, ok := auth.Linked(operator, code); !ok || who.Name != "Ada" {
		t.Fatalf("the link is %+v's, %v", who, ok)
	}
	if _, ok := auth.Invited(operator, code); ok {
		t.Error("a device link is an invitation too")
	}
	if _, ok := auth.Linked(operator, "ch_made_up"); ok {
		t.Error("a code nobody made is a device link")
	}
	accounts.Take(t.Context(), DeviceID(code))
	if _, ok := auth.Linked(operator, code); ok {
		t.Error("a device link worked twice")
	}
}

// An invitation is made by whoever may manage people, to a role the app has; it gives that role once.
func TestAnInvitationGivesItsRoleOnce(t *testing.T) {
	accounts := newFakeAccounts()
	auth := NewAuth(func(name string) string { return map[string]string{"ADMIN_TOKEN": "operator"}[name] },
		People{Name: "Notes", Accounts: func() (Accounts, error) { return accounts, nil },
			Roles: map[string][]Scope{"member": {read}, "admin": {read, Admin}}, Role: "member"},
		Token{Secret: cloud.BoundVariable("ADMIN_TOKEN"), Scopes: []Scope{Admin}})
	operator := httptest.NewRequest("POST", "/", nil)
	operator.Header.Set("Authorization", "Bearer operator")
	if _, err := auth.Invite(httptest.NewRequest("POST", "/", nil), "admin"); err == nil {
		t.Error("nobody made an invitation")
	}
	if _, err := auth.Invite(operator, "owner"); err == nil {
		t.Error("an invitation was made to a role the app does not have")
	}
	code, err := auth.Invite(operator, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if _, kept := accounts.started[code]; kept {
		t.Error("the invitation is kept by its code, which whoever reads the table could use")
	}
	if role, err := auth.invited(t.Context(), accounts, code); err != nil || role != "admin" {
		t.Fatalf("the invitation gives %q, %v", role, err)
	}
	// Looked at, it is still there: a page says what it is before anyone takes it up.
	if role, ok := auth.Invited(operator, code); !ok || role != "admin" {
		t.Fatalf("the invitation says %q, %v", role, ok)
	}
	// Taken for good, as the account is made.
	accounts.Take(t.Context(), InviteID(code))
	if _, err := auth.invited(t.Context(), accounts, code); err == nil {
		t.Error("an invitation worked twice")
	}
	if _, err := auth.invited(t.Context(), accounts, "ch_made_up"); err == nil {
		t.Error("a code nobody made is an invitation")
	}
}

// The overview counts people by role and lists the invitations that wait; one is cancelled by its id, which is not
// its code. None of it is for someone who may not manage people.
func TestTheOverviewIsForWhoeverManagesPeople(t *testing.T) {
	accounts := newFakeAccounts()
	accounts.Create(t.Context(), Person{ID: "u1", Name: "Ada", Role: "member"})
	accounts.Create(t.Context(), Person{ID: "u2", Name: "Lin", Role: "member"})
	auth := NewAuth(func(name string) string { return map[string]string{"ADMIN_TOKEN": "operator"}[name] },
		People{Name: "Notes", Accounts: func() (Accounts, error) { return accounts, nil },
			Roles: map[string][]Scope{"member": {read}, "admin": {read, Admin}}, Role: "member"},
		Token{Secret: cloud.BoundVariable("ADMIN_TOKEN"), Scopes: []Scope{Admin}})
	if _, err := auth.Overview(httptest.NewRequest("GET", "/", nil)); err == nil {
		t.Error("nobody was shown the overview")
	}
	operator := httptest.NewRequest("GET", "/", nil)
	operator.Header.Set("Authorization", "Bearer operator")
	code, err := auth.Invite(operator, "admin")
	if err != nil {
		t.Fatal(err)
	}
	o, err := auth.Overview(operator)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.People) != 2 || o.People[0] != (RoleCount{"admin", 0}) || o.People[1] != (RoleCount{"member", 2}) {
		t.Errorf("people by role: %+v", o.People)
	}
	if len(o.Invitations) != 1 || o.Invitations[0].Role != "admin" || strings.Contains(code, o.Invitations[0].ID) {
		t.Fatalf("invitations: %+v", o.Invitations)
	}
	if err := auth.CancelInvitation(operator, o.Invitations[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := auth.Invited(operator, code); ok {
		t.Error("a cancelled invitation can still be taken up")
	}
	if err := auth.CancelInvitation(operator, o.Invitations[0].ID); err == nil {
		t.Error("an invitation was cancelled twice")
	}
}

// People whose Role is none of its Roles stops the program as it starts, with the role and the roles there are:
// whoever signs up would be given a role that grants nothing, and nothing would say so.
func TestARoleThatIsNoneStopsTheApp(t *testing.T) {
	defer func() {
		said, _ := recover().(string)
		if !strings.Contains(said, `"membr"`) || !strings.Contains(said, "admin, member") {
			t.Errorf("NewAuth said %q", said)
		}
	}()
	NewAuth(nil, People{Name: "Notes", Roles: map[string][]Scope{"member": {read}, "admin": {read, Admin}}, Role: "membr"})
	t.Error("NewAuth made an Auth of it")
}

// A scope is its word wherever it is written out, and two of the same word are the same scope: what a token's row
// says someone may do is compared with what a page declares it needs.
func TestAScopeIsItsWord(t *testing.T) {
	who := Caller{Scheme: TokenScheme, Scopes: scopesOfWords([]string{"read", "write"})}
	if !who.May(read, write) || who.May(Admin) || !who.May() {
		t.Errorf("May: read and write %v, admin %v, nothing %v", who.May(read, write), who.May(Admin), who.May())
	}
	if b, _ := json.Marshal([]Scope{read, Admin}); string(b) != `["read","admin"]` {
		t.Errorf("as JSON: %s", b)
	}
	if got := Needs(write, Admin)[0][Name]; strings.Join(got, " ") != "write admin" {
		t.Errorf("an operation's Security: %v", got)
	}
}
