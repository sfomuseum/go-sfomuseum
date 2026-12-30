// Command sfom-arch-validate checks relationships across WOF repositories.
// Only -fix -dry-run=false can write changes.
package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sfomuseum/go-sfomuseum/v2/placetypes"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"github.com/whosonfirst/go-whosonfirst/v5/graph"
	_ "github.com/whosonfirst/go-whosonfirst/v5/iterate/git"
	wof_placetypes "github.com/whosonfirst/go-whosonfirst/v5/placetypes"
	"github.com/whosonfirst/go-whosonfirst/v5/uri"
)

type record struct {
	*graph.Record
	SFOMPlacetype string
	LogicalKey    string
	FilePath      string
	Digest        [sha256.Size]byte
}

type finding struct {
	Check      string `json:"check"`
	Severity   string `json:"severity"`
	Controlled bool   `json:"controlled,omitzero"`
	ID         int64  `json:"id"`
	Repo       string `json:"repo"`
	Placetype  string `json:"placetype,omitempty"`
	Message    string `json:"message"`
}

var checks = []string{
	"duplicate_id", "id_mismatch", "missing_parent", "parent_cycle",
	"hierarchy_parent_mismatch", "hierarchy_stale", "hierarchy_role_collision",
	"placetype_unknown", "placetype_invalid", "supersedes_missing", "supersedes_asymmetric",
	"supersedes_cycle", "is_current_inconsistent", "active_child_inactive_parent",
	"lineage_multiple_heads", "lineage_multiple_tails", "lineage_disconnected",
}

func main() {

	iterator_uri := flag.String("iterator-uri", "repo://", "WOF iterator URI.")
	format := flag.String("format", "text", "Output format: text, json or csv.")
	check := flag.String("check", "", "Restrict reporting and repairs to one check: "+strings.Join(checks, ", "))
	fix := flag.Bool("fix", false, "Plan only unambiguous mz:is_current corrections (is_current_inconsistent).")
	dry_run := flag.Bool("dry-run", true, "With -fix, preview changes instead of writing local repo:// files.")
	flag.Parse()
	if flag.NArg() == 0 || (*check != "" && !slices.Contains(checks, *check)) ||
		!slices.Contains([]string{"text", "csv", "json"}, *format) {
		flag.Usage()
		os.Exit(2)
	}
	if *fix && !*dry_run && *iterator_uri != "repo://" {
		log.Fatal("Writing corrections requires the local repo:// iterator")
	}

	ctx := context.Background()
	spec, err := placetypes.SFOMuseumPlacetypeSpecification()
	if err != nil {
		log.Fatalf("Failed to load placetypes, %v", err)
	}
	load := func() *validation {
		v, err := validate(ctx, *iterator_uri, flag.Args(), spec)
		if err != nil {
			log.Fatalf("Failed to validate records, %v", err)
		}
		return v
	}
	v := load()
	if *fix {
		plan := v.planFixes(*check)
		applied, err := applyFixes(ctx, plan, *dry_run)
		if err != nil {
			log.Fatalf("Stopped after %d of %d corrections; earlier writes were not rolled back: %v", applied, len(plan), err)
		}
		if *dry_run {
			fmt.Fprintf(os.Stderr, "Dry-run: %d record(s) would be updated.\n", len(plan))
		} else if applied > 0 {
			fmt.Fprintf(os.Stderr, "Updated %d record(s). Rechecking all sources.\n", applied)
			v = load()
		}
	}
	findings := v.report(*check)
	err = printReport(findings, len(v.documents), *format)
	if err != nil {
		log.Fatalf("Failed to write report, %v", err)
	}
	for _, f := range findings {
		if f.Severity == "error" {
			os.Exit(1)
		}
	}
}

type validation struct {
	documents []*record
	unique    map[int64]*record
	blocked   map[int64]bool
	findings  []finding
}

func (v *validation) add(r *record, check, severity, property, message string) {
	v.findings = append(v.findings, finding{
		Check: check, Severity: severity, ID: r.ID, Repo: r.Repo,
		Placetype: r.SFOMPlacetype, Message: message,
		Controlled: property != "" && slices.Contains(r.Controlled, property),
	})
}

