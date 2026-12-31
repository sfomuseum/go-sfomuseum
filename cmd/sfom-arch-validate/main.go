// Command sfom-arch-validate checks WOF relationships using SFO Museum
// placetypes and lineage rules. Only -fix -dry-run=false writes local files.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/sfomuseum/go-sfomuseum/v2/placetypes"
	app "github.com/whosonfirst/go-whosonfirst/v5/app/validate/relationships"
	_ "github.com/whosonfirst/go-whosonfirst/v5/iterate/git"
	"github.com/whosonfirst/go-whosonfirst/v5/validate/relationships"
)

func main() {

	opts, err := museumOptions()

	if err != nil {
		log.Fatal(err)
	}

	fs := app.FlagSetWithOptions("sfom-arch-validate", opts)
	err = opts.ParseFlags(fs, os.Args[1:])

	if err == flag.ErrHelp {
		return
	}

	if err != nil {
		log.Print(err)
		os.Exit(2)
	}

	ctx := context.Background()
	err = app.RunWithOptions(ctx, opts)

	if err == app.ErrFindings {
		os.Exit(1)
	}

	if err != nil {
		log.Fatal(err)
	}
}

func museumOptions() (*app.RunOptions, error) {

	spec, err := placetypes.SFOMuseumPlacetypeSpecification()

	if err != nil {
		return nil, fmt.Errorf("Failed to load museum placetypes, %w", err)
	}

	opts := app.DefaultRunOptions()
	opts.Validation = relationships.Options{
		PlacetypeProperty:     "sfomuseum:placetype",
		Specification:         spec,
		ConcordanceNamespace:  "wof:placetype",
		ConcordancePolicy:     relationships.ConcordancesWithCorePlacetype,
		InactiveParentIsError: true,
		UpdateBelongsTo:       true,
		Lineages: map[string]relationships.LineageRule{
			"exhibition": {
				IdentityProperty: "sfomuseum:exhibition_id",
				PositiveInteger:  true,
				SingleHead:       true,
				SingleTail:       true,
				RequireConnected: true,
			},
			"publicart": {
				IdentityProperty: "sfomuseum:object_id",
				PositiveInteger:  true,
				SingleHead:       true,
				SingleTail:       true,
				RequireConnected: true,
			},
		},
	}

	return opts, nil
}
