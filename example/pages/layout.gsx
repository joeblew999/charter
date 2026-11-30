package pages

import (
	"github.com/gsxhq/gsx"

	"github.com/joeblew999/charter/example/locales"
	"github.com/joeblew999/charter/example/pages/screens"
	ui "github.com/joeblew999/charter/example/ui/styles"
	"github.com/joeblew999/charter/intl"
)

// Layout is a page of the app, in the one document every page has: charter's layout screen, made of gsxui's
// components. It has the header and the footer said below, once, for every page: these, the docs, the theme
// editor, signing in and the admin's pages. app.Head is its whole <head> (the title and description as search
// engines read them, the page in every language, the theme, and web/main.js as Vite built it).
component Layout(title intl.Msg, description intl.Msg, heading intl.Msg, about intl.Msg, children gsx.Node) {
	<screens.Layout
		mode={screens.LayoutPage}
		title={title |> text}
		description={description |> text}
		heading={heading |> text}
		about={about |> text}
	>
		<screens.LanguageOffer/>
		{ children }
	</screens.Layout>
}

// What is around every page of the app, said once.
func init() {
	screens.Around.Links, screens.Around.Tools, screens.Around.Footer = Links(), Tools(), Footer()
	screens.Around.Settings = Settings()
}

// Links are the pages, the one being shown marked (current, by the tree). The layout shows them in the header, and
// under its menu where the window has no room, so nothing in them has an id.
component Links() {
	<ui.Button variant={current(ctx, Home{})} size="sm" href={Home{} |> url}>{ locales.HomeHeading }</ui.Button>
	<ui.Button variant={current(ctx, Built{})} size="sm" href={BuiltIndex{} |> url}>
		{ locales.BuiltNav }
	</ui.Button>
	<ui.Button variant="ghost" size="sm" href={screens.DocsIndex{} |> url}>{ locales.DocsNav }</ui.Button>
}

// Tools are what the header always has, each a screen of charter's: the admin's pages for whoever may open them,
// who is signed in, the theme editor, and light or dark.
component Tools() {
	<screens.AdminLink/>
	<screens.AccountLink/>
	<screens.ThemeLink/>
	<screens.ThemeToggle/>
}

// Footer is under every page: the page in each language the app ships. A full page load: following one chooses it.
component Footer() {
	<screens.LanguageList/>
}

// Settings is what a reader chooses of the app itself where there is no header and no footer: in the app's own
// phone app, on the page its last tab shows, as a phone's own settings are, a list. Its language, which is the
// phone's there as light or dark is, and the way to where the phone chooses it; and the theme editor, by its name.
component Settings() {
	<screens.Rows>
		<screens.Row>
			<screens.LanguageSetting/>
		</screens.Row>
		<screens.Row>
			<screens.ThemeLink labelled={true}/>
		</screens.Row>
	</screens.Rows>
}
