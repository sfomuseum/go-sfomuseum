// Command sfom-arch-validate checks parent, hierarchy, placetype, temporal, and
// supersession relationships across one or more SFO Museum Who's On First data
// repositories (for example sfomuseum-data-architecture,
// sfomuseum-data-publicart, and sfomuseum-data-exhibition).
//
// It is intentionally read-only. It reads all principal GeoJSON records into
// memory, runs a small set of straightforward checks, prints findings as plain
// text or JSON, and exits with status 1 if any check reported an "error".
//
// Example:
//
//	go run -mod=vendor cmd/sfom-arch-validate/main.go \
//	    work/sfomuseum-data-architecture \
//	    work/sfomuseum-data-publicart \
//	    work/sfomuseum-data-exhibition
package main

import (
	"context"
	"encoding/csv"
	"encoding/json/v2"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	_ "github.com/whosonfirst/go-whosonfirst/v5/iterate/git"

	"github.com/sfomuseum/go-sfomuseum/v2/placetypes"
	"github.com/tidwall/gjson"
	"github.com/whosonfirst/go-whosonfirst/v5/export"
	"github.com/whosonfirst/go-whosonfirst/v5/feature/properties"
	"github.com/whosonfirst/go-whosonfirst/v5/iterate"
	wof_placetypes "github.com/whosonfirst/go-whosonfirst/v5/placetypes"
	"github.com/whosonfirst/go-whosonfirst/v5/uri"
)

// record holds the subset of Who's On First properties needed by the validator.
// Keeping only these fields in memory avoids keeping full GeoJSON geometries
// around for thousands of records.
type record struct {
	// ID is properties.wof:id.
	ID int64
	// Name is properties.wof:name.
	Name string
	// Repo is properties.wof:repo.
	Repo string
	// Path is the relative path emitted by the iterator.
	Path string
	// FilePath is the full path on disk when loaded from a local repo://
	// directory. It is used by -fix to read and write the original file.
	FilePath string
	// WOFPlacetype is properties.wof:placetype (for example "wing" or "enclosure").
	WOFPlacetype string
	// SFOMPlacetype is properties.sfomuseum:placetype (for example "terminal" or "gallery").
	SFOMPlacetype string
	// ParentID is properties.wof:parent_id.
	ParentID int64
	// Hierarchies is properties.wof:hierarchy.
	Hierarchies []map[string]int64
	// Supersedes is properties.wof:supersedes.
	Supersedes []int64
	// SupersededBy is properties.wof:superseded_by.
	SupersededBy []int64
	// IsCurrent is properties.mz:is_current (1 = current, 0 = not current, -1 = unknown).
	IsCurrent int64
	// Inception is properties.edtf:inception.
	Inception string
	// Cessation is properties.edtf:cessation.
	Cessation string
	// Deprecated is properties.edtf:deprecated (non-empty when deprecated).
	Deprecated string
	// Controlled is properties.wof:controlled (properties that automated tools
	// should not overwrite, for example "wof:hierarchy").
	Controlled []string
	// LogicalKey identifies the single SFO Museum entity shared across phase-shift
	// splits, if any (for example "exhibition:1234" or "publicart:5678").
	LogicalKey string
}

func (r *record) isControlled(prop string) bool {
	return slices.Contains(r.Controlled, prop)
}

// finding describes a single problem or warning reported by a check.
type finding struct {
	// Check is the machine-readable name of the check (for example "supersedes_asymmetric").
	Check string `json:"check"`
	// Severity is "error" or "warning". Only errors cause a non-zero exit code.
	Severity string `json:"severity"`
	// Controlled is true when the affected property is listed in wof:controlled.
	Controlled bool `json:"controlled,omitempty"`
	// ID is the Who's On First ID of the record that triggered the finding.
	ID int64 `json:"id"`
	// Repo is the repository name (wof:repo) containing the record.
	Repo string `json:"repo"`
	// Placetype is the SFO Museum placetype of the record, when present.
	Placetype string `json:"placetype,omitempty"`
	// Message is a human-readable explanation of what is wrong.
	Message string `json:"message"`
}

