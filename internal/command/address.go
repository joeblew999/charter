package command

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/joeblew999/charter/internal/project"
)

// An app's address. A new app is at <name>.<account>.workers.dev, which Cloudflare gives it for nothing and which
// is enough to build with. An app people sign in to belongs on a domain of its own, said once, in wrangler.jsonc,
// as wrangler has it:
//
//	"routes": [{ "pattern": "notes.example.com", "custom_domain": true }]
//
// From that one line charter deploy does the rest: Cloudflare makes the DNS record and the certificate (that is
// wrangler's custom domain), charter.toml's url becomes that address, so the specs, the tests and every command
// with --deployed ask it, and, when the Worker has a send_email binding, Cloudflare is asked to send mail for
// that host (Email Sending), so the app writes to its people from sign-in@notes.example.com.
//
// Why it matters before anyone signs up: a passkey belongs to the host name it was made under. People who made
// theirs at workers.dev cannot use them at the domain the app moves to later; they get back in by a device link
// (charter run people:device) or by the address they gave. And under workers.dev an app has no address to send
// mail from, so nobody can be sent a way back in.

// ownAddress is the app's own domain as wrangler.jsonc has it (the first custom domain among its routes, the
// environment's own where it has them), "" for an app at workers.dev.
func ownAddress(p *project.Project, env string) string {
	c, err := declaredConfig(p)
	if err != nil {
		return ""
	}
	routes, _ := c["routes"].([]any)
	if envs, _ := c["env"].(map[string]any); envs != nil && env != "" {
		if own, _ := envs[env].(map[string]any); own != nil && own["routes"] != nil {
			routes, _ = own["routes"].([]any)
		}
	}
	for _, route := range routes {
		route, _ := route.(map[string]any)
		pattern, _ := route["pattern"].(string)
		if custom, _ := route["custom_domain"].(bool); custom && pattern != "" && !strings.ContainsAny(pattern, "/*") {
			return pattern
		}
	}
	return ""
}

// sendsMail reports whether the Worker has a send_email binding.
func sendsMail(p *project.Project) bool {
	c, err := declaredConfig(p)
	if err != nil {
		return false
	}
	bindings, _ := c["send_email"].([]any)
	return len(bindings) > 0
}

// signsIn reports whether the app has the sign-in screen.
func signsIn(p *project.Project) bool {
	_, err := os.Stat(filepath.Join(p.Root, "pages", "screens", "sign-in.gsx"))
	return err == nil
}

// addressed sees to what follows from the app's address, as it is deployed: charter.toml's url is the app's own
// domain when it has one, Cloudflare sends mail for it when the Worker sends any, and an app people sign in to
// that has no domain yet is told what that costs. It never stops a deploy.
func addressed(p *project.Project, env string) {
	host := ownAddress(p, env)
	if host == "" {
		if env == "" && signsIn(p) {
			say("· people sign in to this app at an address under workers.dev. A passkey belongs to the address it was made at, so they cannot bring theirs to a domain the app moves to later, and from workers.dev nobody can be sent a way back in. Before real people sign up, give it a domain of the account, in wrangler.jsonc:\n  \"routes\": [{ \"pattern\": \"%s.example.com\", \"custom_domain\": true }]", p.Worker.Name)
		}
		return
	}
	if address := "https://" + host; env == "" && p.URL != address {
		was := p.URL
		check(project.SetTopURL(p.Root, address))
		p.URL = address
		say("charter.toml: url = %q, the app's own domain (wrangler.jsonc's routes)", address)
		// The specs name the server the Worker is at, and are built into it: they are written again before it is.
		if exists(filepath.Join(p.Root, "fern", "openapi.json")) {
			check(spec(p, false))
		}
		if signsIn(p) && was != "" && !strings.Contains(was, ".example.workers.dev") {
			say("· whoever signed up at %s has a passkey for that address, which does not sign in here. Each gets back in by a link: go tool charter run people:device <name> --deployed", was)
		}
	}
	if !sendsMail(p) {
		return
	}
	if listed, err := cloudflareOutput(p, "email", "sending", "list"); err == nil && strings.Contains(listed, " "+host+" ") {
		return
	}
	if err := cloudflareQuietly(p, "email", "sending", "enable", host); err != nil {
		say("✗ Cloudflare does not send mail for %s yet, so the app cannot write to its people from sign-in@%s (a way back in, a confirmation): %s\n  go tool charter run mail:enable %s", host, host, firstLine(err.Error()), host)
		return
	}
	say("✓ Cloudflare sends mail for %s: the app writes to its people from sign-in@%s", host, host)
}

// localConfig is the Worker's configuration for this machine: wrangler.jsonc without the app's address.
const localConfig = "wrangler.local.built.json"

// onThisMachine is what wrangler dev is given to run the Worker here: its configuration without its routes. With a
// domain among them wrangler has the Worker see every request as that domain's, whatever address the developer's
// browser is at: a passkey would be asked for a name the browser is not at, the mail would be written from the
// deployed app's address, and a seed, which runs for this machine alone, would be refused. Without them the
// Worker is where it is asked: localhost, at the dev loop's port or the tests'.
func onThisMachine(p *project.Project) []string {
	c, err := declaredConfig(p)
	check(err)
	delete(c, "routes")
	delete(c, "route")
	check(writeConfig(p, localConfig, c))
	return []string{"--config", localConfig}
}

// here tells wrangler dev that a Worker run from another configuration (one with a binding that is the deployed
// one: test.go) is at localhost too.
func here(port string) []string {
	return []string{"--local-upstream", "localhost:" + port, "--upstream-protocol", "http"}
}
