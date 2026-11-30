# Pages

Pages are a [structpages](https://jackielii.github.io/structpages/) tree, rendered with [gsx](https://gsxhq.github.io) and built from [gsxui](https://ui.gsxhq.dev) components. The tree is the one source of routes, links, element ids and the sitemap.

## With the commands

| When | Command | What it does for your pages |
|---|---|---|
| You save a `.gsx` or `.go` file | `dev`, running | gsx writes the template's Go, the compiler checks it, and the page in your browser is the new one in about 1.5 s |
| You need a component | `add ui:dialog` | gsxui's component, copied into `ui/`, where it is yours |
| Before a push | `check` | structpages-lint holds every link, id and target to the tree; `go vet` runs for your machine and for the Worker's build |
| Before a push | `test` | the pages in a real browser on a real Worker, and every link followed |

**Checked before the app runs:** every value a template shows and every prop it passes (a template is Go); every link, element id and swap target (each takes a page's type, never a string); what a page needs of its caller (a scope is a value); every text it shows (a message is a Go name).

**Not checked until it runs:** that a page's `Props` is handed what it asks for (structpages matches it by type when the page is asked for); an htmx attribute written by hand; anything that happens in the browser. `test` is what finds these.

## The tree

Every route is a field, with its route in the field's tag.

```go file=../example/pages/pages.go#Pages
// Pages is the tree.
type Pages struct {
	home  Home         `route:"GET /{$} Home"`
	built Built        `route:"/built Built"`
	docs  screens.Docs `route:"/docs Docs"`
	// gsxui's theme editor, in the app: a reader chooses, and the app has it from then on.
	theme screens.Theme `route:"/theme Theme"`

	// The app's own people: signing in with a passkey, and what is someone's own (charter's sign-in screen).
	signIn  screens.SignIn  `route:"/sign-in SignIn"`
	account screens.Account `route:"/account Account"`

	// What an admin sees of the system (charter's admin screen): the app at a glance, its bindings, its database.
	admin screens.Admin `route:"/admin Admin"`

	// The time zone and clock dialog's form, and where it is sent.
	preferences screens.Preferences `route:"/preferences Preferences"`

	// What the pages call: routes, not pages.
	paper  NotesPDF   `route:"GET /notes/pdf NotesPDF"`
	send   NotesSend  `route:"POST /notes/send NotesSend"`
	post   PostNote   `route:"POST /notes PostNote"`
	remove RemoveNote `route:"POST /notes/{note}/remove RemoveNote"`
}
```

## A page declares what it needs

A page is a type with a `Page` component, and `Props` for its data. `Props` names what it needs as parameters, and structpages hands each over by its type.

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

The store comes from `main.go`: `RequestArgs: []any{api.OpenStore}`, a function from the request to the value. No page opens a database or reads a binding itself, so a test hands a page a store of its own. The target is what the request wants: the whole page, or one part of it.

## A region that changes by itself

A part of a page that htmx replaces is a component of that page. Its id and its target come from the tree, so the three places that must agree cannot drift apart.

```gsx file=../example/pages/home.gsx#Home.Form
// Form is the form, a region of the page that changes by itself: PostNote answers with it, and htmx puts it in place
// of the one sent (its target is this component, by the tree), empty, or with what was typed, marked as refused.
component (p Home) Form(body string, refused bool) {
	<form
		id={Home.Form |> id}
		class="flex flex-wrap gap-2"
		hx-post={PostNote{} |> url}
		hx-target={Home.Form |> target}
		hx-swap="outerHTML"
	>
		<ui.Input
			name="body"
			class="flex-1"
			value={body}
			maxlength={strconv.Itoa(maxBody)}
			required
			autofocus
			autocomplete="off"
			dir="auto"
			placeholder={locales.HomePlaceholder}
			aria-label={locales.HomeLabel}
			{ if refused {
				aria-invalid="true"
			} }
		/>
		<ui.Button type="submit">{ locales.HomePost }</ui.Button>
	</form>
}
```

One of many (a row, a card) has a key: `id={Home.Item |> key(id)}`, and its own button targets `{Home.Item |> keytarget(id)}`. `Props` then asks whether that row is what is wanted, reads which from `structpages.KeyOf`, and loads that note alone, as above.

## The page being shown

`structpages.Within(ctx, Bindings{})` says whether the page being shown is that page or one under it: how the example's header marks its links.

## A fragment opened as a page

A route with `Props` and no `Page` is a fragment: markup for part of a page, such as a dialog's form. Its address opened in a browser would be that markup alone, so charter sends such a request to the page the fragment is part of (structpages' own convention), before its `Props` runs. Only an htmx request for part of a page gets the fragment.

## What a page calls

A type with `ServeHTTP` that returns an error. It answers with a component, and never writes an error or a redirect itself.

```go file=../example/pages/pages.go#PostNote.ServeHTTP
func (PostNote) ServeHTTP(w http.ResponseWriter, r *http.Request, store api.Store, caller charter.Caller) error {
	body := strings.TrimSpace(r.PostFormValue("body"))
	if body == "" || len(body) > maxBody || strings.Contains(body, api.END) {
		// htmx 4 swaps a 422 too: the form comes back with what was typed.
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusUnprocessableEntity)
		return structpages.RenderComponent(Home{}.Form(body, true))
	}
	if _, err := api.Post(r.Context(), store, caller, body); err != nil {
		return err
	}
	return structpages.RenderComponent(Home{}.Form("", false))
}
```

| To say | Return |
|---|---|
| It is not there | `app.NotFound("no such note")` |
| Another status | `app.Status(http.StatusForbidden, "…")` |
| Go somewhere else | `app.Redirect{To: url}`: `HX-Location` for htmx, a 303 otherwise |
| It broke | the error: a 500, logged, with nothing of it shown |

## Links

A link or a form's target comes from the tree, never from a path written as a string.

```gsx
<ui.Button variant={current(ctx, Built{})} size="sm" href={BuiltIndex{} |> url}>
hx-post={PostNote{} |> url}
hx-post={RemoveNote{} |> url(map[string]any{"note": note.ID})}
```

Those are three lines of the example: a link to a page, a form's target, and one with a value in its address.

`url` is structpages' own `URLFor`. charter mounts the tree once for each language, each told its prefix, so every address it gives is in the reader's language by itself: a page, a form's target, a stream. structpages' linter runs inside `charter check`, for the machine and for the Worker's build, and fails on a link to a page that is not there, a missing parameter, or a path written as a string.

## A link shows the next page with no page load

```gsx
<body data-layout={string(mode)} class={bodyClass} { app.Body()... }>
```

`app.Body()` on the layout's `<body>` is all of it. A link to another page of the app, and a form, then keeps the document: htmx asks for the next page and puts its body in place of this one's (boost). The scripts, the stylesheet and the theme stay; everything in the body is the next page's, as if it had loaded, so nothing a reader opened on one page (a menu, a dialog) is left open over the next. The body's own attributes come with it (its layout), and so do the page's title and `<html>`'s, which are intl's: the page's language and direction, the reader's time zone and clock, so a page that htmx puts in place in another language is in that language. A list that follows a feed opens its stream as it arrives, and Back shows the page that was there. With htmx's preload extension (`web/main.js`: `hx-preload.js`) the request starts when the link is pressed, before the click is done.

What is asked for on a press is asked for before the reader has decided, so a `GET` must change nothing. One that does (a link that declines an offer, or chooses a language) is not boosted.

A script that comes with a page is no reason for a page load: htmx runs it when it puts the page in place, so it runs once each time the page arrives, by a link or by a load. The sign-in screens are reached so, and signing in, out and leaving keep the document too. What such a script does itself is not htmx's to do: the element that holds it says `hx-boost:inherited="false"`, or htmx sends its form as well (the sign-in screen's box, whose form asks the device for a passkey).

