package main

import (
	"flag"
	"fmt"
	"maps"
	"slices"

	"photospots/internal/model"
)

// options holds every command's flags; each command reads the ones it uses.
type options struct {
	region model.Region
	addr   string // serve
	fresh  bool   // ingest-commons
	since  string // ingest-flickr
	names  bool   // cluster
}

// parseOptions parses cmd's flags and looks up the region. Bad flags print
// help and exit; an unknown region is an error.
func parseOptions(cmd string, args []string) (options, error) {
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	regionName := fs.String("region", "singapore", "region to work on")
	addr := fs.String("addr", ":8080", "listen address (serve)")
	fresh := fs.Bool("fresh", false, "Commons: ignore saved progress and re-import everything")
	names := fs.Bool("names", true, "cluster: name spots with Claude Haiku (needs ANTHROPIC_API_KEY); false keeps names from photo titles")
	since := fs.String("since", "", "Flickr: only photos uploaded after this date (default: resume from last run, else 2004-01-01)")
	_ = fs.Parse(args) // ExitOnError: bad flags exit here, Parse never returns an error

	region, ok := model.Regions[*regionName]
	if !ok {
		return options{}, fmt.Errorf("unknown region %q (known: %v)", *regionName, regionNames())
	}
	return options{region: region, addr: *addr, fresh: *fresh, since: *since, names: *names}, nil
}

// regionNames lists the known regions, sorted, for error messages.
func regionNames() []string {
	return slices.Sorted(maps.Keys(model.Regions))
}
