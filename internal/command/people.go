package command

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/joeblew999/charter/api"
	"github.com/joeblew999/charter/app"
	"github.com/joeblew999/charter/internal/project"
	"github.com/joeblew999/charter/internal/run"
)

// The app's own people (the sign-in screen, api.People), from the command line: who there is, and an invitation
// that makes whoever takes it up what it says. That is how an app gets its first admin, on a developer's machine
// and deployed: nobody is an admin until someone is invited to be. After that, an admin says who is what on the
// people page.
//
//	charter run people                          who signed up, and what each is
//	charter run people:invite admin             a link: whoever signs up through it, once, within the hour, is an admin
//	charter run people:invite admin --deployed  the same on the deployed Worker
//	charter run people:device Ada               a link: the device that opens it, once, within the hour, makes a passkey
//	                                            for Ada's account and is signed in. For someone with no device left

// asked runs one statement on the app's database, the local one or with --remote the deployed one, and reads its
// rows into into (nil: none are wanted).
func asked(p *project.Project, binding, flag, sql string, into any) error {
	if flag == "--remote" {
		return remote(p, binding, sql, into)
	}
	bin, err := npm(p, "wrangler")
	if err != nil {
		return err
	}
	out, err := run.Output(p.Root, map[string]string{"WRANGLER_SEND_METRICS": "false", "CI": "1"}, bin, "d1", "execute", binding, "--local", "--json", "--command", sql)
	if err != nil {
		return fmt.Errorf("%w\n%s", err, strings.TrimSpace(out))
	}
	return results(out, into)
}

func people(p *project.Project, args []string) {
	binding, flag := where(p, &args)
	if len(args) > 0 {
		check(errors.New("usage: charter run people [--deployed]"))
	}
	var everyone []struct{ Name, Role, Created_at string }
	check(asked(p, binding, flag, "SELECT name, role, created_at FROM users ORDER BY created_at, id", &everyone))
	if len(everyone) == 0 {
		say("nobody has signed up. The first admin: go tool charter run people:invite admin%s", map[bool]string{true: " --deployed"}[flag == "--remote"])
		return
	}
	for _, person := range everyone {
		say("%-12s %-24s since %s", person.Role, person.Name, person.Created_at)
	}
}

var roleName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,39}$`)

func peopleInvite(p *project.Project, args []string) {
	binding, flag := where(p, &args)
	if len(args) != 1 || !roleName.MatchString(args[0]) {
		check(errors.New("usage: charter run people:invite <role> [--deployed]   (a role of the app's api.People: admin)"))
	}
	role := args[0]
	base, code := linkAt(p, flag), linkCode()
	// Kept as the app keeps one (api.Auth's Invite): by the hash of its code, for an hour.
	check(asked(p, binding, flag, fmt.Sprintf("INSERT INTO ceremonies (id, data, expires_at) VALUES ('%s', '%s', datetime('now', '+%d minutes'))",
		api.InviteID(code), role, int(api.InviteLasts.Minutes())), nil))
	say("An invitation to be %s on %s. It works once, within the hour: open it, give a name, and the device makes the passkey.", role, base)
	say("(A role the app does not have is refused there.)\n")
	say("%s%s?code=%s", base, app.InvitePath, code)
}

// linkAt is where a link is opened: the deployed Worker's address, or the one charter dev is serving.
func linkAt(p *project.Project, flag string) string {
	if flag == "--remote" {
		base := strings.TrimRight(p.URL, "/")
		if base == "" {
			check(errors.New(`charter.toml has no url, where the Worker is deployed: url = "https://…"`))
		}
		return base
	}
	state, running := devState(p)
	if !running {
		check(errors.New("charter dev is not running here, and a link is opened on its sign-in page: go tool charter dev, then this again"))
	}
	return strings.TrimRight(state.URL, "/")
}

// linkCode is a code nobody can guess, as the app makes one.
func linkCode() string {
	b := make([]byte, 24)
	_, err := rand.Read(b)
	check(err)
	return "ch_" + hex.EncodeToString(b)
}

// peopleDevice makes a device link for one person, by the name they gave: the way back in for someone who has no
// device left to sign in with, an only admin too. Whoever opens the link is signed in as them.
func peopleDevice(p *project.Project, args []string) {
	binding, flag := where(p, &args)
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		check(errors.New("usage: charter run people:device <name> [--deployed]   (a person's name, as charter run people lists it)"))
	}
	name := args[0]
	var found []struct{ ID string }
	check(asked(p, binding, flag, fmt.Sprintf("SELECT id FROM users WHERE name = '%s'", strings.ReplaceAll(name, "'", "''")), &found))
	switch {
	case len(found) == 0:
		check(fmt.Errorf("nobody here is called %q: go tool charter run people", name))
	case len(found) > 1:
		check(fmt.Errorf("%d people here are called %q, and a link is one person's: have an admin make it on the people page, on that person's row", len(found), name))
	}
	base, code := linkAt(p, flag), linkCode()
	// Kept as the app keeps one (api.Auth's DeviceFor): by the hash of its code, for an hour.
	check(asked(p, binding, flag, fmt.Sprintf("INSERT INTO ceremonies (id, data, expires_at) VALUES ('%s', '%s', datetime('now', '+%d minutes'))",
		api.DeviceID(code), found[0].ID, int(api.InviteLasts.Minutes())), nil))
	say("A link for %s on %s. It works once, within the hour: the device that opens it makes a passkey for their account and is signed in.", name, base)
	say("(Whoever opens it is %s there: hand it to them and no one else.)\n", name)
	say("%s%s?code=%s", base, app.InvitePath, code)
}
