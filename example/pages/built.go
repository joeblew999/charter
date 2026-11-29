package pages

import (
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/jackielii/structpages"

	charter "github.com/joeblew999/charter/api"
	"github.com/joeblew999/charter/app"
	"github.com/joeblew999/charter/example/api"
	"github.com/joeblew999/charter/example/built"
	"github.com/joeblew999/charter/example/db"
	"github.com/joeblew999/charter/example/env"
	"github.com/joeblew999/charter/example/locales"
	"github.com/joeblew999/charter/intl"
)

// Built is the pages that show what the app is built with (package built): an overview that asks nothing of any
// binding, and a page for each job, which uses what it shows when it is opened and not before. What changes
// something needs someone who may write, as writing a note does; reading is anyone's.
type Built struct {
	index BuiltIndex `route:"GET /{$} Built"`

	attachments AttachmentsPage `route:"GET /attachments Attachments"`
	attach      AttachFile      `route:"POST /attachments AttachFile"`
	file        AttachedFile    `route:"GET /attachments/{file} AttachedFile"`
	detach      DetachFile      `route:"POST /attachments/{file}/remove DetachFile"`

	activity ActivityPage `route:"GET /activity Activity"`

	notice    NoticePage `route:"GET /notice Notice"`
	setNotice NoticeSet  `route:"POST /notice NoticeSet"`

	mail     MailPage `route:"GET /mail Mail"`
	sendMail MailSend `route:"POST /mail MailSend"`

	documents DocumentsPage `route:"GET /documents Documents"`
	asPDF     PagePDF       `route:"GET /documents/pdf PagePDF"`
	asLetter  PageSend      `route:"POST /documents/send PageSend"`

	limits   LimitsPage `route:"GET /limits Limits"`
	useLimit LimitUse   `route:"POST /limits LimitUse"`

	outside OutsidePage   `route:"GET /outside Outside"`
	fetch   OutsideFetch  `route:"POST /outside/fetch OutsideFetch"`
	socket  OutsideSocket `route:"POST /outside/socket OutsideSocket"`
}

// BuiltIndex is the overview: the pages, and what Cloudflare says of the reader's own request. It asks no binding,
// so it is as fast as a page gets.
type BuiltIndex struct{}

func (BuiltIndex) Props(r *http.Request) (built.Facts, error) { return built.FactsOf(r), nil }

// AttachmentsPage is the files attached to notes (R2).
type AttachmentsPage struct{}

// AttachmentsView is what it shows: the files, the reader, and the reader's own notes, which a file may go with.
type AttachmentsView struct {
	Files  []built.Attachment
	Caller charter.Caller
	Notes  []db.NotesRow
}

func (AttachmentsPage) Props(r *http.Request, caller charter.Caller) (AttachmentsView, error) {
	files, err := built.Attachments(r.Context())
	if err != nil {
		return AttachmentsView{}, err
	}
	notes, err := built.NotesBy(r.Context(), caller)
	return AttachmentsView{Files: files, Caller: caller, Notes: notes}, err
}

// AttachFile is the form's target: it keeps the file and goes back to the page.
type AttachFile struct{}

func (AttachFile) Needs() []charter.Scope { return []charter.Scope{api.Write} }

func (AttachFile) ServeHTTP(w http.ResponseWriter, r *http.Request, caller charter.Caller) error {
	r.Body = http.MaxBytesReader(w, r.Body, built.MaxFile+64<<10)
	file, header, err := r.FormFile("file")
	if err != nil {
		return app.Status(http.StatusRequestEntityTooLarge, "a file of up to 1 MB")
	}
	defer file.Close()
	content, err := io.ReadAll(file)
	if err != nil {
		return err
	}
	note, _ := strconv.ParseInt(r.FormValue("note"), 10, 64)
	kind := header.Header.Get("Content-Type")
	if kind == "" {
		kind = "application/octet-stream"
	}
	if _, err := built.Attach(r.Context(), caller, header.Filename, kind, note, content); err != nil {
		return err
	}
	back, err := structpages.URLFor(r.Context(), AttachmentsPage{})
	if err != nil {
		return err
	}
	return app.Redirect{To: back}
}

