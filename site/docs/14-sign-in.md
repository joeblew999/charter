# Signing in, and who may do what

An app has one answer to "who is asking, and may they?", for its pages and for its API alike.

## With the commands

| When | Command | What it does |
|---|---|---|
| You want people to sign in | `add screen:sign-in` | the sign-in, account and people pages, and their tables in `db/schema.sql` |
| The first admin | `run people:invite admin` | a link that makes whoever signs up through it an admin, once, within the hour |
| To see who there is | `run people` | everyone who signed up, and what each is |
| Someone has no device left to sign in with | `run people:device <name>` | a link: the device that opens it makes a passkey for their account, once, within the hour |
| Before a push | `check` | a scope is made only where it is declared; your schema still has the sign-in's tables as charter uses them; the role new people get is one of your roles |
| Before a push | `test` | signing up and in with a passkey in a real browser, as each role, on the pages and through the API |

**Checked before the app runs:** every scope a page, an operation or a rule names (a scope is a value: a misspelt one does not compile); the tables charter's sign-in reads and writes, column by column.

**Not checked until it runs:** that a role grants what you meant it to, which is your decision and what the tests of each role are for. A role's name is still a word (`"moderator"`): only the one new people get is checked, when the app starts.

## One caller

```go file=../example/api/handlers.go#Auth
// Auth is that, for the whole app: the API's operations are checked by it (API), and so are the pages (main.go
// gives it to app.App). So a page that needs Write and the operation that needs Write ask the same thing of
// the same caller.
var Auth = charter.NewAuth(cloud.Var, Trusted...)
```

`api.Auth` works out who a request comes from, whatever it carries:

| The request has | The caller is |
|---|---|
| The session cookie of someone who signed in on a page | That person |
| `Authorization: Bearer` with a token that person made | That person, with the token's scopes |
| `Authorization: Bearer` with one of the Worker's secrets | A program, with that secret's scopes |
| Cloudflare Access's token, or an OpenID Connect issuer's | Whoever those vouch for |

The API's operations are checked by it, and so are the pages: `main.go` gives the same `Auth` to both.

## Saying what is needed

What someone may do is a scope. Each is declared once, as a value, where the app says who may do what:

```go file=../example/api/handlers.go#Read
// What someone may do: each scope is declared here, once, and named everywhere else (a page's Needs, an
// operation's Security, Caller.May). A scope is a value, not a word, so one that is misspelt does not compile.
// charter.Admin is charter's own: whoever has it says who is what, and sees the admin screen.
var (
	Read     = charter.NewScope("read")
	Write    = charter.NewScope("write")
	Moderate = charter.NewScope("moderate")
)
```

An operation says what it needs in the contract. A page, or a group of pages, says it with a method. Both name the same value:

```go
// api/contract.go
Security: charter.Needs(Write),

// pages/pages.go
func (PostNote) Needs() []charter.Scope { return []charter.Scope{api.Write} }
```

A scope is a value and not a word so that it cannot be written as one. `Needs: "wrtie"` would compile, name a scope no role grants, and shut everyone out of the page with nothing to say why. As it is, a scope that is not declared is a name that does not exist, and the compiler says so. `charter check` fails an app that makes one anywhere but in its declaration (its part `scopes`).

`charter.Admin` is charter's own scope: whoever has it says who is what and sees the admin screen. Your roles grant it to whom they will.

`Needs` on a group of the tree covers every route under it. A group that returns `nil` needs someone signed in, whoever they are.

| The caller | An operation answers | A page answers |
|---|---|---|
| Is nobody | 401 | Sent to the sign-in page, then back to where they were going |
| May not | 403 | 403 |
| May | The result | The page |

A page that shows something of the caller declares them, as it declares the store:

