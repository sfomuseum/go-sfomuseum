package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/whosonfirst/go-whosonfirst/v5/validate/relationships"
)

func fixture(t *testing.T, repo string, id int, fields string) string {

	t.Helper()
	dir := filepath.Join(repo, "data")
	err := os.MkdirAll(dir, 0755)

	if err != nil {
		t.Fatal(err)
	}

	name := fmt.Sprintf("%d.geojson", id)
	path := filepath.Join(dir, name)
	body := fmt.Sprintf(`{"type":"Feature","id":%d,"properties":{"wof:id":%d, %s},"geometry":null}`+"\n", id, id, fields)
	err = os.WriteFile(path, []byte(body), 0600)

	if err != nil {
		t.Fatal(err)
	}

	return path
}

func inspect(t *testing.T, repos ...string) *relationships.Validation {

	t.Helper()
	opts, err := museumOptions()

	if err != nil {
		t.Fatal(err)
	}

	ctx := t.Context()
	v, err := relationships.Validate(ctx, "repo://", repos, opts.Validation)

	if err != nil {
		t.Fatal(err)
	}

	return v
}

func TestPlacetypeParentConcordance(t *testing.T) {

	repo := t.TempDir()
	fixture(t, repo, 102527513, `"sfomuseum:placetype":"airport","wof:placetype":"campus"`)
	fixture(t, repo, 1159396321, `"sfomuseum:placetype":"building","wof:placetype":"building","wof:parent_id":102527513`)
	fixture(t, repo, 20, `"sfomuseum:placetype":"terminal","wof:placetype":"campus"`)
	fixture(t, repo, 21, `"sfomuseum:placetype":"building","wof:parent_id":20`)

	v := inspect(t, repo)
	invalid := v.Report("placetype_invalid")

	if len(invalid) != 1 || invalid[0].ID != 21 {
		t.Fatalf("Expected only building under terminal to be invalid, got %v", invalid)
	}
}

func TestHierarchyContextsAndLineage(t *testing.T) {

	repo := t.TempDir()
	fixture(t, repo, 1, `"wof:hierarchy":[{"a":1,"b":2},{"a":1,"b":3}]`)
	fixture(t, repo, 2, `"wof:parent_id":1,"wof:hierarchy":[{"b":3,"a":1},{"b":2,"a":1},{"a":1}]`)
	const event = `"sfomuseum:placetype":"exhibition","sfomuseum:exhibition_id":1`
	fixture(t, repo, 3, event+`,"wof:superseded_by":[4]`)
	fixture(t, repo, 4, event+`,"wof:supersedes":[3]`)
	fixture(t, repo, 5, event+`,"wof:supersedes":[6],"wof:superseded_by":[6]`)
	fixture(t, repo, 6, event+`,"wof:supersedes":[5],"wof:superseded_by":[5]`)
	v := inspect(t, repo)
	stale := v.Report("hierarchy_stale")
	disconnected := v.Report("lineage_disconnected")

	if len(stale) != 1 || stale[0].Repairable {
		t.Fatalf("Expected one ambiguous hierarchy, got %v", stale)
	}

	if !strings.Contains(stale[0].Message, "hierarchy[2]") {
		t.Fatalf("Unexpected hierarchy difference: %s", stale[0].Message)
	}

	if len(disconnected) != 1 {
		t.Fatalf("Expected one disconnected lineage, got %v", disconnected)
	}
}

func TestMuseumRepairAndStatusPolicy(t *testing.T) {

	repo := t.TempDir()
	fixture(t, repo, 10, `"sfomuseum:placetype":"gallery","mz:is_current":0,"wof:hierarchy":[{"enclosure_id":10,"postalcode_id":554784711}]`)
	exhibition := `"sfomuseum:placetype":"exhibition",
		"mz:is_current":1,
		"wof:parent_id":10,
		"wof:hierarchy":[{"enclosure_id":10,"installation_id":20}],
		"wof:controlled":["wof:hierarchy"],
		"wof:belongsto":[10]`
	fixture(t, repo, 20, exhibition)

	v := inspect(t, repo)
	inactive := v.Report("active_child_inactive_parent")

	if len(inactive) != 1 || inactive[0].Severity != "error" {
		t.Fatalf("Expected inactive parent error, got %v", inactive)
	}

	ordinary := v.PlanFixes("hierarchy_stale", false)
	controlled := v.PlanFixes("hierarchy_stale", true)

	if len(ordinary) != 0 || len(controlled) != 1 {
		t.Fatalf("Expected only a controlled repair, got %v and %v", ordinary, controlled)
	}

	changes := controlled[0].Changes()

	if len(changes) != 2 || changes[1].Path != "wof:belongsto.1" || changes[1].Value != 554784711 {
		t.Fatalf("Expected the new postal code in membership, got %v", changes)
	}
}
