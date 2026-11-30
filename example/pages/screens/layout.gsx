package screens

import (
	"context"
	"net/http"

	"github.com/gsxhq/gsx"
	"github.com/joeblew999/charter/app"
	"github.com/joeblew999/charter/example/locales"
	"github.com/joeblew999/charter/example/ui/icon"
	ui "github.com/joeblew999/charter/example/ui/styles"
	"github.com/joeblew999/charter/intl"
)

// LayoutMode says what a page is for. A page names its mode and nothing else: no width, no header, no way back.
type LayoutMode string

const (
	// LayoutMarketing is a front page: as wide as the header.
	LayoutMarketing LayoutMode = "marketing"
	// LayoutPage is a page of the app (a list, a form, signing in, the admin's pages): one column at a width that
	// reads, the same on every one of them.
	LayoutPage LayoutMode = "page"
	// LayoutDocs is a page to read, with its pages listed at the side in gsxui's Sidebar: beside the page on a
	// wide window, folded away by its button, and sliding in over the page on a phone.
	LayoutDocs LayoutMode = "docs"
	// LayoutWorkspace fills the window under the header, with no footer: the theme editor and its preview.
	LayoutWorkspace LayoutMode = "workspace"
	// LayoutLetter is a page that is written to be a message (what the app sends its people: app.Send): one
	// narrow column with nothing around it, made of the letter parts below, which keep to what every mail
	// program draws.
	LayoutLetter LayoutMode = "letter"
)

// Around is what every page of the app has around it, which the app says once, as it starts (pages/layout.gsx):
// the ways to its pages, what its header always has, and what is under every page. Every page then has the same
// header and the same footer, charter's screens too: none passes its own.
var Around struct {
	// Links are the ways to the app's pages: in the header where there is room, and in a drawer (the header's menu
	// button; on a page of docs, the list of pages) where there is not. Shown in both, so nothing in them has an id.
	Links gsx.Node
	// Tools are what the header always has: who is signed in, the theme editor, light or dark.
	Tools gsx.Node
	// Footer is under every page but a workspace.
	Footer gsx.Node
	// Settings is what a reader chooses of the app itself (its language, its theme, light or dark) where there is
	// no header and no footer: in the app's own phone app (Hotwire Native), whose own bars take their place, it is
	// on the page its last tab shows, the account page or the sign-in page (InApp). Shown with the header's and the
	// footer's, so nothing in it has an id.
	Settings gsx.Node
}

