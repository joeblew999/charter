package screens

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"github.com/gsxhq/gsx"
	"github.com/jackielii/structpages"
	"github.com/joeblew999/charter/api"
	"github.com/joeblew999/charter/app"
	"github.com/joeblew999/charter/example/locales"
	"github.com/joeblew999/charter/example/ui/icon"
	ui "github.com/joeblew999/charter/example/ui/styles"
	"github.com/joeblew999/charter/intl"
)

// SignIn is how the app's own people sign in: with a passkey, and no password (api.People). Its routes are the
// page, the four steps of the two ceremonies (api.Auth runs them), and signing out. Mount it in the tree, and
// name its page as where someone who must sign in is sent:
//
//	signIn  screens.SignIn  `route:"/sign-in SignIn"`
//	account screens.Account `route:"/account Account"`
//
//	(&app.App{Auth: auth, SignIn: screens.SignInPage{}, Args: []any{auth}, RequestArgs: []any{auth.Caller}, …})
//
// From charter add screen:sign-in: the app's own now, to change as it likes.
type SignIn struct {
	page     SignInPage    `route:"GET /{$} SignIn"`
	upBegin  SignUpBegin   `route:"POST /up/begin SignUpBegin"`
	upFinish SignUpFinish  `route:"POST /up/finish SignUpFinish"`
	inBegin  SignInBegin   `route:"POST /begin SignInBegin"`
	inFinish SignInFinish  `route:"POST /finish SignInFinish"`
	out      SignOut       `route:"POST /out SignOut"`
	accept   InviteAccept  `route:"POST /accept InviteAccept"`
	recover  SignInRecover `route:"POST /recover SignInRecover"`
	letter   SignInLetter  `route:"GET /letter SignInLetter"`
}

// SignInPage is the page: sign in, or make an account.
type SignInPage struct{}

// SignInView is what the page shows: who is signed in already, and where to go once someone is.
type SignInView struct {
	Caller api.Caller
	Return string
	// Invite is an invitation's code, from its link: whoever signs up here, or signs in and accepts, is what it
	// says (InviteRole). InviteGone: the link was used already, or is too old.
	Invite     string
	InviteRole string
	InviteGone bool
	// Device is whose account the link adds a passkey to, when the code is a device link's (api.Auth's Device):
	// the device that opened it makes one, and is signed in as them.
	Device string
	// Confirmed is whose address the link confirmed, when the code is a confirmation's (api.Auth's EmailBegin).
	Confirmed string
	// Mails is whether the app sends a way back in to an address (app.Mails), and Asked that someone asked
	// for one a moment ago.
	Mails, Asked bool
}

// Noindex keeps the page out of the sitemap and of search engines: it is a door, not something to find.
func (SignInPage) Noindex() bool { return true }

// Sheet makes signing in, in the app's own phone app, a sheet over the screen it was opened from, as a phone's own
// apps have it: signed in, it closes and that screen is the one signed in. As a tab's first page it is the page.
func (SignInPage) Sheet() bool { return true }

func (SignInPage) Props(r *http.Request, caller api.Caller, auth *api.Auth) (SignInView, error) {
	v := SignInView{Caller: caller, Return: intl.SafeReturn(r.URL.Query().Get("return")), Mails: app.Mails(r)}
	if code := r.URL.Query().Get("invite"); code != "" {
		if role, ok := auth.Invited(r, code); ok {
			v.Invite, v.InviteRole = code, role
		} else if who, ok := auth.Linked(r, code); ok {
			v.Invite, v.Device = code, who.Name
		} else if who, ok := auth.EmailConfirm(r, code); ok {
			v.Confirmed = who.Name
		} else {
			v.InviteGone = true
		}
	}
	return v, nil
}

// The ceremonies' steps: what the browser asks the device, and what the device answered. They speak JSON to the
// page's script, so each is a route that writes its own answer.
type (
	SignUpBegin  struct{}
	SignUpFinish struct{}
	SignInBegin  struct{}
	SignInFinish struct{}
	SignOut      struct{}
)

func (SignUpBegin) ServeHTTP(w http.ResponseWriter, r *http.Request, auth *api.Auth) error {
	return auth.SignUpBegin(w, r)
}

func (SignUpFinish) ServeHTTP(w http.ResponseWriter, r *http.Request, auth *api.Auth) error {
	return auth.SignUpFinish(w, r)
}

func (SignInBegin) ServeHTTP(w http.ResponseWriter, r *http.Request, auth *api.Auth) error {
	return auth.SignInBegin(w, r)
}

func (SignInFinish) ServeHTTP(w http.ResponseWriter, r *http.Request, auth *api.Auth) error {
	return auth.SignInFinish(w, r)
}

// SignInRecover sends a way back in to an address someone gave on their account page, and answers the same
// whether or not anyone did: the page tells no one whose address is known here. What it sends is a device link
// for each account that gets back in by that address, in the language of the page.
type SignInRecover struct{}

func (SignInRecover) ServeHTTP(w http.ResponseWriter, r *http.Request, auth *api.Auth) error {
	ctx := r.Context()
	to, ways, err := auth.Recover(r, r.PostFormValue("email"))
	if err != nil {
		return err
	}
	if len(ways) > 0 {
		text := ""
		for _, way := range ways {
			text += intl.Text(ctx, locales.ScreensMailRecoverText(way.Person.Name)) + "\n\n" + api.Origin(r) + app.InvitePath + "?code=" + way.Code + "\n\n"
		}
		codes := url.Values{"kind": {letterRecover}}
		for _, way := range ways {
			codes.Add("code", way.Code)
		}
		page, err := structpages.URLFor(ctx, SignInLetter{})
		if err != nil {
			return err
		}
		if err := app.Send(w, r, app.Message{
			To:      to,
			Subject: intl.Text(ctx, locales.ScreensMailRecoverSubject(auth.Name())),
			Text:    text + intl.Text(ctx, locales.ScreensMailIgnore),
			Page:    page + "?" + codes.Encode(),
		}); err != nil {
			return err
		}
	}
	return structpages.RenderComponent(SignInPage{}.Recover(SignInView{Mails: true, Asked: true}))
}