func main() {

	var iterator_uri string
	var output_format string
	var check_filter string
	var fix_enabled bool
	var dry_run bool

	flag.StringVar(&iterator_uri, "iterator-uri", "repo://", "A valid github.com/whosonfirst/go-whosonfirst/v5/iterate URI.")
	flag.StringVar(&output_format, "format", "text", "Output format: 'text', 'json', or 'csv'.")
	flag.StringVar(&check_filter, "check", "", "Optional check name to run. Leave empty to run all checks.")
	flag.BoolVar(&fix_enabled, "fix", false, "Apply safe mechanical fixes (supersedes_asymmetric, is_current_inconsistent, hierarchy_stale).")
	flag.BoolVar(&dry_run, "dry-run", true, "When -fix is true, print planned changes without modifying files on disk.")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Validate parent, hierarchy, placetype, temporal, and supersession relationships.\n\n")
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

	if output_format != "text" && output_format != "json" && output_format != "csv" {
		log.Fatalf("Invalid -format %q: expected 'text', 'json', or 'csv'", output_format)
	}

	ctx := context.Background()

	// Load the SFO Museum placetype specification so we can check whether a
	// child placetype is allowed under its parent placetype.
	spec, err := placetypes.SFOMuseumPlacetypeSpecification()

	if err != nil {
		log.Fatalf("Failed to load SFO Museum placetype specification, %v", err)
	}

	// Read every principal GeoJSON record from all requested repositories into
	// a single map keyed by wof:id. Duplicate IDs are reported as findings so
	// the rest of the repository can still be checked.
	records, load_findings, err := loadRecords(ctx, iterator_uri, sources)

	if err != nil {
		log.Fatalf("Failed to load records, %v", err)
	}

	// Run all validation checks and collect every finding.
	findings := runChecks(records, spec, check_filter)

	for _, f := range load_findings {
		if check_filter == "" || f.Check == check_filter {
			findings = append(findings, f)
		}
	}

	// When -fix is enabled, compute safe mechanical fixes. If -dry-run is true
	// we only print what would change and leave all files untouched. If
	// -dry-run is false we apply up to max_fix_passes passes (stopping as soon
	// as a pass makes zero changes), reloading and re-validating after every
	// pass so cascading fixes (for example hierarchy_stale across multiple
	// levels) and newly exposed inconsistencies (for example a record that
	// just gained wof:superseded_by while still marked mz:is_current=1) are
	// handled and verified before deciding fixes are complete.
	if fix_enabled {
		if dry_run {
			fixes := planFixes(records, findings)
			planned_count, err := applyFixes(ctx, fixes, true)

			if err != nil {
				log.Fatalf("Failed to plan fixes, %v", err)
			}

			fmt.Fprintf(os.Stderr, "\nDry-run: %d record(s) would be updated (re-run with -fix -dry-run=false to write changes).\n", planned_count)
		} else {
			const max_fix_passes = 3
			before_errors := countBySeverity(findings, "error")
			total_fixed := 0

			for pass := 1; pass <= max_fix_passes; pass++ {
				fmt.Fprintf(os.Stderr, "\n=== Fix pass %d/%d ===\n", pass, max_fix_passes)

				fixes := planFixes(records, findings)

				if len(fixes) == 0 {
					fmt.Fprintln(os.Stderr, "No further safe fixes available.")
					break
				}

				applied_count, err := applyFixes(ctx, fixes, false)

				if err != nil {
					log.Fatalf("Failed to apply fixes in pass %d, %v", pass, err)
				}

				total_fixed += applied_count

				if applied_count == 0 {
					fmt.Fprintln(os.Stderr, "No files changed in this pass.")
					break
				}

				// Reload every repository from disk and re-run validation to
				// verify what was fixed and catch any cascading issues.
				records, load_findings, err = loadRecords(ctx, iterator_uri, sources)

				if err != nil {
					log.Fatalf("Failed to reload records after pass %d, %v", pass, err)
				}

				findings = runChecks(records, spec, check_filter)

				for _, f := range load_findings {
					if check_filter == "" || f.Check == check_filter {
						findings = append(findings, f)
					}
				}
			}

			after_errors := countBySeverity(findings, "error")
			fmt.Fprintf(os.Stderr, "\nFix complete: %d file write(s) applied; errors %d -> %d.\n", total_fixed, before_errors, after_errors)
		}
	}

	// Sort findings in a stable, predictable order so diffs between runs are
	// easy to read.
	sort.Slice(findings, func(i, j int) bool {

		if findings[i].Check != findings[j].Check {
			return findings[i].Check < findings[j].Check
		}

		if findings[i].Repo != findings[j].Repo {
			return findings[i].Repo < findings[j].Repo
		}

		if findings[i].ID != findings[j].ID {
			return findings[i].ID < findings[j].ID
		}

		return findings[i].Message < findings[j].Message
	})

	// Print the results in the requested format.
	switch output_format {
	case "json":
		err = json.MarshalWrite(os.Stdout, findings)

		if err != nil {
			log.Fatalf("Failed to encode findings as JSON, %v", err)
		}

		fmt.Fprintln(os.Stdout)
	case "csv":
		err = printCSVReport(findings)

		if err != nil {
			log.Fatalf("Failed to encode findings as CSV, %v", err)
		}
	default:
		printTextReport(findings, len(records))
	}

	// Exit with status 1 if any finding has severity "error". Warnings alone
	// do not fail the command.
	error_count := countBySeverity(findings, "error")

	if error_count > 0 {
		os.Exit(1)
	}
}

