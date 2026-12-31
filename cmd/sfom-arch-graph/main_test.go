package main

import (
	"testing"

	"github.com/whosonfirst/go-whosonfirst/v5/graph"
	graph_app "github.com/whosonfirst/go-whosonfirst/v5/graph/app"
)

func TestMuseumPolicies(t *testing.T) {

	opts := museumOptions().Application
	rec := &graph_app.Record{Record: &graph.Record{IsCurrent: 1}}

	for _, pt := range []string{"airport", "terminal", "building", "gate"} {
		rec.PreferredPlacetype = pt

		if opts.IsRoot(rec) != (pt != "gate") || opts.StopAtParent(rec) != (pt == "airport") {
			t.Fatalf("Unexpected policy for %s", pt)
		}
	}

	rec.PreferredPlacetype = "terminal"
	rec.Placetype = "campus"
	rec.IsCurrent = 0

	if opts.IsRoot(rec) || !opts.StopAtParent(rec) {
		t.Fatal("Historical terminal should not be a root; campus should stop traversal")
	}
}