// SignInLetter is what the app writes to one of its people, as a page: a way back in, or the confirmation of an
// address. It is a page like any other, of the app's own components and in the language of its address, and the
// app's browser draws it as what the message shows (app.Send). It says what its codes are for and nothing
// else: opened with a code that is none, it is no page.
type SignInLetter struct{}

// What a letter is of.
const (
	letterRecover = "recover"
	letterConfirm = "confirm"
)

// LetterView is what it says: what it is about, and for each code whose account it is for and the link.
type LetterView struct {
	Subject string
	Confirm bool
	Ways    []LetterWay
}

// LetterWay is one link of a letter.
type LetterWay struct{ Name, Link string }

func (SignInLetter) Noindex() bool { return true }

func (SignInLetter) Props(r *http.Request, auth *api.Auth) (LetterView, error) {
	ctx, q := r.Context(), r.URL.Query()
	v := LetterView{Confirm: q.Get("kind") == letterConfirm}
	for _, code := range q["code"] {
		who, ok := auth.Linked(r, code)
		if v.Confirm {
			who, ok = auth.Confirming(r, code)
		}
		if !ok {
			return v, app.NotFound("no such letter")
		}
		v.Ways = append(v.Ways, LetterWay{
			Name: who.Name,
			Link: api.Origin(r) + app.InvitePath + "?code=" + url.QueryEscape(code),
		})
	}
	if len(v.Ways) == 0 {
		return v, app.NotFound("no such letter")
	}
	v.Subject = intl.Text(ctx, locales.ScreensMailRecoverSubject(auth.Name()))
	if v.Confirm {
		v.Subject = intl.Text(ctx, locales.ScreensMailConfirmSubject(auth.Name()))
	}
	return v, nil
}

component (p SignInLetter) Page(v LetterView) {
	<Layout mode={LayoutLetter} title={v.Subject} description={v.Subject} heading={v.Subject}>
		{ for _, way := range v.Ways {
			<LetterText>
				{ if v.Confirm {
					{ locales.ScreensMailConfirmText(way.Name) }
				} else {
					{ locales.ScreensMailRecoverText(way.Name) }
				} }
			</LetterText>
			<LetterButton href={way.Link}>
				{ if v.Confirm {
					{ locales.ScreensMailConfirmButton }
				} else {
					{ locales.ScreensDeviceAddButton }
				} }
			</LetterButton>
			<LetterNote translate="no">{ way.Link }</LetterNote>
		} }
		<LetterNote>{ locales.ScreensMailIgnore }</LetterNote>
	</Layout>
}

// InviteAccept gives whoever is signed in what an invitation says, and goes to their account, which shows it.
type InviteAccept struct{}

func (InviteAccept) ServeHTTP(w http.ResponseWriter, r *http.Request, auth *api.Auth) error {
	if err := auth.Accept(r, r.PostFormValue("invite")); err != nil {
		return err
	}
	to, err := structpages.URLFor(r.Context(), AccountPage{})
	if err != nil {
		return err
	}
	return app.Redirect{To: to}
}

// SignOut ends the session, and the account page, which asks whoever is no one to sign in, takes its place: in the
// app's own phone app the account's tab shows signing in again, with nothing to go back to.
func (SignOut) ServeHTTP(w http.ResponseWriter, r *http.Request, auth *api.Auth) error {
	if err := auth.SignOut(w, r); err != nil {
		return err
	}
	to, err := structpages.URLFor(r.Context(), AccountPage{})
	if err != nil {
		return err
	}
	return app.Redirect{To: to, Replace: true}
}

component (p SignInPage) Page(v SignInView) {
	// Here by an invitation's link: the page says so first, and what it is to.
	<Layout
		mode={LayoutPage}
		title={locales.ScreensSignIn |> text}
		description={locales.ScreensSignUpIntro |> text}
		heading={signInHeading(ctx, v)}
		about={signInAbout(ctx, v)}
	>
		<Panel>
			{ if v.InviteGone {
				<p id="invite-gone" role="alert" class="text-sm text-destructive">{ locales.ScreensInviteGone }</p>
			} }
			{ if v.Confirmed != "" {
				<p id="email-confirmed" role="status" class="text-sm">{ locales.ScreensEmailConfirmed(v.Confirmed) }</p>
			} }
			// A device link is for whoever opens it, signed in or not: this device has no passkey of the account yet.
			{ if v.Caller.SignedIn() && v.Device == "" {
				<p id="signed-in">{ locales.ScreensSignedInAs(v.Caller.Name()) }</p>
				// Here by an invitation's link, with an account already: it is theirs to accept.
				{ if v.Invite != "" {
					<form method="post" action={InviteAccept{} |> url} id="accept">
						<input type="hidden" name="invite" value={v.Invite}/>
						<ui.Button type="submit">{ locales.ScreensInviteAccept }</ui.Button>
					</form>
				} }
				<div class="flex flex-wrap gap-2">
					<ui.Button variant="outline" size="sm" href={AccountPage{} |> url} id="account">
						{ locales.ScreensAccount }
					</ui.Button>
					<SignOutForm/>
				</div>
			} else {
				// What is in it is the script's (signInScript): htmx does not boost its form, which asks the device.
				<div
					id="sign-in"
					class="flex flex-col gap-4"
					hx-boost:inherited="false"
					data-return={v.Return}
					data-invite={v.Invite}
					data-accept={InviteAccept{} |> url}
					data-account={AccountPage{} |> url}
					data-in-begin={SignInBegin{} |> url}
					data-in-finish={SignInFinish{} |> url}
					data-up-begin={SignUpBegin{} |> url}
					data-up-finish={SignUpFinish{} |> url}
					data-failed={locales.ScreensSignInFailed |> text}
					data-has={locales.ScreensDeviceHas |> text}
					data-unknown={locales.ScreensPasskeyUnknown |> text}
				>
					// By a device link there is one thing to do. By an invitation, the account to make comes first:
					// signing in is for whoever has one.
					{ if v.Device != "" {
						<form id="sign-up" class="flex flex-col gap-2">
							<ui.Button type="submit">
								<icon.KeyRound/>
								{ locales.ScreensDeviceAddButton }
							</ui.Button>
						</form>
					} else if v.Invite != "" {
						<signUpForm variant="default"/>
						<ui.Separator/>
						<p class="text-sm text-muted-foreground">{ locales.ScreensHaveAccount }</p>
						<passkeyButton variant="outline"/>
					} else {
						<passkeyButton variant="default"/>
						<ui.Separator/>
						<p class="text-sm text-muted-foreground">{ locales.ScreensSignUpIntro }</p>
						<signUpForm variant="outline"/>
					} }
					<p id="sign-in-error" role="alert" class="text-sm text-destructive" hidden></p>
				</div>
				<signInScript/>
				// With no device to sign in with: not by an invitation or a device link, which are ways in already.
				{ if v.Invite == "" {
					<ui.Separator/>
					<p.Recover v={v}/>
				} }
			} }
		</Panel>
		<appSettings/>
	</Layout>
}

