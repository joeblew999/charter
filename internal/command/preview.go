package command

import "slices"

// Preview runs charter preview: the Worker as Cloudflare runs it, on wrangler dev, with the local D1's migrations
// applied first. More arguments are wrangler dev's.
func Preview(args []string) {
	p := load()
	check(migrate(p, nil, "--local"))
	bin, err := npm(p, "wrangler")
	check(err)
	// At localhost, as charter dev is (address.go), unless it was given another configuration.
	if !slices.Contains(args, "--config") {
		args = append(onThisMachine(p), args...)
	}
	check(passthrough(p, bin, append([]string{"dev"}, args...)...))
}
