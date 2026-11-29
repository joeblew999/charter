package command

import "slices"

// Preview runs charter preview: the Worker as Cloudflare runs it, on wrangler dev, with the local D1's migrations
// applied first. More arguments are wrangler dev's.
func Preview(args []string) {
	p := load()
	check(migrate(p, nil, "--local"))
	bin, err := npm(p, "wrangler")
	check(err)
	// At localhost, as charter dev is (address.go), unless it was told where.
	if !slices.Contains(args, "--port") && !slices.Contains(args, "--local-upstream") {
		args = append(here("8787"), args...)
	}
	check(passthrough(p, bin, append([]string{"dev"}, args...)...))
}
