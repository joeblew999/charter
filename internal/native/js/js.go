// Package js is the JavaScript that lets the app's own phone apps (Hotwire Native around the same pages) drive them,
// which charter build writes into an app's .charter/native/native.mjs, imported by web/main.js as charter/native (it
// does nothing in a browser):
//
//	native.mjs   htmx's boost as Hotwire Native's window.Turbo: the app decides every visit, htmx fetches and swaps it
package js

import "embed"

//go:embed *.mjs
var FS embed.FS
