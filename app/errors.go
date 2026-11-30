package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/gsxhq/gsx"
	"github.com/jackielii/structpages"

	"github.com/joeblew999/charter/intl"
)

// How a page or a handler of the tree says something went another way than a page, as structpages has it: it returns
// an error, and never writes the response itself. One handler, failed, answers for all of them.

// Status is an error with the HTTP status the answer should have: a page that is not there, a request that is
// refused. A plain error is a 500, logged, with nothing of it shown.
func Status(status int, message string) error { return statusError{status, message} }

// StatusOf is the status and message of an error made by Status or NotFound: for what answers in another form
// than a page does (an API's problem document).
func StatusOf(err error) (status int, message string, ok bool) {
	var known statusError
	if errors.As(err, &known) {
		return known.status, known.message, true
	}
	return 0, "", false
}

// NotFound is Status(404): what a page's Props returns when what was asked for is not there.
func NotFound(what string) error { return statusError{http.StatusNotFound, what} }

type statusError struct {
	status  int
	message string
}

func (e statusError) Error() string { return e.message }

// Redirect is what a handler returns to send the browser somewhere else: not an error, but it takes the error's way
// out, so nothing has been written. An htmx request gets HX-Location (htmx follows it as a navigation; a 3xx would be
// followed by the request itself, and its answer swapped into the wrong place), any other a 303. Replace has the page
// it goes to take this one's place in history, and in the app's own phone app this screen's: where there is no going
// back (signed out, the page of who was signed in has nothing to show).
type Redirect struct {
	To      string
	Replace bool
}

func (Redirect) Error() string { return "redirect" }

// Auth is who may do what: api.Auth, which is what checks the API's operations too. Allow is nil when the request's
// caller has the scopes; else an error with the status 401 (nobody is signed in) or 403 (someone who may not).
type Auth interface {
	Allow(r *http.Request, needs ...Scope) error
}

// allowed checks what a route needs of its caller before it runs: the scopes its type's Needs method lists, and
// those of every group above it in the tree. A route with no Needs, under none, is everyone's.
func (a *App) allowed(next http.Handler, pn *structpages.PageNode) http.Handler {
	var needs []Scope
	found := false
	for node := pn; node != nil; node = node.Parent {
		if n, ok := node.Value.Interface().(interface{ Needs() []Scope }); ok {
			found = true
			needs = append(needs, n.Needs()...)
		}
	}
	if !found {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.Auth == nil {
			a.failed(w, r, Status(http.StatusInternalServerError, "a page says what it needs of its caller, and the app has no Auth to ask"))
			return
		}
		if err := a.Auth.Allow(r, needs...); err != nil {
			a.failed(w, r, err)
			return
		}
		// What a signed-in reader sees is theirs: no cache keeps it for another.
		w.Header().Set("Cache-Control", "private, no-store")
		next.ServeHTTP(w, r)
	})
}

// failed answers for a page or handler that returned an error. Someone who must sign in first is sent to the
// app's sign-in page, and comes back to where they were going.
func (a *App) failed(w http.ResponseWriter, r *http.Request, err error) {
	var known statusError
	if errors.As(err, &known) && known.status == http.StatusUnauthorized && a.SignIn != nil && a.tree != nil {
		if to, urlErr := structpages.URLFor(r.Context(), a.SignIn); urlErr == nil {
			back := intl.URL(r.Context(), r.URL.RequestURI())
			if r.Method != http.MethodGet {
				back = r.Header.Get("HX-Current-URL") // a form: back to the page it is on
			}
			if back != "" {
				to += "?return=" + url.QueryEscape(intl.SafeReturn(back))
			}
			err = Redirect{To: to}
		}
	}
	failed(w, r, err)
}

// failed answers for a page or handler that returned an error.
func failed(w http.ResponseWriter, r *http.Request, err error) {
	// The reader went away: expected, and no one to answer.
	if errors.Is(err, context.Canceled) || r.Context().Err() != nil {
		w.WriteHeader(499)
		return
	}
	var to Redirect
	if errors.As(err, &to) {
		if r.Header.Get("HX-Request") == "true" {
			location := to.To
			if to.Replace {
				b, _ := json.Marshal(map[string]string{"path": to.To, "replace": "true"})
				location = string(b)
			}
			w.Header().Set("HX-Location", location)
			return
		}
		http.Redirect(w, r, to.To, http.StatusSeeOther)
		return
	}
	var known statusError
	if errors.As(err, &known) {
		say(w, r, known.status, known.message)
		return
	}
	// What went wrong is the app's to know, not the reader's: it is logged, with a reference the reader is given, so
	// that "it said reference 8f3a…" finds this very request (go tool charter run logs --since 1d --find 8f3a…).
	ref := Reference(r)
	logFailure(r, err, ref)
	w.Header().Set("X-Request-Id", ref)
	say(w, r, http.StatusInternalServerError, "Something went wrong. Reference: "+ref)
}