// loadRecords iterates over every source in sources and returns a map of
// principal records keyed by their Who's On First ID, along with any load-time
// findings (such as duplicate wof:id values). Alternate geometry files and
// editor backup files ending in "~" are skipped.
func loadRecords(ctx context.Context, iterator_uri string, sources []string) (map[int64]*record, []finding, error) {

	iter, err := iterate.NewIterator(ctx, iterator_uri)

	if err != nil {
		return nil, nil, fmt.Errorf("failed to create iterator: %w", err)
	}

	records := make(map[int64]*record)
	load_findings := make([]finding, 0)

	// Iterate one source at a time so we can reliably associate each record
	// with the exact repository directory it came from (needed by -fix).
	for _, source := range sources {

		for rec, err := range iter.Iterate(ctx, source) {

			if err != nil {
				return nil, nil, fmt.Errorf("iterator error: %w", err)
			}

			if strings.HasSuffix(rec.Path, "~") {
				rec.Body.Close()
				continue
			}

			_, uri_args, err := uri.ParseURI(rec.Path)

			if err != nil {
				rec.Body.Close()
				return nil, nil, fmt.Errorf("failed to parse URI %s: %w", rec.Path, err)
			}

			// Alternate geometry files do not carry their own hierarchy or
			// supersession state, so skip them.
			if uri_args.IsAlternate {
				rec.Body.Close()
				continue
			}

			body, err := rec.ReadAllAndClose()

			if err != nil {
				return nil, nil, fmt.Errorf("failed to read %s: %w", rec.Path, err)
			}

			r, err := parseRecord(rec.Path, body)

			if err != nil {
				return nil, nil, fmt.Errorf("failed to parse %s: %w", rec.Path, err)
			}

			// Record the full disk path when reading from a standard repo://
			// layout ({source}/data/{relpath}).
			candidate_path := filepath.Join(source, "data", rec.Path)
			_, stat_err := os.Stat(candidate_path)

			if stat_err == nil {
				r.FilePath = candidate_path
			}

			existing, dup := records[r.ID]

			if dup {
				load_findings = append(load_findings, newFinding(
					"duplicate_id",
					"error",
					r,
					fmt.Sprintf("duplicate wof:id %d found at %s and %s", r.ID, existing.Path, r.Path),
				))
				continue
			}

			records[r.ID] = r
		}
	}

	return records, load_findings, nil
}

// parseRecord extracts the fields needed for validation from a single GeoJSON
// Feature byte slice.
func parseRecord(path string, body []byte) (*record, error) {

	id, err := properties.Id(body)

	if err != nil {
		return nil, fmt.Errorf("missing wof:id: %w", err)
	}

	name, _ := properties.Name(body)
	repo := gjson.GetBytes(body, "properties.wof:repo").String()
	wof_pt := gjson.GetBytes(body, "properties.wof:placetype").String()
	sfom_pt := gjson.GetBytes(body, "properties.sfomuseum:placetype").String()
	parent_id := gjson.GetBytes(body, "properties.wof:parent_id").Int()
	inception := gjson.GetBytes(body, "properties.edtf:inception").String()
	cessation := gjson.GetBytes(body, "properties.edtf:cessation").String()
	deprecated := gjson.GetBytes(body, "properties.edtf:deprecated").String()

	is_current := int64(-1)
	is_current_rsp := gjson.GetBytes(body, "properties.mz:is_current")

	if is_current_rsp.Exists() {
		is_current = is_current_rsp.Int()
	}

	hierarchies := properties.Hierarchies(body)
	supersedes := int64Slice(body, "properties.wof:supersedes")
	superseded_by := int64Slice(body, "properties.wof:superseded_by")
	controlled := stringSlice(body, "properties.wof:controlled")

	logical_key := deriveLogicalKey(sfom_pt, body)

	r := &record{
		ID:            id,
		Name:          name,
		Repo:          repo,
		Path:          path,
		WOFPlacetype:  wof_pt,
		SFOMPlacetype: sfom_pt,
		ParentID:      parent_id,
		Hierarchies:   hierarchies,
		Supersedes:    supersedes,
		SupersededBy:  superseded_by,
		IsCurrent:     is_current,
		Inception:     inception,
		Cessation:     cessation,
		Deprecated:    deprecated,
		Controlled:    controlled,
		LogicalKey:    logical_key,
	}

	return r, nil
}

// deriveLogicalKey returns a shared key for records where one logical SFO Museum
// entity may have multiple Who's On First records due to architectural phase
// shifts (currently exhibitions and public art works).
func deriveLogicalKey(sfom_placetype string, body []byte) string {

	switch sfom_placetype {
	case "exhibition":
		rsp := gjson.GetBytes(body, "properties.sfomuseum:exhibition_id")

		if rsp.Exists() && rsp.Int() > 0 {
			return fmt.Sprintf("exhibition:%d", rsp.Int())
		}
	case "publicart":
		rsp := gjson.GetBytes(body, "properties.sfomuseum:object_id")

		if rsp.Exists() && rsp.Int() > 0 {
			return fmt.Sprintf("publicart:%d", rsp.Int())
		}
	}

	return ""
}

// int64Slice reads a JSON array of integers at path. If the property is absent
// or empty it returns an empty slice.
func int64Slice(body []byte, path string) []int64 {

	out := make([]int64, 0)
	rsp := gjson.GetBytes(body, path)

	for _, item := range rsp.Array() {
		out = append(out, item.Int())
	}

	return out
}

// stringSlice reads a JSON array of strings at path. If the property is absent
// or empty it returns an empty slice.
func stringSlice(body []byte, path string) []string {

	out := make([]string, 0)
	rsp := gjson.GetBytes(body, path)

	for _, item := range rsp.Array() {
		out = append(out, item.String())
	}

	return out
}

