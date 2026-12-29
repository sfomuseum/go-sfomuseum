// Command sfom-placetypes-render-spec renders the SFO Museum placetype
// specification as a Graphviz PNG or JPEG image with configurable layout
// options to keep edges tidy and readable.
package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"flag"
	"fmt"
	"image/jpeg"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/goccy/go-graphviz"
	"github.com/sfomuseum/go-sfomuseum/v2/placetypes"
	wof_placetypes "github.com/whosonfirst/go-whosonfirst/v5/placetypes"
)

type edge struct {
	from    string
	to      string
	primary bool
}

type concordanceFile struct {
	Name         string            `json:"sfomuseum:name"`
	Concordances map[string]string `json:"sfomuseum:concordances"`
}

func main() {

	var output_path string
	var splines string
	var concentrate bool
	var nodesep float64
	var ranksep float64
	var reduce_edges bool
	var cluster_mode string
	var concordances_dir string
	var stagger int

	flag.StringVar(&output_path, "path", "placetypes.png", "Output image path (.png, .jpg, or .jpeg).")
	flag.StringVar(&splines, "splines", "ortho", "Graphviz splines mode: 'ortho', 'polyline', 'spline', or 'line'.")
	flag.BoolVar(&concentrate, "concentrate", true, "Merge parallel edge segments using Graphviz concentrate=true.")
	flag.Float64Var(&nodesep, "nodesep", 0.9, "Minimum horizontal space between nodes in inches.")
	flag.Float64Var(&ranksep, "ranksep", 0.75, "Minimum vertical space between ranks in inches.")
	flag.BoolVar(&reduce_edges, "reduce-edges", true, "Hide redundant direct edges already implied by a longer parent path.")
	flag.StringVar(&cluster_mode, "cluster", "source", "Cluster nodes by: 'source', 'role', or 'none'.")
	flag.StringVar(&concordances_dir, "concordances-dir", "work/sfomuseum-placetypes/placetypes", "Directory of sfomuseum-placetypes JSON files used to draw pale dotted links to WOF equivalents. Set to empty string to disable.")
	flag.IntVar(&stagger, "stagger", 5, "Stack disconnected nodes inside each cluster into vertical columns up to this length. Set to 0 to disable.")

	flag.Parse()

	ext := strings.ToLower(strings.TrimLeft(filepath.Ext(output_path), "."))

	if ext != "png" && ext != "jpg" && ext != "jpeg" {
		log.Fatalf("Invalid or unsupported format %q: expected png, jpg, or jpeg", ext)
	}

	if cluster_mode != "role" && cluster_mode != "source" && cluster_mode != "none" {
		log.Fatalf("Invalid -cluster %q: expected 'role', 'source', or 'none'", cluster_mode)
	}

	spec, err := placetypes.SFOMuseumPlacetypeSpecification()

	if err != nil {
		log.Fatalf("Failed to load specification, %v", err)
	}

	wof_spec, err := wof_placetypes.DefaultWOFPlacetypeSpecification()

	if err != nil {
		log.Fatalf("Failed to load default WOF specification, %v", err)
	}

	concordances := make([]edge, 0)

	if concordances_dir != "" {
		concordances, err = loadConcordances(concordances_dir)

		if err != nil {
			log.Fatalf("Failed to load concordances from %s, %v", concordances_dir, err)
		}
	}

	dot, err := buildDOT(spec, wof_spec, splines, concentrate, nodesep, ranksep, reduce_edges, cluster_mode, concordances, stagger)

	if err != nil {
		log.Fatalf("Failed to build DOT graph, %v", err)
	}

	ctx := context.Background()

	gv, err := graphviz.New(ctx)

	if err != nil {
		log.Fatalf("Failed to create graphviz renderer, %v", err)
	}

	defer gv.Close()

	graph, err := graphviz.ParseBytes(dot)

	if err != nil {
		log.Fatalf("Failed to parse DOT graph, %v", err)
	}

	im, err := gv.RenderImage(ctx, graph)

	if err != nil {
		log.Fatalf("Failed to render DOT graph, %v", err)
	}

	wr, err := os.Create(output_path)

	if err != nil {
		log.Fatalf("Failed to create %s, %v", output_path, err)
	}

	if ext == "png" {
		err = png.Encode(wr, im)
	} else {
		opts := &jpeg.Options{
			Quality: 90,
		}

		err = jpeg.Encode(wr, im, opts)
	}

	if err != nil {
		wr.Close()
		log.Fatalf("Failed to encode image to %s, %v", output_path, err)
	}

	err = wr.Close()

	if err != nil {
		log.Fatalf("Failed to close %s, %v", output_path, err)
	}
}