What stays a page load, and how each says so:

| What | How |
|---|---|
| A page whose script waits for its document to load, and is not the app's to change (the theme editor: gsxui's) | Its type has `FullLoad() bool`: a link to it from anywhere is a page load, with nothing on the link |
| A link whose following changes something (one to another language chooses it, and the offer's "no thanks" declines it) | `hx-boost="false"` on the link, or `hx-boost:inherited="false"` on what holds several (the language list has it) |
| A link whose answer is no page: a download, JSON, a text file | Nothing: charter sends the reader there as a page load |
| A link to another site, one with `download`, one to a place on the same page | Nothing: htmx does not boost them |

## Which pages search engines get

The tree's GET pages without parameters are in the sitemap, in every language. The pages of the docs are too.

## A page that is the same for every reader

A page that shows every reader the same thing says so on its type, and Cloudflare keeps it:

```go
func (DocsIndex) Shared() bool { return true }
```

Cloudflare's [cache for the Worker](https://developers.cloudflare.com/workers/cache/) is asked before the Worker runs. A page it has is answered from the nearest of Cloudflare's places with no Worker started and no Go, so a reader's first hit, which otherwise waits for both, is as quick as any other. It is on in `wrangler.jsonc`:

```jsonc
  "cache": { "enabled": true },
```

charter decides, as each answer goes, whether it may be kept, and only all of this makes it so:

| | |
|---|---|
| The page | Its type says `Shared`, and it answered 200 to a GET for a page. A part of a page is never kept |
| The request | Brought no cookie and no `Authorization`. A reader who has chosen a style or a language, or signed in, is answered by the Worker |
| The answer | Gives no cookie, and read no database |

Everything else the Worker answers says `private`: the API, a page that is not shared, an error, a stream. That matters, since with its cache on Cloudflare keeps an answer that says nothing for two hours.

- **There is one copy of a page for every reader who brings no cookie**, however they ask: a page load, a link followed in the app, a crawler, any browser in any language. Cloudflare keeps a copy for each value of the request headers an answer names (`Vary`), compared as written, so a shared page names only `Cookie` and `Authorization` (a reader with either is answered by the Worker), `HX-Target` (htmx asking for a part of the page is not given the page) and `X-Forwarded-Proto` (a request over http is sent to https).
- **It is not drawn from the browser's languages.** In an app with several, a shared page offers another language only to a reader who has chosen one; every reader has the language list.
- **A deploy starts an empty cache**, so what is kept is never of older code, and that is checked on every deploy. Every answer says the build that drew it (`X-Charter-Build`), a kept one too. `charter deploy` asks for every page of the sitemap, which fills the cache of the data centre the deploy reaches, until each is answered by the build it deployed: a new version takes some seconds to reach every data centre, and until then the one before it answers there, from its own cache. A page still of another build after a minute fails the deploy. `charter test --deployed` asks the same of a kept page.
- **Each of Cloudflare's data centres fills its own cache, so behind it is one copy for all of them.** Where a data centre has no copy, the request reaches the Worker in front ([two Workers](10-deploy.md#two-workers)), which answers from KV, under the build's name: the Go is not loaded. Asked on 2026-11-28 from one place, requests that missed the cache were answered from KV in 68 to 190 ms at the nearest data centre and 139 to 587 ms at the next (the first read of a page in a place is KV's slowest); before, the Go Worker drew each in 1.2 to 1.5 s. Such an answer says `X-Charter-Kept: kv`.
- **A copy is kept a day**, and for a week after that it is still given at once while the Worker draws a new one behind it.
- **A shared page shows nothing it read for the request**: no row of a database, no time in the reader's zone, nothing of who asks. The docs, the theme editor and this site's front page are shared; the example's front page reads its database and is not.
- **It gives no cookie**, so the language of the last page viewed is not remembered from a shared page. A language the reader chose is.
- **A reader with a cookie is answered by the Worker**, as before there was a cache. charter gives a reader none until they choose something (a style, a language, a time zone), sign in, read a page in another language than the first, or read a page that reads the database (its bookmark, for five minutes). A cookie your own script sets for every reader takes every reader out of the cache.

Not checked before the app runs: that a page which says `Shared` really is the same for everyone. `charter test` asks each of charter's own; a test of yours asks yours.

## A page as a PDF, and as a message

Anything an app shows as a page can also be a PDF, or what an email shows. Nothing is written a second time: Cloudflare's own browser (the Worker's `browser` binding) draws the page itself, at its own address.

The app says once what it does it with, three bindings of `wrangler.jsonc`:

```jsonc
"browser": { "binding": "BROWSER" }
```

```go
		Mail:    env.MAIL,
		Browser: env.BROWSER,
		Queue:   env.DOCUMENTS,
```

`DOCUMENTS` is a queue of charter's own, which this Worker sends to and consumes, and nothing else uses:

```jsonc
    "producers": [{ "binding": "QUEUE", "queue": "charter-example" }, { "binding": "DOCUMENTS", "queue": "charter-example-documents" }],
    "consumers": [{ "queue": "charter-example", "max_batch_timeout": 1 }, { "queue": "charter-example-documents", "max_batch_timeout": 1 }]
```

Then a handler asks, with the path of a page:

| What you want | What you write | What happens |
|---|---|---|
| A page as a PDF, for whoever asks | `app.PDF(w, r, path)` | The answer is the PDF |
| A message that is its words | `app.Send(w, r, app.Message{To: to, Subject: s, Text: t})` | Sent at once |
| A page as what a message shows | the same, with `Page: path` | The reader is answered at once; the message is a job on the queue, which has the page drawn and sends it with its words and the page |
| A page as a PDF that goes with a message | the same, with `Page: path, File: "notes.pdf"` | The same job: the message goes with its words and the PDF |

The example's notes page does it for itself:

```go
	return app.PDF(w, r, notes)
```

What follows from the browser drawing the page itself:

- **It is in the reader's language.** The language is in the address (`/de/…`), and the path you hand over has it.
- **It shows what that person may see.** In an app with people the browser is let in as whoever asks: it is handed a token that is them for a while, and sends it as any program sends one. A page they may not open is no document either, and nobody is drawn the page anyone is. A page that reads a database, or is one person's own, needs nothing more: it is asked for as it always is.
- **A page says nothing of this itself.** The browser says what it draws for, with a header (`X-Charter-Document`), and the layout screen then leaves out what is around a page (the header, the footer, the ways to other pages) and sets it in one column. Asked for by a reader, the same page is as it always was. A part of a page that is for a reader's browser alone asks `app.Document(ctx)` and leaves itself out, as the offer of another language does.
- **It is light**, whatever the machine that draws it prefers. Paper is white, and a mail program's window is its reader's to colour.

An email is the harder of the two. A mail program is no browser: it follows no stylesheet link, knows no CSS variable and runs no script. So once the browser has drawn the page, Go writes the page's own stylesheet onto its elements, rule by rule as the cascade has it, with the inliner the rest of the world sends email with (juice, as [go-juicer](https://github.com/customerio/go-juicer)). Around it are charter's own steps for what gsxui's stylesheet has that an inliner and a mail program do not read: a colour becomes red, green and blue, arithmetic is done, a rem is pixels, and what a mail program drops is taken out (scripts, forms, icons drawn in the markup). What is sent needs nothing but itself. A message always has its words too, which a program that shows no HTML, and a reader who chose so, read.

For that the app has its stylesheet with it, beside Vite's manifest:

```go
//go:embed dist/.vite/manifest.json dist/assets/*.css
```

A page that is to be a message is written as a letter. Rows, columns and the space between them (flex, grid, gap) are followed by some mail programs and not by others, and a message that reads well in one and is a heap in the next is worse than one that is plain in all. So what goes out has none of them: a row or a column is a block, one thing under the other, and what you see with `mail:sent` is what a mailbox shows. A page made for a browser's window (cards in a grid, things side by side) comes out stacked and close together; it is not what a letter is.

A letter names its mode, and is made of the layout screen's letter parts, each of which brings the space under it itself:

| Part | What it is |
|---|---|
| `mode={LayoutLetter}` | one narrow column, with the page's heading and nothing around it |
| `LetterText` | a paragraph |
| `LetterButton` | the one thing the letter asks its reader to do: a link, as gsxui's Button |
| `LetterNote` | a quieter line: an address written out, what to do when it was not asked for |

The sign-in screen's two messages are such a page (`SignInLetter`).

### How it goes

A browser takes a second or more, and to draw a page of the app it asks the Worker for that page. Nothing long holds a Go runtime, so Go never asks the browser.

| | Who does what |
|---|---|
| A PDF that is the answer | Go's answer says what is to be drawn; the Worker's own JavaScript, which has the answer next, asks the browser, and the browser's answer is the reader's |
| A message with a page | Go puts a job on the queue and answers. The job is the whole message. The queue's consumer (the same JavaScript) has the browser draw the page, and hands it to Go with the message. Go makes the page a message's, and sends it |

So how long a drawing takes holds nobody up, and asking for a way back in takes as long whether or not an address is known. A drawing that fails is given again, three times, after which the message goes as its words; a message that could not be sent is given again too, and the Worker's log says why. Where the page is handed back is the Worker's own to ask: from outside it is no address.

Each piece is optional. Without `Mail` the app writes to no one; without `Browser` a message is its words and no page is a PDF; without `Queue` a message is its words.

Under `charter dev` and `charter test` the queue, the browser and the mail are wrangler's, on your machine, and the same code runs. `go tool charter run mail:sent` shows what was sent ([on your machine](10-deploy.md#on-your-machine)). The example's `TestAPageIsADocument` asks for the PDF as its reader would, and `TestAnAddressGetsSomeoneBackIn` reads the messages.

**Checked before the app runs:** the bindings (`env.BROWSER` is a name that exists or does not compile). **Not checked until it runs:** how a page of yours reads on paper and in a mail program. Send it, and look.

## The head

```gsx
<html { app.HTML(ctx)... }>
	<head>
		<app.Head title={title} description={description}/>
	</head>
```

`app.Head` writes the title and description, the canonical address, every language's alternate, Open Graph, and the scripts Vite built.

Under `charter dev` Vite gives the stylesheet by script, so that a change to it shows without a reload, and a script comes after the page's markup: `app.Head` hides the page until it is styled, as gsxui's own site does, so it is never seen bare. What is built for a deploy links its stylesheet in the head, which a browser waits for by itself.

What Vite built is kept by a browser for good. Each file has its contents in its name (`assets/main-uiJkX3bL.css`), so `charter build` writes the rule for it into the built files' `_headers`: `Cache-Control: public, max-age=31536000, immutable` for `/assets/*`. Cloudflare serves a Worker's static assets to be [asked about on every page](https://developers.cloudflare.com/workers/static-assets/headers/#default-headers) unless told otherwise, and then the font's answer comes after the text is shown in another one: the page is seen to change. An app's own `public/_headers` is kept beside the rule, and one that says what `/assets/*` gets is left as it is.