```go file=../example/pages/pages.go#Home.Props
// Props loads what the request wants, as structpages has it. A row's button asks for that row alone (its target is
// Home's Item, with the note's id as its key): then one note is read, and structpages renders Item with it. The
// list asks for itself when its stream says the notes changed (its target is Home's List): then the newest notes
// are read, and structpages renders List with them, for this reader. Anything else is the page. Each component
// takes its share of the results by their types.
func (p Home) Props(r *http.Request, store api.Store, caller charter.Caller, target structpages.RenderTarget) (HomeProps, []api.Note, charter.Caller, api.Note, Open, Removable, Kept, error) {
	if target.Is(p.Item) {
		id, err := strconv.ParseInt(structpages.KeyOf(target), 10, 64)
		if err != nil {
			return HomeProps{}, nil, caller, api.Note{}, false, false, false, app.NotFound("no such note")
		}
		note, err := store.Get(r.Context(), id)
		if err != nil {
			return HomeProps{}, nil, caller, api.Note{}, false, false, false, app.NotFound("no such note")
		}
		return HomeProps{}, nil, caller, note, r.URL.Query().Get("open") != "", Removable(api.MayRemove(caller, note)), false, nil
	}
	notes, err := store.Before(r.Context(), math.MaxInt64, shown)
	if err != nil {
		return HomeProps{}, nil, caller, api.Note{}, false, false, false, err
	}
	if target.Is(p.List) {
		return HomeProps{}, notes, caller, api.Note{}, false, false, false, nil
	}
	props := HomeProps{Notes: notes, MayWrite: caller.May(PostNote{}.Needs()...), Caller: caller}
	// One read of KV, for every reader: what it is for.
	if props.Notice, err = built.NoticeNow(r.Context()); err != nil {
		return HomeProps{}, nil, caller, api.Note{}, false, false, false, err
	}
	// Where the notes go as a PDF: the address someone signed in gave, where the app writes to people.
	if auth, ok := app.AuthOf(r.Context()).(*charter.Auth); ok && app.Mails(r) && caller.Scheme == charter.SessionScheme {
		props.Email, _ = auth.Email(r)
		props.Sent = r.URL.Query().Get("sent") != ""
	}
	return props, notes, caller, api.Note{}, false, false, false, nil
}
```

In a component, `caller.May(api.Write)` decides what to show: the form, or the way to sign in. Hiding a button protects nothing; the check on the route does.

## Roles

What people may be is said once, as names and what each may do. A person has one role; someone who signs up gets the first you name.

```go file=../example/api/handlers.go#Roles
// Roles are what the app's people may be, and what each may do. Someone who signs up is a member. A moderator
// may also take anyone's note away; an admin may also say who is what.
var Roles = map[string][]charter.Scope{
	"member":    {Read, Write},
	"moderator": {Read, Write, Moderate},
	"admin":     {Read, Write, Moderate, charter.Admin},
}
```

The role someone who signs up gets (`Role: "member"`) must be one of these: an app whose `Role` is none of its `Roles` does not start, which `charter check` finds as it writes the specs.

A role changes for everyone who has it when you change it here, and a person's changes at their next request: in the session they have open, and for the tokens they made before.

A rule that is about more than a scope is a function, asked by the page and by the API alike:

```go file=../example/api/handlers.go#MayRemove
// MayRemove is the rule for taking a note away, said once: whoever wrote it may, and so may whoever may moderate.
// The page asks it to show the button, the page's route and the API's deleteNote ask it before they act.
func MayRemove(who charter.Caller, note Note) bool {
	return who.May(Moderate) || (who.SignedIn() && who.Subject != "" && who.Subject == note.AuthorID)
}
```

In the example a note says who wrote it. Its writer may take it away, and so may a moderator: the page shows the button to exactly those, and the page's route and the API's `deleteNote` ask the same function before they act.

Who is what is an admin's to say: on the people page (from their account), and through the API (`listPeople`, `setRole`), so the generated clients and the command-line client can do it too.

### The first admin, and inviting people

Nobody is an admin until someone is invited to be. An invitation is a link: whoever signs up through it, once, within the hour, is what it says.

```sh
go tool charter run people:invite admin              # under charter dev
go tool charter run people:invite admin --deployed   # on the deployed Worker
go tool charter run people                           # who signed up, and what each is
```

Open the link, give a display name, and your device makes the passkey: you are signed in as an admin. The link's page says what the invitation is to, and one that was used or is too old says so. Someone who has an account already, and is signed in, gets a button there instead: "Accept the invitation". From then on you invite others on the people page ("Invite someone"), to any role, or change the role of someone who signed up already. Under a new invitation's link is a Share button: the device's own share sheet on a phone, the clipboard elsewhere.

On the people page an admin also takes a person away (the bin on their row, asked first): what your app keeps of theirs goes as it does when they delete their own account (`Leaving`). An admin's own row has no bin; their account is theirs to delete, on their account page.

An invitation is kept as a started sign-in is, by the SHA-256 of its code, so the database has nothing that invites anyone. A program does the same with `auth.Invite(r, role)`.

## Signing in

People sign in with a passkey: the device keeps the key and asks its owner (a finger, a face, a PIN). There is no password anywhere.

```sh
go tool charter add screen:sign-in
```

