// The example: one app that uses all of charter. Pages (structpages, gsx, gsxui, htmx 4) in three languages, an API
// from a contract with auth, limits, streams, MCP and SDKs, one live feed behind both, and a card for everything
// Cloudflare gives a Worker.
//
//	go tool charter dev       work on it: a save rebuilds and reloads → http://localhost:5173
//	go tool charter check && go tool charter test
//	go tool charter deploy    then: go tool charter test --deployed
package main

import (
	"context"
	"embed"

	"github.com/joeblew999/charter/app"
	charter "github.com/joeblew999/charter/cloud"
	"github.com/joeblew999/charter/example/api"
	"github.com/joeblew999/charter/example/built"
	"github.com/joeblew999/charter/example/docs"
	"github.com/joeblew999/charter/example/env"
	"github.com/joeblew999/charter/example/locales"
	"github.com/joeblew999/charter/example/pages"
	"github.com/joeblew999/charter/example/pages/screens"
)

// Vite's manifest (charter build): which hashed file each entry in web/ became. And the stylesheet it built, which
// a page that is sent as a message has its styles written from.
//
//go:embed dist/.vite/manifest.json dist/assets/*.css
var dist embed.FS

func main() {
	// What the Worker does that is no request: a queue's consumer, a Cron Trigger's task, email (package built).
	built.Background()
	(&app.App{
		Name:  "charter-example",
		Dist:  dist,
		Pages: pages.Mount,
		// The app's own docs (docs/*.md), shown by charter's docs pages, which the tree mounts at /docs.
		Docs: &app.Docs{
			Name:    "charter-example",
			Summary: "charter's example: notes that are live on every open page, an API from a contract, and a card for everything Cloudflare gives a Worker.",
			Pages:   docs.Pages,
			Repo:    "https://github.com/joeblew999/charter",
			Dir:     "example",
			Agents:  "A coding agent working on this app uses the Claude Code plugins of the marketplace joeblew999/charter: charter, gsx, gsxui and structpages. The app's .claude/settings.json enables them.",
		},
		// Who may do what, for the pages as for the API (api.Auth): a page or a group says what it needs with a Needs
		// method, and whoever is not signed in is sent to the sign-in screen.
		Auth:   api.Auth,
		SignIn: screens.SignInPage{},
		// What the app writes to people with, and draws its pages as documents with: a message is sent through
		// MAIL, a page is drawn by BROWSER, and a message with a page is a job on DOCUMENTS (wrangler.jsonc).
		Mail:    env.MAIL,
		Browser: env.BROWSER,
		Queue:   env.DOCUMENTS,
		// The app's own phone apps, which show these pages in a native shell: the Worker names them to Apple and
		// Google, so that a passkey made here signs in from them too. The team ID and the fingerprint are made up
		// until the apps exist.
		Native: &app.Native{
			IOS:     "ABCDE12345.net.ubuntusoftware.charter-example",
			Android: app.Android{Package: "net.ubuntusoftware.charter_example", Fingerprints: []string{"00:11:22:33:44:55:66:77:88:99:AA:BB:CC:DD:EE:FF:00:11:22:33:44:55:66:77:88:99:AA:BB:CC:DD:EE:FF"}},
			// The apps' tabs, which the Worker gives them in the reader's language: the header's links, and the
			// account, whose page has what a reader chooses of the app.
			Tabs: []app.Tab{
				{Page: pages.Home{}, Name: locales.HomeHeading, Symbol: "note.text"},
				{Page: pages.BuiltIndex{}, Name: locales.BuiltNav, Symbol: "hammer"},
				{Page: screens.DocsIndex{}, Name: locales.DocsNav, Symbol: "book"},
				{Page: screens.AccountPage{}, Name: locales.ScreensAccount, Symbol: "person.crop.circle"},
			},
		},
		// The app's own lines on the admin screen's overview: asked when that page is.
		Facts: []app.Fact{
			{Label: locales.FactsNotes, Value: func(ctx context.Context) (any, error) {
				report, err := api.Report(ctx)
				return report.Notes, err
			}},
			{Label: locales.FactsWriters, Value: func(ctx context.Context) (any, error) {
				report, err := api.Report(ctx)
				return report.Authors, err
			}},
		},
		Args: []any{api.Auth},
		// What a page asks for by type, made from the request: the notes' store (D1), and who is asking.
		RequestArgs: []any{api.OpenStore, api.Auth.Caller},
		API:         api.Handler(api.Env{Var: charter.Var}),
	}).Run()
}
