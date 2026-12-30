// Command sfom-arch-graph loads one or more SFO Museum Who's On First data
// repositories, starts a local web server using github.com/sfomuseum/go-www-show,
// and renders clickable Graphviz SVG ego graphs for any Who's On First ID.
//
// Clicking any node in the SVG re-centers the graph on that record so you can
// walk parent/child containment and supersedes/superseded_by chains using
// standard browser navigation (including Back and Forward).
//
// Example:
//
//	go run -mod=vendor cmd/sfom-arch-graph/main.go \
//	    -id 1947304591 \
//	    work/sfomuseum-data-architecture \
//	    work/sfomuseum-data-exhibition \
//	    work/sfomuseum-data-publicart \
//	    work/sfomuseum-data-wayfinding
package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json/jsontext"
	"flag"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/whosonfirst/go-whosonfirst/v5/iterate/git"

	"github.com/goccy/go-graphviz"
	show "github.com/sfomuseum/go-www-show/v2"
	"github.com/tidwall/gjson"
	"github.com/whosonfirst/go-whosonfirst/v5/feature/properties"
	"github.com/whosonfirst/go-whosonfirst/v5/iterate"
	"github.com/whosonfirst/go-whosonfirst/v5/uri"
)

// record holds the subset of Who's On First properties needed to draw ego
// graphs and link back to each record's raw GeoJSON file on disk.
type record struct {
	ID            int64
	Name          string
	Repo          string
	Path          string
	FilePath      string
	WOFPlacetype  string
	SFOMPlacetype string
	ParentID      int64
	Hierarchies   []map[string]int64
	Supersedes    []int64
	SupersededBy  []int64
	IsCurrent     int64
	Inception     string
	Cessation     string
	Deprecated    string
}

//go:embed templates/*.html
var templates_fs embed.FS

//go:embed static
var static_fs embed.FS

type graphApp struct {
	records   map[int64]*record
	children  map[int64][]int64
	templates *template.Template
	start_id  int64
	gv        *graphviz.Graphviz
	gv_mu     sync.Mutex
}

type indexTemplateVars struct {
	Roots []*record
}

type recordTemplateVars struct {
	ID              int64
	Title           string
	Depth           int
	DepthMinus      int
	DepthPlus       int
	IncludeChildren bool
	ChildrenToggle  string
	ChildrenLabel   string
	SVG             template.HTML
	RawGeoJSON      string
}

func main() {

	var iterator_uri string
	var browser_uri string
	var host string
	var port int
	var start_id int64

	flag.StringVar(&iterator_uri, "iterator-uri", "repo://", "A valid github.com/whosonfirst/go-whosonfirst/v5/iterate URI.")
	flag.StringVar(&browser_uri, "browser-uri", "web://", "A valid github.com/sfomuseum/go-www-show browser URI.")
	flag.StringVar(&host, "host", "localhost", "Hostname for the local web server.")
	flag.IntVar(&port, "port", 0, "Port for the local web server (0 picks an available port).")
	flag.Int64Var(&start_id, "id", 0, "Optional Who's On First ID to open immediately.")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Serve clickable SVG lineage and hierarchy graphs for SFO Museum WOF records.\n\n")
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

	ctx := context.Background()

	records, children, err := loadRecords(ctx, iterator_uri, sources)

	if err != nil {
		log.Fatalf("Failed to load records, %v", err)
	}

	log.Printf("Loaded %d principal records", len(records))

	templates, err := template.ParseFS(templates_fs, "templates/*.html")

	if err != nil {
		log.Fatalf("Failed to parse HTML templates, %v", err)
	}

	gv, err := graphviz.New(ctx)

	if err != nil {
		log.Fatalf("Failed to initialize graphviz, %v", err)
	}

	defer gv.Close()

	app := &graphApp{
		records:   records,
		children:  children,
		templates: templates,
		start_id:  start_id,
		gv:        gv,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", app.handleIndex)
	mux.HandleFunc("/id/", app.handleRecord)
	mux.HandleFunc("/raw/", app.handleRaw)
	mux.Handle("/static/", http.FileServer(http.FS(static_fs)))

	browser, err := show.NewBrowser(ctx, browser_uri)

	if err != nil {
		log.Fatalf("Failed to create browser for %q, %v", browser_uri, err)
	}

	// EnsureServiceDelay must be non-zero in go-www-show/v2 so time.NewTicker
	// does not panic at startup.
	opts := &show.RunOptions{
		Host:               host,
		Port:               port,
		Mux:                mux,
		Browser:            browser,
		EnsureServiceDelay: 100 * time.Millisecond,
	}

	err = show.RunWithOptions(ctx, opts)

	if err != nil {
		log.Fatalf("Failed to run graph viewer, %v", err)
	}
}

func loadRecords(ctx context.Context, iterator_uri string, sources []string) (map[int64]*record, map[int64][]int64, error) {

	iter, err := iterate.NewIterator(ctx, iterator_uri)

	if err != nil {
		return nil, nil, fmt.Errorf("failed to create iterator: %w", err)
	}

	records := make(map[int64]*record)
	children := make(map[int64][]int64)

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

			candidate_path := filepath.Join(source, "data", rec.Path)
			_, stat_err := os.Stat(candidate_path)

			if stat_err == nil {
				r.FilePath = candidate_path
			}

			records[r.ID] = r

			if r.ParentID > 0 {
				children[r.ParentID] = append(children[r.ParentID], r.ID)
			}
		}
	}

	for parent_id, list := range children {
		sort.Slice(list, func(i, j int) bool {
			return list[i] < list[j]
		})
		children[parent_id] = list
	}

	return records, children, nil
}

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

	r := &record{
		ID:            id,
		Name:          name,
		Repo:          repo,
		Path:          path,
		WOFPlacetype:  wof_pt,
		SFOMPlacetype: sfom_pt,
		ParentID:      parent_id,
		Hierarchies:   properties.Hierarchies(body),
		Supersedes:    int64Slice(body, "properties.wof:supersedes"),
		SupersededBy:  int64Slice(body, "properties.wof:superseded_by"),
		IsCurrent:     is_current,
		Inception:     inception,
		Cessation:     cessation,
		Deprecated:    deprecated,
	}

	return r, nil
}