// runChecks runs every validation check across records and returns only the
// findings matching check_filter (or all findings when check_filter is empty).
func runChecks(records map[int64]*record, spec *wof_placetypes.WOFPlacetypeSpecification, check_filter string) []finding {

	all := make([]finding, 0)

	// Sort IDs so iteration order is deterministic.
	ids := make([]int64, 0, len(records))

	for id := range records {
		ids = append(ids, id)
	}

	sort.Slice(ids, func(i, j int) bool {
		return ids[i] < ids[j]
	})

	for _, id := range ids {
		r := records[id]

		all = append(all, checkParentAndHierarchy(r, records)...)
		all = append(all, checkPlacetype(r, records, spec)...)
		all = append(all, checkSupersedes(r, records)...)
		all = append(all, checkTemporal(r, records)...)
	}

	all = append(all, checkSupersedesCycles(records, ids)...)
	all = append(all, checkLogicalLineages(records, ids)...)

	if check_filter == "" {
		return all
	}

	filtered := make([]finding, 0)

	for _, f := range all {
		if f.Check == check_filter {
			filtered = append(filtered, f)
		}
	}

	return filtered
}

// checkParentAndHierarchy verifies that:
//  1. A record's wof:parent_id exists in the loaded repos (otherwise reports a
//     warning, because the parent may live in core Who's On First such as the
//     SFO campus record).
//  2. When wof:parent_id > 0 and wof:hierarchy is present, wof:parent_id appears
//     in at least one hierarchy map.
//  3. When the parent is loaded, every entry in the parent's hierarchy appears
//     with the same ID in the child's hierarchy.
func checkParentAndHierarchy(r *record, records map[int64]*record) []finding {

	findings := make([]finding, 0)

	if r.ParentID <= 0 {
		return findings
	}

	// Check that wof:parent_id is referenced in wof:hierarchy.
	if len(r.Hierarchies) > 0 {
		found_parent := false

		for _, h := range r.Hierarchies {
			for _, v := range h {
				if v == r.ParentID {
					found_parent = true
					break
				}
			}

			if found_parent {
				break
			}
		}

		if !found_parent {
			msg := fmt.Sprintf("wof:parent_id %d does not appear in wof:hierarchy", r.ParentID)
			is_controlled := r.isControlled("wof:hierarchy")

			if is_controlled {
				msg = fmt.Sprintf("%s (wof:hierarchy is in wof:controlled)", msg)
			}

			f := newFinding("hierarchy_parent_mismatch", "error", r, msg)
			f.Controlled = is_controlled
			findings = append(findings, f)
		}
	}

	parent, ok := records[r.ParentID]

	if !ok {
		findings = append(findings, newFinding(
			"missing_parent",
			"warning",
			r,
			fmt.Sprintf("wof:parent_id %d is not in the loaded repositories", r.ParentID),
		))
		return findings
	}

	// Compare the child's first hierarchy against the parent's first hierarchy.
	// Every key present on the parent should match on the child.
	if len(r.Hierarchies) == 0 || len(parent.Hierarchies) == 0 {
		return findings
	}

	child_h := r.Hierarchies[0]
	parent_h := parent.Hierarchies[0]

	parent_keys := make([]string, 0, len(parent_h))

	for k := range parent_h {
		parent_keys = append(parent_keys, k)
	}

	sort.Strings(parent_keys)

	is_controlled := r.isControlled("wof:hierarchy")

	for _, k := range parent_keys {
		expected := parent_h[k]
		actual, exists := child_h[k]

		if !exists {
			msg := fmt.Sprintf("wof:hierarchy is missing key %q (parent %d has %d)", k, parent.ID, expected)

			if is_controlled {
				msg = fmt.Sprintf("%s (wof:hierarchy is in wof:controlled)", msg)
			}

			f := newFinding("hierarchy_stale", "error", r, msg)
			f.Controlled = is_controlled
			findings = append(findings, f)
			continue
		}

		if actual != expected {
			msg := fmt.Sprintf("wof:hierarchy[%q] is %d, but parent %d has %d", k, actual, parent.ID, expected)

			if is_controlled {
				msg = fmt.Sprintf("%s (wof:hierarchy is in wof:controlled)", msg)
			}

			f := newFinding("hierarchy_stale", "error", r, msg)
			f.Controlled = is_controlled
			findings = append(findings, f)
		}
	}

	return findings
}

// checkPlacetype verifies that a child's sfomuseum:placetype is allowed to be
// parented by its parent's sfomuseum:placetype according to the SFO Museum
// placetype specification.
func checkPlacetype(r *record, records map[int64]*record, spec *wof_placetypes.WOFPlacetypeSpecification) []finding {

	findings := make([]finding, 0)

	if r.SFOMPlacetype == "" {
		return findings
	}

	child_pt, err := spec.GetPlacetypeByName(r.SFOMPlacetype)

	if err != nil {
		findings = append(findings, newFinding(
			"placetype_unknown",
			"warning",
			r,
			fmt.Sprintf("sfomuseum:placetype %q is not defined in placetypes.json", r.SFOMPlacetype),
		))
		return findings
	}

	parent, ok := records[r.ParentID]

	if !ok || parent.SFOMPlacetype == "" {
		return findings
	}

	parent_pt, err := spec.GetPlacetypeByName(parent.SFOMPlacetype)

	if err != nil {
		// The parent itself will be reported as placetype_unknown when visited.
		return findings
	}

	if !spec.IsAncestor(child_pt, parent_pt) {
		findings = append(findings, newFinding(
			"placetype_invalid",
			"error",
			r,
			fmt.Sprintf("placetype %q cannot be parented by %q (parent %d)", r.SFOMPlacetype, parent.SFOMPlacetype, parent.ID),
		))
	}

	return findings
}