// Layout is the document around every page of the app, the charter screens' too: one header (the app's name, its
// links, its tools: Around), the page, one footer. Everything in it that moves is a gsxui component, as gsxui add
// brings them and keeps them: its Sidebar (which is a drawer on a phone by itself), its Sheet for what else has no
// room on a phone, its Separator. Nothing in a page can make the page wider than the window: every column here may
// shrink (min-w-0), so what is too wide scrolls where it is.
//
// What a page says of itself, each shown in one way on every page:
//
//   - heading, about: what the page is and a line about it, above everything in it. A page writes no heading of
//     the first level of its own.
//   - tabs: the pages it is one of (the admin's), above its heading: Tabs.
//   - tools: before the app's own in the header (the docs' search).
//   - navigation: a docs page's list of pages, as gsxui Sidebar groups (LayoutDocs).
//   - contents: a docs page's own sections: at the other side on a wide window, and under a button at the top of
//     the page where there is no side. Shown in both, so nothing in them has an id.
//   - here: where a docs page is among the others, in its header.
//
// From charter add screen:layout: the app's own now, to change as it likes.
component Layout(mode LayoutMode, title string, description string, heading string, about string, tabs gsx.Node, tools gsx.Node, navigation gsx.Node, contents gsx.Node, here gsx.Node, children gsx.Node) {
	{{
		bodyClass := "min-h-svh bg-background font-sans text-foreground antialiased"
		containerClass := "mx-auto w-full max-w-6xl px-4"
		mainClass := "flex min-w-0 flex-1 flex-col gap-6 py-10"
		links, footer := Around.Links, Around.Footer
		if mode == LayoutPage {
			mainClass = "mx-auto flex w-full max-w-3xl min-w-0 flex-col gap-6 py-10"
		}
		if mode == LayoutWorkspace {
			bodyClass += " lg:flex lg:h-svh lg:flex-col lg:overflow-hidden"
			containerClass = "w-full px-4"
			mainClass = "flex min-w-0 flex-1 flex-col gap-6 py-10 lg:min-h-0 lg:overflow-y-auto lg:py-4"
		}
	}}
	<!DOCTYPE html>
	<html { app.HTML(ctx)... }>
		<head>
			<app.Head title={title} description={description}/>
		</head>
		<body data-layout={string(mode)} class={ bodyClass } { app.Body()... }>
			{ if mode == LayoutLetter || app.Document(ctx) == app.DocumentLetter {
				// A message: the page and nothing around it, in one narrow column, each part spaced by its own
				// margin. No row, no column and no space between: not every mail program draws those.
				<main data-layout-main data-document={app.DocumentLetter} class="mx-auto w-full max-w-xl p-6">
					{ if heading != "" {
						<h1 id="heading" class="mb-6 text-2xl font-semibold tracking-tight" dir="auto">{ heading }</h1>
					} }
					{ if about != "" {
						<p id="about" class="mb-6 text-muted-foreground">{ about }</p>
					} }
					{ children }
				</main>
			} else if app.Document(ctx) != "" {
				// Asked for as a PDF (app.Document): the page and nothing around it, in one column that fits a
				// sheet of paper.
				<main
					data-layout-main
					data-document={app.Document(ctx)}
					class="mx-auto flex w-full max-w-xl min-w-0 flex-col gap-6 p-6"
				>
					{ if heading != "" {
						<div class="flex flex-col gap-1">
							<h1 id="heading" class="text-2xl font-semibold tracking-tight" dir="auto">{ heading }</h1>
							{ if about != "" {
								<p id="about" class="text-muted-foreground">{ about }</p>
							} }
						</div>
					} }
					{ children }
				</main>
			} else if mode == LayoutDocs {
				<ui.SidebarProvider open={true}>
					<ui.Sidebar open={true} side={layoutSide(ctx)}>
						<ui.SidebarHeader>
							<ui.SidebarMenu>
								<ui.SidebarMenuItem>
									<ui.SidebarMenuButton size="lg" href={intl.URL(ctx, "/")}>
										<span class="truncate font-semibold" translate="no">{ app.Name(ctx) }</span>
									</ui.SidebarMenuButton>
								</ui.SidebarMenuItem>
							</ui.SidebarMenu>
						</ui.SidebarHeader>
						<ui.SidebarContent>
							{ if links != nil {
								// The ways to the app's pages, where the header has no room for them.
								<div data-layout-menu-links class="flex flex-col items-start gap-1 p-2 xl:hidden">{ links }</div>
							} }
							{ if navigation != nil {
								{ navigation }
							} }
						</ui.SidebarContent>
						<ui.SidebarRail/>
					</ui.Sidebar>
					// What is beside the Sidebar may be narrower than what is in it: a wide table scrolls in its place.
					<ui.SidebarInset class="min-w-0">
						<header
							data-layout-header
							class="[[data-bridge-platform]_&]:hidden sticky top-0 z-30 flex h-14 shrink-0 items-center gap-2 border-b bg-background/95 px-4 backdrop-blur supports-backdrop-filter:bg-background/80"
						>
							<ui.SidebarTrigger data-layout-menu/>
							<ui.Separator orientation="vertical" class="me-1 h-4"/>
							<div class="min-w-0 flex-1">
								{ if here != nil {
									{ here }
								} }
							</div>
							{ if links != nil {
								// Beside the Sidebar the header is narrower: the links are in it on a wide window, and at
								// the top of the list of pages below that.
								<div data-layout-links class="hidden items-center gap-1 xl:flex">{ links }</div>
							} }
							<LayoutTools tools={tools}/>
						</header>
						<div class="mx-auto flex w-full max-w-6xl min-w-0 gap-10 px-4 py-8 md:px-8 [[data-bridge-platform]_&]:py-4">
							<main data-layout-main class="min-w-0 flex-1">
								{ if contents != nil {
									// The page's sections where there is no side for them: they come down from the top,
									// and go when one is chosen (gsxui closes a dialog from what is marked so).
									<ui.Sheet>
										<ui.SheetTrigger
											data-layout-contents-button
											class="mb-6 inline-flex h-8 items-center gap-1 rounded-md border px-2.5 text-sm text-muted-foreground hover:bg-accent hover:text-accent-foreground xl:hidden"
										>
											{ locales.ScreensDocsOnThisPage }
											<icon.ChevronDown class="size-4"/>
										</ui.SheetTrigger>
										<ui.SheetContent
											side="top"
											data-layout-contents-sheet
											class="max-h-[80svh] gap-0 overflow-y-auto p-2"
										>
											<ui.SheetTitle class="px-2 pt-2">{ locales.ScreensDocsOnThisPage }</ui.SheetTitle>
											<div data-gsxui-dialog-close>{ contents }</div>
										</ui.SheetContent>
									</ui.Sheet>
								} }
								{ children }
							</main>
							{ if contents != nil {
								// At the other side: a gsxui Sidebar that does not fold, staying in view.
								<ui.Sidebar
									collapsible="none"
									data-layout-contents
									class="sticky top-20 hidden h-auto max-h-[calc(100svh-6rem)] w-56 shrink-0 self-start overflow-y-auto bg-transparent xl:flex"
								>
									<ui.SidebarGroup>
										<ui.SidebarGroupLabel>{ locales.ScreensDocsOnThisPage }</ui.SidebarGroupLabel>
										<ui.SidebarGroupContent>
											{ contents }
										</ui.SidebarGroupContent>
									</ui.SidebarGroup>
								</ui.Sidebar>
							} }
						</div>
						<LayoutFooter footer={footer} class="mt-auto px-4 md:px-8"/>
					</ui.SidebarInset>
				</ui.SidebarProvider>
			} else {
				<header
					data-layout-header
					class="[[data-bridge-platform]_&]:hidden sticky top-0 z-30 shrink-0 border-b bg-background/95 backdrop-blur supports-backdrop-filter:bg-background/80"
				>
					<div class={ "flex h-14 items-center gap-2", containerClass }>
						{ if links != nil {
							// Where the header has no room for the ways to the pages: a drawer, gsxui's Sheet, from a
							// button. It goes when one is chosen.
							<ui.Sheet>
								<ui.SheetTrigger
									data-layout-menu
									aria-label={locales.ScreensMenu}
									title={locales.ScreensMenu}
									class="inline-flex size-8 shrink-0 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-accent-foreground md:hidden"
								>
									<icon.Menu class="size-4"/>
								</ui.SheetTrigger>
								<ui.SheetContent side={layoutSide(ctx)} data-layout-menu-sheet class="w-72 gap-0 p-4">
									<ui.SheetTitle>{ locales.ScreensMenu }</ui.SheetTitle>
									<div data-layout-menu-links data-gsxui-dialog-close class="flex flex-col items-start gap-1 pt-4">
										{ links }
									</div>
								</ui.SheetContent>
							</ui.Sheet>
						} }
						<div class="flex min-w-0 flex-1 items-center">
							<a href={intl.URL(ctx, "/")} class="min-w-0 truncate font-semibold" translate="no">{ app.Name(ctx) }</a>
						</div>
						{ if links != nil {
							<div data-layout-links class="hidden items-center gap-1 md:flex">{ links }</div>
						} }
						<LayoutTools tools={tools}/>
					</div>
				</header>
				<div class={ "flex", containerClass, "lg:min-h-0 lg:flex-1": mode == LayoutWorkspace }>
					<main data-layout-main class={ mainClass, "[[data-bridge-platform]_&]:py-4" }>
						{ if tabs != nil {
							{ tabs }
						} }
						{ if heading != "" {
							// In the app's own phone app its bar is the page's title (charter/native gives it the heading),
							// so the page leaves the heading out there, and keeps the line about it.
							<div class={ "flex flex-col gap-1", "[[data-bridge-platform]_&]:hidden": about == "" }>
								<h1
									id="heading"
									class="text-2xl font-semibold tracking-tight [[data-bridge-platform]_&]:hidden"
									dir="auto"
								>
									{ heading }
								</h1>
								{ if about != "" {
									<p id="about" class="text-muted-foreground">{ about }</p>
								} }
							</div>
						} }
						{ children }
					</main>
				</div>
				{ if mode != LayoutWorkspace {
					<LayoutFooter footer={footer} class={ containerClass }/>
				} }
			} }
		</body>
	</html>
}