// buildDOT constructs a Graphviz digraph for spec with tidy layout defaults,
// optional transitive edge reduction, and optional clustering.
func buildDOT(
	spec *wof_placetypes.WOFPlacetypeSpecification,
	wof_spec *wof_placetypes.WOFPlacetypeSpecification,
	splines string,
	concentrate bool,
	nodesep float64,
	ranksep float64,
	reduce_edges bool,
	cluster_mode string,
	concordances []edge,
	stagger int,
) ([]byte, error) {

	roles := wof_placetypes.AllRoles()

	pts, err := spec.PlacetypesForRoles(roles)

	if err != nil {
		return nil, fmt.Errorf("failed to list placetypes: %w", err)
	}

	// Build a lookup set of core WOF placetype names so source clustering can
	// separate core WOF types from SFO Museum extensions.
	core_names := make(map[string]bool)
	core_pts, err := wof_spec.PlacetypesForRoles(roles)

	if err != nil {
		return nil, fmt.Errorf("failed to list core WOF placetypes: %w", err)
	}

	for _, pt := range core_pts {
		core_names[pt.Name] = true
	}

	// Collect direct parent edges (child -> parent) preserving the spec's
	// declared parent preference order so index 0 is the principal parent.
	parents_map := make(map[string][]string)
	names := make([]string, 0, len(pts))
	role_by_name := make(map[string]string)

	for _, pt := range pts {
		names = append(names, pt.Name)
		role_by_name[pt.Name] = pt.Role

		direct_parents := spec.ParentsForRoles(pt, roles)
		parent_names := make([]string, 0, len(direct_parents))

		for _, parent_pt := range direct_parents {
			parent_names = append(parent_names, parent_pt.Name)
		}

		parents_map[pt.Name] = parent_names
	}

	sort.Strings(names)

	edges := make([]edge, 0)
	shortcut_edges := make([]edge, 0)

	for _, child := range names {
		parent_names := parents_map[child]

		for idx, parent := range parent_names {
			is_primary := idx == 0

			if reduce_edges && isReachableWithoutEdge(parents_map, child, parent) {
				shortcut_edges = append(shortcut_edges, edge{
					from:    child,
					to:      parent,
					primary: is_primary,
				})
				continue
			}

			edges = append(edges, edge{
				from:    child,
				to:      parent,
				primary: is_primary,
			})
		}
	}

	var buf bytes.Buffer

	fmt.Fprintln(&buf, "digraph placetypes {")
	fmt.Fprintf(&buf, "  graph [rankdir=BT, splines=%s, concentrate=%t, nodesep=%.2f, ranksep=%.2f, pad=0.6];\n", splines, concentrate, nodesep, ranksep)
	fmt.Fprintln(&buf, "  node [shape=box, style=rounded, penwidth=1.8, fontname=\"Helvetica\", fontsize=11];")
	fmt.Fprintln(&buf, "  edge [arrowsize=0.7];")

	if cluster_mode == "role" {
		writeClustersByRole(&buf, names, role_by_name)
	} else if cluster_mode == "source" {
		writeClustersBySource(&buf, names, core_names, role_by_name, edges, stagger)
	} else {
		for _, name := range names {
			fmt.Fprintf(&buf, "  %q [color=%q];\n", name, roleColor(role_by_name[name]))
		}
	}

	for _, e := range shortcut_edges {
		fmt.Fprintf(&buf, "  %q -> %q [style=dashed, color=\"#d1d5db\", penwidth=0.9, arrowsize=0.55, constraint=false];\n", e.from, e.to)
	}

	for _, e := range edges {
		if e.primary {
			fmt.Fprintf(&buf, "  %q -> %q [color=\"#111827\", penwidth=1.4];\n", e.from, e.to)
		} else {
			fmt.Fprintf(&buf, "  %q -> %q [color=\"#9ca3af\", penwidth=1.0];\n", e.from, e.to)
		}
	}

	node_set := make(map[string]bool, len(names))

	for _, name := range names {
		node_set[name] = true
	}

	for _, c := range concordances {
		if !node_set[c.from] || !node_set[c.to] {
			continue
		}

		fmt.Fprintf(&buf, "  %q -> %q [style=dotted, color=\"#15803d\", penwidth=1.2, arrowsize=0.6, constraint=false];\n", c.from, c.to)
	}

	writeLegend(&buf)

	fmt.Fprintln(&buf, "}")

	return buf.Bytes(), nil
}

