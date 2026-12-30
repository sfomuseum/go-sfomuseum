package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sfomuseum/go-sfomuseum/v2/placetypes"
)

func fixture(t *testing.T, repo string, id int, fields string) string {

	t.Helper()
	dir := filepath.Join(repo, "data")
	err := os.MkdirAll(dir, 0755)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, fmt.Sprintf("%d.geojson", id))
	body := fmt.Sprintf(`{"type":"Feature","id":%d,"properties":{"wof:id":%d, %s},"geometry":null}`+"\n", id, id, fields)
	err = os.WriteFile(path, []byte(body), 0600)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func inspect(t *testing.T, repos ...string) *validation {

	t.Helper()
	spec, err := placetypes.SFOMuseumPlacetypeSpecification()
	if err != nil {
		t.Fatal(err)
	}
	v, err := validate(t.Context(), "repo://", repos, spec)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func contents(t *testing.T, path string) string {

	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestStatusOnly(t *testing.T) {

	repo := t.TempDir()
	path := fixture(t, repo, 10, `"mz:is_current": 1,"wof:superseded_by":[11],"wof:parent_id":12,"wof:hierarchy":[{"venue_id":10,"arcade_id":12}]`)
	witness := fixture(t, repo, 11, `"wof:supersedes":[10]`)
	fixture(t, repo, 12, `"wof:hierarchy":[{"venue_id":12,"arcade_id":12}]`)
	asymmetric := fixture(t, repo, 13, `"mz:is_current":1,"wof:superseded_by":[11]`)
	before, other, link := contents(t, path), contents(t, witness), contents(t, asymmetric)
	v := inspect(t, repo)
	if len(v.report("hierarchy_role_collision")) != 1 || len(v.report("supersedes_asymmetric")) != 1 || len(v.planFixes("supersedes_asymmetric")) != 0 {
		t.Fatalf("Unexpected findings: %v", v.findings)
	}
	plan := v.planFixes("is_current_inconsistent")
	if len(plan) != 1 || plan[0].target.ID != 10 {
		t.Fatalf("Unexpected plan: %v", plan)
	}
	n, err := applyFixes(t.Context(), plan, true)
	if err != nil || n != 0 || contents(t, path) != before {
		t.Fatalf("Preview changed files: %v", err)
	}
	n, err = applyFixes(t.Context(), plan, false)
	if err != nil || n != 1 {
		t.Fatalf("Applied %d: %v", n, err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 || contents(t, path) != strings.Replace(before, `"mz:is_current": 1`, `"mz:is_current": 0`, 1) || contents(t, witness) != other || contents(t, asymmetric) != link {
		t.Fatal("Changed more than the authorized current flag")
	}
	if len(inspect(t, repo).planFixes("")) != 0 {
		t.Fatal("Second run should not write")
	}
}

func TestFilteredSafety(t *testing.T) {

	repo, mirror := t.TempDir(), t.TempDir()
	const deprecated = `"mz:is_current":1,"edtf:deprecated":"2000-01-01"`
	fixture(t, repo, 1, deprecated+`,"wof:controlled":["mz:is_current"]`)
	fixture(t, repo, 2, deprecated+`,"wof:parent_id":2`)
	fixture(t, repo, 3, deprecated)
	fixture(t, mirror, 3, deprecated)
	fixture(t, repo, 4, `"mz:is_current":1,"wof:superseded_by":[5],"wof:supersedes":[5]`)
	fixture(t, repo, 5, `"wof:superseded_by":[4],"wof:supersedes":[4]`)
	fixture(t, repo, 6, `"mz:is_current":1,"wof:superseded_by":[999]`)
	fixture(t, repo, 7, `"mz:is_current":1,"edtf:deprecated":"9999-01-01"`)
	path := fixture(t, repo, 8, deprecated)
	err := os.Rename(path, filepath.Join(repo, "data", "9.geojson"))
	if err != nil {
		t.Fatal(err)
	}
	v := inspect(t, repo, mirror)
	if len(v.report("parent_cycle")) != 1 || len(v.report("supersedes_cycle")) != 2 || len(v.report("id_mismatch")) != 1 || len(v.planFixes("is_current_inconsistent")) != 0 {
		t.Fatalf("Safety checks lost: %v", v.findings)
	}
}

func TestAdditionalSuccessor(t *testing.T) {

	repo := t.TempDir()
	fixture(t, repo, 1, `"mz:is_current":1,"wof:superseded_by":[2]`)
	fixture(t, repo, 2, `"wof:supersedes":[1]`)
	fixture(t, repo, 3, `"wof:supersedes":[1]`)
	v := inspect(t, repo)
	if len(v.planFixes("is_current_inconsistent")) != 0 {
		t.Fatal("A one-sided second successor makes the transition ambiguous")
	}
}

func TestChangedFile(t *testing.T) {

	repo := t.TempDir()
	path := fixture(t, repo, 1, `"mz:is_current":1,"edtf:deprecated":"2000-01-01"`)
	plan := inspect(t, repo).planFixes("")
	fixture(t, repo, 1, `"wof:name":"edited"`)
	n, err := applyFixes(t.Context(), plan, false)
	if len(plan) != 1 || n != 0 || err == nil || !strings.Contains(contents(t, path), "edited") {
		t.Fatalf("Expected stale write rejection, got %d, %v", n, err)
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
	stale := v.report("hierarchy_stale")
	if len(stale) != 1 || !strings.Contains(stale[0].Message, "hierarchy[2]") || len(v.report("lineage_disconnected")) != 1 {
		t.Fatalf("Unexpected findings: %v", v.findings)
	}
}