func logicalKey(placetype string, body []byte) string {

	var id int64
	switch placetype {
	case "exhibition":
		id = gjson.GetBytes(body, "properties.sfomuseum:exhibition_id").Int()
	case "publicart":
		id = gjson.GetBytes(body, "properties.sfomuseum:object_id").Int()
	}
	if id <= 0 {
		return ""
	}
	return fmt.Sprintf("%s:%d", placetype, id)
}

func validate(ctx context.Context, iterator_uri string, sources []string, spec *wof_placetypes.WOFPlacetypeSpecification) (*validation, error) {

	v := &validation{
		unique:  make(map[int64]*record),
		blocked: make(map[int64]bool),
	}
	g, err := graph.Load(ctx, iterator_uri, sources, func(doc *graph.Record, body []byte) error {
		pt := gjson.GetBytes(body, "properties.sfomuseum:placetype").String()
		r := &record{Record: doc, SFOMPlacetype: pt, LogicalKey: logicalKey(pt, body), Digest: sha256.Sum256(body)}
		if r.IsCurrent == 1 && gjson.GetBytes(body, "properties.mz:is_current").Raw != "1" {
			v.blocked[r.ID] = true
		}
		if iterator_uri == "repo://" {
			if !filepath.IsLocal(doc.Path) {
				return fmt.Errorf("Expected a repository-relative path, got %s", doc.Path)
			}
			r.FilePath = filepath.Join(doc.Source, "data", doc.Path)
			id, _, err := uri.ParseURI(doc.Path)
			if err != nil {
				return err
			}
			if id != r.ID {
				v.blocked[id], v.blocked[r.ID] = true, true
				v.add(r, "id_mismatch", "error", "", fmt.Sprintf("filename %s disagrees with wof:id %d", doc.Path, r.ID))
			}
		}
		if doc.FeatureID != nil && *doc.FeatureID != r.ID {
			v.blocked[*doc.FeatureID], v.blocked[r.ID] = true, true
			v.add(r, "id_mismatch", "error", "", fmt.Sprintf("%s has top-level id %d but wof:id %d", doc.Path, *doc.FeatureID, r.ID))
		}
		v.documents = append(v.documents, r)
		return nil
	})
	if err != nil {
		return nil, err
	}

	conflicts := make(map[int64]bool)
	for _, r := range v.documents {
		first := v.unique[r.ID]
		if first == nil {
			v.unique[r.ID] = r
			continue
		}
		v.blocked[r.ID] = true
		severity := "error"
		if first.Source != r.Source && first.Repo != r.Repo && sameRelationships(first, r) {
			severity = "warning"
		} else {
			conflicts[r.ID] = true
		}
		v.add(r, "duplicate_id", severity, "", fmt.Sprintf("duplicate wof:id %d at %s:%s and %s:%s", r.ID, first.Source, first.Path, r.Source, r.Path))
	}
	// Never resolve a conflicting ID by repository order.
	for id := range conflicts {
		delete(v.unique, id)
	}
	for check, groups := range map[string][][]int64{
		"parent_cycle": g.ParentCycles(), "supersedes_cycle": g.SupersessionCycles(),
	} {
		participants := make(map[int64][]int64)
		for _, group := range groups {
			for _, id := range group {
				v.blocked[id] = true
				participants[id] = group
			}
		}
		for _, r := range v.documents {
			group := participants[r.ID]
			if group != nil {
				v.add(r, check, "error", "", fmt.Sprintf("cycle involving IDs %v", group))
			}
		}
	}
	for _, r := range v.documents {
		v.checkRecord(r, g, spec)
	}
	v.checkLineages()
	return v, nil
}

func sameRelationships(a, b *record) bool {
	return a.SameDeclarations(*b.Record) && a.SFOMPlacetype == b.SFOMPlacetype && a.LogicalKey == b.LogicalKey
}

