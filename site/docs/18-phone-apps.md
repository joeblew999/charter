# The app on phones

The same pages in an iOS app of the app's own, with [Hotwire Native](https://native.hotwired.dev) around them. The app's bars, its tabs and the swipe back are native. Every screen is a page of the app, from the same Worker.

## With the commands

| When | Command | What it does |
|---|---|---|
| Working on the app | `dev` | on a Mac, the app's iOS app (`native/ios`) beside the web: built by the Mac's Xcode and started in a simulator once the Worker answers, on the same address, and built and started again when a file of `native/ios` changes. Signing in with a passkey works in it |
| Starting it again by hand | `run app:ios` | the same, once, on the running `charter dev` |
| On the deployed Worker | `run app:ios --deployed` | the same, at `charter.toml`'s `url` |

**Checked before the app runs:**
- **That this Mac has Xcode**, by `check`, for an app with `native/ios`.
- **The app's Swift**, by Xcode as it builds, and by CI on macOS whenever something the app is made of changes and for every release, so it builds for everyone without a Mac.
- **What the pages do in the app**, by `test`, in a browser that says it is the app: no header, the page's heading as its title for the app's bar, the docs' pages listed on their front page, the settings on the account page, and `window.Turbo` there and not in a browser.

**Not checked until it runs:** how each screen is shown (pushed, or as a modal) and how the app moves between them. That is seen in the simulator. Apple builds iOS on a Mac only.

## What the app is

`native/ios` is the app's own. It holds XcodeGen's `project.yml`, which says the app's name and Hotwire Native's version, and two Swift files beside it: the app and its window.

No Xcode project is kept. `run app:ios` has XcodeGen write it, and mise pins XcodeGen with the rest.

The app's address is not written there either. `run app:ios` gives it the running `charter dev`'s address, and a build for others has `charter.toml`'s `url`.

The app asks the Worker for the rest as it starts, in its language: Hotwire Native's path configuration, which charter writes (`/__charter/native/ios.json`, and `/de/__charter/native/ios.json` in German). So the tabs, their names and how the app moves are the Worker's to say, and a deploy changes them with no new build of the app.

| What | Where it is said | What the app gets |
|---|---|---|
| The tabs | `app.App`'s `Native.Tabs`, in `main.go`: each a page of the tree, a message and an SF Symbol | each tab's name in the app's language, and its address |
| The languages | the app's catalogs (`locales/`) | each language's address prefix; and, written into the app as it is built, its languages, which iOS offers in its Settings |
| Who is signed in | the session's cookie, by its name | when it changes (signed in, signed out, the account gone), every other tab goes back to its first page and loads it again |
| How an address is shown | the page tree: a page that must be a page load (`FullLoad`), and a page that is a sheet (`Sheet() bool` on its type) | a rule that opens each as a modal: the theme editor, and signing in, which closes once signed in and leaves the screen it was opened from signed in |
| Which apps may use the site's passkeys | `app.App`'s `Native`, in `main.go` ([in the app's own phone apps](14-sign-in.md#in-the-apps-own-phone-apps)) | |

```go
				{Page: pages.Home{}, Name: locales.HomeHeading, Symbol: "note.text"},
```

The app's language is the phone's, as light or dark is: the one iOS gives the app, from the app's own Language in the phone's Settings, else the phone's first that the app has. The app opens the Worker in it, so its bars (the tabs, Back, Done) and its pages are in one language and one direction, right to left in Arabic. The language list and the offer are a browser's; in the app, the settings name the language and lead to that page of the phone's Settings, and the app opens in the one chosen there.

## How the pages are driven

Hotwire Native decides every visit. A link, a redirect and Back are proposed to it; it pushes, replaces or presents a screen, and asks the page for it.

Its own script expects Turbo, and a charter app's pages have htmx. So `web/main.js` imports `charter/native`, which charter writes: htmx's boost under Turbo's contract. In the app, htmx fetches the page and swaps it in, as a link does in a browser. In a browser, `charter/native` does nothing.

```js
import "charter/native";
```

## What the app shows, and what the pages do

Each side does what it is good at. The app has what a phone's own apps have: the bar with the page's title and the way back, the tabs, the swipe back, and how a screen is shown (pushed, or as a modal). The pages have what is in them, laid out for a phone.

Inside the app, a page marks itself (`data-bridge-platform`), and the layout leaves out the header and the footer: the app's bars take their place. The page's heading is the title in the app's bar, and the page leaves it out. Its sections have no cards around them and its lists are grouped, as a phone's own screens are, and its text is the size the reader chose for their phone. The docs' tab opens on the list of their pages. All of it is the layout screen's own parts, so a page says nothing of it ([screens and themes](13-screens-and-themes.md)). Light or dark is the phone's there, and follows it as it changes, so a page is never dark under the app's light bars; the switch between them is a browser's.

## Web and phone together

Under `charter dev` on a Mac, the app is there as soon as the web is, with nothing to run: `dev` opens your browser and starts the app, on the same address, Vite's, over https. A save rebuilds once, and the browser and the app both show the change: the page reloads in each, and in the app the reload is Hotwire Native's own. A change to the app's Swift or `project.yml` builds and starts the app again. On Linux and Windows `dev` is the web alone. The app keeps the address `run app:ios` gave it, so opening it again by hand, or a relaunch by iOS, lands on your `charter dev` too. A tab's name changes when the app starts again.

## Signing in, in the simulator

Signing in inside the app works under `charter dev`, in the simulator, with nothing deployed and no Apple account. A phone lets an app use a site's passkeys only for a domain that the app names and that names the app back, and `charter dev` does both on this Mac:

| What the phone asks | How it is so |
|---|---|
| A domain with a period in it, which `localhost` has not | `charter dev`'s address is the app's name under `localhost` (`https://charter-example.localhost:5173`), for the browser and the app alike |
| The app names the domain | the app is built as Xcode builds one for the simulator, signed to run on this Mac, with that address among its entitlements (`webcredentials`, in developer mode) |
| The domain names the app | the simulator asks the address itself, on port 443, for Apple's file, which `charter dev` answers from the Worker with its own certificate, mkcert's, whose authority the simulator is told to trust (as it is for the pages, which are https too) |
| A face | `charter dev` enrolls Face ID in the simulator; show it when it asks: in DeviceHub, Device › Face ID › Authorized with Face ID (⌥⌘M); in Simulator before Xcode 27, Features › Face ID › Matching Face |

Kiri's router for `https://*.kiri.local` has port 443 until then: `charter dev` moves it to 8443 with Kiri's own command, and says so. On a Mac without the iOS app, and on Linux and Windows, `charter dev`'s address stays `localhost`.

## Seeing it, as an agent

An agent working on a charter app on a Mac sees the simulator and presses its buttons with Xcode's own tools (`xcrun mcpbridge`), which charter's Claude Code plugin declares. Xcode asks you to approve the agent before it may use them.

## Who can do what

| Who | What |
|---|---|
| A Mac with Xcode | builds and runs the iOS app |
| Linux, Windows | everything but building the iOS app: Apple builds iOS on a Mac only, and CI builds it on every push |

## Not yet

- **Android:** the same, built in a container through Kiri.
- **Signing in on a phone of one's own, and in the App Store:** these need the app signed by a paid Apple team (`DEVELOPMENT_TEAM`); the simulator needs none.
- **The admin's pages and the docs' search inside the app:** both are reached from the header, which the app leaves out.