// appSettings is, in the app's own phone app, what the header and the footer have for a reader to choose (Around's
// Settings): there the app's last tab shows this page, and the app's own bars take the header's place.
component appSettings() {
	{ if Around.Settings != nil {
		<InApp>
			<Panel>{ Around.Settings }</Panel>
		</InApp>
	} }
}

// Recover is the way back in for someone with no device to sign in with: a region of the page that changes by
// itself. Where the app sends mail, a link goes to the address they gave on their account page; where it does
// not, it says who can give them one.
component (p SignInPage) Recover(v SignInView) {
	<div id={SignInPage.Recover |> id} class="flex flex-col gap-2">
		<p class="text-sm font-medium">{ locales.ScreensRecover }</p>
		{ if !v.Mails {
			<p class="text-sm text-muted-foreground">{ locales.ScreensRecoverAsk }</p>
		} else if v.Asked {
			<p id="recover-sent" role="status" class="text-sm text-muted-foreground">{ locales.ScreensRecoverSent }</p>
		} else {
			<p class="text-sm text-muted-foreground">{ locales.ScreensRecoverIntro }</p>
			<form
				class="flex flex-wrap gap-2"
				hx-post={SignInRecover{} |> url}
				hx-target={SignInPage.Recover |> target}
				hx-swap="outerHTML"
			>
				<ui.Input
					type="email"
					name="email"
					class="flex-1"
					required
					maxlength="254"
					autocomplete="email"
					dir="auto"
					placeholder={locales.ScreensEmail}
					aria-label={locales.ScreensEmail}
				/>
				<ui.Button type="submit" variant="outline">{ locales.ScreensRecoverSend }</ui.Button>
			</form>
		} }
	</div>
}

// signInHeading is what the page is: signing in, or, by an invitation's link, what the invitation is to.
func signInHeading(ctx context.Context, v SignInView) string {
	if v.Device != "" {
		return intl.Text(ctx, locales.ScreensDeviceAdd(v.Device))
	}
	if v.Invite != "" {
		return intl.Text(ctx, locales.ScreensInvited(v.InviteRole))
	}
	return intl.Text(ctx, locales.ScreensSignIn)
}

func signInAbout(ctx context.Context, v SignInView) string {
	if v.Device != "" {
		return intl.Text(ctx, locales.ScreensDeviceAddIntro)
	}
	if v.Invite != "" && !v.Caller.SignedIn() {
		return intl.Text(ctx, locales.ScreensInvitedIntro)
	}
	return ""
}

// passkeyButton signs in with a passkey the device has.
component passkeyButton(variant string) {
	<ui.Button type="button" id="sign-in-passkey" variant={variant}>
		<icon.KeyRound/>
		{ locales.ScreensSignInPasskey }
	</ui.Button>
}

// signUpForm makes an account: the name its person is shown by, and the button that has the device make a passkey.
component signUpForm(variant string) {
	<form id="sign-up" class="flex flex-col gap-2">
		<ui.Input
			name="name"
			id="sign-up-name"
			required
			maxlength="60"
			// What they are called here, for everyone to see: not what a browser fills in as a user name, and never
			// an address.
			autocomplete="nickname"
			pattern="[^@]*"
			title={locales.ScreensNameHint}
			aria-describedby="sign-up-name-hint"
			dir="auto"
			placeholder={locales.ScreensName}
			aria-label={locales.ScreensName}
		/>
		<p id="sign-up-name-hint" class="text-xs text-muted-foreground">{ locales.ScreensNameHint }</p>
		<ui.Button type="submit" variant={variant}>{ locales.ScreensSignUp }</ui.Button>
	</form>
}