func (v *validation) checkRecord(r *record, g *graph.Graph, spec *wof_placetypes.WOFPlacetypeSpecification) {

	var parent *record
	if r.ParentID != nil && *r.ParentID >= 0 {
		id := *r.ParentID
		parent = v.unique[id]
		if parent == nil && len(g.Records(id)) == 0 {
			v.add(r, "missing_parent", "warning", "wof:parent_id", fmt.Sprintf("wof:parent_id %d is not in the loaded repositories", id))
		}
		if len(r.Hierarchies) > 0 && !slices.ContainsFunc(r.Hierarchies, func(h map[string]int64) bool {
			for _, ancestor := range h {
				if ancestor == id {
					return true
				}
			}
			return false
		}) {
			v.add(r, "hierarchy_parent_mismatch", "error", "wof:hierarchy", fmt.Sprintf("wof:parent_id %d does not appear in wof:hierarchy", id))
		}
		if parent != nil {
			v.checkHierarchies(r, parent)
			if r.IsCurrent == 1 && r.Deprecated == "" && (parent.Deprecated != "" || parent.IsCurrent == 0) {
				v.add(r, "active_child_inactive_parent", "error", "mz:is_current", fmt.Sprintf("current child of parent %d (%s) with mz:is_current=%d deprecated=%q", id, parent.SFOMPlacetype, parent.IsCurrent, parent.Deprecated))
			}
		}
	}
	if r.SFOMPlacetype != "" {
		child_pt, err := spec.GetPlacetypeByName(r.SFOMPlacetype)
		if err != nil {
			v.add(r, "placetype_unknown", "warning", "sfomuseum:placetype", fmt.Sprintf("unknown sfomuseum:placetype %q", r.SFOMPlacetype))
		} else if parent != nil && parent.SFOMPlacetype != "" {
			parent_pt, err := spec.GetPlacetypeByName(parent.SFOMPlacetype)
			if err == nil && !spec.IsAncestor(child_pt, parent_pt) {
				v.add(r, "placetype_invalid", "error", "wof:parent_id", fmt.Sprintf("placetype %q cannot be parented by %q (parent %d)", r.SFOMPlacetype, parent.SFOMPlacetype, parent.ID))
			}
		}
	}
	if r.IsCurrent == 1 {
		if r.Deprecated != "" {
			v.add(r, "is_current_inconsistent", "error", "mz:is_current", fmt.Sprintf("mz:is_current is 1 even though edtf:deprecated is %q", r.Deprecated))
		}
		if len(r.SupersededBy) > 0 {
			v.add(r, "is_current_inconsistent", "error", "mz:is_current", fmt.Sprintf("mz:is_current is 1 even though wof:superseded_by is %v", r.SupersededBy))
		}
	}

	for _, forward := range []bool{false, true} {
		ids, prop, reciprocal := r.Supersedes, "wof:supersedes", "wof:superseded_by"
		if forward {
			ids, prop, reciprocal = r.SupersededBy, reciprocal, prop
		}
		for _, id := range ids {
			target := v.unique[id]
			if target == nil {
				if len(g.Records(id)) == 0 {
					v.add(r, "supersedes_missing", "warning", prop, fmt.Sprintf("%s references %d, which is not in the loaded repositories", prop, id))
				}
				continue
			}
			back := target.SupersededBy
			if forward {
				back = target.Supersedes
			}
			if !slices.Contains(back, r.ID) {
				v.add(r, "supersedes_asymmetric", "error", prop, fmt.Sprintf("lists %d in %s, but %d does not list %d in %s", id, prop, id, r.ID, reciprocal))
			}
		}
	}
}

func (v *validation) checkHierarchies(child, parent *record) {

	if len(parent.Hierarchies) == 0 {
		return
	}
	for i, h := range child.Hierarchies {
		// Do not combine keys from distinct geographic contexts. Report the
		// smallest set of differences against any single parent context.
		var best []string
		best_self := false
		for _, ph := range parent.Hierarchies {
			var differences []string
			self_only := true
			for _, key := range slices.Sorted(maps.Keys(ph)) {
				actual, ok := h[key]
				if !ok {
					self_only = false
					differences = append(differences, fmt.Sprintf("missing %s=%d", key, ph[key]))
				} else if actual != ph[key] {
					if actual != child.ID {
						self_only = false
					}
					differences = append(differences, fmt.Sprintf("%s=%d (parent has %d)", key, actual, ph[key]))
				}
			}
			if best == nil || len(differences) < len(best) || (len(differences) == len(best) && self_only && !best_self) {
				best = differences
				best_self = self_only
			}
			if len(best) == 0 {
				break
			}
		}
		if len(best) == 0 {
			continue
		}
		check, severity := "hierarchy_stale", "error"
		if best_self {
			check, severity = "hierarchy_role_collision", "warning"
		}
		v.add(child, check, severity, "wof:hierarchy", fmt.Sprintf("wof:hierarchy[%d] differs from parent %d: %s", i, parent.ID, strings.Join(best, ", ")))
	}
}

