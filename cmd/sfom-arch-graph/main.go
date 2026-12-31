// Command sfom-arch-graph launches the Who's On First viewer with SFO Museum
// policies for placetypes, index entries and supplementary parent traversal.
//
// Clicking any node in the SVG re-centers the graph on that record so you can
// walk parent/child containment and supersedes/superseded_by chains using
// standard browser navigation (including Back and Forward).
//
// Example:
//
//	go run cmd/sfom-arch-graph/main.go \
//	    work/sfomuseum-data-architecture \
//	    work/sfomuseum-data-exhibition \
//	    work/sfomuseum-data-publicart \
//	    work/sfomuseum-data-wayfinding
package main

import (
	"context"
	"flag"
	"log"
	"os"

	app_graph "github.com/whosonfirst/go-whosonfirst/v5/app/graph"
	graph_app "github.com/whosonfirst/go-whosonfirst/v5/graph/app"
)

func main() {

	opts := museumOptions()
	fs := app_graph.FlagSetWithOptions(opts.Application.Title, opts)
	err := opts.ParseFlags(fs, os.Args[1:])

	if err == flag.ErrHelp {
		return
	}
	if err != nil {
		log.Print(err)
		os.Exit(2)
	}

	err = app_graph.RunWithOptions(context.Background(), opts)

	if err != nil {
		log.Fatalf("Failed to run graph viewer, %v", err)
	}
}

func museumOptions() *app_graph.RunOptions {

	opts := app_graph.DefaultRunOptions()
	opts.Application.Title = "sfom-arch-graph"
	opts.Application.PlacetypeProperty = "sfomuseum:placetype"
	opts.Application.IsRoot = func(rec *graph_app.Record) bool {

		switch rec.PreferredPlacetype {
		case "airport", "terminal", "building":
			return rec.IsCurrent == 1
		}
		return false
	}
	opts.Application.StopAtParent = func(rec *graph_app.Record) bool {
		return rec.PreferredPlacetype == "airport" || rec.Placetype == "campus"
	}

	return opts
}