// signInScript asks the device, as the two ceremonies have it: what the app says to ask (begin), the browser's own
// navigator.credentials, and what the device answered sent back (finish). Nothing here decides anything: the
// Worker checks every answer. It runs where its page arrives, by a page load or by a link: htmx runs a script that
// comes with the page it puts in place, so the page is reached as any other is.
component signInScript() {
	<script>
		(function () {
			var box = document.getElementById("sign-in");
			var error = document.getElementById("sign-in-error");
			var post = function (path, body) {
				return fetch(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: body ? JSON.stringify(body) : undefined }).then(function (response) {
					return response.ok ? response.json() : response.text().then(function (text) {
						var e = new Error(text);
						e.status = response.status;
						throw e;
					});
				});
			};
			var invite = box.dataset.invite;
			var run = function (begin, finish, ask, body) {
				error.hidden = true;
				var rpId, asked;
				return post(begin, body).then(function (options) {
					rpId = options.publicKey.rpId;
					return ask(options.publicKey);
				}).then(function (credential) {
					asked = credential;
					return post(finish, credential.toJSON());
				}).then(function () {
					// Signed in by an invitation's link, with an account they had: the invitation is theirs. (An
					// account made by the link was made with it.)
					if (invite && !body) {
						return fetch(box.dataset.accept, { method: "POST", body: new URLSearchParams({ invite: invite }) });
					}
				}).then(function () {
					// Invited, they land where it says what they are now: by htmx, as a link would take them there
					// (what HX-Location does for app.Redirect), so the document stays. In place of the sign-in page,
					// in history and in the app's own phone app, so Back does not bring back a form that is done.
					htmx.ajax("GET", invite ? box.dataset.account : box.dataset.return || "/", { replace: "true" });
				}).catch(function (e) {
					// A passkey no account here has (the Worker's 404): its account was deleted, or it was taken away
					// from it. The device is told to forget it where it can be (WebAuthn's signal), so it is not
					// offered again.
					var unknown = e && e.status === 404;
					if (unknown && asked && rpId && PublicKeyCredential.signalUnknownCredential) {
						PublicKeyCredential.signalUnknownCredential({ rpId: rpId, credentialId: asked.id }).catch(function () {});
					}
					// The device holds a passkey of the account already (the browser's InvalidStateError): it says so
					// in the reader's words, not the browser's.
					error.textContent = unknown ? box.dataset.unknown : e && e.name === "InvalidStateError" ? box.dataset.has : e && e.message && e.name !== "NotAllowedError" ? e.message : box.dataset.failed;
					error.hidden = false;
				});
			};
			// By a device link there is no signing in: the form is all there is.
			var passkey = document.getElementById("sign-in-passkey");
			if (passkey) passkey.addEventListener("click", function () {
				run(box.dataset.inBegin, box.dataset.inFinish, function (options) {
					return navigator.credentials.get({ publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(options) });
				});
			});
			document.getElementById("sign-up").addEventListener("submit", function (event) {
				event.preventDefault();
				run(box.dataset.upBegin, box.dataset.upFinish, function (options) {
					return navigator.credentials.create({ publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(options) });
				}, { name: event.target.elements.name ? event.target.elements.name.value : "", invite: box.dataset.invite });
			});
		})();
	</script>
}

// SignOutForm is the button that signs out: a form of its own, since it changes who is asking.
component SignOutForm() {
	<form method="post" action={SignOut{} |> url}>
		<ui.Button type="submit" variant="outline" size="sm" id="sign-out">{ locales.ScreensSignOut }</ui.Button>
	</form>
}

// AccountLink is who is signed in, for a header: their name, which leads to their account, or the way to sign in.
component AccountLink(attrs gsx.Attrs) {
	{{ who := api.Current(ctx) }}
	{ if who.SignedIn() {
		<ui.Button variant="ghost" size="sm" href={AccountPage{} |> url} id="account-link" { attrs... }>
			<icon.CircleUser/>
			<span dir="auto" translate="no">{ who.Name() }</span>
		</ui.Button>
	} else {
		<ui.Button variant="ghost" size="sm" href={SignInPage{} |> url} id="sign-in-link" { attrs... }>
			{ locales.ScreensSignIn }
		</ui.Button>
	} }
}

// Account is what is someone's own: who they are, how they sign in (their passkeys, an address to get back in by),
// the tokens they make for their programs, signing out and leaving. Its page is a short list, each line leading to a
// page of its own, as a phone's own settings are; in the app's own phone app each is pushed, with the app's Back.
// Its Needs is why no one else gets here: whoever is not signed in is sent to sign in first.
type Account struct {
	page     AccountPage     `route:"GET /{$} Account"`
	passkeys AccountPasskeys `route:"GET /passkeys AccountPasskeys"`
	recovery AccountRecovery `route:"GET /recovery AccountRecovery"`
	tokens   AccountTokens   `route:"GET /tokens AccountTokens"`
	delete   AccountDelete   `route:"GET /delete AccountDelete"`
	create   TokenCreate     `route:"POST /tokens TokenCreate"`
	revoke   TokenRevoke     `route:"POST /tokens/{token}/revoke TokenRevoke"`
	device   DeviceLink      `route:"POST /device DeviceLink"`
	forget   PasskeyRemove   `route:"POST /passkeys/{passkey}/remove PasskeyRemove"`
	email    EmailAdd        `route:"POST /email EmailAdd"`
	noMail   EmailRemove     `route:"POST /email/remove EmailRemove"`
	leave    AccountLeave    `route:"POST /leave AccountLeave"`
	people   People          `route:"/people People"`
}

// Needs is what every route here needs: someone signed in.
func (Account) Needs() []api.Scope { return nil }

// AccountPage is the page: the list.
type AccountPage struct{}

// AccountPasskeys is the account's passkeys, and the way to another device.
type AccountPasskeys struct{}

// AccountRecovery is the address someone gets back in by, where the app sends mail.
type AccountRecovery struct{}

// AccountTokens is the tokens someone makes for their programs.
type AccountTokens struct{}

// AccountDelete is deleting the account: asked here a second time, with what goes.
type AccountDelete struct{}

// Noindex keeps each out of the sitemap and of search engines: they are one person's.
func (AccountPasskeys) Noindex() bool { return true }
func (AccountRecovery) Noindex() bool { return true }
func (AccountTokens) Noindex() bool   { return true }
func (AccountDelete) Noindex() bool   { return true }

func (AccountPasskeys) Props(r *http.Request, caller api.Caller, auth *api.Auth) (AccountView, error) {
	return devices(r, caller, auth)
}

func (AccountRecovery) Props(r *http.Request, caller api.Caller, auth *api.Auth) (AccountView, error) {
	v := AccountView{Caller: caller, Mails: app.Mails(r)}
	if !v.Mails {
		return v, app.NotFound("this app sends no mail, so there is no address to get back in by")
	}
	var err error
	v.Email, err = auth.Email(r)
	return v, err
}

func (AccountTokens) Props(r *http.Request, caller api.Caller, auth *api.Auth) (AccountView, error) {
	tokens, err := auth.Tokens(r)
	return AccountView{Caller: caller, Tokens: tokens}, err
}

