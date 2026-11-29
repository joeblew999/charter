package command

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/joeblew999/charter/internal/project"
)

// An app's own domain is the custom domain among wrangler.jsonc's routes, an environment's where it has its own;
// a route that is a pattern of a zone is no address of the app's.
func TestTheAppsOwnDomainIsItsCustomDomain(t *testing.T) {
	root := t.TempDir()
	write := func(config string) *project.Project {
		if err := os.WriteFile(filepath.Join(root, project.Wrangler), []byte(config), 0o644); err != nil {
			t.Fatal(err)
		}
		return &project.Project{Root: root}
	}
	p := write(`{
		// The app's address.
		"name": "notes",
		"routes": [{ "pattern": "example.com/api/*", "zone_name": "example.com" }, { "pattern": "notes.example.com", "custom_domain": true }],
		"send_email": [{ "name": "MAIL" }],
		"env": { "staging": { "routes": [{ "pattern": "staging.example.com", "custom_domain": true }] }, "preview": {} }
	}`)
	for env, want := range map[string]string{"": "notes.example.com", "staging": "staging.example.com", "preview": "notes.example.com"} {
		if got := ownAddress(p, env); got != want {
			t.Errorf("the address of %q is %q, want %q", env, got, want)
		}
	}
	if !sendsMail(p) {
		t.Error("a Worker with a send_email binding is said to send no mail")
	}
	p = write(`{ "name": "notes" }`)
	if got := ownAddress(p, ""); got != "" || sendsMail(p) {
		t.Errorf("an app at workers.dev has the address %q", got)
	}
}
