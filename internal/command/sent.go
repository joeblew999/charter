package command

import (
	"encoding/base64"
	"errors"
	"mime"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"github.com/joeblew999/charter/internal/project"
)

// What the app sent, on this machine. Under charter dev and charter test nothing is sent: wrangler keeps each
// message as a file under the app's .wrangler, for as long as it runs. So what a message says and how it looks is
// seen here, with no deploy and no mailbox: its words in the terminal, and its page, when it has one, as a file a
// browser opens (.charter/sent, where it stays after wrangler has gone).
//
//	charter run mail:sent              the newest message the local Worker sent: its words, and its page opened
//	charter run mail:sent ada@x.org    the newest one to that address
//	charter run mail:sent --all        every message there is, newest first, one line each

// sentMail is one message wrangler kept.
type sentMail struct {
	source                  string
	at                      int64
	from, to, subject, text string
	page                    string
	// A file that went with it (a PDF), and its name.
	fileName string
	file     []byte
}

func mailSent(p *project.Project, args []string) {
	all, to := false, ""
	for _, arg := range args {
		switch {
		case arg == "--all":
			all = true
		case strings.Contains(arg, "@") && to == "":
			to = arg
		default:
			check(errors.New("usage: charter run mail:sent [address] [--all]   (what the Worker on this machine sent: under charter dev, nothing leaves it)"))
		}
	}
	files, _ := filepath.Glob(filepath.Join(p.Root, ".wrangler", "tmp", "email", "*", "email", "*.eml"))
	var sent []sentMail
	for _, file := range files {
		if m, ok := readSent(file); ok && (to == "" || strings.EqualFold(m.to, to)) {
			sent = append(sent, m)
		}
	}
	sort.Slice(sent, func(i, j int) bool { return sent[i].at > sent[j].at })
	if len(sent) == 0 {
		say("the Worker on this machine has sent nothing%s. wrangler keeps what is sent while it runs: go tool charter dev, do what sends a message, then this again.", map[bool]string{true: " to " + to}[to != ""])
		return
	}
	if all {
		for _, m := range sent {
			say("%-32s %s%s%s", m.to, m.subject, map[bool]string{true: "   (with a page)"}[m.page != ""], map[bool]string{true: "   (with " + m.fileName + ")"}[len(m.file) > 0])
		}
		return
	}
	m := sent[0]
	say("From:    %s\nTo:      %s\nSubject: %s\n\n%s", m.from, m.to, m.subject, strings.TrimSpace(m.text))
	dir := filepath.Join(p.Root, ".charter", "sent")
	check(os.MkdirAll(dir, 0o755))
	show := func(file string) {
		// Shown, where there is something to show it with: a look is the point.
		if opener := map[string]string{"darwin": "open", "linux": "xdg-open"}[runtime.GOOS]; opener != "" && os.Getenv("CI") == "" {
			exec.Command(opener, file).Start()
		}
	}
	if len(m.file) > 0 {
		file := filepath.Join(dir, strings.TrimSuffix(filepath.Base(m.source), ".eml")+"-"+filepath.Base(m.fileName))
		check(os.WriteFile(file, m.file, 0o644))
		say("\nWith it, %s (%d bytes):\n  %s", m.fileName, len(m.file), file)
		show(file)
	}
	if m.page == "" {
		if len(m.file) == 0 {
			say("\n(its words alone: no page was drawn for it)")
		}
		return
	}
	page := filepath.Join(dir, strings.TrimSuffix(filepath.Base(m.source), ".eml")+".html")
	check(os.WriteFile(page, []byte(m.page), 0o644))
	say("\nIts page, as a mail program is given it (%d bytes, no stylesheet, no script):\n  %s", len(m.page), page)
	show(page)
}

var mailBoundary = regexp.MustCompile(`boundary="([^"]+)"`)

// readSent reads one message as RFC 5322 has it: what charter's own letter writes (api's recovery.go), and any
// plain message of an app's.
func readSent(file string) (sentMail, bool) {
	info, err := os.Stat(file)
	b, readErr := os.ReadFile(file)
	if err != nil || readErr != nil {
		return sentMail{}, false
	}
	raw := strings.ReplaceAll(string(b), "\r\n", "\n")
	head, body, _ := strings.Cut(raw, "\n\n")
	m := sentMail{source: file, at: info.ModTime().UnixNano()}
	word := new(mime.WordDecoder)
	for _, line := range strings.Split(head, "\n") {
		name, value, _ := strings.Cut(line, ": ")
		if decoded, err := word.DecodeHeader(value); err == nil {
			value = decoded
		}
		switch strings.ToLower(name) {
		case "from":
			m.from = value
		case "to":
			m.to = strings.Trim(value, "<>")
		case "subject":
			m.subject = value
		}
	}
	part := func(head, body string) string {
		if !strings.Contains(strings.ToLower(head), "base64") {
			return body
		}
		out, _ := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(body), ""))
		return string(out)
	}
	boundary := mailBoundary.FindStringSubmatch(head)
	if boundary == nil {
		m.text = part(head, body)
		return m, true
	}
	for _, each := range strings.Split(body, "--"+boundary[1]) {
		h, b, ok := strings.Cut(strings.TrimSpace(each), "\n\n")
		switch {
		case !ok:
		case strings.Contains(h, "application/pdf"):
			if name := regexp.MustCompile(`filename="([^"]+)"`).FindStringSubmatch(h); name != nil {
				m.fileName = name[1]
			}
			m.file, _ = base64.StdEncoding.DecodeString(strings.Join(strings.Fields(b), ""))
		case strings.Contains(h, "text/html"):
			m.page = part(h, b)
		case strings.Contains(h, "text/plain"):
			m.text = part(h, b)
		}
	}
	return m, true
}