func int64Slice(body []byte, path string) []int64 {

	out := make([]int64, 0)
	rsp := gjson.GetBytes(body, path)

	for _, item := range rsp.Array() {
		out = append(out, item.Int())
	}

	return out
}

func (app *graphApp) handleIndex(w http.ResponseWriter, r *http.Request) {

	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}

	if app.start_id > 0 {
		target := fmt.Sprintf("/id/%d", app.start_id)
		http.Redirect(w, r, target, http.StatusFound)
		return
	}

	query_id := strings.TrimSpace(r.URL.Query().Get("id"))

	if query_id != "" {
		id, err := strconv.ParseInt(query_id, 10, 64)

		if err == nil {
			target := fmt.Sprintf("/id/%d", id)
			http.Redirect(w, r, target, http.StatusFound)
			return
		}
	}

	roots := make([]*record, 0)

	for _, rec := range app.records {
		if rec.IsCurrent == 1 && (rec.SFOMPlacetype == "airport" || rec.SFOMPlacetype == "terminal" || rec.SFOMPlacetype == "building") {
			roots = append(roots, rec)
		}
	}

	sort.Slice(roots, func(i, j int) bool {
		if roots[i].SFOMPlacetype != roots[j].SFOMPlacetype {
			return roots[i].SFOMPlacetype < roots[j].SFOMPlacetype
		}

		return roots[i].Name < roots[j].Name
	})

	vars := indexTemplateVars{
		Roots: roots,
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")

	err := app.templates.ExecuteTemplate(w, "index.html", vars)

	if err != nil {
		log.Printf("Failed to render index template: %v", err)
	}
}