// AttachedFile is a file itself, from the bucket: bytes, not a page.
type AttachedFile struct{}

func (AttachedFile) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("file"), 10, 64)
	about, file, err := built.File(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	// As a download, with no type a browser would run: the file is whatever someone attached.
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename="+strconv.Quote(about.Name))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	io.Copy(w, file)
}

// DetachFile is a file's remove button: it answers with nothing, which is what the row becomes.
type DetachFile struct{}

func (DetachFile) Needs() []charter.Scope { return []charter.Scope{api.Write} }

func (DetachFile) ServeHTTP(w http.ResponseWriter, r *http.Request, caller charter.Caller) error {
	id, err := strconv.ParseInt(r.PathValue("file"), 10, 64)
	if err != nil {
		return app.NotFound("no such file")
	}
	return built.Detach(r.Context(), caller, id)
}

// ActivityPage is what happened (Queues, a Cron Trigger, D1), followed live (a Durable Object).
type ActivityPage struct{}

// Props is the latest of what happened: for the page, and for its rows alone when their stream says there is more
// (the target is ActivityPage's Rows).
func (ActivityPage) Props(r *http.Request) ([]built.Activity, error) {
	latest, _, err := built.Recent(r.Context(), 30)
	return latest, err
}

// NoticePage is the line for everyone (KV), and the form that sets it.
type NoticePage struct{}

// NoticeView is the notice, and whether the reader may set it.
type NoticeView struct {
	Notice built.Notice
	MaySet bool
}

func (NoticePage) Props(r *http.Request, caller charter.Caller) (NoticeView, error) {
	notice, err := built.NoticeNow(r.Context())
	return NoticeView{notice, caller.May(NoticeSet{}.Needs()...)}, err
}

// NoticeSet shows a line to everyone, and goes back to the page.
type NoticeSet struct{}

// Needs is whoever may moderate: what everyone sees is theirs to say.
func (NoticeSet) Needs() []charter.Scope { return []charter.Scope{api.Moderate} }

func (NoticeSet) ServeHTTP(w http.ResponseWriter, r *http.Request) error {
	if _, err := built.SetNotice(r.Context(), r.PostFormValue("notice")); err != nil {
		return err
	}
	back, err := structpages.URLFor(r.Context(), NoticePage{})
	if err != nil {
		return err
	}
	return app.Redirect{To: back}
}

// DocumentsPage is the app's own pages as documents: each as a PDF, and as a message sent to its reader. Cloudflare's
// browser draws the page itself (charter's Auth, with the app's browser binding), as whoever asks, in the language
// of the address: no page is written a second time for paper or for mail.
type DocumentsPage struct{}

// DocumentsView is the pages offered, who it is for, and the address a page is sent to ("" when they gave none, or
// the app sends no mail here).
type DocumentsView struct {
	SignedIn bool
	Email    string
	Sent     bool
	Pages    []DocumentOf
}

// DocumentOf is one page offered as a document: what it is called, its path, and where its PDF is.
type DocumentOf struct{ Title, Path, PDF string }

func (DocumentsPage) Props(r *http.Request, caller charter.Caller, auth *charter.Auth) (DocumentsView, error) {
	ctx := r.Context()
	v := DocumentsView{SignedIn: caller.SignedIn(), Sent: r.URL.Query().Get("sent") != ""}
	pdf, err := structpages.URLFor(ctx, PagePDF{})
	if err != nil {
		return v, err
	}
	for _, page := range []struct {
		of    any
		title string
	}{{Home{}, intl.Text(ctx, locales.SiteTitle)}, {BuiltIndex{}, intl.Text(ctx, locales.BuiltTitle)}, {DocumentsPage{}, intl.Text(ctx, locales.BuiltDocumentsTitle)}} {
		path, err := structpages.URLFor(ctx, page.of)
		if err != nil {
			return v, err
		}
		v.Pages = append(v.Pages, DocumentOf{Title: page.title, Path: path, PDF: pdf + "?" + url.Values{"page": {path}}.Encode()})
	}
	if auth.Mails(r) && caller.Scheme == charter.SessionScheme {
		v.Email, _ = auth.Email(r)
	}
	return v, nil
}