That brings the sign-in page, the account page, the people page and their routes, built from your app's gsxui components, and writes five tables into `db/schema.sql`: users, their passkeys, their tokens, what was started and not finished (a sign-in, an invitation, a device link, a confirmation), and a note of each message the app wrote ([the admin's messages](15-admin.md#messages)).

```go
// pages/pages.go
signIn  screens.SignIn  `route:"/sign-in SignIn"`
account screens.Account `route:"/account Account"`

// main.go
Auth:        api.Auth,
SignIn:      screens.SignInPage{},
Args:        []any{api.Auth},
RequestArgs: []any{api.OpenStore, api.Auth.Caller},
```

`<screens.AccountLink/>` in a header says who is signed in, or leads to signing in.

The name someone gives when they make an account is a display name: it is shown to everyone, beside what they write. The field says so, and an email address is refused there, by the browser and by the Worker.

The account page is a short list, as a phone's own settings are: who someone is and their role; under "Sign-in and security" their passkeys and the address they get back in by; the app's settings, in its phone app; under "Developer" their API tokens, and the people page for an admin; then signing out, and deleting the account. Each line leads to a page of its own, which the app's phone app pushes with its own Back.

Someone signed in has a session: a token the app issued, kept by their browser as a cookie that scripts cannot read. On their account's API tokens page they make tokens for their programs, each with a name; a token is shown once, and the database keeps only its SHA-256. A program sends one as `Authorization: Bearer`, and is that person.

At the foot of the account page someone can delete their account: asked twice, the line and then its page, which says what goes. Their passkeys, sessions and tokens go with it, and so does what your app keeps of theirs, which you say once:

```go
charter.People{Name: "Notes", Accounts: charter.D1Accounts(env.DB), Roles: Roles, Role: "member", Leaving: Leaving},
```

The example takes away the notes they wrote, what the activity page recorded of those, and the files they attached. Only the person can do this, signed in on the page: a program with one of their tokens cannot.

A passkey belongs to a host name. Under `charter dev` that is `localhost`, or the app's name under it (`charter-example.localhost`) where `charter dev` starts the iOS app beside the web; an IP address has none.

A device keeps a passkey after its account is gone (deleted, or the passkey taken away from it on the Passkeys page), and goes on offering it. Signing in with one, the Worker answers that no account has it, the page says so in the reader's words, and tells the device to forget it (WebAuthn's `signalUnknownCredential`, where the browser has it), so it is not offered again.

### Another device

A passkey stays with the device that made it, or with the devices of one maker: Apple's keychain takes it to that person's other Apple devices, Google's to their Android phones and their Chrome, and one a Windows computer made is usually that computer's alone. So someone who signed up on a Windows computer has nothing to sign in with on their iPhone, and an account that could only ever have the passkey it was made with would be an account for one device.

An account has as many passkeys as it has been given devices, and there is a way to the next one from wherever someone is:

| Where they are | What they do | What happens |
|---|---|---|
| Signed in on one device, wanting another | "Add another device", on their account's Passkeys page, makes a link; they open it on the other device (Share hands it to the phone's own share sheet) | That device makes a passkey of its own for the account, and is signed in |
| At a computer that is not theirs, phone in hand | Sign in, and choose the phone in the browser's own dialog (a QR code) | Signed in with the phone's passkey; nothing is kept on the computer |
| With no device left, having given an address | "No device to sign in with?" on the sign-in page, and their address | The same link, sent to that address |
| With no device left, and no address | An admin presses the key on their row of the people page, or you run `people:device` | The same link, made for them: it is shown once, to hand to them |

The Passkeys page lists the account's passkeys, each with the browser and the system that made it ("Chrome, Windows"), the day it was made and the day it last signed in. One on a device that is gone is taken away there. The last one stays: without it there is no signing in, and an account is deleted as a whole.

```sh
go tool charter run people:device Ada              # under charter dev
go tool charter run people:device Ada --deployed   # on the deployed Worker
```

A device link is kept as an invitation is: by the SHA-256 of its code, once, for an hour. Whoever opens it is signed in as that person, so it is shown once, to whoever asked for it, and an admin who makes one for someone else can be them: that is what a way back in is, and why only whoever may manage people has it. A device that already holds a passkey of the account says so and makes no second.

### An address to get back in by

Someone may give an email address on their account's Recovery email page. It is for one thing: with no device left, the link is sent there. It is no name to sign in with, the sign-in page never asks for it first, and it is shown to no one, an admin included.