func (v *validation) checkLineages() {

	groups := make(map[string][]*record)
	for _, id := range slices.Sorted(maps.Keys(v.unique)) {
		r := v.unique[id]
		if r.LogicalKey != "" && r.Deprecated == "" {
			groups[r.LogicalKey] = append(groups[r.LogicalKey], r)
		}
	}
	for key, group := range groups {
		if len(group) < 2 {
			continue
		}
		if !connected(group) {
			v.add(group[0], "lineage_disconnected", "warning", "", fmt.Sprintf("%s has disconnected records in the loaded non-deprecated lineage", key))
		}
		var heads, tails []int64
		for _, r := range group {
			if len(r.Supersedes) == 0 {
				heads = append(heads, r.ID)
			}

			if len(r.SupersededBy) == 0 {
				tails = append(tails, r.ID)
			}
		}
		if len(heads) > 1 {
			v.add(group[0], "lineage_multiple_heads", "error", "", fmt.Sprintf("%s has %d records with no wof:supersedes: %v", key, len(heads), heads))
		}
		if len(tails) > 1 {
			v.add(group[0], "lineage_multiple_tails", "error", "", fmt.Sprintf("%s has %d records with no wof:superseded_by: %v", key, len(tails), tails))
		}
	}
}

// Direction matters for cycles, but either declaration connects two phases.
func connected(group []*record) bool {

	neighbors := make(map[int64][]int64)
	for _, r := range group {
		neighbors[r.ID] = nil
	}
	for _, r := range group {
		for _, id := range slices.Concat(r.Supersedes, r.SupersededBy) {
			_, ok := neighbors[id]
			if ok {
				neighbors[r.ID] = append(neighbors[r.ID], id)
				neighbors[id] = append(neighbors[id], r.ID)
			}
		}
	}
	queue := []int64{group[0].ID}
	for len(queue) > 0 {
		id := queue[0]
		queue = append(queue[1:], neighbors[id]...)
		delete(neighbors, id)
	}
	return len(neighbors) == 0
}

func (v *validation) report(check string) []finding {
	out := make([]finding, 0)
	for _, f := range v.findings {
		if check == "" || check == f.Check {
			out = append(out, f)
		}
	}
	slices.SortFunc(out, func(a, b finding) int {
		if a.Check != b.Check {
			return strings.Compare(a.Check, b.Check)
		}
		if a.Repo != b.Repo {
			return strings.Compare(a.Repo, b.Repo)
		}
		if a.ID != b.ID {
			return cmp.Compare(a.ID, b.ID)
		}
		return strings.Compare(a.Message, b.Message)
	})
	return out
}

func printReport(findings []finding, count int, format string) error {
	switch format {
	case "json":
		err := json.MarshalWrite(os.Stdout, findings)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(os.Stdout)
		return err
	case "csv":
		wr := csv.NewWriter(os.Stdout)
		err := wr.Write([]string{"check", "severity", "controlled", "id", "repo", "placetype", "message"})
		if err != nil {
			return err
		}
		for _, f := range findings {
			err = wr.Write([]string{f.Check, f.Severity, strconv.FormatBool(f.Controlled), strconv.FormatInt(f.ID, 10), f.Repo, f.Placetype, f.Message})
			if err != nil {
				return err
			}
		}
		wr.Flush()
		return wr.Error()
	}
	counts := make(map[string]int)
	errors_count := 0
	for _, f := range findings {
		counts[f.Check]++
		if f.Severity == "error" {
			errors_count++
		}
		tag := ""
		if f.Controlled {
			tag = " [CONTROLLED]"
		}
		fmt.Printf("[%s]%s %s repo=%s id=%d placetype=%s: %s\n", strings.ToUpper(f.Severity), tag, f.Check, f.Repo, f.ID, f.Placetype, f.Message)
	}
	fmt.Printf("\nChecked %d records: %d errors, %d warnings\n", count, errors_count, len(findings)-errors_count)
	for _, name := range slices.Sorted(maps.Keys(counts)) {
		fmt.Printf("  %-30s %d\n", name, counts[name])
	}
	return nil
}

