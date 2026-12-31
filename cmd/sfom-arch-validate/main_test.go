package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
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

func TestPlacetypeParentConcordance(t *testing.T) {

	repo := t.TempDir()
	fixture(t, repo, 102527513, `"sfomuseum:placetype":"airport","wof:placetype":"campus"`)
	fixture(t, repo, 1159396321, `"sfomuseum:placetype":"building","wof:placetype":"building","wof:parent_id":102527513`)
	fixture(t, repo, 20, `"sfomuseum:placetype":"terminal","wof:placetype":"campus"`)
	fixture(t, repo, 21, `"sfomuseum:placetype":"building","wof:parent_id":20`)

	v := inspect(t, repo)
	invalid := v.report("placetype_invalid")

	if len(invalid) != 1 || invalid[0].ID != 21 {
		t.Fatalf("Expected only building under terminal to be invalid, got %v", invalid)
	}
}

func TestStatusOnly(t *testing.T) {

	repo := t.TempDir()
	path := fixture(t, repo, 10, `"mz:is_current": 1,"wof:superseded_by":[11],"wof:parent_id":12,"wof:hierarchy":[{"venue_id":10,"arcade_id":12}]`)
	witness := fixture(t, repo, 11, `"wof:supersedes":[10]`)
	fixture(t, repo, 12, `"wof:hierarchy":[{"venue_id":12,"arcade_id":12}]`)
	asymmetric := fixture(t, repo, 13, `"mz:is_current":1,"wof:superseded_by":[11]`)
	before, other, link := contents(t, path), contents(t, witness), contents(t, asymmetric)
	v := inspect(t, repo)
	if len(v.report("hierarchy_role_collision")) != 1 || len(v.report("supersedes_asymmetric")) != 1 || len(v.planFixes("supersedes_asymmetric", false)) != 0 {
		t.Fatalf("Unexpected findings: %v", v.findings)
	}
	plan := v.planFixes("is_current_inconsistent", false)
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
	if len(inspect(t, repo).planFixes("", false)) != 0 {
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
	if len(v.report("parent_cycle")) != 1 || len(v.report("supersedes_cycle")) != 2 || len(v.report("id_mismatch")) != 1 || len(v.planFixes("is_current_inconsistent", false)) != 0 {
		t.Fatalf("Safety checks lost: %v", v.findings)
	}
	plan := v.planFixes("is_current_inconsistent", true)
	if len(plan) != 1 || plan[0].target.ID != 1 {
		t.Fatal("Controlled authorization must not bypass identity, date or cycle checks")
	}
}

func TestAdditionalSuccessor(t *testing.T) {

	repo := t.TempDir()
	fixture(t, repo, 1, `"mz:is_current":1,"wof:superseded_by":[2]`)
	fixture(t, repo, 2, `"wof:supersedes":[1]`)
	fixture(t, repo, 3, `"wof:supersedes":[1]`)
	v := inspect(t, repo)
	if len(v.planFixes("is_current_inconsistent", false)) != 0 {
		t.Fatal("A one-sided second successor makes the transition ambiguous")
	}
}

func TestChangedFile(t *testing.T) {

	repo := t.TempDir()
	path := fixture(t, repo, 1, `"mz:is_current":1,"edtf:deprecated":"2000-01-01"`)
	plan := inspect(t, repo).planFixes("", false)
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
	if len(stale) != 1 || stale[0].Repairable || !strings.Contains(stale[0].Message, "hierarchy[2]") || len(v.report("lineage_disconnected")) != 1 {
		t.Fatalf("Unexpected findings: %v", v.findings)
	}
}

func TestControlledHierarchyRepair(t *testing.T) {

	repo := t.TempDir()
	fixture(t, repo, 10, `"wof:hierarchy":[{"gallery_id":10,"postalcode_id":554784711}]`)
	path := fixture(t, repo, 20, `"wof:controlled":["wof:hierarchy"],"wof:parent_id":10,"wof:hierarchy":[{"gallery_id":10,"installation_id":20}],"wof:belongsto":["10",99]`)
	before := contents(t, path)
	v := inspect(t, repo)
	stale := v.report("hierarchy_stale")
	if len(stale) != 1 || !stale[0].Controlled || !stale[0].Repairable || len(v.planFixes("", false)) != 0 {
		t.Fatalf("Expected a protected repair, got %v", stale)
	}

	plan := v.planFixes("hierarchy_stale", true)
	n, err := applyFixes(t.Context(), plan, true)
	if err != nil || n != 0 || contents(t, path) != before {
		t.Fatalf("Unexpected preview: %d, %v", n, err)
	}
	n, err = applyFixes(t.Context(), plan, false)
	if err != nil || n != 1 {
		t.Fatalf("Applied %d: %v", n, err)
	}
	expected := strings.Replace(before, `"installation_id":20`, `"installation_id":20,"postalcode_id":554784711`, 1)
	expected = strings.Replace(expected, `["10",99]`, `["10",99,554784711]`, 1)
	if contents(t, path) != expected || len(inspect(t, repo).planFixes("", true)) != 0 {
		t.Fatal("Repair should be additive and idempotent")
	}
}

func TestHierarchyBranchSelection(t *testing.T) {

	repo := t.TempDir()
	fixture(t, repo, 1, `"wof:hierarchy":[{"a":1,"b":2,"c":4},{"a":1,"b":3,"c":4}]`)
	fixture(t, repo, 10, `"wof:parent_id":1,"wof:hierarchy":[{"a":1,"b":2},{"a":1,"b":3}],"mz:is_current":1,"edtf:deprecated":"2020-01-01"`)
	fixture(t, repo, 11, `"wof:parent_id":1,"wof:hierarchy":[{"a":1,"b":11}]`)
	fixture(t, repo, 12, `"wof:parent_id":1,"wof:hierarchy":[{"a":1,"b":9}]`)
	fixture(t, repo, 13, `"wof:parent_id":1,"wof:hierarchy":[{"a":1,"b":2}],"wof:controlled":["wof:belongsto"]`)
	v := inspect(t, repo)
	plan := v.planFixes("hierarchy_stale", false)
	if len(plan) != 1 || plan[0].target.ID != 10 || len(v.planFixes("hierarchy_stale", true)) != 2 {
		t.Fatalf("Unexpected repairs: %v", plan)
	}

	n, err := applyFixes(t.Context(), plan, false)
	if n != 1 || err != nil {
		t.Fatalf("Applied %d: %v", n, err)
	}
	r := inspect(t, repo).unique[10]
	if r.IsCurrent != 1 || r.Hierarchies[0]["c"] != 4 || r.Hierarchies[1]["c"] != 4 || !slices.Equal(r.BelongsTo, []int64{4}) {
		t.Fatalf("Expected two additions, one new membership and unchanged status: %+v", r.Record)
	}

	fixture(t, repo, 1, `"wof:hierarchy":[]`)
	n, err = applyFixes(t.Context(), v.planFixes("hierarchy_stale", true)[1:], false)
	if err == nil || n != 0 {
		t.Fatal("Accepted a changed parent")
	}
}
