package graph

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
)

func add(t *testing.T, g *Graph, source, properties string) *Record {

	t.Helper()
	r, err := g.Add(source, "feature.geojson", []byte(`{"properties":`+properties+`}`))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestIndexes(t *testing.T) {

	g := New()
	a := add(t, g, "a", `{"wof:id":2,"wof:parent_id":0,"wof:hierarchy":[{"a":1,"b":2},{"a":1,"c":3}]}`)
	b := add(t, g, "b", `{"wof:id":2,"wof:parent_id":-4}`)
	c := add(t, g, "a", `{"wof:id":1}`)
	if c.ParentID != nil || c.IsCurrent != -1 || !slices.Equal(g.Children(0), []*Record{a}) || len(g.Children(-4)) != 0 {
		t.Fatal("Absent, sentinel and Earth parents must remain distinct")
	}
	if !slices.Equal(g.Records(2), []*Record{a, b}) || !slices.Equal(g.IDs(), []int64{1, 2}) {
		t.Fatal("Lost a source document")
	}
	if !slices.Equal(g.Members(1), []*Record{a}) || len(g.Members(2)) != 0 || len(g.Children(1)) != 0 || len(g.Members(3)) != 1 {
		t.Fatal("Hierarchy membership was confused with parentage or self-reference")
	}
	_, err := g.Add("a", "3.geojson", []byte(`{"properties":{"wof:id":3,"wof:supersedes":["bad"]}}`))
	if err == nil || len(g.Records(3)) != 0 {
		t.Fatal("Invalid reference indexed")
	}
}

func TestCycles(t *testing.T) {

	g := New()
	add(t, g, "a", `{"wof:id":1,"wof:parent_id":2,"wof:superseded_by":["2"]}`)
	add(t, g, "a", `{"wof:id":2,"wof:parent_id":1,"wof:supersedes":[1]}`)
	if len(g.SupersessionCycles()) != 0 {
		t.Fatal("Reciprocal declarations are one chronological edge")
	}
	add(t, g, "a", `{"wof:id":3,"wof:parent_id":3,"wof:supersedes":[2],"wof:superseded_by":[1]}`)
	if !reflect.DeepEqual(g.ParentCycles(), [][]int64{{1, 2}, {3}}) || !reflect.DeepEqual(g.SupersessionCycles(), [][]int64{{1, 2, 3}}) {
		t.Fatalf("Unexpected cycles: %v %v", g.ParentCycles(), g.SupersessionCycles())
	}
}

func TestCanceledLoad(t *testing.T) {

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := Load(ctx, "repo://", []string{t.TempDir()}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Expected cancellation, got %v", err)
	}
}
