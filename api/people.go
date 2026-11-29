package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/joeblew999/charter/internal/accounts"

	"github.com/joeblew999/charter/app"
	"github.com/joeblew999/charter/cloud"
)

// People are the app's own users: who signed in on its pages (with a passkey: passkeys.go), and the tokens they
// made for their programs. It is one of the ways in an API trusts, beside Token, Access and OIDC, and the one a
// page's reader comes by, so a person on a page and a program with that person's token are the same Caller with
// the same scopes: what an operation of the contract needs (Needs("write")) is what a page needs (its Needs
// method), in the same words, checked by the same code (Auth).
//
// Someone who signed in has a session: a token the app issued, which their browser keeps as a cookie. A token
// they make for a program is the same kind of thing, sent as Authorization: Bearer. Neither is kept as it is: the
// database has its SHA-256.
type People struct {
	// Name is what the app is called where a passkey is kept (the browser's and the device's own lists).
	Name string
	// Accounts opens where users, passkeys and tokens are kept, for a request: D1Accounts(env.DB).
	Accounts func() (Accounts, error)
	// Roles are what people may be, each a name and the scopes it has: who may do what is said here once, and a
	// person has one role. Role is the one someone who signs up gets. Changing what a role may do changes it for
	// everyone who has it, at their next request.
	//
	//	Roles: map[string][]api.Scope{"member": {Read, Write}, "moderator": {Read, Write, Moderate}, "admin": {Read, Write, Moderate, api.Admin}},
	//	Role:  "member",
	//
	// Whoever's role has api.Admin sees everyone and says who is what (Auth.Everyone, Auth.SetRole).
	Roles map[string][]Scope
	Role  string
	// Leaving is what the app does when someone deletes their account (Auth.Leave), before the account goes: its
	// own rows that are theirs, such as what they wrote. An error keeps the account.
	Leaving func(ctx context.Context, who Person) error
	// Mail is what the app sends email through (env.MAIL, its send_email binding): with it, someone who gave an
	// address is sent a way back in when they have no device left (recovery.go). Without it, an admin gives them
	// one.
	Mail Sender
	// Browser is what draws the app's pages as documents (env.BROWSER, its browser binding): with it, a page is a
	// PDF for whoever may open it, and what the app writes to its people is a page of the app, as a message
	// (documents.go). Without it a message is its words.
	Browser cloud.Browser
	// Queue is the app's queue (env.QUEUE, with a consumer on this Worker in wrangler.jsonc): what a message with a
	// page is a job of. Its reader is answered at once, the page is drawn when the queue hands the job over, and a
	// drawing that fails is tried again. Without one the page is drawn once the answer has left, once.
	Queue cloud.Queue
}

// scopes are what a role may do; a role that is no longer one of them is the one new people get.
func (p People) scopes(role string) []Scope {
	if s, ok := p.Roles[role]; ok {
		return s
	}
	return p.Roles[p.Role]
}

func (People) trusted() {}

// SessionScheme is who vouched for a Caller that signed in on a page, and TokenScheme for a program with a token
// such a person made.
const (
	SessionScheme = "session"
	TokenScheme   = "token"
)

// SessionCookie is the cookie a session is kept in.
const SessionCookie = "session"

// tokenPrefix starts every token the app issues: what tells one from a secret of the Worker's before the database
// is asked.
const tokenPrefix = "ch_"

// How long a session lasts, and a sign-in that was started.
const (
	sessionLasts  = 30 * 24 * time.Hour
	ceremonyLasts = 5 * time.Minute
)

// ErrNoAccount is what Accounts answer for a user, a token or a sign-in that is not there (or no longer good).
var ErrNoAccount = errors.New("no such account")

// Person is one of the app's users.
type Person struct {
	ID   string // a random id: what a passkey is tied to
	Name string // what they called themselves
	Role string // what they are (People's Roles): what they may do follows from it
}

// IssuedToken is a token someone holds, as a page lists it: never the token itself, which is shown once, when it
// is made.
type IssuedToken struct {
	ID      int64
	Name    string
	Scopes  []string
	Created string
}

