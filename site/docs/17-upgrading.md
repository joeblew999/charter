# Upgrading

```sh
go tool charter upgrade
```

That moves the app to charter's latest, the library and the command together, and runs the new `check --fix`: what charter writes for an app (its screens, its generated files, its tool versions) follows by itself.

What you wrote does not, when a release changes how something is written. This page lists those changes, newest first: what it was, what it is now, and what tells you. In every case below something does: the compiler or `charter check` names the file and the line. Nothing here fails silently on a Worker.

charter is before 1.0: a release may change how an app is written, and says so here. This page starts at 0.63; it does not cover what changed before that.

## 0.101

`charter dev` is https: an app's `vite.config.ts` takes its certificate, and `charter dev` says the line when it does not. An app with an iOS app gives its settings the phone's language.

- **`vite.config.ts` serves charter dev's https** ([the commands](02-commands.md#dev)): its `server` takes `https: env.CHARTER_DEV_CERT ? { cert: readFileSync(env.CHARTER_DEV_CERT), key: readFileSync(env.CHARTER_DEV_KEY) } : undefined`, with `import { readFileSync } from "node:fs"`. `go tool charter check --fix` pins mkcert in the app's `mise.toml`.
- **In `screens.Around.Settings`, `screens.LanguageSetting` takes the place of `screens.LanguageList`**: in the app the language is the phone's, chosen in its Settings ([languages](08-languages.md#in-the-apps-own-phone-apps)). With the list there, the app shows a browser's way of choosing.
- **`native/ios/project.yml` needs no exception for plain http** (`NSAppTransportSecurity`): the pages are https.
- **The account page is a short list, and its parts are pages of their own** ([signing in](14-sign-in.md)): `go tool charter check --fix` brings the screen. A test of yours that named a part of the account page names the page's now: `screens.AccountTokens.Tokens`, `screens.AccountPasskeys.Devices`, `screens.AccountRecovery.Recovery`, each opened at its own page, and deleting the account is the form `#leave` on `screens.AccountDelete`.

## 0.100

Nothing of yours has to change; an app with an iOS app may drop `<screens.ThemeToggle/>` from its `Around.Settings`, which the app no longer has a use for.

- **`charter dev` starts the iOS app on a Mac** ([the app on phones](18-phone-apps.md)), beside the web and on the same address, and builds and starts it again when a file of `native/ios` changes: `run app:ios` is for the deployed Worker and for starting it by hand.
- **In the app, light or dark is the phone's**, and follows it: a choice kept in the web view no longer makes a page dark under the app's light bars.

## 0.99

An app with an iOS app adds `DEVELOPMENT_TEAM` beside `PRODUCT_BUNDLE_IDENTIFIER` in `native/ios/project.yml` (its Apple team), and `main.go` says `IOS: env.IOSApp` where it wrote the app's ID: the compiler names the line.

- **The iOS app is said once**, where Xcode reads it: charter writes its team and bundle ID into `env.IOSApp`, which the Worker names to Apple for passkeys.
- **`check` on a Mac** fails an app with `native/ios` when Xcode is missing, and says how to get it.
- **CI builds and starts the example's iOS app on macOS** on every push.

## 0.98