// writeLegend adds a compact key showing the three role outline colors.
func writeLegend(buf *bytes.Buffer) {

	fmt.Fprintln(buf, "  subgraph cluster_legend {")
	fmt.Fprintln(buf, "    label=\"Roles\";")
	fmt.Fprintln(buf, "    style=rounded;")
	fmt.Fprintln(buf, "    color=\"#cbd5e1\";")
	fmt.Fprintln(buf, "    fontname=\"Helvetica\";")
	fmt.Fprintln(buf, "    fontsize=10;")
	fmt.Fprintf(buf, "    \"legend_common\" [label=\"common\", color=%q];\n", roleColor("common"))
	fmt.Fprintf(buf, "    \"legend_common_optional\" [label=\"common_optional\", color=%q];\n", roleColor("common_optional"))
	fmt.Fprintf(buf, "    \"legend_optional\" [label=\"optional\", color=%q];\n", roleColor("optional"))
	fmt.Fprintln(buf, "    \"legend_optional\" -> \"legend_common_optional\" -> \"legend_common\" [style=invis];")
	fmt.Fprintln(buf, "  }")
}

// loadConcordances reads *.json files from dir and returns deterministic edges
// mapping each SFO Museum placetype name to its sfomuseum:concordances wof:placetype.
func loadConcordances(dir string) ([]edge, error) {

	pattern := filepath.Join(dir, "*.json")
	matches, err := filepath.Glob(pattern)

	if err != nil {
		return nil, fmt.Errorf("failed to glob %s: %w", pattern, err)
	}

	sort.Strings(matches)

	out := make([]edge, 0)

	for _, path := range matches {
		body, err := os.ReadFile(path)

		if err != nil {
			return nil, fmt.Errorf("failed to read %s: %w", path, err)
		}

		var cf concordanceFile
		err = json.Unmarshal(body, &cf)

		if err != nil {
			return nil, fmt.Errorf("failed to unmarshal %s: %w", path, err)
		}

		wof_name := cf.Concordances["wof:placetype"]

		if cf.Name == "" || wof_name == "" {
			continue
		}

		out = append(out, edge{
			from: cf.Name,
			to:   wof_name,
		})
	}

	return out, nil
}

// isReachableWithoutEdge reports whether target can still be reached from start
// by following parent edges while skipping the direct edge start -> target.
// Used to drop redundant skip edges during transitive reduction.
func isReachableWithoutEdge(parents_map map[string][]string, start string, target string) bool {

	visited := make(map[string]bool)
	stack := make([]string, 0)

	for _, next := range parents_map[start] {
		if next == target {
			continue
		}

		stack = append(stack, next)
	}

	for len(stack) > 0 {
		last := len(stack) - 1
		current := stack[last]
		stack = stack[:last]

		if current == target {
			return true
		}

		if visited[current] {
			continue
		}

		visited[current] = true

		for _, next := range parents_map[current] {
			if !visited[next] {
				stack = append(stack, next)
			}
		}
	}

	return false
}

