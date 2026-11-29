// Package worker has the scripts of the Worker's glue that Go hands on: what Cloudflare's browser runs in a page
// that is to be a document (paper.js) and a message (letter.js). The rest of this folder is what charter build
// copies beside the Wasm.
package worker

import _ "embed"

// Letter is what a browser runs in a page before its HTML is a message's: letter.js.
//
//go:embed letter.js
var Letter string

// Paper is what a browser runs in a page before it is a document of any kind: paper.js.
//
//go:embed paper.js
var Paper string