// PagePDF is a page of the app as a PDF, for whoever is signed in: drawn as them.
type PagePDF struct{}

// Needs is someone signed in: a browser is started for each, which is not for anyone passing by.
func (PagePDF) Needs() []charter.Scope { return nil }

func (PagePDF) ServeHTTP(w http.ResponseWriter, r *http.Request, auth *charter.Auth) error {
	w.Header().Set("Content-Disposition", `inline; filename="page.pdf"`)
	return auth.PDF(w, r, r.URL.Query().Get("page"))
}

// PageSend sends a page of the app to whoever is signed in, at the address they gave on their account page: the
// page as the message shows it, and its address as the message's words.
type PageSend struct{}

func (PageSend) Needs() []charter.Scope { return nil }

func (PageSend) ServeHTTP(w http.ResponseWriter, r *http.Request, auth *charter.Auth) error {
	to, err := auth.Email(r)
	if err != nil {
		return err
	}
	if to == "" {
		return app.Status(http.StatusUnprocessableEntity, "give an address on your account page first: a page is sent there")
	}
	page, title := r.PostFormValue("page"), r.PostFormValue("title")
	// As what the message shows, or as a PDF that goes with it: either is a job on the app's queue.
	if r.PostFormValue("as") == "pdf" {
		err = auth.SendPDF(w, r, to, title, charter.Origin(r)+page, page, title)
	} else {
		err = auth.Send(w, r, to, title, charter.Origin(r)+page, page)
	}
	if err != nil {
		return err
	}
	back, err := structpages.URLFor(r.Context(), DocumentsPage{})
	if err != nil {
		return err
	}
	return app.Redirect{To: back + "?sent=1"}
}

// MailPage is the last message sent and the last received (email).
type MailPage struct{}

// MailView is those, and whether the reader may send one.
type MailView struct {
	Mail    built.Mail
	MaySend bool
}

func (MailPage) Props(r *http.Request, caller charter.Caller) (MailView, error) {
	mail, err := built.MailNow(r.Context())
	return MailView{mail, caller.May(MailSend{}.Needs()...)}, err
}

// MailSend sends one, and goes back to the page.
type MailSend struct{}

func (MailSend) Needs() []charter.Scope { return []charter.Scope{api.Write} }

func (MailSend) ServeHTTP(w http.ResponseWriter, r *http.Request) error {
	if err := built.SendMail(r.Context()); err != nil {
		return err
	}
	back, err := structpages.URLFor(r.Context(), MailPage{})
	if err != nil {
		return err
	}
	return app.Redirect{To: back}
}

// LimitsPage is the write limit, and an answer kept in the cache.
type LimitsPage struct{}

func (LimitsPage) Props(r *http.Request) (built.Report, built.Limit, error) {
	report, err := built.ReportNow(r)
	return report, built.Limit{Calls: env.WRITE_LIMIT.Calls(), Seconds: env.WRITE_LIMIT.Seconds()}, err
}

// LimitUse makes one call against the limit, as the reader, and answers with whether it was within it.
type LimitUse struct{}

func (LimitUse) ServeHTTP(w http.ResponseWriter, r *http.Request, caller charter.Caller) error {
	key := caller.Subject
	if key == "" {
		key = r.Header.Get("CF-Connecting-IP")
	}
	limit, err := built.UseLimit("page:" + key)
	if err != nil {
		return err
	}
	return structpages.RenderComponent(LimitsPage{}.Limit(limit))
}

// OutsidePage is the two requests the Worker makes to another site, each when its button is pressed.
type OutsidePage struct{}

// OutsideFetch and OutsideSocket make them, and answer with what the other site said.
type (
	OutsideFetch  struct{}
	OutsideSocket struct{}
)

func (OutsideFetch) ServeHTTP(w http.ResponseWriter, r *http.Request) error {
	return structpages.RenderComponent(OutsidePage{}.Said(built.Fetch(r.Context())))
}

func (OutsideSocket) ServeHTTP(w http.ResponseWriter, r *http.Request) error {
	return structpages.RenderComponent(OutsidePage{}.Said(built.Socket(r.Context())))
}