| What | How |
|---|---|
| The address is theirs | A confirmation goes to it, and it is kept once its link is opened. An address mistyped would otherwise be a stranger's way in |
| Nobody learns whose address is known | The sign-in page answers the same for an address someone gave and for one nobody did |
| Nobody fills an inbox from here | One confirmation and one way back in go to an address in five minutes |
| The message is in their language | It is written by the sign-in screen, from the app's catalogs, in the language of the page that sent it |
| The message looks like the app | With a `browser` binding it is a page of the sign-in screen, drawn by Cloudflare's browser and sent as what the message shows ([a page as a message](04-pages.md#a-page-as-a-pdf-and-as-a-message)); its words are always there too |
| Asking tells nothing by how long it takes | The reader is answered before anything is drawn or sent |

The app sends it through its `send_email` binding, which you hand to the app (`Mail: env.MAIL`, in `main.go`: [a page as a message](04-pages.md#a-page-as-a-pdf-and-as-a-message)). It writes from `sign-in@` the name it is served under, so this is there once the app is on [a domain of its own](10-deploy.md#your-own-domain), which `charter deploy` has Cloudflare send mail for. Under `workers.dev` an app has no address to write from: the account page has no such panel, and the sign-in page says to ask whoever runs the app.

In a test, what the app sent is read where wrangler dev keeps it: `apptest.Mailed(t, address, since)` is the link in the newest message to an address, and `apptest.MailedPage` the page it shows. The example's `TestAnAddressGetsSomeoneBackIn` goes the whole way: an address given and confirmed, a link asked for from a browser that has never been there, and the old passkey taken away.

### In the app's own phone apps

An app whose pages are also shown in a phone app of its own (Hotwire Native around the same pages) signs in there with the same passkeys. A passkey belongs to the site's domain, and a phone lets an app use it only when the domain names that app, in a file at an address Apple and Google ask for. You name the apps in `main.go`:

```go
		Native: &app.Native{
			IOS:     env.IOSApp,
			Android: app.Android{Package: "net.ubuntusoftware.charter_example", Fingerprints: []string{"00:11:22:33:44:55:66:77:88:99:AA:BB:CC:DD:EE:FF:00:11:22:33:44:55:66:77:88:99:AA:BB:CC:DD:EE:FF"}},
		},
```

and the Worker answers both files from that:

| Address | What it says |
|---|---|
| `/.well-known/apple-app-site-association` | the iOS app, by its team ID and bundle ID, may use the domain's passkeys (`webcredentials`) |
| `/.well-known/assetlinks.json` | the Android app, by its package and the SHA-256 of each certificate it is signed with, may (`delegate_permission/common.get_login_creds`) |

The iOS app is said once, where Xcode reads it: `native/ios/project.yml`'s `DEVELOPMENT_TEAM` and `PRODUCT_BUNDLE_IDENTIFIER`, which charter writes into `env.IOSApp`. A file is answered only when its app is said. The example's team ID and fingerprint are made up until its apps exist. Apple reads its file through its own cache, from the deployed domain, so on a phone this is seen after a deploy. In the simulator it is seen under `charter dev`, with nothing deployed and no Apple account: the app is built to name `charter dev`'s address, and the simulator asks that address itself ([the app on phones](18-phone-apps.md#signing-in-in-the-simulator)).

## Testing it

| Test | How it has a caller |
|---|---|
| A page's logic (`pages/pages_test.go`) | The test hands the page a caller, as it hands it a store |
| A page in a browser | `page.SignUp(path, "Ada")`: Chrome's own virtual authenticator makes the passkey, in a fraction of a second; `page.Press(selector)` is a real click, for a passkey asked for by hand |
| The API | A bearer token: one of the Worker's secrets |

The example holds both sides to one rule in `test/page_signin_test.go`: nobody is refused by the page's form and by the API's `createNote`; someone signed in is let through by both, and so is the token they made. A member may not remove another's note, on the page or through the API; made a moderator, they may, through both, at once.

## The clients

Every client Fern generates is run against the Worker itself (`go tool charter pack -prove`), by the program in `test/sdk/<language>/`: a token nobody issued is refused, a token that may only read may not write, a token that may write does, and what it wrote is read back. Go, Python, TypeScript and the command-line client each prove it in their own language.

## What is left to you

- **Someone with no device, no address and no admin to ask.** There is nothing of theirs left to know them by. Say so where people sign up, if your app's people would not think to give an address.
- **More than one role each, groups, teams.** A person has one role. Anything richer is your app's own tables and its own rule, written as `MayRemove` is.