// checkSupersedes checks that every reference in wof:supersedes and
// wof:superseded_by exists in the loaded repositories and is symmetric
// (if A supersedes B, then B must list A in wof:superseded_by, and vice versa).
func checkSupersedes(r *record, records map[int64]*record) []finding {

	findings := make([]finding, 0)

	for _, old_id := range r.Supersedes {
		old_rec, ok := records[old_id]

		if !ok {
			findings = append(findings, newFinding(
				"supersedes_missing",
				"warning",
				r,
				fmt.Sprintf("wof:supersedes references %d, which is not in the loaded repositories", old_id),
			))
			continue
		}

		if !slices.Contains(old_rec.SupersededBy, r.ID) {
			findings = append(findings, newFinding(
				"supersedes_asymmetric",
				"error",
				r,
				fmt.Sprintf("lists %d in wof:supersedes, but %d does not list %d in wof:superseded_by", old_id, old_id, r.ID),
			))
		}
	}

	for _, new_id := range r.SupersededBy {
		new_rec, ok := records[new_id]

		if !ok {
			findings = append(findings, newFinding(
				"supersedes_missing",
				"warning",
				r,
				fmt.Sprintf("wof:superseded_by references %d, which is not in the loaded repositories", new_id),
			))
			continue
		}

		if !slices.Contains(new_rec.Supersedes, r.ID) {
			findings = append(findings, newFinding(
				"supersedes_asymmetric",
				"error",
				r,
				fmt.Sprintf("lists %d in wof:superseded_by, but %d does not list %d in wof:supersedes", new_id, new_id, r.ID),
			))
		}
	}

	return findings
}

// checkTemporal catches two common existential-state mistakes:
//  1. A deprecated or superseded record that is still marked mz:is_current == 1.
//  2. A current, non-deprecated child whose parent is not current or is deprecated.
func checkTemporal(r *record, records map[int64]*record) []finding {

	findings := make([]finding, 0)

	is_deprecated := r.Deprecated != ""
	is_superseded := len(r.SupersededBy) > 0

	if r.IsCurrent == 1 && is_deprecated {
		findings = append(findings, newFinding(
			"is_current_inconsistent",
			"error",
			r,
			fmt.Sprintf("mz:is_current is 1 even though edtf:deprecated is %q", r.Deprecated),
		))
	}

	if r.IsCurrent == 1 && is_superseded {
		findings = append(findings, newFinding(
			"is_current_inconsistent",
			"error",
			r,
			fmt.Sprintf("mz:is_current is 1 even though wof:superseded_by is %v", r.SupersededBy),
		))
	}

	if r.IsCurrent != 1 || is_deprecated {
		return findings
	}

	parent, ok := records[r.ParentID]

	if !ok {
		return findings
	}

	if parent.Deprecated != "" || parent.IsCurrent == 0 {
		findings = append(findings, newFinding(
			"active_child_inactive_parent",
			"error",
			r,
			fmt.Sprintf("mz:is_current is 1, but parent %d (%s) has mz:is_current=%d deprecated=%q", parent.ID, parent.SFOMPlacetype, parent.IsCurrent, parent.Deprecated),
		))
	}

	return findings
}

// checkSupersedesCycles walks wof:superseded_by edges using standard three-color
// depth-first search (0 = unvisited, 1 = visiting, 2 = done) to report any
// cycle in the supersession graph.
func checkSupersedesCycles(records map[int64]*record, ids []int64) []finding {

	findings := make([]finding, 0)
	state := make(map[int64]int)

	var visit func(id int64)

	visit = func(id int64) {
		state[id] = 1
		r := records[id]

		for _, next_id := range r.SupersededBy {
			_, ok := records[next_id]

			if !ok {
				continue
			}

			if state[next_id] == 1 {
				findings = append(findings, newFinding(
					"supersedes_cycle",
					"error",
					r,
					fmt.Sprintf("wof:superseded_by edge %d -> %d forms a cycle", id, next_id),
				))
				continue
			}

			if state[next_id] == 0 {
				visit(next_id)
			}
		}

		state[id] = 2
	}

	for _, id := range ids {
		if state[id] == 0 {
			visit(id)
		}
	}

	return findings
}

