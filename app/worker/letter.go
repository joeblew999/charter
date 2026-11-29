// Package worker has the one script of the Worker's glue that Go hands on: what Cloudflare's browser runs in a page
// that is to be a message (letter.js). The rest of this folder is what charter build copies beside the Wasm.
package worker

import _ "embed"

// Letter is what a browser runs in a page before its HTML is a message's: letter.js.
//
//go:embed letter.js
var Letter string