// What a letter is made of (LayoutLetter): a page written to be a message puts these together, one under the
// other. Each brings the space under it itself, as a margin, and none lays anything out in a row: a mail program
// is no browser, and what is plain in all of them reads better than what is right in one. They are gsxui's own
// (its Button, its colours), so a letter looks like the app.

// LetterText is a paragraph of a letter.
component LetterText(children gsx.Node, attrs gsx.Attrs) {
	<p class="mb-4 text-base" dir="auto" { attrs... }>{ children }</p>
}

// LetterButton is the one thing a letter asks its reader to do: a link, as gsxui's Button, on a line of its own.
component LetterButton(href string, children gsx.Node) {
	<p class="mb-4">
		<ui.Button href={href}>{ children }</ui.Button>
	</p>
}

// LetterNote is a quieter line of a letter: an address written out, what to do when it was not asked for.
component LetterNote(children gsx.Node, attrs gsx.Attrs) {
	<p class="mb-4 text-sm break-words text-muted-foreground" { attrs... }>{ children }</p>
}

// What every page is made of, said once: a page puts these together and writes none of them out itself.

// Panel is one thing on a page: gsxui's Card, with what it is (a heading of the second level) and a line about
// it, and its parts one under the other. Extra attributes are the card's (an id, for a part that changes by itself).
// In the app's own phone app a panel is a section of the screen, as a phone's own screens have them: its heading
// and its parts on the page, with no card around them, and its lists grouped (Rows). In every style of gsxui a
// card's edge is its ring and its room is --card-spacing, so those are what goes; nothing in it is cut off there,
// a field's focus ring at its side included.
component Panel(title string, about string, children gsx.Node, attrs gsx.Attrs) {
	<ui.Card
		class="[[data-bridge-platform]_&]:gap-3 [[data-bridge-platform]_&]:overflow-visible [[data-bridge-platform]_&]:rounded-none [[data-bridge-platform]_&]:bg-transparent [[data-bridge-platform]_&]:shadow-none [[data-bridge-platform]_&]:ring-0 [[data-bridge-platform]_&]:[--card-spacing:0px]"
		{ attrs... }
	>
		{ if title != "" || about != "" {
			<ui.CardHeader>
				{ if title != "" {
					<ui.CardTitle>
						<h2 dir="auto">{ title }</h2>
					</ui.CardTitle>
				} }
				{ if about != "" {
					<ui.CardDescription>{ about }</ui.CardDescription>
				} }
			</ui.CardHeader>
		} }
		<ui.CardContent class="flex flex-col gap-4">
			{ children }
		</ui.CardContent>
	</ui.Card>
}