// checkLogicalLineages groups non-deprecated records by their LogicalKey (for
// example "exhibition:1234" or "publicart:5678") and checks that each group
// forms a single connected chain with at most one head (no wof:supersedes) and
// at most one tail (no wof:superseded_by).
func checkLogicalLineages(records map[int64]*record, ids []int64) []finding {

	findings := make([]finding, 0)
	groups := make(map[string][]*record)

	for _, id := range ids {
		r := records[id]

		if r.LogicalKey == "" || r.Deprecated != "" {
			continue
		}

		groups[r.LogicalKey] = append(groups[r.LogicalKey], r)
	}

	keys := make([]string, 0, len(groups))

	for k := range groups {
		keys = append(keys, k)
	}

	sort.Strings(keys)

	for _, k := range keys {
		group := groups[k]

		if len(group) < 2 {
			continue
		}

		heads := make([]int64, 0)
		tails := make([]int64, 0)

		for _, r := range group {
			if len(r.Supersedes) == 0 {
				heads = append(heads, r.ID)
			}

			if len(r.SupersededBy) == 0 {
				tails = append(tails, r.ID)
			}
		}

		if len(heads) > 1 {
			findings = append(findings, newFinding(
				"lineage_multiple_heads",
				"error",
				group[0],
				fmt.Sprintf("%s has %d records with no wof:supersedes: %v", k, len(heads), heads),
			))
		}

		if len(tails) > 1 {
			findings = append(findings, newFinding(
				"lineage_multiple_tails",
				"error",
				group[0],
				fmt.Sprintf("%s has %d records with no wof:superseded_by: %v", k, len(tails), tails),
			))
		}
	}

	return findings
}

func newFinding(check string, severity string, r *record, message string) finding {
	return finding{
		Check:     check,
		Severity:  severity,
		ID:        r.ID,
		Repo:      r.Repo,
		Placetype: r.SFOMPlacetype,
		Message:   message,
	}
}

func countBySeverity(findings []finding, severity string) int {
	count := 0

	for _, f := range findings {
		if f.Severity == severity {
			count++
		}
	}

	return count
}

func printCSVReport(findings []finding) error {

	wr := csv.NewWriter(os.Stdout)

	header := []string{
		"check",
		"severity",
		"controlled",
		"id",
		"repo",
		"placetype",
		"message",
	}

	err := wr.Write(header)

	if err != nil {
		return err
	}

	for _, f := range findings {
		row := []string{
			f.Check,
			f.Severity,
			strconv.FormatBool(f.Controlled),
			strconv.FormatInt(f.ID, 10),
			f.Repo,
			f.Placetype,
			f.Message,
		}

		err = wr.Write(row)

		if err != nil {
			return err
		}
	}

	wr.Flush()

	err = wr.Error()

	if err != nil {
		return err
	}

	return nil
}

func printTextReport(findings []finding, record_count int) {

	counts := make(map[string]int)

	for _, f := range findings {
		counts[f.Check]++

		tag := ""
		if f.Controlled {
			tag = " [CONTROLLED]"
		}

		fmt.Printf("[%s]%s %s repo=%s id=%d placetype=%s: %s\n",
			strings.ToUpper(f.Severity),
			tag,
			f.Check,
			f.Repo,
			f.ID,
			f.Placetype,
			f.Message,
		)
	}

	error_count := countBySeverity(findings, "error")
	warning_count := countBySeverity(findings, "warning")

	fmt.Printf("\nChecked %d records: %d errors, %d warnings\n", record_count, error_count, warning_count)

	if len(counts) == 0 {
		return
	}

	check_names := make([]string, 0, len(counts))

	for name := range counts {
		check_names = append(check_names, name)
	}

	sort.Strings(check_names)

	for _, name := range check_names {
		fmt.Printf("  %-30s %d\n", name, counts[name])
	}
}

// plannedFix holds the exact property updates we intend to write to a single
// Who's On First record during a -fix pass.
//
// Grouping all changes for a record into one map means we only read, export,
// and write each file once per pass—even when multiple checks fire on it.
type plannedFix struct {
	// Record is the in-memory snapshot of the record being modified.
	Record *record
	// Updates maps GeoJSON property paths (for example "properties.mz:is_current")
	// to their new values, in the format expected by export.AssignPropertiesIfChanged.
	Updates map[string]any
	// Reasons lists short human-readable explanations for each update, printed
	// during -dry-run and when writing changes.
	Reasons []string
}

