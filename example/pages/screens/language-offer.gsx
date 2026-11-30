package screens

import (
	"github.com/gsxhq/gsx"
	"github.com/joeblew999/charter/app"
	"github.com/joeblew999/charter/example/locales"
	"github.com/joeblew999/charter/example/ui/icon"
	ui "github.com/joeblew999/charter/example/ui/styles"
	"github.com/joeblew999/charter/intl"
)

// LanguageOffer offers this page in the reader's own language, written in that language, on every page until they
// choose one: the language they chose, or the one their browser asks for, when the site has it and the page is in
// another (intl.Suggested). A link, never a redirect, so search engines still reach every language version. "No
// thanks" (intl.Decline) keeps the page's language as their choice. Nothing renders when there is nothing to offer.
// Never in the app's own phone app, whose language is the phone's (LanguageSetting). Extra attributes fall through
// to the alert.
//
// From charter add screen:language-offer: the app's own now, to change as it likes.
component LanguageOffer(attrs gsx.Attrs) {
	// Never in a page drawn as a document (app.Document): its language is the one it was asked for in, and whoever
	// reads a PDF or a message has nothing to press.
	{ if s, ok := intl.Suggested(ctx); ok && app.Document(ctx) == "" {
		<ui.Alert lang={s.Lang} dir="auto" class="[[data-bridge-platform]_&]:hidden" { attrs... }>
			<icon.Languages/>
			<ui.AlertTitle>
				<a href={s.Href} hreflang={s.Lang} class="underline underline-offset-4" hx-boost="false">{ locales.ScreensAlsoIn(s.Name).In(s.Lang) }</a>
			</ui.AlertTitle>
			<ui.AlertDescription>
				<a href={intl.Decline(ctx)} rel="nofollow" hx-boost="false">{ locales.ScreensNoThanks.In(s.Lang) }</a>
			</ui.AlertDescription>
		</ui.Alert>
	} }
}