type correction struct {
	target  *record
	reason  string
	witness *record
}

func (v *validation) planFixes(check string) []correction {

	if check != "" && check != "is_current_inconsistent" {
		return nil
	}
	// A second successor may be declared only on the newer record.
	ambiguous := make(map[int64]bool)
	for _, newer := range v.documents {
		for _, old_id := range newer.Supersedes {
			old := v.unique[old_id]
			if old != nil && !slices.Contains(old.SupersededBy, newer.ID) {
				ambiguous[old_id] = true
			}
		}
	}
	var plan []correction
	for _, id := range slices.Sorted(maps.Keys(v.unique)) {
		r := v.unique[id]
		if r.IsCurrent != 1 || r.FeatureID == nil || v.blocked[id] || slices.Contains(r.Controlled, "mz:is_current") {
			continue
		}
		if r.Deprecated != "" {
			// An unknown, approximate or future date needs editorial review.
			date, err := time.Parse(time.DateOnly, r.Deprecated)
			if err == nil && !date.After(time.Now()) {
				plan = append(plan, correction{target: r, reason: "edtf:deprecated=" + r.Deprecated})
			}
			continue
		}
		if len(r.SupersededBy) != 1 || ambiguous[id] {
			continue
		}
		next := v.unique[r.SupersededBy[0]]
		if next == nil || next.FeatureID == nil || v.blocked[next.ID] || next.Deprecated != "" || !slices.Contains(next.Supersedes, id) {
			continue
		}
		plan = append(plan, correction{target: r, witness: next, reason: fmt.Sprintf("reciprocal successor %d", next.ID)})
	}
	return plan
}

func applyFixes(ctx context.Context, plan []correction, dry_run bool) (int, error) {

	applied := 0
	for _, fix := range plan {
		if ctx.Err() != nil {
			return applied, ctx.Err()
		}
		r := fix.target
		tag := "DRY-RUN"
		if !dry_run {
			body, mode, err := snapshot(r)
			if err != nil {
				return applied, err
			}
			if fix.witness != nil {
				_, _, err = snapshot(fix.witness)
				if err != nil {
					return applied, err
				}
			}
			// A full WOF export can also rebuild hierarchy and belongsto.
			// Patch the one authorized field without normalizing the document.
			updated, err := sjson.SetBytes(body, "properties.mz:is_current", 0)
			if err != nil {
				return applied, fmt.Errorf("Failed to update %s, %w", r.FilePath, err)
			}
			err = replaceFile(r, updated, mode)
			if err != nil {
				return applied, fmt.Errorf("Failed to replace %s, %w", r.FilePath, err)
			}
			r.Digest = sha256.Sum256(updated)
			applied++
			tag = "FIXED"
		}
		fmt.Fprintf(os.Stderr, "[%s] repo=%s id=%d path=%s: mz:is_current 1 -> 0 (%s)\n", tag, r.Repo, r.ID, r.Path, fix.reason)
	}
	return applied, nil
}

func snapshot(r *record) ([]byte, os.FileMode, error) {
	info, err := os.Lstat(r.FilePath)
	if err != nil {
		return nil, 0, err
	}
	if !info.Mode().IsRegular() {
		return nil, 0, fmt.Errorf("Not a regular file: %s", r.FilePath)
	}
	body, err := os.ReadFile(r.FilePath)
	if err != nil {
		return nil, 0, err
	}
	if sha256.Sum256(body) != r.Digest {
		return nil, 0, fmt.Errorf("File changed since validation: %s", r.FilePath)
	}
	return body, info.Mode().Perm(), nil
}

func replaceFile(r *record, body []byte, mode os.FileMode) (err error) {

	tmp, err := os.CreateTemp(filepath.Dir(r.FilePath), ".sfom-arch-validate-*~")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(tmp.Name()))
		}
	}()
	err = tmp.Chmod(mode)
	if err == nil {
		_, err = tmp.Write(body)
	}
	if err == nil {
		err = tmp.Sync()
	}
	err = errors.Join(err, tmp.Close())
	if err != nil {
		return err
	}
	_, _, err = snapshot(r)
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), r.FilePath)
}