// planFixes inspects the current set of loaded records and validation findings
// and computes only the safe, unambiguous, mechanical fixes:
//
//  1. supersedes_asymmetric:
//     If record A lists record B in wof:superseded_by (or wof:supersedes) and
//     both records are loaded, add the missing back-pointer on record B. Any
//     record that is already part of a supersedes_cycle finding is skipped so
//     we never reinforce a broken loop.
//
//  2. is_current_inconsistent:
//     If a record is still marked mz:is_current == 1 even though it has a
//     non-empty edtf:deprecated or wof:superseded_by value, set mz:is_current
//     to 0.
//
//  3. hierarchy_stale:
//     If a record's wof:parent_id is loaded and the record does NOT also have a
//     hierarchy_parent_mismatch or missing_parent finding, update the child's
//     wof:hierarchy[0] so every key present on the parent's wof:hierarchy[0]
//     matches the parent. The child's own keys (such as {wof:placetype}_id)
//     are preserved untouched.
//
// All other checks (duplicate_id, supersedes_cycle, missing_parent,
// hierarchy_parent_mismatch, placetype_invalid, placetype_unknown,
// active_child_inactive_parent, lineage_multiple_heads, lineage_multiple_tails)
// require human judgment and are deliberately left untouched.
func planFixes(records map[int64]*record, findings []finding) []*plannedFix {

	// First build quick lookup sets of records that are unsafe to auto-fix for
	// specific checks. Doing this up front keeps the fix loops below boring and
	// easy to read.
	cycle_ids := make(map[int64]bool)
	parent_mismatch_ids := make(map[int64]bool)
	missing_parent_ids := make(map[int64]bool)

	for _, f := range findings {
		switch f.Check {
		case "supersedes_cycle":
			cycle_ids[f.ID] = true
		case "hierarchy_parent_mismatch":
			parent_mismatch_ids[f.ID] = true
		case "missing_parent":
			missing_parent_ids[f.ID] = true
		}
	}

	// Collect planned fixes keyed by wof:id so multiple fixes on the same
	// record merge cleanly into a single file write.
	fixes_by_id := make(map[int64]*plannedFix)

	get_or_create_fix := func(r *record) *plannedFix {
		pf, exists := fixes_by_id[r.ID]

		if !exists {
			pf = &plannedFix{
				Record:  r,
				Updates: make(map[string]any),
				Reasons: make([]string, 0),
			}
			fixes_by_id[r.ID] = pf
		}

		return pf
	}

	// Track pending supersedes / superseded_by additions separately so that if
	// a single record needs two back-pointers added in the same pass, we do
	// not overwrite the first addition with the second.
	pending_supersedes := make(map[int64][]int64)
	pending_superseded_by := make(map[int64][]int64)

	// Sort IDs so fix planning and printed output are completely deterministic.
	ids := make([]int64, 0, len(records))

	for id := range records {
		ids = append(ids, id)
	}

	sort.Slice(ids, func(i, j int) bool {
		return ids[i] < ids[j]
	})

	// 1. Plan symmetric back-pointer fixes for wof:supersedes / wof:superseded_by.
	for _, id := range ids {
		r := records[id]

		if cycle_ids[id] {
			continue
		}

		for _, old_id := range r.Supersedes {
			old_rec, ok := records[old_id]

			if !ok || cycle_ids[old_id] {
				continue
			}

			if !slices.Contains(old_rec.SupersededBy, r.ID) {
				list, exists := pending_superseded_by[old_id]

				if !exists {
					list = slices.Clone(old_rec.SupersededBy)
				}

				if !slices.Contains(list, r.ID) {
					list = append(list, r.ID)
					pending_superseded_by[old_id] = list

					pf := get_or_create_fix(old_rec)
					pf.Reasons = append(pf.Reasons, fmt.Sprintf("add %d to wof:superseded_by (symmetric with %d.wof:supersedes)", r.ID, r.ID))
				}
			}
		}

		for _, new_id := range r.SupersededBy {
			new_rec, ok := records[new_id]

			if !ok || cycle_ids[new_id] {
				continue
			}

			if !slices.Contains(new_rec.Supersedes, r.ID) {
				list, exists := pending_supersedes[new_id]

				if !exists {
					list = slices.Clone(new_rec.Supersedes)
				}

				if !slices.Contains(list, r.ID) {
					list = append(list, r.ID)
					pending_supersedes[new_id] = list

					pf := get_or_create_fix(new_rec)
					pf.Reasons = append(pf.Reasons, fmt.Sprintf("add %d to wof:supersedes (symmetric with %d.wof:superseded_by)", r.ID, r.ID))
				}
			}
		}
	}

	for id, list := range pending_supersedes {
		sort.Slice(list, func(i, j int) bool {
			return list[i] < list[j]
		})

		pf := get_or_create_fix(records[id])
		pf.Updates["properties.wof:supersedes"] = list
	}

	for id, list := range pending_superseded_by {
		sort.Slice(list, func(i, j int) bool {
			return list[i] < list[j]
		})

		pf := get_or_create_fix(records[id])
		pf.Updates["properties.wof:superseded_by"] = list
	}

	// 2. Plan mz:is_current fixes for deprecated or superseded records.
	//
	// We also check pending_superseded_by so that if step 1 just marked a
	// record as superseded, we still wait until re-validation (or handle it
	// cleanly in the next pass). Here we only touch records that are already
	// inconsistent in the loaded snapshot so each reason matches the finding
	// reported in this pass.
	for _, id := range ids {
		r := records[id]

		if r.IsCurrent != 1 {
			continue
		}

		if r.Deprecated != "" {
			pf := get_or_create_fix(r)
			pf.Updates["properties.mz:is_current"] = int64(0)
			pf.Reasons = append(pf.Reasons, fmt.Sprintf("set mz:is_current=0 (edtf:deprecated is %q)", r.Deprecated))
		} else if len(r.SupersededBy) > 0 {
			pf := get_or_create_fix(r)
			pf.Updates["properties.mz:is_current"] = int64(0)
			pf.Reasons = append(pf.Reasons, fmt.Sprintf("set mz:is_current=0 (wof:superseded_by is %v)", r.SupersededBy))
		}
	}

	// 3. Plan wof:hierarchy[0] fixes for records with a stale hierarchy whose
	//    parent pointer itself is unambiguous.
	for _, id := range ids {
		r := records[id]

		if r.ParentID <= 0 {
			continue
		}

		// Do not rewrite hierarchies when we are not sure whether
		// wof:parent_id or wof:hierarchy is the source of truth, or when
		// wof:hierarchy is explicitly listed in wof:controlled.
		if parent_mismatch_ids[id] || missing_parent_ids[id] || r.isControlled("wof:hierarchy") {
			continue
		}

		parent, ok := records[r.ParentID]

		if !ok {
			continue
		}

		if len(r.Hierarchies) == 0 || len(parent.Hierarchies) == 0 {
			continue
		}

		parent_h := parent.Hierarchies[0]
		child_h := r.Hierarchies[0]

		changed := false
		updated_h := make(map[string]int64, len(child_h)+len(parent_h))

		// Copy the child's existing hierarchy first so its own placetype key
		// (for example "gallery_id" or "enclosure_id") is preserved.
		for k, v := range child_h {
			updated_h[k] = v
		}

		// Then copy every key from the parent's hierarchy, noting whether any
		// key was missing or had a different ID.
		for k, expected := range parent_h {
			actual, exists := updated_h[k]

			if !exists || actual != expected {
				updated_h[k] = expected
				changed = true
			}
		}

		if !changed {
			continue
		}

		// Preserve any additional hierarchy entries (index 1+) unchanged.
		new_hierarchies := make([]map[string]int64, len(r.Hierarchies))
		new_hierarchies[0] = updated_h

		for idx := 1; idx < len(r.Hierarchies); idx++ {
			new_hierarchies[idx] = r.Hierarchies[idx]
		}

		pf := get_or_create_fix(r)
		pf.Updates["properties.wof:hierarchy"] = new_hierarchies
		pf.Reasons = append(pf.Reasons, fmt.Sprintf("sync wof:hierarchy[0] from parent %d", parent.ID))
	}

	// Return planned fixes in deterministic order sorted by repo and ID.
	fix_list := make([]*plannedFix, 0, len(fixes_by_id))

	for _, pf := range fixes_by_id {
		fix_list = append(fix_list, pf)
	}

	sort.Slice(fix_list, func(i, j int) bool {
		if fix_list[i].Record.Repo != fix_list[j].Record.Repo {
			return fix_list[i].Record.Repo < fix_list[j].Record.Repo
		}

		return fix_list[i].Record.ID < fix_list[j].Record.ID
	})

	return fix_list
}