// AccountView is what it shows; Made is a token made a moment ago, shown this once.
type AccountView struct {
	Caller api.Caller
	Tokens []api.IssuedToken
	Made   string
	// MayManage is whether they may see everyone and change roles: the link to that page.
	MayManage bool
	// Link is a device link made a moment ago, shown this once.
	Link string
	// Passkeys are the passkeys the account has: one for each device, or each maker's devices, it signs in on.
	Passkeys []api.Passkey
	// Mails is whether the app sends a way back in to an address; Email is the address they gave for that, and
	// Pending one a confirmation went to a moment ago (Waiting: one went there too recently for another).
	Mails          bool
	Email, Pending string
	Waiting        bool
}

// Noindex keeps the page out of the sitemap and of search engines: it is one person's.
func (AccountPage) Noindex() bool { return true }

func (AccountPage) Props(r *http.Request, caller api.Caller, auth *api.Auth) (AccountView, error) {
	tokens, err := auth.Tokens(r)
	if err != nil {
		return AccountView{}, err
	}
	v, err := devices(r, caller, auth)
	v.Tokens, v.MayManage = tokens, caller.May(People{}.Needs()...)
	if err != nil || !v.Mails {
		return v, err
	}
	v.Email, err = auth.Email(r)
	return v, err
}

// devices is what the account page's list of passkeys shows.
func devices(r *http.Request, caller api.Caller, auth *api.Auth) (AccountView, error) {
	passkeys, err := auth.Passkeys(r)
	return AccountView{Caller: caller, Passkeys: passkeys, Mails: app.Mails(r)}, err
}

// TokenCreate makes a token and answers with the list again, the new token shown once.
type TokenCreate struct{}

func (TokenCreate) ServeHTTP(w http.ResponseWriter, r *http.Request, caller api.Caller, auth *api.Auth) error {
	made, err := auth.NewToken(r, r.PostFormValue("name"))
	if err != nil {
		return err
	}
	tokens, err := auth.Tokens(r)
	if err != nil {
		return err
	}
	return structpages.RenderComponent(AccountTokens{}.Tokens(AccountView{Caller: caller, Tokens: tokens, Made: made}))
}

// TokenRevoke takes a token away and answers with the list again.
type TokenRevoke struct{}

func (TokenRevoke) ServeHTTP(w http.ResponseWriter, r *http.Request, caller api.Caller, auth *api.Auth) error {
	id, err := strconv.ParseInt(r.PathValue("token"), 10, 64)
	if err != nil {
		return app.NotFound("no such token")
	}
	if err := auth.RevokeToken(r, id); err != nil {
		return err
	}
	tokens, err := auth.Tokens(r)
	if err != nil {
		return err
	}
	return structpages.RenderComponent(AccountTokens{}.Tokens(AccountView{Caller: caller, Tokens: tokens}))
}

// DeviceLink makes a link that adds a passkey for the account on the device that opens it, and answers with it,
// shown this once.
type DeviceLink struct{}

func (DeviceLink) ServeHTTP(w http.ResponseWriter, r *http.Request, caller api.Caller, auth *api.Auth) error {
	code, err := auth.Device(r)
	if err != nil {
		return err
	}
	v, err := devices(r, caller, auth)
	if err != nil {
		return err
	}
	v.Link = api.Origin(r) + app.InvitePath + "?code=" + code
	return structpages.RenderComponent(AccountPasskeys{}.Devices(v))
}

// PasskeyRemove takes one of the account's passkeys away (the one on a device that is gone) and answers with the
// list again.
type PasskeyRemove struct{}

func (PasskeyRemove) ServeHTTP(w http.ResponseWriter, r *http.Request, caller api.Caller, auth *api.Auth) error {
	if err := auth.RemovePasskey(r, r.PathValue("passkey")); err != nil {
		return err
	}
	v, err := devices(r, caller, auth)
	if err != nil {
		return err
	}
	return structpages.RenderComponent(AccountPasskeys{}.Devices(v))
}

// EmailAdd sends a confirmation to an address someone wants to get back in by: the address is kept once its link
// is opened, which shows the mailbox is theirs.
type EmailAdd struct{}

func (EmailAdd) ServeHTTP(w http.ResponseWriter, r *http.Request, caller api.Caller, auth *api.Auth) error {
	ctx := r.Context()
	to, code, ok, err := auth.EmailBegin(r, r.PostFormValue("email"))
	if err != nil {
		return err
	}
	if ok {
		text := intl.Text(ctx, locales.ScreensMailConfirmText(caller.Name())) + "\n\n" + api.Origin(r) + app.InvitePath + "?code=" + code + "\n\n" + intl.Text(ctx, locales.ScreensMailIgnore)
		page, err := structpages.URLFor(ctx, SignInLetter{})
		if err != nil {
			return err
		}
		if err := app.Send(w, r, app.Message{
			To:      to,
			Subject: intl.Text(ctx, locales.ScreensMailConfirmSubject(auth.Name())),
			Text:    text,
			Page:    page + "?" + url.Values{"kind": {letterConfirm}, "code": {code}}.Encode(),
		}); err != nil {
			return err
		}
	}
	return structpages.RenderComponent(AccountRecovery{}.Recovery(AccountView{
		Caller:  caller,
		Mails:   true,
		Pending: to,
		Waiting: !ok,
	}))
}

// EmailRemove forgets the address, and answers with the form again.
type EmailRemove struct{}

func (EmailRemove) ServeHTTP(w http.ResponseWriter, r *http.Request, caller api.Caller, auth *api.Auth) error {
	if err := auth.EmailRemove(r); err != nil {
		return err
	}
	return structpages.RenderComponent(AccountRecovery{}.Recovery(AccountView{Caller: caller, Mails: true}))
}

// AccountLeave deletes the account of whoever is signed in, with what the app keeps of theirs: a plain form's target.
// The account page takes its place, as after signing out: there is nobody now, and it asks to sign in.
type AccountLeave struct{}

func (AccountLeave) ServeHTTP(w http.ResponseWriter, r *http.Request, auth *api.Auth) error {
	if err := auth.Leave(w, r); err != nil {
		return err
	}
	to, err := structpages.URLFor(r.Context(), AccountPage{})
	if err != nil {
		return err
	}
	return app.Redirect{To: to, Replace: true}
}