// Rows is a list, and Row a line of it: what it is, then what it is now or what is done with it. Extra attributes
// are the element's own (an id, a target). In the app's own phone app a list is one group, as a phone's own lists
// are: its lines in one box, a line between each, each as tall as a finger needs.
component Rows(children gsx.Node, attrs gsx.Attrs) {
	<ul
		class="flex flex-col gap-2 [[data-bridge-platform]_&]:gap-0 [[data-bridge-platform]_&]:rounded-xl [[data-bridge-platform]_&]:border [[data-bridge-platform]_&]:bg-card [[data-bridge-platform]_&]:empty:border-0"
		{ attrs... }
	>
		{ children }
	</ul>
}

component Row(children gsx.Node, attrs gsx.Attrs) {
	<li
		class="flex flex-wrap items-center gap-2 rounded-md border px-3 py-2 text-sm [[data-bridge-platform]_&]:min-h-11 [[data-bridge-platform]_&]:rounded-none [[data-bridge-platform]_&]:border-x-0 [[data-bridge-platform]_&]:border-t-0 [[data-bridge-platform]_&]:px-4 [[data-bridge-platform]_&]:py-3 [[data-bridge-platform]_&]:text-base [[data-bridge-platform]_&]:last:border-b-0"
		{ attrs... }
	>
		{ children }
	</li>
}