// Accounts is where People are kept. D1Accounts is the one a Worker uses; a test has one in memory.
type Accounts interface {
	// ByToken is who holds the token with this hash, its kind (SessionScheme or TokenScheme) and the scopes it was
	// made with (none: all its holder has): ErrNoAccount when none does, or it has expired.
	ByToken(ctx context.Context, hash string) (who Person, kind string, scopes []string, err error)
	// Person is the user with that id.
	Person(ctx context.Context, id string) (Person, error)
	// Create keeps a new user; Everyone is all of them, oldest first; SetRole changes what one is.
	Create(ctx context.Context, p Person) error
	Everyone(ctx context.Context) ([]Person, error)
	SetRole(ctx context.Context, id, role string) error
	// Remove takes a user away, with their passkeys, sessions and tokens.
	Remove(ctx context.Context, id string) error
	// Passkeys are a user's passkeys, each as it was kept; AddPasskey keeps one under the name its device is known
	// by, and again when it was used. PasskeyList is them as their owner sees them; RemovePasskey takes one away.
	Passkeys(ctx context.Context, userID string) ([]string, error)
	AddPasskey(ctx context.Context, userID, id, credential, name string) error
	PasskeyList(ctx context.Context, userID string) ([]Passkey, error)
	RemovePasskey(ctx context.Context, userID, id string) error
	// Email is the address a user gets back in by ("" none), SetEmail keeps it ("" forgets it), and ByEmail is
	// whoever gets back in by one.
	Email(ctx context.Context, userID string) (string, error)
	SetEmail(ctx context.Context, userID, email string) error
	ByEmail(ctx context.Context, email string) ([]Person, error)
	// Issue keeps a token's hash for a user; Tokens are those a user made for programs; Revoke takes one away
	// (a session by its hash, a program's token by its id).
	Issue(ctx context.Context, userID, kind, name, hash string, scopes []string, expires time.Time) error
	Tokens(ctx context.Context, userID string) ([]IssuedToken, error)
	Revoke(ctx context.Context, userID string, id int64, hash string) error
	// Begin keeps what a sign-in that was started needs to be finished; Take gives it back, once.
	Begin(ctx context.Context, id, data string, expires time.Time) error
	Take(ctx context.Context, id string) (string, error)
	// Look is what Take would give, left where it is.
	Look(ctx context.Context, id string) (string, error)
	// Invitations are the invitations that can still be taken up, soonest to end first.
	Invitations(ctx context.Context) ([]Invitation, error)
}

// newToken is a token and its hash.
func newToken() (token, hash string) {
	b := make([]byte, 32)
	rand.Read(b)
	token = tokenPrefix + base64.RawURLEncoding.EncodeToString(b)
	return token, hashOf(token)
}

