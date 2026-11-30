# The app on phones

The same pages in an iOS app of the app's own, with [Hotwire Native](https://native.hotwired.dev) around them. The app's bars, its tabs and the swipe back are native. Every screen is a page of the app, from the same Worker.

## With the commands

| When | Command | What it does |
|---|---|---|
| To see the app on a phone, beside `charter dev` | `run app:ios` | the app's iOS app (`native/ios`), built by this Mac's Xcode and started in a simulator, on the running `charter dev` |
| On the deployed Worker | `run app:ios --deployed` | the same, at `charter.toml`'s `url` |

**Checked before the app runs:**
- **The app's Swift**, by Xcode as it builds.
- **What the pages do in the app**, by `test`, in a browser that says it is the app: no header, the settings on the account page, and `window.Turbo` there and not in a browser.

**Not checked until it runs:** how each screen is shown (pushed, or as a modal) and how the app moves between them. That is seen in the simulator. Apple builds iOS on a Mac only.

## What the app is

`native/ios` is the app's own. It holds XcodeGen's `project.yml`, which says the app's name and Hotwire Native's version, and three Swift files beside it: the app, its window and its tabs.

No Xcode project is kept. `run app:ios` has XcodeGen write it, and mise pins XcodeGen with the rest.

The app's address is not written there either. `run app:ios` gives it the running `charter dev`'s address, and a build for others has `charter.toml`'s `url`.

| What | Where |
|---|---|
| The app's tabs | `native/ios/App/Tabs.swift`: the ways to its pages, and the account |
| How an address is shown (the theme editor as a modal) | `native/ios/App/path-configuration.json`, Hotwire Native's path configuration |
| Which apps may use the site's passkeys | `app.App`'s `Native`, in `main.go` ([in the app's own phone apps](14-sign-in.md#in-the-apps-own-phone-apps)) |

## How the pages are driven

Hotwire Native decides every visit. A link, a redirect and Back are proposed to it; it pushes, replaces or presents a screen, and asks the page for it.

Its own script expects Turbo, and a charter app's pages have htmx. So `web/main.js` imports `charter/native`, which charter writes: htmx's boost under Turbo's contract. In the app, htmx fetches the page and swaps it in, as a link does in a browser. In a browser, `charter/native` does nothing.

```js
import "charter/native";
```

Inside the app, a page marks itself (`data-bridge-platform`), and the layout leaves out the header and the footer: the app's bars take their place ([screens and themes](13-screens-and-themes.md)).

## Seeing it, as an agent

An agent working on a charter app on a Mac sees the simulator and presses its buttons with Xcode's own tools (`xcrun mcpbridge`), which charter's Claude Code plugin declares. Xcode asks you to approve the agent before it may use them.

## Who can do what

| Who | What |
|---|---|
| A Mac with Xcode | builds and runs the iOS app |
| Linux, Windows | everything but the iOS app: Apple builds iOS on a Mac only |

## Not yet

- **Android:** the same, built in a container through Kiri.
- **The tabs:** written from the layout's links and served by the Worker with the path configuration, in the reader's language.
- **CI:** a job on macOS that builds the iOS app for everyone.