// RowLink is a line of a list that leads to a page of its own: what it is, what it is now (value, which may be
// nil), and the way there, the whole line being the link, as a phone's own lists are. In the app's own phone app the
// page it leads to is pushed, and its Back is the app's. Extra attributes are the link's (an id).
component RowLink(href string, value gsx.Node, children gsx.Node, attrs gsx.Attrs) {
	<li
		class="flex rounded-md border text-sm [[data-bridge-platform]_&]:rounded-none [[data-bridge-platform]_&]:border-x-0 [[data-bridge-platform]_&]:border-t-0 [[data-bridge-platform]_&]:text-base [[data-bridge-platform]_&]:last:border-b-0"
	>
		<a
			href={href}
			class="flex min-w-0 flex-1 items-center gap-2 px-3 py-2 hover:bg-muted/50 [[data-bridge-platform]_&]:min-h-11 [[data-bridge-platform]_&]:px-4 [[data-bridge-platform]_&]:py-3"
			{ attrs... }
		>
			<span class="flex min-w-0 flex-1 items-center gap-2" dir="auto">{ children }</span>
			{ if value != nil {
				<span class="truncate text-muted-foreground" dir="auto">{ value }</span>
			} }
			<icon.ChevronRight class="size-4 shrink-0 text-muted-foreground rtl:rotate-180"/>
		</a>
	</li>
}

// None is what a list says when there is nothing in it.
component None(children gsx.Node, attrs gsx.Attrs) {
	<p class="text-sm text-muted-foreground" { attrs... }>
		{ children }
	</p>
}

// Once is something shown this once and never again (a token, an invitation's link): what it is, and itself, to
// copy. Extra attributes are the value's (its id). What is done with it (a share button) is under it.
component Once(label string, value string, children gsx.Node, attrs gsx.Attrs) {
	<div class="flex flex-col items-start gap-2">
		<p class="text-sm font-medium">{ label }</p>
		<code class="rounded-md bg-muted px-2 py-1 font-mono text-sm break-all" translate="no" { attrs... }>{ value }</code>
		{ children }
	</div>
}

// Tab is one of the pages a page is one of, and Tabs the way between them, the one being shown marked.
type Tab struct {
	Href, Name string
	Here       bool
}

component Tabs(tabs []Tab, attrs gsx.Attrs) {
	<nav class="flex flex-wrap gap-1" { attrs... }>
		{ for _, tab := range tabs {
			{ if tab.Here {
				<ui.Button variant="secondary" size="sm" href={tab.Href} aria-current="page">{ tab.Name }</ui.Button>
			} else {
				<ui.Button variant="ghost" size="sm" href={tab.Href}>{ tab.Name }</ui.Button>
			} }
		} }
	</nav>
}

// Failed is the page an error is: a page the app does not have, one someone may not open, something that went
// wrong. It is a page of the app like any other, in the same layout. charter answers with it (app.SetErrorPage).
component Failed(status int, message string) {
	<Layout mode={LayoutPage} title={message} description={message} heading={http.StatusText(status)} about={message}>
		<div>
			<ui.Button variant="outline" size="sm" href={intl.URL(ctx, "/")}>{ app.Name(ctx) }</ui.Button>
		</div>
	</Layout>
}

func init() {
	app.SetErrorPage(func(status int, message string) gsx.Node { return Failed(status, message) })
}

// LayoutTools is what a header ends with: what the page adds of its own, then what the app's header always has.
component LayoutTools(tools gsx.Node) {
	{ if tools != nil {
		{ tools }
	} }
	{ if Around.Tools != nil {
		{ Around.Tools }
	} }
}

// InApp is what a page shows only in the app's own phone app (Hotwire Native: the page's <html> has its
// data-bridge-platform), where the app's own bars take the place of the header and the footer.
component InApp(children gsx.Node) {
	<div data-layout-in-app class="hidden [[data-bridge-platform]_&]:contents">{ children }</div>
}

// LayoutFooter is what is under a page: the app's footer, the same under every one.
component LayoutFooter(footer gsx.Node, class string) {
	{ if footer != nil {
		<footer data-layout-footer class="border-t [[data-bridge-platform]_&]:hidden">
			<div class={ "py-6 text-sm text-muted-foreground", class }>
				{ footer }
			</div>
		</footer>
	} }
}

// layoutSide is the side a drawer comes from and a list of pages is at: where a line starts, in the reader's
// language. gsxui's Sidebar and Sheet take a side of the window, not of the text.
func layoutSide(ctx context.Context) string {
	if intl.Current(ctx).Dir() == "rtl" {
		return "right"
	}
	return "left"
}