// errorPage is the page an error is, which the app's layout screen gives (pages/screens/layout.gsx): the same
// document every page of the app is in.
var errorPage func(status int, message string) gsx.Node

// SetErrorPage is called by the layout screen as the program starts, and by nothing else.
func SetErrorPage(page func(status int, message string) gsx.Node) { errorPage = page }

// say answers with an error: to a reader who asked for a page, the app's own page for one, in its layout; to
// anything else (a part of a page, a form, a program), its words. A page that cannot be written is its words too.
func say(w http.ResponseWriter, r *http.Request, status int, message string) {
	if errorPage != nil && r.Method == http.MethodGet && wanted(r) != partOfAPage && strings.Contains(r.Header.Get("Accept"), "text/html") {
		var page bytes.Buffer
		if err := errorPage(status, message).Render(r.Context(), &page); err == nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "private, no-store")
			w.WriteHeader(status)
			_, _ = w.Write(page.Bytes())
			return
		}
	}
	http.Error(w, message, status)
}

// Reference is what a request is known by, to quote and to find in the logs: Cloudflare's own id of it (the
// Cf-Ray header), or on a machine that has none, one made here.
func Reference(r *http.Request) string {
	if ray := r.Header.Get("Cf-Ray"); ray != "" {
		return ray
	}
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// logFailure writes one line for a request the app could not answer: JSON, which Workers Logs keeps field by field,
// so a failure is found by its route, its reference or its words. It says what was asked and what went wrong, and
// never what was sent: no body, no query, no header, nobody's name.
func logFailure(r *http.Request, err error, ref string) {
	line, _ := json.Marshal(struct {
		Level     string `json:"level"`
		Message   string `json:"message"`
		Method    string `json:"method"`
		Path      string `json:"path"`
		Route     string `json:"route,omitempty"`
		Status    int    `json:"status"`
		Error     string `json:"error"`
		Reference string `json:"reference"`
	}{"error", "the app could not answer a request", r.Method, r.URL.Path, r.Pattern, http.StatusInternalServerError, err.Error(), ref})
	fmt.Fprintln(failures, string(line))
}

// failures is where a failed request is logged: the Worker's standard error, which Cloudflare keeps.
var failures io.Writer = os.Stderr

// llms is /llms.txt as seo.Site takes it: the app's own LLMs, with the tree's addresses; else the docs'.
func (a *App) llms() func(origin string) string {
	if a.LLMs == nil {
		if a.Docs != nil {
			return a.Docs.llms
		}
		return nil
	}
	return func(origin string) string {
		return a.LLMs(origin, func(page any) string {
			if a.tree == nil {
				return ""
			}
			path, err := a.tree.URLFor(page)
			if err != nil {
				log.Printf("app: llms.txt: %v", err)
			}
			return path
		})
	}
}

// missing has an address that nothing answers be a page of the app for a reader who asked for a page: what is no
// page is the API's to answer, and its "not found" is a document for a program. Anything else it says goes as it is.
func (a *App) missing(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if errorPage == nil || a.tree == nil || r.Method != http.MethodGet || wanted(r) == partOfAPage || !strings.Contains(r.Header.Get("Accept"), "text/html") {
			next.ServeHTTP(w, r)
			return
		}
		// The page is written with the tree's own addresses in it (the header's links).
		next.ServeHTTP(&notFound{ResponseWriter: w, asked: r.WithContext(a.tree.PageContext(r.Context()))}, r)
	})
}

type notFound struct {
	http.ResponseWriter
	asked *http.Request
	said  bool
}

func (n *notFound) WriteHeader(status int) {
	if status != http.StatusNotFound {
		n.ResponseWriter.WriteHeader(status)
		return
	}
	n.said = true
	say(n.ResponseWriter, n.asked, http.StatusNotFound, "There is no page at this address.")
}

func (n *notFound) Write(b []byte) (int, error) {
	if n.said {
		return len(b), nil
	}
	return n.ResponseWriter.Write(b)
}
