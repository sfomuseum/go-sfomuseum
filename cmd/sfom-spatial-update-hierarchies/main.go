package main

import (
	"context"
	"flag"
	"log"
	"os"

	_ "github.com/whosonfirst/go-whosonfirst/v5/spatial/pmtiles"
	_ "github.com/whosonfirst/go-whosonfirst/v5/spatial/sqlite"

	sfom_hierarchy "github.com/sfomuseum/go-sfomuseum/v2/spatial/hierarchy"
	"github.com/whosonfirst/go-whosonfirst/v5/export"
	"github.com/whosonfirst/go-whosonfirst/v5/spatial/database"
	"github.com/whosonfirst/go-whosonfirst/v5/spatial/filter"
	"github.com/whosonfirst/go-whosonfirst/v5/spatial/hierarchy"
	wof_reader "github.com/whosonfirst/go-whosonfirst/v5/wof/reader"
	"github.com/whosonfirst/go-whosonfirst/v5/wof/repip"
	wof_writer "github.com/whosonfirst/go-whosonfirst/v5/wof/writer"
)

func main() {

	ctx := context.Background()

	fs := repip.DefaultFlagSet()

	err := fs.Parse(os.Args[1:])

	if err != nil {
		log.Fatalf("Failed to parse flags, %v", err)
	}

	spatial_database_uri := fs.Lookup("spatial-database-uri").Value.String()
	placetype := fs.Lookup("placetype").Value.String()
	stdout := fs.Lookup("stdout").Value.(flag.Getter).Get().(bool)
	exportify := fs.Lookup("export").Value.(flag.Getter).Get().(bool)
	reader_uri := fs.Lookup("reader-uri").Value.String()
	writer_uri := fs.Lookup("writer-uri").Value.String()
	access_token_uri := fs.Lookup("gh-access-token-uri").Value.String()
	pr_owner := fs.Lookup("gh-pr-owner").Value.String()
	gh_fork := fs.Lookup("gh-fork").Value.(flag.Getter).Get().(bool)

	spatial_db, err := database.NewSpatialDatabase(ctx, spatial_database_uri)

	if err != nil {
		log.Fatalf("Failed to create new spatial database, %v", err)
	}

	resolver_opts := &hierarchy.PointInPolygonHierarchyResolverOptions{
		Database:            spatial_db,
		SkipPlacetypeFilter: true,
	}

	resolver, err := hierarchy.NewPointInPolygonHierarchyResolver(ctx, resolver_opts)

	if err != nil {
		log.Fatalf("Failed to create hierarchy resolver, %v", err)
	}

	opts := &repip.RunOptions{
		URIs:         fs.Args(),
		Stdout:       stdout,
		Placetype:    placetype,
		Resolver:     resolver,
		Strategy:     sfom_hierarchy.DefaultStrategy(),
		InputFilters: &filter.SPRInputs{},
	}

	if exportify || writer_uri != "" {

		ex, err := export.NewExporter(ctx, "whosonfirst://")

		if err != nil {
			log.Fatalf("Failed to create new exporter, %v", err)
		}

		opts.Export = true
		opts.Exporter = ex
	}

	if reader_uri != "" {

		if writer_uri == "" {
			log.Fatalf("-writer-uri is required if -reader-uri is not-empty")
		}

		r, err := wof_reader.NewExpandedReader(ctx, reader_uri)

		if err != nil {
			log.Fatalf("Failed to create reader, %v", err)
		}

		opts.Reader = r
	}

	writers := wof_writer.NewWriterSet(access_token_uri, pr_owner, gh_fork)

	if writer_uri != "" {

		wr, err := writers.Writer(ctx, writer_uri)

		if err != nil {
			log.Fatalf("Failed to create writer, %v", err)
		}

		opts.Writer = wr
	}

	err = repip.RunWithOptions(ctx, opts)

	if err != nil {
		log.Fatalf("Failed to run update hierarchy tool, %v", err)
	}

	err = writers.Close(ctx)

	if err != nil {
		log.Fatalf("Failed to close writers, %v", err)
	}
}
