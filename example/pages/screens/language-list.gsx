package screens

import (
	"github.com/gsxhq/gsx"
	"github.com/joeblew999/charter/example/locales"
	"github.com/joeblew999/charter/example/ui/icon"
	ui "github.com/joeblew999/charter/example/ui/styles"
	"github.com/joeblew999/charter/intl"
)

// LanguageList links the current page in every language the site ships (intl.Links): plain links, crawlable without
// JavaScript, each named in its own language with lang and hreflang, and translate="no" (a language's own name must
// not be machine-translated). Keep it out of boosted navigation: following one chooses the language (intl.Site), and
// a boosted link is asked for when it is pressed, so a press alone would choose. Switching language is a page load.
// Extra attributes fall through to the <nav>.
//
// From charter add screen:language-list: the app's own now, to change as it likes.
component LanguageList(attrs gsx.Attrs) {
	<nav
		aria-label={locales.ScreensLanguages}
		class={ "flex flex-wrap items-center gap-1" }
		hx-boost:inherited="false"
		{ attrs... }
	>
		<icon.Languages class="me-1 size-4 text-muted-foreground"/>
		{ for _, l := range intl.Links(ctx) {
			<ui.Button
				variant={languageVariant(l.Current)}
				size="sm"
				href={l.Href}
				hreflang={l.Lang}
				lang={l.Lang}
				translate="no"
				{ if l.Current {
					aria-current="page"
				} }
			>
				{ l.Name }
			</ui.Button>
		} }
	</nav>
}

// languageVariant marks the page's own language.
func languageVariant(current bool) string {
	if current {
		return "secondary"
	}
	return "ghost"
}

// LanguageSetting is the app's language where the phone chooses it: in the app's own phone app, whose language is
// the one iOS gives it (its Settings, the app, Language), so that the app's bars and its pages are in one language
// and one direction. It names the language the app is in, in that language, and opens the app's own page of the
// phone's Settings (app-settings:, which the app hands to the phone), where it is chosen; the app opens in it again.
// Extra attributes fall through to the link.
component LanguageSetting(attrs gsx.Attrs) {
	<a
		href="app-settings:"
		hx-boost="false"
		aria-label={locales.ScreensLanguages}
		class="flex flex-1 items-center gap-2"
		{ attrs... }
	>
		<icon.Languages class="size-4 text-muted-foreground"/>
		{ for _, l := range intl.Links(ctx) {
			{ if l.Current {
				<span class="flex-1" lang={l.Lang} translate="no">{ l.Name }</span>
			} }
		} }
		<icon.ChevronRight class="size-4 text-muted-foreground rtl:rotate-180"/>
	</a>
}