// roleColor returns a distinct outline color for each placetype role.
func roleColor(role string) string {

	switch role {
	case "common":
		return "#1d4ed8"
	case "common_optional":
		return "#0f766e"
	case "optional":
		return "#b45309"
	default:
		return "#666666"
	}
}

func writeClustersByRole(buf *bytes.Buffer, names []string, role_by_name map[string]string) {

	groups := make(map[string][]string)

	for _, name := range names {
		role := role_by_name[name]
		groups[role] = append(groups[role], name)
	}

	role_order := []string{"common", "common_optional", "optional"}

	for _, role := range role_order {
		members := groups[role]

		if len(members) == 0 {
			continue
		}

		color := roleColor(role)

		fmt.Fprintf(buf, "  subgraph cluster_%s {\n", role)
		fmt.Fprintf(buf, "    label=%q;\n", role)
		fmt.Fprintln(buf, "    style=dashed;")
		fmt.Fprintf(buf, "    color=%q;\n", color)

		for _, name := range members {
			fmt.Fprintf(buf, "    %q [color=%q];\n", name, color)
		}

		fmt.Fprintln(buf, "  }")
	}
}

func writeClustersBySource(buf *bytes.Buffer, names []string, core_names map[string]bool, role_by_name map[string]string, edges []edge, stagger int) {

	core := make([]string, 0)
	sfom := make([]string, 0)

	for _, name := range names {
		if core_names[name] {
			core = append(core, name)
		} else {
			sfom = append(sfom, name)
		}
	}

	// Build a set of nodes that participate in hierarchy edges inside the same
	// cluster so we can stack unconnected nodes into vertical columns.
	core_connected := make(map[string]bool)
	sfom_connected := make(map[string]bool)

	for _, e := range edges {
		if core_names[e.from] && core_names[e.to] {
			core_connected[e.from] = true
			core_connected[e.to] = true
		} else if !core_names[e.from] && !core_names[e.to] {
			sfom_connected[e.from] = true
			sfom_connected[e.to] = true
		}
	}

	if len(core) > 0 {
		fmt.Fprintln(buf, "  subgraph cluster_wof {")
		fmt.Fprintln(buf, "    label=\"Who's On First\";")
		fmt.Fprintln(buf, "    style=dashed;")
		fmt.Fprintln(buf, "    color=\"#999999\";")

		for _, name := range core {
			fmt.Fprintf(buf, "    %q [color=%q];\n", name, roleColor(role_by_name[name]))
		}

		writeClusterStagger(buf, core, core_connected, stagger)
		fmt.Fprintln(buf, "  }")
	}

	if len(sfom) > 0 {
		fmt.Fprintln(buf, "  subgraph cluster_sfomuseum {")
		fmt.Fprintln(buf, "    label=\"SFO Museum\";")
		fmt.Fprintln(buf, "    style=dashed;")
		fmt.Fprintln(buf, "    color=\"#666666\";")

		for _, name := range sfom {
			fmt.Fprintf(buf, "    %q [color=%q];\n", name, roleColor(role_by_name[name]))
		}

		writeClusterStagger(buf, sfom, sfom_connected, stagger)
		fmt.Fprintln(buf, "  }")
	}
}

func writeClusterStagger(buf *bytes.Buffer, members []string, connected map[string]bool, stagger int) {

	if stagger <= 1 {
		return
	}

	orphans := make([]string, 0)

	for _, name := range members {
		if !connected[name] {
			orphans = append(orphans, name)
		}
	}

	for i := 0; i+1 < len(orphans); i++ {
		if (i+1)%stagger == 0 {
			continue
		}

		fmt.Fprintf(buf, "    %q -> %q [style=invis];\n", orphans[i], orphans[i+1])
	}
}