An app with an iOS app names its tabs in `main.go` (`app.App`'s `Native.Tabs`: a page, a message and an SF Symbol each), and drops `native/ios/App/Tabs.swift` and `path-configuration.json`: the app now asks the Worker for both, in its language. Take the example's `native/ios/App/SceneDelegate.swift` and `AppDelegate.swift`.

- **The tabs, the languages and how an address is shown are the Worker's** ([the app on phones](18-phone-apps.md#what-the-app-is)), at `/__charter/native/ios.json` in each language: a deploy changes them.
- **A link into another language switches the whole app**: its tabs are made again in it, and nothing is pushed.
- **The app keeps the address `run app:ios` gave it**, so a relaunch lands on the same `charter dev`.

## 0.97

Nothing of yours has to change. An app that wants an iOS app of its own takes the example's `native/ios`, and the line that imports `charter/native` in `web/main.js`, with its alias in `vite.config.ts`.

- **The app on phones** ([the app on phones](18-phone-apps.md)): `go tool charter run app:ios` builds the app's iOS app (`native/ios`, Hotwire Native around the same pages) with the Mac's Xcode and starts it in a simulator on the running `charter dev`. `charter/native` is htmx's boost as Hotwire Native's `window.Turbo`.
- **mise pins XcodeGen** on a Mac (`mise install`), which writes the app's Xcode project from `native/ios/project.yml`.
- **charter's Claude Code plugin declares Xcode's own MCP tools** (`xcrun mcpbridge`), with which an agent sees the simulator and presses its buttons.

## 0.96

An app with a route that has `Props` and no `Page` (a fragment: part of a page with an address of its own) moves it into its page; the app stops at its first start and names the route.

- **Every address is a page** ([every address is a page](04-pages.md#every-address-is-a-page)): a part of a page is a component of its page, asked for at the page's own address with its target (`hx-get={Home{} |> url}`, `hx-target={Home.List |> target}`). charter no longer sends a browser that opens a fragment's address to its page, and a type's `Landing` is not read.

## 0.95

The time zone and clock dialog is gone: a time is in the reader's own zone and clock, as their browser has them. An app that had it deletes three things, and the compiler and `go tool charter check` name each:

- `pages/screens/preferences.gsx`, the `preferences screens.Preferences` route in the page tree, and `<screens.PreferencesDialog/>` in the header's tools.
- Its messages under `[screens]` in every catalog (`preferences`, `preferences_description`, `loading`, `time_zone`, `time_zone_auto`, `hour_cycle`, `hour_cycle_auto`, `save`): `check` names each one no file uses.
- In Go, if you used them: `intl.Site`'s `Preferences`, `TimeZoneCookie`, `HourCycleCookie`, `ChosenTimeZone`, `HourCycle`, `Clock` and `Slot` are gone, and `Locale.Intl` takes a time zone and no clock. `<html>` has no `data-tz` or `data-hc`.

## 0.94

Nothing has to change; one line gives the app's own phone app what the header and the footer have.

- **A page in the app's own phone app has no header and no footer** ([the layout](13-screens-and-themes.md)): Hotwire Native says so in its user agent, the page marks its `<html>` with `data-bridge-platform` before it paints, and the app's own bars take their place. `go tool charter check --fix` brings the layout and sign-in screens that do it.
- **`screens.Around.Settings`** is what a reader chooses of the app there (the example's: `screens.LanguageList`, `screens.ThemeLink`, `screens.ThemeToggle`), on the sign-in page and the account page. Without it, nothing is shown there.

## 0.93

Nothing of yours has to change.

- **An app with phone apps of its own names them** (`app.App`'s `Native`: the iOS app's team and bundle ID, the Android app's package and certificates), and the Worker answers `/.well-known/apple-app-site-association` and `/.well-known/assetlinks.json` from it, so that the site's passkeys sign in from those apps too ([in the app's own phone apps](14-sign-in.md#in-the-apps-own-phone-apps)).

## 0.92

Nothing of yours has to change.

- **A page reached by a link is as it loads, down to `<body>` and `<html>`** ([a link shows the next page](04-pages.md#a-link-shows-the-next-page-with-no-page-load)): the body's attributes come with it, so a page reached from the theme screen is no longer held to the window's height with the rest cut off, and a page that htmx puts in place in another language is in that language and its direction.

## 0.91

Nothing of yours has to change. `go tool charter check --fix` brings the sign-in screen.

- **The sign-in screens are reached by a link, as any page is** ([a link shows the next page](04-pages.md#a-link-shows-the-next-page-with-no-page-load)): signing in, the account page, people, signing out and leaving keep the document. Their pages had `FullLoad`, which only the theme screen has now: a script that comes with a page runs when htmx puts the page in place.

## 0.90

An app with the sign-in screen adds one table to `db/schema.sql`; `go tool charter check` names it until it has, and `check --fix` writes the migration.

- **The table `messages`**: `id INTEGER PRIMARY KEY AUTOINCREMENT`, `recipient`, `subject`, `kind`, `outcome` (each `TEXT NOT NULL`), `detail TEXT NOT NULL DEFAULT ''`, `created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP`. It is where what the app wrote to people is noted, for [the admin's page of messages](15-admin.md#messages).
- **The admin screen has a page of messages**: whether the app can write to people and draw its pages, a page tried as a PDF or sent to the admin, and the last messages with how each ended.

## 0.89

Nothing of yours has to change. `go tool charter check --fix` brings the layout screen's letter parts.

- **A page that is to be a message is a letter**: `mode={LayoutLetter}`, made of `LetterText`, `LetterButton` and `LetterNote` ([a page as a message](04-pages.md#a-page-as-a-pdf-and-as-a-message)). What goes out in a message has no row, no column and no gap any more, since not every mail program draws them: a page made for a browser's window comes out stacked.

## 0.88

An app that draws documents or sends mail says so in `main.go`, where it said so in its `charter.People`; the compiler names each line.

- **`Mail`, `Browser` and `Queue` are the app's**: `app.App{…, Mail: env.MAIL, Browser: env.BROWSER, Queue: env.DOCUMENTS}`. An app with no people draws PDFs and writes to people too.
- **`app.PDF(w, r, path)` and `app.Send(w, r, app.Message{…})`**, where they were `auth.PDF`, `auth.Send` and `auth.SendPDF`. A message's page is `Page`, and `File` names the PDF it goes as.
- **A queue of charter's own** for a message's page: `DOCUMENTS`, in `wrangler.jsonc`'s producers and consumers. It shared the app's queue. Without one a message is its words: nothing is drawn after an answer any more.

## 0.87

An app that sends a page as a message adds its stylesheet to what `main.go` embeds; the Worker's log names it until it has.

- **`//go:embed dist/.vite/manifest.json dist/assets/*.css`** in `main.go`, where it was the manifest alone. What makes a drawn page a message is Go now, from the page's own stylesheet ([a page as a message](04-pages.md#a-page-as-a-pdf-and-as-a-message)), where it was a script run in the page.

## 0.85

Nothing of yours has to change.

- **A page goes with a message as a PDF**: `auth.SendPDF(w, r, to, subject, text, path, file)`, a job on the app's queue as a message with a page is.
- **What the app sent is seen on your machine**: `go tool charter run mail:sent` shows the newest message the local Worker sent, its words in the terminal and its page in your browser ([on your machine](10-deploy.md#on-your-machine)).
- **Under `charter dev` the Worker knows the dev loop's front door as its address.** It took its own port for it: a passkey made at the front door was refused, and a link in a message led to the wrong door.

## 0.83

An app that calls `auth.Send` or `apptest.Mailed` changes those calls; the compiler names each.

- **A page is a PDF and a message.** With a `browser` binding in `wrangler.jsonc` and `Browser: env.BROWSER` in the app's `charter.People`, `auth.PDF(w, r, path)` answers with a page of the app as a PDF, and what the app writes to its people is a page, sent as what the message shows ([a page as a document](04-pages.md#a-page-as-a-pdf-and-as-a-message)). Without the binding nothing changes: a message is its words.
- **A message with a page is a job on the app's queue**, with `Queue: env.QUEUE` in `charter.People`: drawn when the queue hands it over, and again when that fails.
- **`auth.Send` takes the answer and a page**: `auth.Send(w, r, to, subject, text, page)`. With `""` for the page it sends the words, as before.
- **`apptest.Mailed` takes a moment to wait from**: `apptest.Mailed(t, address, since)`. A message with a page goes a moment after its reader was answered.
- **A page asked for as a document has nothing around it.** `go tool charter check --fix` brings the layout screen that does it.

## 0.82

An app with the sign-in screen adds three columns to `db/schema.sql`; `go tool charter check` names them until it has, and `check --fix` writes the migration.

- **Three columns.** In `users`: `email TEXT`. In `passkeys`: `name TEXT NOT NULL DEFAULT ''` and `used_at TEXT`. They are what the account page's list of passkeys and the address to get back in by are kept in ([another device](14-sign-in.md#another-device)).
- **A way back in by email**, for an app that hands its people a mailer: `Mail: env.MAIL` in its `charter.People`, with a `send_email` binding in `wrangler.jsonc`. Without it nothing changes.
- **An app's own domain is said once**, as a custom domain among `wrangler.jsonc`'s `routes`: deploy makes it `charter.toml`'s `url` and has Cloudflare send mail for it ([your own domain](10-deploy.md#your-own-domain)). An app at `workers.dev` works as before, and deploy says what that costs an app people sign in to.
- **Moving an app to a domain signs everyone out for good.** A passkey belongs to the host name it was made under. Each person gets back in by a link: `go tool charter run people:device <name> --deployed`.
- **The account page lists the account's passkeys**, and one is taken away there.

## 0.81

Nothing of yours has to change. `go tool charter check --fix` brings the sign-in screen's new parts.

- **An account comes to another device.** A passkey stays with the device that made it, or with that maker's devices, and an account had only the one it was made with. "Another device" on the account page makes a link that the other device opens to make a passkey of its own; an admin makes one on the people page for someone with no device left, and so does `run people:device <name>` ([another device](14-sign-in.md#another-device)). No table changes.

## 0.80

Nothing of yours has to change. The next `go tool charter deploy` makes the app two Workers.

- **A deployed app is two Workers**: the Go Worker (`<name>-go`, the app) and a small one in front at the app's address, which answers a page that is the same for every reader from KV ([two Workers](10-deploy.md#two-workers)). A reader in a data centre with no copy is answered without the Go being loaded.
- **The first deploy moves the app's queue, cron and secrets to the Go Worker.** A secret fnox does not have cannot be moved: deploy names it, and you put it again (`run secrets:put`).
- **What the Go runtimes may hold follows the size of the build**, and a request that finds no room waits. A large app that ended requests over memory under load no longer does.
- **Health, logs and secrets are the Go Worker's**: in Cloudflare's dashboard the app's own logs are under `<name>-go`.

## 0.79

Nothing of yours has to change.

- **A shared page is one copy for every reader with no cookie.** It named eleven request headers it was drawn from, and Cloudflare kept a copy for each set of their values: a browser in another language, a page load and a link each got their own, drawn by the Worker. It names four now (`Vary: HX-Target, Cookie, Authorization, X-Forwarded-Proto`).
- **A shared page does not read the browser's languages**, so it offers another language only to a reader who has chosen one.
- **A reader with any cookie is answered by the Worker.** A copy was kept for each style and language cookie; there is one copy of a page now.
- **Every answer says its build** (`X-Charter-Build`), and `charter deploy` fails when a page is answered by an older one: a deploy is seen to have emptied the cache.
- **A first page in the first language gives no `locale` cookie.** No cookie says the same.

## 0.78

Nothing of yours has to change. One line in `wrangler.jsonc` turns on what is new, and `charter create` writes it for a new app.

- **Cloudflare keeps the pages that are the same for every reader**, and answers with them before the Worker runs: add `"cache": { "enabled": true }` to `wrangler.jsonc`. The docs and the theme editor are kept from then on. A page of yours is when its type has `Shared() bool` ([a shared page](04-pages.md#a-page-that-is-the-same-for-every-reader)).
- **Every answer says who may keep it.** What says nothing is `private` now, the API too. An answer of yours that sets its own `Cache-Control` keeps it.
- **A shared page gives no cookie**: the language of the last page viewed is no longer remembered from the docs. A language the reader chose still is.
- **The browser no longer tells the server its time zone** (the `browser_tz` cookie is gone). A time is drawn in the zone the reader chose, else in Cloudflare's guess from where they connect, and their browser puts it right in the page as before. `intl.Decision` has no `BrowserZone`.
- **An app with one language no longer varies by the browser's languages** (`Vary: Accept-Language`): there is none to offer.

## 0.77

Your pages change where they wrote out what is now said once.

- **A page's heading is the layout's**: `<screens.Layout … heading={…} about={…}>`. A page has no `<h1>` of its own, and no card whose title is the page's.
- **What a page is made of is in the layout screen**: `screens.Panel` (a titled card), `screens.Rows` and `screens.Row` (a list and its lines), `screens.None`, `screens.Once`, `screens.Tabs`. charter's screens are made of them; yours can be, in place of a `ui.Card` with its header and content written out and a `<li>` with its classes.
- **An error is a page of the app**, in its layout, for a reader who asked for a page; a program still gets its words.
- **The account asks before it is deleted in gsxui's `Dialog`**, where it had the browser's own disclosure; the people's page has the admin's tabs.

## 0.76

Two lines of yours change: what is around your pages is said once.

- **Every page has the same header and footer.** The app says them once, and no page or screen passes its own:

  | Was | Is |
  |---|---|
  | `<screens.Layout mode={…} title={…} description={…} brand={…} links={…} tools={…} footer={…}>` on each page | `screens.Around.Links, screens.Around.Tools, screens.Around.Footer = Links(), Tools(), Footer()` in a `func init()`, once, and `<screens.Layout mode={…} title={…} description={…}>` on each page |

  The compiler names each page that still passes them.
- **`LayoutPage`** is a page of the app at one width, the same for all: your lists and forms, and charter's sign-in, account and admin pages. `LayoutMarketing` is a front page.
- **No screen has a way back of its own** (the account's, the admin's): the app's name in the header is the way to the front page everywhere. The docs' link to the repository is at the foot of a page, beside "Edit this page".

## 0.75

Nothing to change in an app's code, unless it took 0.74.

- **The layout is of gsxui's components**: its `Sidebar` for a page of docs (a drawer on a phone) and its `Sheet` for the header's links on a phone and for "On this page". 0.74 had copied the shell of gsxui's own website instead, which on a phone had the pages in a small popover and no "On this page"; that is gone. `check --fix` writes the screens again.
- **A page of the docs is put in place by a link again**, with no page load.

## 0.74

A page of yours that writes its own `<!DOCTYPE html>` moves into the layout.

- **One document around every page: the `layout` screen**, with three modes (a centred page, a page of docs, a workspace). `check --fix` adds it and moves charter's screens onto it. Your own pages move by hand, and `check` names each that has not:

  | Was | Is |
  |---|---|
  | `<!DOCTYPE html>`, `<html>`, `<head>`, `<body>`, a `<header>` and a `<main>` with widths of your own | `<screens.Layout mode={screens.LayoutMarketing} title={…} description={…} brand={<screens.LayoutBrand/>} links={…} tools={…} footer={…}>` around the page |

  `links` are the ways to your pages: in the header where there is room, in a drawer where there is not, so nothing in them has an id. `tools` are what the header always has.
- **`apptest`'s `Page` has `Wide(width)` and `Fits()`**: a test that no page is wider than its window, at a phone's width and a desk's.

## 0.73

Nothing to change in an app's code.

- **A docs page looks as gsxui's own docs do**, by gsxui's own stylesheet for them (`web/gsxui-site/site.css`, which `check --fix` writes and adds to `web/main.js`) and gsxui's `Table`, which `check --fix` adds. charter's own styling of a page is gone. Commit what `check --fix` writes.
- **`app.Doc` has `Sections`** where it had `HTML`: a page's parts under each heading, a table as its head and rows. Only a docs screen you changed yourself reads it; `check` says which.

## 0.72

One line to change in each page that uses gsxui's components.

- **A reader chooses a style too.** The app has its components in every one of gsxui's eight styles: `check --fix` writes the other seven into `ui/styles/<style>/` with gsxui's own `apply`, and `ui/styles` itself, a package named `ui` that renders the reader's. Commit all of it. In each `.gsx` of yours that imports the components, take them from there:

  | Was | Is |
  |---|---|
  | `"example.com/app/ui"` | `ui "example.com/app/ui/styles"` |

  `check` names each file that still has the first. charter's screens are changed by `check --fix`. Nothing else in a page changes: `<ui.Button>` stays `<ui.Button>`.
- **`charter add ui:<name>`** writes a new component in every style. `gsxui add` alone fails once a page uses the component.
- **A page's answer varies by cookie** (`Vary: Cookie`): the style is in one.

## 0.71

Nothing to change in an app's code, unless it took 0.70's theme picker.

- **gsxui's theme editor is a screen** (`theme`), and the docs screen brings it. `check --fix` adds it, writes gsxui's editor into the app (`pages/screens/theme-editor.gen.html`, `pages/screens/theme_editor.gen.go`, `web/gsxui-site/`), adds two npm packages gsxui's scripts import (`css-tree`, `jsonc-parser`) and a line to `web/main.js`. Mount it, and commit all of it:

  | In | Add |
  |---|---|
  | the page tree | ``theme screens.Theme `route:"/theme Theme"` `` |
  | a header | `<screens.ThemeLink/>` beside `<screens.ThemeToggle/>` |

- **0.70's `theme-picker` screen is gone**, with `web/gsxui/themes.css`: it was one of the editor's eight parts. In an app that has them, delete `pages/screens/theme-picker.gsx` and `web/gsxui/themes.css`, take `import "./gsxui/themes.css";` out of `web/main.js` and `screens.theme_own` out of the catalogs, and write `<screens.ThemeLink/>` where `<screens.ThemePicker/>` was. The compiler and `check` name each.
- **`charter run ui:theme --style <name>`** switches to another of gsxui's eight styles and keeps the app's colours, radius and fonts.

## 0.69

Nothing to change in an app's code. The docs screen is made of gsxui's `Sidebar`, `Breadcrumb`, `Sheet` and `Item`, which `check --fix` adds to `ui/` as it brings the screen up to date.

- **A message is gone.** An app whose docs screen was brought up to date by 0.68 has `screens.docs_menu` in its catalogs, which nothing uses now: `check` says so, and the line is to be taken out of each `locales/*.toml`.
- **A docs screen you changed** is yours and is left as it is: `go tool charter add screen:docs -diff` shows what charter's is now.
- **The groups and the order of the docs are their front page's** (since 0.68): a line of `docs/index.md` that is only bold names a group, and the list under it its pages ([groups, and the order](11-docs.md#groups-and-the-order)). With no such lines the pages are in their files' order, as before.

## 0.65

Nothing to change in an app's code. Three things behave differently.

- **A page reached by a link is a new page.** Its body takes the place of the one before, where 0.61 to 0.64 morphed it in and left a menu or a dialog that was open still open over the next page. If you relied on something in the body staying across a link (a value typed into a field outside a form, an element you changed with a script), it no longer does: it is as if the page had loaded.
- **`charter test` follows every link** a page has to the app, and fails on one that leads nowhere. A link in your docs to a page you removed is now an error.
- **Three pages are added to your docs**, written from the app: `/docs/reference-api`, `/docs/reference-database` and `/docs/reference-bindings` ([what charter writes](11-docs.md#what-you-write-and-what-charter-writes)). A file of yours in `docs/` that would be at one of those addresses stops the build, which says which: give it another name.

Worth doing while you are here, though nothing requires it: a test that opens a browser can say `t.Parallel()`, which took the example's suite to a third of its time. A test that takes "the first row" for its own, or counts what is on a page, then fails; [tests](09-tests.md) says what to do instead.

## 0.64

Two things an app names are no longer text. Both changes are mechanical: the compiler stops at each line, and the table says what to write.

### A binding, a variable, a secret's name

Each is a value in the package `env`, which charter writes from `wrangler.jsonc`, `.dev.vars.example` and `fnox.toml` ([what the Worker is bound to](03-layout.md#what-the-worker-is-bound-to)). Import it as `"<your module>/env"`.

| It was | It is |
|---|---|
| `cloud.Open("DB")` | `env.DB.Open()` |
| `kv.NewNamespace("KV")` | `env.KV.Open()` |
| `r2.NewBucket("BUCKET")` | `env.BUCKET.Open()` |
| `queues.NewProducer("QUEUE")` | `env.QUEUE.Open()` |
| `cloud.Allow("WRITE_LIMIT", key)` | `env.WRITE_LIMIT.Allow(key)` |
| `cloud.SendEmail("MAIL", from, to, raw)` | `env.MAIL.Send(from, to, raw)` |
| `cloud.Var("APP_NAME")`, `cloudflare.Getenv("APP_NAME")` | `env.APP_NAME.Value()` |
| `live.Feed[Note]{Binding: "HUB", …}` | `live.Feed[Note]{Binding: env.HUB, …}` |
| `charter.Limit{Binding: "WRITE_LIMIT", Limit: 100, Period: 60}` | `charter.Limit{Binding: env.WRITE_LIMIT}`: the calls and the seconds are `wrangler.jsonc`'s |
| a constant of your own that repeats a limit (`LimitCalls = 100`) | `env.WRITE_LIMIT.Calls()`, `env.WRITE_LIMIT.Seconds()` |
| `charter.Token{Secret: "ADMIN_TOKEN", …}` | `charter.Token{Secret: env.ADMIN_TOKEN, …}` |
| `charter.D1Accounts("DB")` | `charter.D1Accounts(env.DB)` |
| `app.Seed("DB", …)` | `app.Seed(env.DB, …)` |
| `apptest.Secret(t, "WRITE_TOKEN")`, in a test | `apptest.Secret(t, env.WRITE_TOKEN)` |

Who tells you: the compiler, for everything of charter's (`undefined: cloud.Open`, or "cannot use "DB" as cloud.Database"). `charter check`, in its part `bindings`, for workers-go's own (`kv.NewNamespace`, `cloudflare.Getenv`), which still compile.

Two things this may turn up, as it did in charter's own example:

- **A name your code reads that is declared nowhere.** `env.MAIL_UNLIMITED` does not exist until `MAIL_UNLIMITED` is in `wrangler.jsonc`'s `vars` (empty is fine), or among the secrets.
- **A binding's name that is no name in Go** (`my-db`, `db`). It must start with a capital letter, then letters, digits and `_`: rename it in `wrangler.jsonc`.

### A scope

A scope is a value, declared once and named everywhere else ([saying what is needed](14-sign-in.md#saying-what-is-needed)).

| It was | It is |
|---|---|
| nothing: a scope was the word wherever it was used | `var Write = charter.NewScope("write")`, once, beside your roles |
| `map[string][]string{"member": {"read", "write"}}` | `map[string][]charter.Scope{"member": {Read, Write}}` |
| the scope `"admin"` | `charter.Admin`, which is charter's own |
| `func (PostNote) Needs() []string { return []string{"write"} }` | `func (PostNote) Needs() []charter.Scope { return []charter.Scope{api.Write} }` |
| `charter.Needs("write")` | `charter.Needs(Write)` |
| `caller.May("moderate")` | `caller.May(api.Moderate)` |
| `charter.Token{…, Scopes: []string{"read"}}` | `charter.Token{…, Scopes: []charter.Scope{Read}}` |
| `charter.Access{People: []string{"read"}, …}` | `charter.Access{People: []charter.Scope{Read}, …}` |
| `charter.Caller{…, Scopes: []string{"read", "write"}}`, in a test | `charter.Caller{…, Scopes: []charter.Scope{api.Read, api.Write}}`, or a role's: `Scopes: api.Roles["member"]` |
| `charter.People{…, Manage: "admin"}` | leave `Manage` out: it is `charter.Admin` |
| `Allow(r *http.Request, needs ...string)`, on an Auth of your own for a test | `Allow(r *http.Request, needs ...charter.Scope)` |

The list above is every kind of change charter's own example needed, taken from its history. Who tells you: the compiler, at every one ("cannot use "write" as Scope"). `charter check`, in its part `scopes`, where a scope is made with `NewScope` anywhere but its declaration.

One thing this may turn up: an app whose `People` has a `Role` that is none of its `Roles` no longer starts, and `charter check` fails as it writes the specs, with the role and the roles there are.

### Screens

A copy of the sign-in or the admin screen that you have not changed is brought up to date by `check --fix`. One you changed is yours: it will not compile until its `Needs` methods return `[]api.Scope` (`api.Admin` for the people and the admin pages), and where it shows a caller's scopes, `scope.String()`.

## 0.63

**No statement on the database is written in Go.**

| It was | It is |
|---|---|
| `cloud.Query[Row](db, "SELECT …", id)`, and `cloud.One`, `cloud.Exec`, `cloud.ExecRows` by hand | a query in `db/queries.sql` (`-- name: Something :one`), and the function `check --fix` writes for it: `db.Something(conn, id)` |
| `cloud.Batch(db, cloud.Stmt("DELETE …", id), …)` | `cloud.Batch(conn, db.ForgetNoteStmt(id), …)`: each query that returns no rows has a `…Stmt` function |
| `cloud.SQL("DB")`, workers-go's `database/sql` driver | a query, as above. `cloud.SQL` is gone: what went through it read the primary always and gave its reader no bookmark |

Who tells you: `charter check`, in its part `statements`, with the file and the line. The compiler, for `cloud.SQL`.

One thing this may turn up: a statement that never matched your schema. sqlc checks each query's columns and types against `db/schema.sql`, which nothing did for a statement written in Go.

`check` now also holds your `db/schema.sql` to the statements charter's sign-in runs on its tables (`users`, `passkeys`, `tokens`, `ceremonies`): you may add columns to them, and a column of theirs that you dropped, renamed or retyped is said, with the statement that needs it.

## When `upgrade` stops

`charter upgrade` ends with the new `check --fix`. When your code no longer compiles against the new release, that is where it stops, with the compiler's lines. Work through them with the tables above, then:

```sh
go tool charter check --fix
go tool charter test
```
