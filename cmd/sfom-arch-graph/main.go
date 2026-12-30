// Command sfom-arch-graph loads one or more SFO Museum Who's On First data
// repositories, starts a local web server using github.com/sfomuseum/go-www-show,
// and renders clickable Graphviz SVG ego graphs for any Who's On First ID.
//
// Clicking any node in the SVG re-centers the graph on that record so you can
// walk parent/child containment and supersedes/superseded_by chains using
// standard browser navigation (including Back and Forward).
//
// Example:
//
//	go run -mod=vendor cmd/sfom-arch-graph/main.go \
//	    work/sfomuseum-data-architecture \
//	    work/sfomuseum-data-exhibition \
//	    work/sfomuseum-data-publicart \
//	    work/sfomuseum-data-wayfinding
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	_ "github.com/whosonfirst/go-whosonfirst/v5/iterate/git"

	graph_app "github.com/sfomuseum/go-sfomuseum/v2/graph/app"
	show "github.com/sfomuseum/go-www-show/v2"
)

func main() {

	var iterator_uri string
	var browser_uri string
	var host string
	var port int
	var start_id int64

	flag.StringVar(&iterator_uri, "iterator-uri", "repo://", "A valid github.com/whosonfirst/go-whosonfirst/v5/iterate URI.")
	flag.StringVar(&browser_uri, "browser-uri", "web://", "A valid github.com/sfomuseum/go-www-show browser URI.")
	flag.StringVar(&host, "host", "localhost", "Hostname for the local web server.")
	flag.IntVar(&port, "port", 0, "Port for the local web server (0 picks an available port).")
	flag.Int64Var(&start_id, "id", 0, "Optional Who's On First ID to open immediately.")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Serve clickable SVG lineage and hierarchy graphs for SFO Museum WOF records.\n\n")
		fmt.Fprintf(os.Stderr, "Usage:\n\t%s [options] repo-path [repo-path...]\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Options:\n")
		flag.PrintDefaults()
	}

	flag.Parse()

	sources := flag.Args()

	if len(sources) == 0 {
		flag.Usage()
		os.Exit(2)
	}

	options := graph_app.Options{
		Title:             "sfom-arch-graph",
		IteratorURI:       iterator_uri,
		Sources:           sources,
		StartID:           start_id,
		PlacetypeProperty: "sfomuseum:placetype",
		IsRoot: func(rec *graph_app.Record) bool {
			switch rec.PreferredPlacetype {
			case "airport", "terminal", "building":
				return rec.IsCurrent == 1
			}
			return false
		},
		StopAtParent: func(rec *graph_app.Record) bool {
			return rec.PreferredPlacetype == "airport" || rec.Placetype == "campus"
		},
	}

	err := run(context.Background(), options, browser_uri, host, port)
	if err != nil {
		log.Fatalf("Failed to run graph viewer, %v", err)
	}
}

func run(ctx context.Context, options graph_app.Options, browser_uri, host string, port int) (err error) {

	viewer, err := graph_app.NewApp(ctx, options)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, viewer.Close())
	}()

	mux := http.NewServeMux()
	mux.Handle("/", viewer)

	browser, err := show.NewBrowser(ctx, browser_uri)

	if err != nil {
		return fmt.Errorf("Failed to create browser for %q, %w", browser_uri, err)
	}

	// EnsureServiceDelay must be non-zero in go-www-show/v2 so time.NewTicker
	// does not panic at startup.
	opts := &show.RunOptions{
		Host:               host,
		Port:               port,
		Mux:                mux,
		Browser:            browser,
		EnsureServiceDelay: 100 * time.Millisecond,
	}

	return show.RunWithOptions(ctx, opts)
}