component (p AccountPage) Page(v AccountView) {
	<Layout
		mode={LayoutPage}
		title={locales.ScreensAccount |> text}
		description={locales.ScreensSignedInAs(v.Caller.Name()) |> text}
		heading={locales.ScreensAccount |> text}
	>
		// Who they are, and what (their role, which the app says what may do).
		<Rows>
			<Row>
				<icon.CircleUser class="size-5 text-muted-foreground"/>
				<span id="account-name" class="flex-1 font-medium" dir="auto" translate="no">{ v.Caller.Name() }</span>
				<ui.Badge id="role" variant="secondary" translate="no">{ v.Caller.Role }</ui.Badge>
			</Row>
		</Rows>
		<Panel title={locales.ScreensSecurity |> text}>
			<Rows>
				<RowLink
					href={AccountPasskeys{} |> url}
					value={ <span>{ len(v.Passkeys) |> number }</span> }
					id="account-passkeys"
				>
					<icon.KeyRound class="size-4 text-muted-foreground"/>
					{ locales.ScreensPasskeys }
				</RowLink>
				{ if v.Mails {
					<RowLink href={AccountRecovery{} |> url} value={accountEmail(v)} id="account-recovery">
						<icon.Mail class="size-4 text-muted-foreground"/>
						{ locales.ScreensRecoveryEmail }
					</RowLink>
				} }
			</Rows>
		</Panel>
		<appSettings/>
		<Panel title={locales.ScreensDeveloper |> text}>
			<Rows>
				<RowLink href={AccountTokens{} |> url} value={ <span>{ len(v.Tokens) |> number }</span> } id="account-tokens">
					<icon.KeySquare class="size-4 text-muted-foreground"/>
					{ locales.ScreensApiTokens }
				</RowLink>
				{ if v.MayManage {
					<RowLink href={PeoplePage{} |> url} value={nil} id="people-link">
						<icon.Users class="size-4 text-muted-foreground"/>
						{ locales.ScreensPeople }
					</RowLink>
				} }
			</Rows>
		</Panel>
		// Last, as a phone's own settings have them: signing out, and leaving.
		<div class="flex flex-col gap-3">
			<SignOutForm/>
			<Rows>
				<RowLink href={AccountDelete{} |> url} value={nil} id="account-delete">
					<span class="text-destructive">{ locales.ScreensAccountLeave }</span>
				</RowLink>
			</Rows>
		</div>
	</Layout>
}

// accountEmail is the address someone gets back in by, or that there is none yet.
component accountEmail(v AccountView) {
	{ if v.Email != "" {
		<span translate="no">{ v.Email }</span>
	} else {
		{ locales.ScreensNotSet }
	} }
}

component (p AccountPasskeys) Page(v AccountView) {
	<Layout
		mode={LayoutPage}
		title={locales.ScreensPasskeys |> text}
		description={locales.ScreensDeviceIntro |> text}
		heading={locales.ScreensPasskeys |> text}
		about={locales.ScreensDeviceIntro |> text}
	>
		<p.Devices v={v}/>
	</Layout>
}

component (p AccountRecovery) Page(v AccountView) {
	<Layout
		mode={LayoutPage}
		title={locales.ScreensRecoveryEmail |> text}
		description={locales.ScreensRecoveryIntro |> text}
		heading={locales.ScreensRecoveryEmail |> text}
		about={locales.ScreensRecoveryIntro |> text}
	>
		<p.Recovery v={v}/>
	</Layout>
}

component (p AccountTokens) Page(v AccountView) {
	<Layout
		mode={LayoutPage}
		title={locales.ScreensApiTokens |> text}
		description={locales.ScreensTokensIntro |> text}
		heading={locales.ScreensApiTokens |> text}
		about={locales.ScreensTokensIntro |> text}
	>
		<p.Tokens v={v}/>
	</Layout>
}

// Leaving is asked twice: the account page's line, then here, with what goes.
component (p AccountDelete) Page() {
	<Layout
		mode={LayoutPage}
		title={locales.ScreensAccountLeave |> text}
		description={locales.ScreensAccountLeaveIntro |> text}
		heading={locales.ScreensAccountLeave |> text}
		about={locales.ScreensAccountLeaveIntro |> text}
	>
		<form id="leave" method="post" action={AccountLeave{} |> url}>
			<ui.Button type="submit" variant="destructive" class="w-full">{ locales.ScreensAccountLeaveConfirm }</ui.Button>
		</form>
	</Layout>
}

// Devices is the passkeys the account has, and how it comes to another device: a link that device opens, to make
// a passkey of its own. One on a device that is gone is taken away here, down to the last. A region of the page
// that changes by itself.
component (p AccountPasskeys) Devices(v AccountView) {
	<Panel id={AccountPasskeys.Devices |> id}>
		<Rows id="passkeys">
			{ for _, passkey := range v.Passkeys {
				<Row>
					<icon.KeyRound class="size-4 text-muted-foreground"/>
					<span class="flex-1" dir="auto">
						{ if passkey.Name != "" {
							{ passkey.Name }
						} else {
							{ locales.ScreensPasskey }
						} }
					</span>
					<span class="text-muted-foreground">{ passkey.Created |> date("dateStyle", "medium") }</span>
					{ if !passkey.Used.IsZero() {
						<span class="text-muted-foreground">{ locales.ScreensPasskeyUsed } { passkey.Used |> date("dateStyle", "medium") }</span>
					} }
					// The last one stays: without it there is no signing in.
					{ if len(v.Passkeys) > 1 {
						<ui.Button
							type="button"
							variant="ghost"
							size="sm"
							data-remove
							hx-post={PasskeyRemove{} |> url(map[string]any{"passkey": passkey.ID})}
							hx-confirm={locales.ScreensPasskeyRemoveConfirm |> text}
							hx-target={AccountPasskeys.Devices |> target}
							hx-swap="outerHTML"
						>
							{ locales.ScreensRemove }
						</ui.Button>
					} }
				</Row>
			} }
		</Rows>
		{ if v.Link != "" {
			<Once label={locales.ScreensDeviceOnce |> text} value={v.Link} id="device-link">
				<shareLink link={v.Link} id="device-share"/>
			</Once>
		} }
		<form hx-post={DeviceLink{} |> url} hx-target={AccountPasskeys.Devices |> target} hx-swap="outerHTML">
			<ui.Button type="submit" variant="outline">{ locales.ScreensAddDevice }</ui.Button>
		</form>
	</Panel>
}