// applyFixes reads each target record from disk, applies the planned property
// updates via go-whosonfirst/v5/export so formatting and timestamps follow WOF
// conventions, and writes the updated bytes back to disk.
//
// When dry_run is true, nothing is read or written—only a description of each
// planned change is printed to stderr.
//
// Returns the number of files actually modified (or that would be modified in
// dry-run mode).
func applyFixes(ctx context.Context, fixes []*plannedFix, dry_run bool) (int, error) {

	if len(fixes) == 0 {
		return 0, nil
	}

	var ex export.Exporter
	var err error

	if !dry_run {
		ex, err = export.NewExporter(ctx, "whosonfirst://")

		if err != nil {
			return 0, fmt.Errorf("failed to create WOF exporter: %w", err)
		}
	}

	applied := 0

	for _, pf := range fixes {
		r := pf.Record

		if dry_run {
			fmt.Fprintf(os.Stderr, "[DRY-RUN] repo=%s id=%d path=%s\n", r.Repo, r.ID, r.FilePath)

			for _, reason := range pf.Reasons {
				fmt.Fprintf(os.Stderr, "          - %s\n", reason)
			}

			applied++
			continue
		}

		if r.FilePath == "" {
			return applied, fmt.Errorf("cannot fix id %d (%s): unknown file path on disk (is -iterator-uri repo://?)", r.ID, r.Path)
		}

		original_body, err := os.ReadFile(r.FilePath)

		if err != nil {
			return applied, fmt.Errorf("failed to read %s: %w", r.FilePath, err)
		}

		has_changed, assigned_body, err := export.AssignPropertiesIfChanged(ctx, original_body, pf.Updates)

		if err != nil {
			return applied, fmt.Errorf("failed to assign properties for id %d (%s): %w", r.ID, r.FilePath, err)
		}

		if !has_changed {
			continue
		}

		// ExportEdited compares original_body against assigned_body so only
		// truly edited records have wof:lastmodified bumped and formatting
		// normalized according to Who's On First rules.
		_, exported_body, err := export.ExportEdited(ctx, ex, original_body, assigned_body)

		if err != nil {
			return applied, fmt.Errorf("failed to export edited record for id %d (%s): %w", r.ID, r.FilePath, err)
		}

		err = os.WriteFile(r.FilePath, exported_body, 0644)

		if err != nil {
			return applied, fmt.Errorf("failed to write %s: %w", r.FilePath, err)
		}

		fmt.Fprintf(os.Stderr, "[FIXED] repo=%s id=%d path=%s\n", r.Repo, r.ID, r.FilePath)

		for _, reason := range pf.Reasons {
			fmt.Fprintf(os.Stderr, "        - %s\n", reason)
		}

		applied++
	}

	return applied, nil
}