func hashOf(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// person is the Caller a token of the app's is: from Authorization: Bearer, or from the session cookie. A cookie
// that is no longer good is no caller (a browser keeps cookies); a bearer token that is not is refused.
func (g gate) person(ctx context.Context, bearerToken, cookies string) (Caller, bool, error) {
	token, fromCookie := bearerToken, false
	if token == "" {
		r := http.Request{Header: http.Header{"Cookie": {cookies}}}
		if c, err := r.Cookie(SessionCookie); err == nil {
			token, fromCookie = c.Value, true
		}
	}
	if !strings.HasPrefix(token, tokenPrefix) {
		return Caller{}, false, nil
	}
	accounts, err := g.people.Accounts()
	if err != nil {
		return Caller{}, false, err
	}
	who, kind, narrowed, err := accounts.ByToken(ctx, hashOf(token))
	switch {
	case errors.Is(err, ErrNoAccount) && fromCookie:
		return Caller{}, false, nil
	case errors.Is(err, ErrNoAccount):
		return Caller{}, false, errUnknownToken
	case err != nil:
		return Caller{}, false, err
	}
	// What they may do is their role's, now: a role that changed, or was taken away, has. A token made to do less
	// does that much of it.
	scopes := g.people.scopes(who.Role)
	if len(narrowed) > 0 {
		scopes = slices.DeleteFunc(scopesOfWords(narrowed), func(s Scope) bool { return !slices.Contains(scopes, s) })
	}
	return Caller{Scheme: kind, Subject: who.ID, Person: who.Name, Role: who.Role, Scopes: scopes}, true, nil
}

// May reports whether the caller has every one of these scopes. No one (a Caller that is nobody) has none.
func (c Caller) May(scopes ...Scope) bool {
	return !slices.ContainsFunc(scopes, func(s Scope) bool { return !slices.Contains(c.Scopes, s) })
}

// SignedIn reports whether the caller is someone: a person, a program with a token, a machine.
func (c Caller) SignedIn() bool { return c.Scheme != "" }

// Auth is who may do what, for the whole app: the API's operations (Middleware) and its pages alike. An app has
// one, made from the ways in it trusts, and gives it to both:
//
//	var Auth = api.NewAuth(cloud.Var, api.People{Name: "Notes", Accounts: api.D1Accounts(env.DB), Roles: Roles, Role: "member"},
//		api.Token{Secret: env.WRITE_TOKEN, Scopes: []api.Scope{Read, Write}})
//
//	(&app.App{Auth: Auth, Args: []any{Auth}, RequestArgs: []any{Auth.Caller}, …}).Run()
//
// A page then declares who it needs as the contract's operations do: a Needs method on its type (or on a group
// above it in the tree) with the scopes, and a caller api.Caller among its Props' parameters when it shows
// something of them.
type Auth struct {
	g      gate
	people *People
}

// NewAuth is the app's Auth: setting looks a secret or variable up, trusted are the ways in.
//
// It stops the program, as it starts, for People whose Role is not one of its Roles: the role someone who signs
// up gets would grant nothing, and say nothing. An app's Auth is a package's variable, so that is when charter
// check writes the specs, and not on a Worker.
func NewAuth(setting func(name string) string, trusted ...Trusted) *Auth {
	g := newGate(setting, trusted)
	if p := g.people; p != nil && len(p.Roles) > 0 {
		if _, ok := p.Roles[p.Role]; !ok {
			names := make([]string, 0, len(p.Roles))
			for name := range p.Roles {
				names = append(names, name)
			}
			slices.Sort(names)
			panic(fmt.Sprintf("api: People's Role is %q, the role someone who signs up gets, and its Roles are %s", p.Role, strings.Join(names, ", ")))
		}
	}
	return &Auth{g: g, people: g.people}
}

// Name is what the app's People call it: what a passkey is kept under, and whom its mail is from.
func (a *Auth) Name() string {
	if a.people == nil {
		return ""
	}
	return a.people.Name
}

// Caller is who the request comes from: the request arg a page's Props asks for by its type. A request with no
// credentials, or with a session that has ended, is nobody (Caller.SignedIn is false), and no error.
func (a *Auth) Caller(r *http.Request) (Caller, error) {
	if c, ok := r.Context().Value(callerKey{}).(Caller); ok {
		return c, nil
	}
	// Asked once for a request: the page's check, its Props and its header all ask.
	memo := app.Memo(r.Context())
	if memo != nil {
		if c, ok := memo.Load(callerKey{}); ok {
			return c.(Caller), nil
		}
	}
	c := a.identified(r)
	if memo != nil {
		memo.Store(callerKey{}, c)
	}
	return c, nil
}

func (a *Auth) identified(r *http.Request) Caller {
	callers, err := a.g.identify(r.Context(), r.Header.Get)
	if err != nil || len(callers) == 0 {
		return Caller{}
	}
	// Whoever may do most: a person behind Access who also signed in is both.
	best := callers[0]
	for _, c := range callers[1:] {
		if len(c.Scopes) > len(best.Scopes) {
			best = c
		}
	}
	return best
}

// For is a request that is ctx's, for an operation of the contract (which has a context, and no request) to ask
// what a page asks: auth.Everyone(auth.For(ctx)). Its caller is the one the API's middleware let in.
func (a *Auth) For(ctx context.Context) *http.Request {
	return (&http.Request{Header: http.Header{}}).WithContext(ctx)
}

// Current is who the page being rendered is for: for a component that is no page's own, such as a header that
// says who is signed in. Nobody when the app has no Auth.
func Current(ctx context.Context) Caller {
	auth, _ := app.AuthOf(ctx).(*Auth)
	r := app.Request(ctx)
	if auth == nil || r == nil {
		return Caller{}
	}
	c, _ := auth.Caller(r)
	return c
}

// Allow is the check a page's Needs gets, the one an operation's Security gets: nil when the request's caller has
// the scopes, an error with status 401 when it is nobody (which app.App turns into the way to sign in), 403 when
// it is someone who may not.
func (a *Auth) Allow(r *http.Request, needs ...Scope) error {
	c, _ := a.Caller(r)
	switch {
	case c.May(needs...) && (len(needs) > 0 || c.SignedIn()):
		return nil
	case !c.SignedIn():
		return app.Status(http.StatusUnauthorized, "sign in to do this")
	}
	return app.Status(http.StatusForbidden, c.Name()+" may not do this: it needs "+strings.Join(app.Words(needs), " and "))
}

// PeopleScheme says in the specs that a bearer token may be one of the app's own: a token someone signed in to
// the app made for a program, on their account page. Call it after Scheme. A browser on the app's own pages needs
// none: its session is a cookie of the same origin, which is the same caller.
func PeopleScheme(spec *huma.OpenAPI) {
	if s := spec.Components.SecuritySchemes[Name]; s != nil {
		s.Description = "A token of the Worker's own, or one a person who signed in to the app made for a program on their account page: it may do what they may, or less"
	}
}

// D1Accounts keeps People in a D1 database (the app's env.DB), in the tables charter add screen:sign-in writes
// into db/schema.sql: users, passkeys, tokens, ceremonies.
func D1Accounts(binding cloud.Database) func() (Accounts, error) {
	return func() (Accounts, error) {
		// Who someone is is read where it is newest: a session or a token that was just taken away, a role that
		// just changed, a sign-in begun a moment ago, must not be answered by a copy of the database that is behind.
		// The rest of the request then reads from there on, so it sees what its caller wrote before.
		cloud.Newest()
		db, err := binding.Open()
		return d1Accounts{db}, err
	}
}

// AccountsOn keeps People in a D1 database that is open already: for an app's seed, which is handed one.
func AccountsOn(db cloud.DB) Accounts { return d1Accounts{db} }

// SeedPerson keeps a person for an app's seed, and, when token is not empty, a token that is them: a value the seed
// names, so that a developer, a test and an agent can be that person on a database they have just seeded. A token
// starts with "ch_", as every token the app issues does. A token whose value is written down is no secret, so it
// is kept on a local database only: a seed that fills a deployed one (charter run db:seed --deployed) keeps the
// person and no token, whatever it is handed.
func SeedPerson(ctx context.Context, accounts Accounts, who Person, token string) error {
	if err := accounts.Create(ctx, who); err != nil {
		return err
	}
	if token == "" || app.SeedIsDeployed(ctx) {
		return nil
	}
	if !strings.HasPrefix(token, tokenPrefix) {
		return errors.New("api: a seeded token starts with " + tokenPrefix)
	}
	return accounts.Issue(ctx, who.ID, TokenScheme, "seed", hashOf(token), nil, time.Time{})
}

type d1Accounts struct{ db cloud.DB }

// stamp is a time as SQLite's CURRENT_TIMESTAMP writes it, so the two compare as text.
func stamp(t time.Time) string { return t.UTC().Format("2006-01-02 15:04:05") }

func none(err error) error {
	if errors.Is(err, cloud.ErrNoRows) {
		return ErrNoAccount
	}
	return err
}

// Every statement below is one of internal/accounts' queries.sql, typed against the tables as an app's are.

func (a d1Accounts) ByToken(_ context.Context, hash string) (Person, string, []string, error) {
	row, err := accounts.PersonByToken(a.db, hash)
	return Person{ID: row.ID, Name: row.Name, Role: row.Role}, row.Kind, strings.Fields(row.Scopes), none(err)
}

func (a d1Accounts) Person(_ context.Context, id string) (Person, error) {
	row, err := accounts.Person(a.db, id)
	return Person{ID: row.ID, Name: row.Name, Role: row.Role}, none(err)
}

func (a d1Accounts) Create(_ context.Context, p Person) error {
	return accounts.CreatePerson(a.db, p.ID, p.Name, p.Role)
}

func (a d1Accounts) Everyone(context.Context) ([]Person, error) {
	rows, err := accounts.Everyone(a.db)
	out := make([]Person, len(rows))
	for i, row := range rows {
		out[i] = Person{ID: row.ID, Name: row.Name, Role: row.Role}
	}
	return out, err
}

func (a d1Accounts) SetRole(_ context.Context, id, role string) error {
	n, err := accounts.SetRole(a.db, role, id)
	if err == nil && n == 0 {
		return ErrNoAccount
	}
	return err
}

func (a d1Accounts) Remove(_ context.Context, id string) error {
	// One batch: all of it goes, or none.
	return cloud.Batch(a.db, accounts.RemoveTokensOfStmt(id), accounts.RemovePasskeysOfStmt(id), accounts.RemovePersonStmt(id))
}

func (a d1Accounts) Passkeys(_ context.Context, userID string) ([]string, error) {
	return accounts.Passkeys(a.db, userID)
}

func (a d1Accounts) AddPasskey(_ context.Context, userID, id, credential, name string) error {
	return accounts.AddPasskey(a.db, id, userID, credential, name)
}

// moment is a time as SQLite's CURRENT_TIMESTAMP wrote it.
func moment(at string) time.Time {
	t, _ := time.Parse("2006-01-02 15:04:05", at)
	return t
}

func (a d1Accounts) PasskeyList(_ context.Context, userID string) ([]Passkey, error) {
	rows, err := accounts.PasskeyList(a.db, userID)
	out := make([]Passkey, len(rows))
	for i, row := range rows {
		out[i] = Passkey{ID: row.ID, Name: row.Name, Created: moment(row.CreatedAt)}
		if row.UsedAt != nil {
			out[i].Used = moment(*row.UsedAt)
		}
	}
	return out, err
}

func (a d1Accounts) RemovePasskey(_ context.Context, userID, id string) error {
	n, err := accounts.RemovePasskey(a.db, userID, id)
	if err == nil && n == 0 {
		return ErrNoAccount
	}
	return err
}

func (a d1Accounts) Email(_ context.Context, userID string) (string, error) {
	email, err := accounts.Email(a.db, userID)
	if email == nil {
		return "", none(err)
	}
	return *email, none(err)
}

func (a d1Accounts) SetEmail(_ context.Context, userID, email string) error {
	if email == "" {
		return accounts.SetEmail(a.db, nil, userID)
	}
	return accounts.SetEmail(a.db, &email, userID)
}

func (a d1Accounts) ByEmail(_ context.Context, email string) ([]Person, error) {
	rows, err := accounts.PeopleByEmail(a.db, &email)
	out := make([]Person, len(rows))
	for i, row := range rows {
		out[i] = Person{ID: row.ID, Name: row.Name, Role: row.Role}
	}
	return out, err
}

func (a d1Accounts) Issue(_ context.Context, userID, kind, name, hash string, scopes []string, expires time.Time) error {
	var until *string
	if !expires.IsZero() {
		at := stamp(expires)
		until = &at
	}
	// What is no longer good goes as the next one comes.
	return cloud.Batch(a.db, accounts.ForgetExpiredTokensStmt(), accounts.IssueTokenStmt(hash, userID, kind, name, strings.Join(scopes, " "), until))
}

func (a d1Accounts) Tokens(_ context.Context, userID string) ([]IssuedToken, error) {
	rows, err := accounts.Tokens(a.db, userID, TokenScheme)
	out := make([]IssuedToken, len(rows))
	for i, row := range rows {
		out[i] = IssuedToken{ID: row.ID, Name: row.Name, Scopes: strings.Fields(row.Scopes), Created: row.CreatedAt}
	}
	return out, err
}

func (a d1Accounts) Revoke(_ context.Context, userID string, id int64, hash string) error {
	return accounts.RevokeToken(a.db, userID, id, hash)
}

func (a d1Accounts) Begin(_ context.Context, id, data string, expires time.Time) error {
	// What was started and never finished goes as the next one starts.
	return cloud.Batch(a.db, accounts.ForgetStartedStmt(), accounts.StartStmt(id, data, stamp(expires)))
}

func (a d1Accounts) Look(_ context.Context, id string) (string, error) {
	data, err := accounts.Started(a.db, id)
	return data, none(err)
}

func (a d1Accounts) Take(_ context.Context, id string) (string, error) {
	data, err := accounts.Finish(a.db, id)
	return data, none(err)
}

// AccountsSchema is the tables D1Accounts keeps People in, as charter add screen:sign-in writes them into
// db/schema.sql (the one place a table is written down; charter writes the migration from there). The statements
// on them are internal/accounts' queries.sql, written as Go by the generator an app's queries are written by, and
// charter check holds an app's own schema to them.
var AccountsSchema = accounts.Schema

// Everyone is the app's people, for whoever may manage them (the scope Admin): a person signed in, or a
// program with a token that has it.
func (a *Auth) Everyone(r *http.Request) ([]Person, error) {
	accounts, err := a.managing(r)
	if err != nil {
		return nil, err
	}
	return accounts.Everyone(r.Context())
}

// SetRole makes a person what role says, for whoever may manage people. What they may do changes at their next
// request, in their open sessions and for the tokens they made.
func (a *Auth) SetRole(r *http.Request, id, role string) error {
	accounts, err := a.managing(r)
	if err != nil {
		return err
	}
	if _, ok := a.people.Roles[role]; !ok {
		return app.Status(http.StatusUnprocessableEntity, "no such role: "+role)
	}
	if err := accounts.SetRole(r.Context(), id, role); errors.Is(err, ErrNoAccount) {
		return app.NotFound("no such person")
	} else if err != nil {
		return err
	}
	return nil
}

// Remove takes a person away, for whoever may manage people: what the app keeps of theirs first (People's
// Leaving), then the person, their passkeys, sessions and tokens. Their own account is theirs to delete, on their
// account page (Leave), so nobody removes themselves here by a slip.
func (a *Auth) Remove(r *http.Request, id string) error {
	accounts, err := a.managing(r)
	if err != nil {
		return err
	}
	if who, _ := a.Caller(r); who.Subject == id {
		return app.Status(http.StatusUnprocessableEntity, "your own account is deleted on your account page")
	}
	person, err := accounts.Person(r.Context(), id)
	if errors.Is(err, ErrNoAccount) {
		return app.NotFound("no such person")
	} else if err != nil {
		return err
	}
	if a.people.Leaving != nil {
		if err := a.people.Leaving(r.Context(), person); err != nil {
			return err
		}
	}
	return accounts.Remove(r.Context(), id)
}

// Roles are the roles there are, in order of their names: what a page that changes someone's offers.
func (a *Auth) Roles() []string {
	if a.people == nil {
		return nil
	}
	names := make([]string, 0, len(a.people.Roles))
	for name := range a.people.Roles {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func (a *Auth) managing(r *http.Request) (Accounts, error) {
	if a.people == nil {
		return nil, errors.New("api: the app's Auth has no People")
	}
	if err := a.Allow(r, Admin); err != nil {
		return nil, err
	}
	return a.people.Accounts()
}