// Recovery is the address someone is sent a way back in at, when they have no device left: a region of the page
// that changes by itself. It is there where the app sends mail (api.Auth's Mails), and kept once its mailbox
// answered.
component (p AccountRecovery) Recovery(v AccountView) {
	{ if v.Mails {
		<Panel id={AccountRecovery.Recovery |> id}>
			{ if v.Email != "" {
				<Rows>
					<Row>
						<span id="recovery-email" class="flex-1" translate="no" dir="auto">{ v.Email }</span>
						<ui.Button
							type="button"
							variant="ghost"
							size="sm"
							hx-post={EmailRemove{} |> url}
							hx-target={AccountRecovery.Recovery |> target}
							hx-swap="outerHTML"
						>
							{ locales.ScreensRemove }
						</ui.Button>
					</Row>
				</Rows>
			} else {
				{ if v.Waiting {
					<p id="recovery-waiting" role="status" class="text-sm">{ locales.ScreensRecoveryWait }</p>
				} else if v.Pending != "" {
					<p id="recovery-pending" role="status" class="text-sm">{ locales.ScreensRecoveryPending(v.Pending) }</p>
				} }
				<form
					class="flex flex-wrap gap-2"
					hx-post={EmailAdd{} |> url}
					hx-target={AccountRecovery.Recovery |> target}
					hx-swap="outerHTML"
				>
					<ui.Input
						type="email"
						name="email"
						class="flex-1"
						required
						maxlength="254"
						autocomplete="email"
						dir="auto"
						placeholder={locales.ScreensEmail}
						aria-label={locales.ScreensEmail}
					/>
					<ui.Button type="submit" variant="outline">{ locales.ScreensRecoveryAdd }</ui.Button>
				</form>
			} }
		</Panel>
	} }
}

// shareLink hands a link to the device's own share sheet where it has one (a phone: Messages, Mail, AirDrop), else
// to the clipboard, and then says so.
component shareLink(link string, id string) {
	<ui.Button
		type="button"
		variant="outline"
		size="sm"
		id={id}
		data-link={link}
		data-copied={locales.ScreensInviteCopied |> text}
		hx-on:click=js`var b = this, link = b.dataset.link; if (navigator.share) { navigator.share({ url: link }).catch(function () {}); } else { navigator.clipboard.writeText(link).then(function () { b.lastElementChild.textContent = b.dataset.copied; }); }`
	>
		<icon.Share/>
		<span>{ locales.ScreensInviteShare }</span>
	</ui.Button>
}

// Tokens is the tokens someone made for their programs, with the form that makes one: a region of the page that
// changes by itself. A token is shown once, when it is made; the app keeps only what lets it know the token again.
component (p AccountTokens) Tokens(v AccountView) {
	<Panel id={AccountTokens.Tokens |> id}>
		{ if v.Made != "" {
			<Once label={locales.ScreensTokenOnce |> text} value={v.Made} id="token-made"/>
		} }
		<form
			class="flex flex-wrap gap-2"
			hx-post={TokenCreate{} |> url}
			hx-target={AccountTokens.Tokens |> target}
			hx-swap="outerHTML"
		>
			<ui.Input
				name="name"
				class="flex-1"
				required
				maxlength="60"
				autocomplete="off"
				dir="auto"
				placeholder={locales.ScreensTokenName}
				aria-label={locales.ScreensTokenName}
			/>
			<ui.Button type="submit">{ locales.ScreensTokenNew }</ui.Button>
		</form>
		<Rows>
			{ for _, token := range v.Tokens {
				<Row>
					<span dir="auto" class="flex-1">{ token.Name }</span>
					{ for _, scope := range token.Scopes {
						<ui.Badge variant="secondary" translate="no">{ scope }</ui.Badge>
					} }
					<ui.Button
						variant="ghost"
						size="sm"
						type="button"
						hx-post={TokenRevoke{} |> url(map[string]any{"token": token.ID})}
						hx-target={AccountTokens.Tokens |> target}
						hx-swap="outerHTML"
					>
						{ locales.ScreensTokenRevoke }
					</ui.Button>
				</Row>
			} }
		</Rows>
	</Panel>
}

// People is everyone who signed up, and what each is: for whoever may manage people. What a role may do is the
// app's to say (api.People's Roles); here a person is given one.
type People struct {
	page   PeoplePage   `route:"GET /{$} People"`
	set    RoleSet      `route:"POST /{person}/role RoleSet"`
	invite PeopleInvite `route:"POST /invite PeopleInvite"`
	remove PersonRemove `route:"POST /{person}/remove PersonRemove"`
	device PersonDevice `route:"POST /{person}/device PersonDevice"`
}

// Needs is what every route here needs: the scope of whoever runs the app. Someone signed in without it gets a 403.
func (People) Needs() []api.Scope { return []api.Scope{api.Admin} }

// PeoplePage is the page.
type PeoplePage struct{}

func (PeoplePage) Noindex() bool { return true }

// PeopleView is what it shows: everyone, and the roles there are.
type PeopleView struct {
	Caller api.Caller
	People []api.Person
	Roles  []string
}

func (PeoplePage) Props(r *http.Request, caller api.Caller, auth *api.Auth) (PeopleView, error) {
	people, err := auth.Everyone(r)
	return PeopleView{Caller: caller, People: people, Roles: auth.Roles()}, err
}

// RoleSet gives a person a role and answers with their row again.
type RoleSet struct{}