func (app *graphApp) handleRecord(w http.ResponseWriter, r *http.Request) {

	id_str := strings.TrimPrefix(r.URL.Path, "/id/")
	id_str = strings.Trim(id_str, "/")

	id, err := strconv.ParseInt(id_str, 10, 64)

	if err != nil {
		http.Error(w, fmt.Sprintf("invalid ID %q", id_str), http.StatusBadRequest)
		return
	}

	depth := 2
	depth_str := r.URL.Query().Get("depth")

	if depth_str != "" {
		parsed, err := strconv.Atoi(depth_str)

		if err == nil && parsed >= 0 && parsed <= 10 {
			depth = parsed
		}
	}

	include_children := r.URL.Query().Get("children") == "true"

	dot := app.buildDOT(id, depth, include_children)

	ctx := r.Context()

	graph, err := graphviz.ParseBytes(dot)

	if err != nil {
		http.Error(w, fmt.Sprintf("failed to parse DOT: %v", err), http.StatusInternalServerError)
		return
	}

	defer graph.Close()

	var svg_buf bytes.Buffer

	app.gv_mu.Lock()
	err = app.gv.Render(ctx, graph, graphviz.SVG, &svg_buf)
	app.gv_mu.Unlock()

	if err != nil {
		http.Error(w, fmt.Sprintf("failed to render SVG: %v", err), http.StatusInternalServerError)
		return
	}

	rec := app.records[id]
	title := fmt.Sprintf("%d", id)

	if rec != nil && rec.Name != "" {
		title = fmt.Sprintf("%d — %s", id, rec.Name)
	}

	children_toggle := "true"
	children_label := "Show children"

	if include_children {
		children_toggle = "false"
		children_label = "Hide children"
	}

	raw_geojson := ""

	if rec != nil && rec.FilePath != "" {
		body, read_err := os.ReadFile(rec.FilePath)

		if read_err == nil {
			val := jsontext.Value(body)
			indent_err := val.Indent(jsontext.WithIndent("  "))

			if indent_err == nil {
				raw_geojson = string(val)
			} else {
				raw_geojson = string(body)
			}
		} else {
			log.Printf("Failed to read raw GeoJSON for %d (%s): %v", id, rec.FilePath, read_err)
		}
	}

	vars := recordTemplateVars{
		ID:              id,
		Title:           title,
		Depth:           depth,
		DepthMinus:      maxInt(0, depth-1),
		DepthPlus:       minInt(10, depth+1),
		IncludeChildren: include_children,
		ChildrenToggle:  children_toggle,
		ChildrenLabel:   children_label,
		SVG:             template.HTML(svg_buf.String()),
		RawGeoJSON:      raw_geojson,
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")

	err = app.templates.ExecuteTemplate(w, "record.html", vars)

	if err != nil {
		log.Printf("Failed to render record template for %d: %v", id, err)
	}
}

func (app *graphApp) handleRaw(w http.ResponseWriter, r *http.Request) {

	id_str := strings.TrimPrefix(r.URL.Path, "/raw/")
	id_str = strings.Trim(id_str, "/")

	id, err := strconv.ParseInt(id_str, 10, 64)

	if err != nil {
		http.Error(w, fmt.Sprintf("invalid ID %q", id_str), http.StatusBadRequest)
		return
	}

	rec, ok := app.records[id]

	if !ok || rec.FilePath == "" {
		http.NotFound(w, r)
		return
	}

	body, err := os.ReadFile(rec.FilePath)

	if err != nil {
		http.Error(w, fmt.Sprintf("failed to read file: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/geo+json; charset=utf-8")
	w.Write(body)
}

func (app *graphApp) buildDOT(center_id int64, depth int, include_children bool) []byte {

	visible := make(map[int64]bool)
	visited := make(map[int64]bool)

	type queue_item struct {
		id   int64
		dist int
	}

	queue := []queue_item{{id: center_id, dist: 0}}
	visible[center_id] = true
	visited[center_id] = true

	for len(queue) > 0 {
		item := queue[0]
		queue = queue[1:]

		if item.dist >= depth {
			continue
		}

		rec, ok := app.records[item.id]

		if !ok {
			continue
		}

		neighbors := make([]int64, 0)

		if rec.ParentID > 0 {
			neighbors = append(neighbors, rec.ParentID)
		}

		for _, id := range rec.Supersedes {
			neighbors = append(neighbors, id)
		}

		for _, id := range rec.SupersededBy {
			neighbors = append(neighbors, id)
		}

		if include_children && item.id == center_id {
			for _, id := range app.children[item.id] {
				neighbors = append(neighbors, id)
			}
		}

		for _, next_id := range neighbors {
			visible[next_id] = true

			if !visited[next_id] {
				visited[next_id] = true
				queue = append(queue, queue_item{id: next_id, dist: item.dist + 1})
			}
		}
	}

	// Walk wof:parent_id upward for every visible node so parallel lineages
	// (such as superseded terminals and concourses) always connect all the way
	// up to the airport/campus root. The edge pass below automatically draws
	// parent and supersession edges between all visible nodes.
	parent_queue := make([]int64, 0, len(visible))

	for id := range visible {
		parent_queue = append(parent_queue, id)
	}

	for len(parent_queue) > 0 {
		id := parent_queue[0]
		parent_queue = parent_queue[1:]

		rec, ok := app.records[id]

		if !ok || rec.ParentID <= 0 {
			continue
		}

		if rec.SFOMPlacetype == "airport" || rec.WOFPlacetype == "campus" {
			continue
		}

		if visible[rec.ParentID] {
			continue
		}

		visible[rec.ParentID] = true
		parent_queue = append(parent_queue, rec.ParentID)
	}

	ids := make([]int64, 0, len(visible))

	for id := range visible {
		ids = append(ids, id)
	}

	sort.Slice(ids, func(i, j int) bool {
		return ids[i] < ids[j]
	})

	var buf bytes.Buffer

	fmt.Fprintln(&buf, "digraph ego {")
	fmt.Fprintln(&buf, "  graph [rankdir=BT, splines=ortho, nodesep=0.5, ranksep=0.65, pad=0.35];")
	fmt.Fprintln(&buf, "  node [shape=box, style=\"rounded,filled\", fontname=\"Helvetica\", fontsize=10, penwidth=1.6];")
	fmt.Fprintln(&buf, "  edge [arrowsize=0.65];")

	// Helper returning the placetype key used to group nodes onto the same rank.
	placetypeKey := func(id int64) string {
		rec, ok := app.records[id]
		if !ok {
			return ""
		}
		if rec.SFOMPlacetype != "" {
			return rec.SFOMPlacetype
		}
		return rec.WOFPlacetype
	}

	// Build each rank=same placetype group ordered oldest -> newest along
	// superseded_by chains (falling back to inception date, then ID) so that
	// superseded_by arrows read left-to-right.
	by_placetype := make(map[string][]int64)

	for _, id := range ids {
		pt_key := placetypeKey(id)

		if pt_key == "" {
			continue
		}

		by_placetype[pt_key] = append(by_placetype[pt_key], id)
	}

	pt_keys := make([]string, 0, len(by_placetype))

	for k := range by_placetype {
		pt_keys = append(pt_keys, k)
	}

	sort.Strings(pt_keys)

	order_index := make(map[int64]int)

	for _, k := range pt_keys {
		group := by_placetype[k]

		if len(group) < 2 {
			continue
		}

		in_group := make(map[int64]bool, len(group))
		for _, id := range group {
			in_group[id] = true
		}

		// Topological sort along same-group superseded_by edges (with Kahn's
		// algorithm, picking the earliest inception / smallest ID first).
		indegree := make(map[int64]int, len(group))
		adj := make(map[int64][]int64, len(group))

		for _, id := range group {
			indegree[id] = 0
		}

		for _, id := range group {
			rec := app.records[id]
			for _, next_id := range rec.SupersededBy {
				if in_group[next_id] && next_id != id {
					adj[id] = append(adj[id], next_id)
					indegree[next_id]++
				}
			}
		}

		lessNode := func(a, b int64) bool {
			ra := app.records[a]
			rb := app.records[b]
			if ra.Inception != rb.Inception {
				return ra.Inception < rb.Inception
			}
			return a < b
		}

		ordered := make([]int64, 0, len(group))
		ready := make([]int64, 0, len(group))

		for _, id := range group {
			if indegree[id] == 0 {
				ready = append(ready, id)
			}
		}

		for len(ready) > 0 {
			sort.Slice(ready, func(i, j int) bool {
				return lessNode(ready[i], ready[j])
			})
			cur := ready[0]
			ready = ready[1:]
			ordered = append(ordered, cur)

			for _, next_id := range adj[cur] {
				indegree[next_id]--
				if indegree[next_id] == 0 {
					ready = append(ready, next_id)
				}
			}
		}

		// Append any remaining nodes (in case of a cycle) deterministically.
		if len(ordered) < len(group) {
			seen := make(map[int64]bool, len(ordered))
			for _, id := range ordered {
				seen[id] = true
			}
			rest := make([]int64, 0)
			for _, id := range group {
				if !seen[id] {
					rest = append(rest, id)
				}
			}
			sort.Slice(rest, func(i, j int) bool {
				return lessNode(rest[i], rest[j])
			})
			ordered = append(ordered, rest...)
		}

		by_placetype[k] = ordered
		for idx, id := range ordered {
			order_index[id] = idx
		}
	}

	// Emit nodes ordered by rank group position first so Graphviz's initial
	// left-to-right placement matches supersession chronology.
	node_order := slices.Clone(ids)
	sort.Slice(node_order, func(i, j int) bool {
		ki := placetypeKey(node_order[i])
		kj := placetypeKey(node_order[j])
		if ki == kj {
			oi, oki := order_index[node_order[i]]
			oj, okj := order_index[node_order[j]]
			if oki && okj && oi != oj {
				return oi < oj
			}
		}
		return node_order[i] < node_order[j]
	})

	for _, id := range node_order {
		rec, ok := app.records[id]
		is_center := id == center_id

		if !ok {
			label := fmt.Sprintf("%d\n(missing / external)", id)
			fmt.Fprintf(&buf, "  %q [label=%q, color=\"#b45309\", fillcolor=\"#fffbeb\", style=\"rounded,dotted,filled\", URL=\"/id/%d\"];\n", nodeID(id), label, id)
			continue
		}

		pt := rec.WOFPlacetype

		if rec.SFOMPlacetype != "" && rec.WOFPlacetype != "" && rec.SFOMPlacetype != rec.WOFPlacetype {
			pt = fmt.Sprintf("%s (%s)", rec.SFOMPlacetype, rec.WOFPlacetype)
		} else if rec.SFOMPlacetype != "" {
			pt = rec.SFOMPlacetype
		}

		dates := fmt.Sprintf("%s – %s", rec.Inception, rec.Cessation)
		label := fmt.Sprintf("%d\n%s\n%s\n%s", rec.ID, rec.Name, pt, dates)

		color := "#1d4ed8"
		fill := "#ffffff"
		style := "rounded,filled"

		if rec.Deprecated != "" {
			label = fmt.Sprintf("%s\ndeprecated: %s", label, rec.Deprecated)
			color = "#dc2626"
			fill = "#fef2f2"
			style = "rounded,dashed,filled"
		} else if rec.IsCurrent == 0 {
			color = "#6b7280"
			fill = "#f9fafb"
			style = "rounded,dashed,filled"
		}

		if is_center {
			fill = "#eff6ff"
		}

		penwidth := "1.6"

		if is_center {
			penwidth = "2.8"
		}

		fmt.Fprintf(&buf, "  %q [label=%q, color=%q, fillcolor=%q, style=%q, penwidth=%s, URL=\"/id/%d\"];\n",
			nodeID(id), label, color, fill, style, penwidth, id)
	}

	for _, id := range node_order {
		rec, ok := app.records[id]

		if !ok {
			continue
		}

		if rec.ParentID > 0 && visible[rec.ParentID] {
			fmt.Fprintf(&buf, "  %q -> %q [color=\"#111827\", penwidth=1.4];\n", nodeID(id), nodeID(rec.ParentID))
		}

		pt_key := placetypeKey(id)

		for _, next_id := range rec.SupersededBy {
			if !visible[next_id] {
				continue
			}

			if pt_key != "" && pt_key == placetypeKey(next_id) {
				fmt.Fprintf(&buf, "  %q -> %q [color=\"#2563eb\", penwidth=1.2, weight=10];\n", nodeID(id), nodeID(next_id))
			} else {
				fmt.Fprintf(&buf, "  %q -> %q [color=\"#2563eb\", penwidth=1.2, constraint=false];\n", nodeID(id), nodeID(next_id))
			}
		}

		for _, prev_id := range rec.Supersedes {
			if visible[prev_id] {
				fmt.Fprintf(&buf, "  %q -> %q [color=\"#64748b\", style=dashed, penwidth=1.0, arrowsize=0.55, constraint=false];\n", nodeID(id), nodeID(prev_id))
			}
		}
	}

	// Emit rank=same groups in the topologically sorted left-to-right order.
	for _, k := range pt_keys {
		group := by_placetype[k]

		if len(group) < 2 {
			continue
		}

		fmt.Fprint(&buf, "  { rank=same;")

		for _, id := range group {
			fmt.Fprintf(&buf, " %q;", nodeID(id))
		}

		fmt.Fprintln(&buf, " }")
	}

	fmt.Fprintln(&buf, "}")

	return buf.Bytes()
}

func nodeID(id int64) string {
	return fmt.Sprintf("n%d", id)
}

func maxInt(a int, b int) int {
	if a > b {
		return a
	}

	return b
}

func minInt(a int, b int) int {
	if a < b {
		return a
	}

	return b
}