func (RoleSet) ServeHTTP(w http.ResponseWriter, r *http.Request, auth *api.Auth) error {
	id, role := r.PathValue("person"), r.PostFormValue("role")
	if err := auth.SetRole(r, id, role); err != nil {
		return err
	}
	return structpages.RenderComponent(PeoplePage{}.Person(api.Person{
		ID:   id,
		Name: r.PostFormValue("name"),
		Role: role,
	}, auth.Roles(), false))
}

// PersonRemove takes a person away, with what the app keeps of theirs, and answers with nothing: their row goes.
type PersonRemove struct{}

func (PersonRemove) ServeHTTP(w http.ResponseWriter, r *http.Request, auth *api.Auth) error {
	if err := auth.Remove(r, r.PathValue("person")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusOK)
	return nil
}

// PersonDevice makes a device link for a person who has no device left to sign in with, and answers with it where
// an invitation's link is shown, this once: whoever opens it is signed in as them, so it is theirs alone to get.
type PersonDevice struct{}

func (PersonDevice) ServeHTTP(w http.ResponseWriter, r *http.Request, auth *api.Auth) error {
	code, err := auth.DeviceFor(r, r.PathValue("person"))
	if err != nil {
		return err
	}
	return structpages.RenderComponent(PeoplePage{}.Invite(auth.Roles(), api.Origin(r)+app.InvitePath+"?code="+code))
}

// PeopleInvite makes an invitation to a role and answers with its link, shown this once: whoever signs up through
// it is that. The same thing charter run people:invite makes for the first admin.
type PeopleInvite struct{}

func (PeopleInvite) ServeHTTP(w http.ResponseWriter, r *http.Request, auth *api.Auth) error {
	code, err := auth.Invite(r, r.PostFormValue("role"))
	if err != nil {
		return err
	}
	link := api.Origin(r) + app.InvitePath + "?code=" + code
	return structpages.RenderComponent(PeoplePage{}.Invite(auth.Roles(), link))
}

component (p PeoplePage) Page(v PeopleView) {
	<Layout
		mode={LayoutPage}
		title={locales.ScreensPeople |> text}
		description={locales.ScreensPeopleIntro |> text}
		heading={locales.ScreensPeople |> text}
		about={locales.ScreensPeopleIntro |> text}
		tabs={peopleTabs()}
	>
		<Panel>
			<Rows id="people">
				{ for _, person := range v.People {
					<p.Person person={person} roles={v.Roles} mine={person.ID == v.Caller.Subject}/>
				} }
			</Rows>
		</Panel>
		<p.Invite roles={v.Roles} link=""/>
	</Layout>
}

// PeopleTabs is the way between the pages this one is one of, for an app that has them: the admin screen says it
// (its own tabs), since who is what is an admin's to say. nil: the page stands by itself.
var PeopleTabs func() gsx.Node

func peopleTabs() gsx.Node {
	if PeopleTabs == nil {
		return nil
	}
	return PeopleTabs()
}

// Invite is the form that makes an invitation, and the link of one made a moment ago: a region of the page that
// changes by itself.
component (p PeoplePage) Invite(roles []string, link string) {
	<Panel id={PeoplePage.Invite |> id} title={locales.ScreensInvite |> text} about={locales.ScreensInviteIntro |> text}>
		{ if link != "" {
			<Once label={locales.ScreensInviteOnce |> text} value={link} id="invite-link">
				<shareLink link={link} id="invite-share"/>
			</Once>
		} }
		<form
			class="flex flex-wrap gap-2"
			hx-post={PeopleInvite{} |> url}
			hx-target={PeoplePage.Invite |> target}
			hx-swap="outerHTML"
		>
			<ui.NativeSelect name="role" aria-label={locales.ScreensRole}>
				{ for _, role := range roles {
					<ui.NativeSelectOption value={role}>{ role }</ui.NativeSelectOption>
				} }
			</ui.NativeSelect>
			<ui.Button type="submit">{ locales.ScreensInviteNew }</ui.Button>
		</form>
	</Panel>
}

// Person is one person and their role, which changes as it is chosen: the row asks for itself again (its id is
// the component's, keyed by the person).
component (p PeoplePage) Person(person api.Person, roles []string, mine bool) {
	<Row id={PeoplePage.Person |> key(person.ID)}>
		<span dir="auto" class="flex-1" translate="no">{ person.Name }</span>
		<form
			hx-post={RoleSet{} |> url(map[string]any{"person": person.ID})}
			hx-target={PeoplePage.Person |> keytarget(person.ID)}
			hx-swap="outerHTML"
			hx-trigger="change"
		>
			<input type="hidden" name="name" value={person.Name}/>
			<ui.NativeSelect name="role" aria-label={locales.ScreensRole}>
				{ for _, role := range roles {
					<ui.NativeSelectOption value={role} selected={role == person.Role}>{ role }</ui.NativeSelectOption>
				} }
			</ui.NativeSelect>
		</form>
		// Anyone but oneself: one's own are on one's account page. A way back in for someone with no device left,
		// then taking them away, asked first.
		{ if !mine {
			<ui.Button
				type="button"
				variant="ghost"
				size="icon"
				class="size-8"
				data-device
				aria-label={locales.ScreensPersonDevice(person.Name)}
				title={locales.ScreensPersonDevice(person.Name)}
				hx-post={PersonDevice{} |> url(map[string]any{"person": person.ID})}
				hx-target={PeoplePage.Invite |> target}
				hx-swap="outerHTML"
			>
				<icon.KeyRound/>
			</ui.Button>
			<ui.Button
				type="button"
				variant="ghost"
				size="icon"
				class="size-8"
				data-remove
				aria-label={locales.ScreensPersonRemove(person.Name)}
				title={locales.ScreensPersonRemove(person.Name)}
				hx-post={PersonRemove{} |> url(map[string]any{"person": person.ID})}
				hx-confirm={locales.ScreensPersonRemoveConfirm(person.Name)}
				hx-target={PeoplePage.Person |> keytarget(person.ID)}
				hx-swap="delete"
			>
				<icon.Trash2/>
			</ui.Button>
		} }
	</Row>
}
