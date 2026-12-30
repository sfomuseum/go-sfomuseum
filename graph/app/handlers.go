package app

import (
	"bytes"
	"encoding/json/jsontext"
	"fmt"
	"html/template"
	"maps"
	"net/http"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"

	http_slog "github.com/aaronland/go-http/v5/slog"
	"github.com/goccy/go-graphviz"
	"github.com/sfomuseum/go-sfomuseum/v2/graph"
)

type indexTemplateVars struct {
	Title     string
	Roots     []*Record
	Conflicts []int64
}

type recordTemplateVars struct {
	TrailingSlash   bool
	Children        []*Record
	ChildCount      int
	Conflicts       []*graph.Record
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

func (app *App) handleReload(rsp http.ResponseWriter, req *http.Request) {

	if !app.reloading.CompareAndSwap(false, true) {
		http.Error(rsp, "Graph reload already in progress.", http.StatusConflict)
		return
	}
	defer app.reloading.Store(false)

	data, err := loadRecords(req.Context(), app.options)
	if err != nil {
		logger := http_slog.LoggerWithRequest(req, nil)
		logger.Error("Failed to reload graph", "error", err)
		http.Error(rsp, "Reload failed. The previous graph is still available. See the server log.", http.StatusInternalServerError)
		return
	}
	app.current.Store(data)
	target := "index"
	query := req.URL.Query()
	id, err := strconv.ParseInt(query.Get("id"), 10, 64)
	if err == nil && id >= 0 {
		query.Del("id")
		target = fmt.Sprintf("id/%d?%s", id, query.Encode())
	}
	// Keep Location relative: http.Redirect would resolve it against the
	// stripped request path and lose the host application's mount point.
	rsp.Header().Set("Location", target)
	rsp.WriteHeader(http.StatusSeeOther)
}

func (app *App) handleIndex(rsp http.ResponseWriter, req *http.Request) {

	if req.Method == http.MethodHead {
		rsp.WriteHeader(http.StatusOK)
		return
	}

	query_id := strings.TrimSpace(req.URL.Query().Get("id"))
	if app.options.StartID > 0 && req.URL.Path == "/" && !req.URL.Query().Has("id") {
		query_id = strconv.FormatInt(app.options.StartID, 10)
	}

	if query_id != "" {
		id, err := strconv.ParseInt(query_id, 10, 64)

		if err != nil || id < 0 {
			http.Error(rsp, "Expected a nonnegative Who's On First ID.", http.StatusBadRequest)
			return
		}
		rsp.Header().Set("Location", fmt.Sprintf("id/%d", id))
		rsp.WriteHeader(http.StatusFound)
		return
	}

	roots := make([]*Record, 0)

	data := app.current.Load()
	for _, rec := range data.records {
		is_root := rec.ParentID == nil || *rec.ParentID < 0 || data.records[*rec.ParentID] == nil
		if app.options.IsRoot != nil {
			is_root = app.options.IsRoot(rec)
		}
		if is_root {
			roots = append(roots, rec)
		}
	}

	sort.Slice(roots, func(i, j int) bool {
		if roots[i].displayPlacetype() != roots[j].displayPlacetype() {
			return roots[i].displayPlacetype() < roots[j].displayPlacetype()
		}

		return roots[i].Name < roots[j].Name
	})

	vars := indexTemplateVars{
		Title:     app.options.Title,
		Roots:     roots,
		Conflicts: slices.Sorted(maps.Keys(data.conflicts)),
	}

	rsp.Header().Set("Content-Type", "text/html; charset=utf-8")

	err := app.templates.ExecuteTemplate(rsp, "index.html", vars)

	if err != nil {
		logger := http_slog.LoggerWithRequest(req, nil)
		logger.Error("Failed to render index template", "error", err)
	}
}

func (app *App) handleRecord(rsp http.ResponseWriter, req *http.Request) {

	id_str := strings.TrimPrefix(req.URL.Path, "/id/")
	id_str = strings.Trim(id_str, "/")

	id, err := strconv.ParseInt(id_str, 10, 64)

	if err != nil {
		http.Error(rsp, fmt.Sprintf("invalid ID %q", id_str), http.StatusBadRequest)
		return
	}

	logger := http_slog.LoggerWithRequest(req, nil).With("id", id)
	depth := 2
	depth_str := req.URL.Query().Get("depth")

	if depth_str != "" {
		parsed, err := strconv.Atoi(depth_str)

		if err == nil && parsed >= 0 && parsed <= 10 {
			depth = parsed
		}
	}

	include_children := req.URL.Query().Get("children") == "true"

	data := app.current.Load()
	children := data.children(id)
	var nodes, list []*Record
	if include_children {
		if len(children) > app.options.MaxChildNodes {
			list = children
		} else {
			nodes = children
		}
	}
	dot := data.buildDOT(id, data.visibleIDs(id, depth, nodes))

	ctx := req.Context()

	graph, err := graphviz.ParseBytes(dot)

	if err != nil {
		logger.Error("Failed to parse DOT", "error", err)
		http.Error(rsp, "Failed to parse DOT.", http.StatusInternalServerError)
		return
	}

	defer graph.Close()

	var svg_buf bytes.Buffer

	app.gv_mu.Lock()
	err = app.gv.Render(ctx, graph, graphviz.SVG, &svg_buf)
	app.gv_mu.Unlock()

	if err != nil {
		logger.Error("Failed to render SVG", "error", err)
		http.Error(rsp, "Failed to render SVG.", http.StatusInternalServerError)
		return
	}

	rec := data.records[id]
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
			logger.Error("Failed to read raw GeoJSON", "file", rec.FilePath, "error", read_err)
		}
	}

	vars := recordTemplateVars{
		TrailingSlash:   strings.HasSuffix(req.URL.Path, "/"),
		Children:        list,
		ChildCount:      len(children),
		ID:              id,
		Title:           title,
		Depth:           depth,
		DepthMinus:      max(0, depth-1),
		DepthPlus:       min(10, depth+1),
		IncludeChildren: include_children,
		ChildrenToggle:  children_toggle,
		ChildrenLabel:   children_label,
		SVG:             template.HTML(svg_buf.String()),
		RawGeoJSON:      raw_geojson,
	}
	if data.conflicts[id] {
		vars.Conflicts = data.index.Records(id)
	}

	rsp.Header().Set("Content-Type", "text/html; charset=utf-8")

	err = app.templates.ExecuteTemplate(rsp, "record.html", vars)

	if err != nil {
		logger.Error("Failed to render record template", "error", err)
	}
}

func (app *App) handleRaw(rsp http.ResponseWriter, req *http.Request) {

	id_str := strings.TrimPrefix(req.URL.Path, "/raw/")
	id_str = strings.Trim(id_str, "/")

	id, err := strconv.ParseInt(id_str, 10, 64)

	if err != nil {
		http.Error(rsp, fmt.Sprintf("invalid ID %q", id_str), http.StatusBadRequest)
		return
	}

	data := app.current.Load()
	if data.conflicts[id] {
		http.Error(rsp, "Multiple conflicting records for this ID.", http.StatusConflict)
		return
	}
	rec, ok := data.records[id]

	if !ok || rec.FilePath == "" {
		http.NotFound(rsp, req)
		return
	}

	body, err := os.ReadFile(rec.FilePath)

	if err != nil {
		logger := http_slog.LoggerWithRequest(req, nil)
		logger.Error("Failed to read raw GeoJSON", "id", id, "file", rec.FilePath, "error", err)
		http.Error(rsp, "Failed to read raw GeoJSON.", http.StatusInternalServerError)
		return
	}

	rsp.Header().Set("Content-Type", "application/geo+json; charset=utf-8")
	_, err = rsp.Write(body)
	if err != nil {
		logger := http_slog.LoggerWithRequest(req, nil)
		logger.Error("Failed to write raw GeoJSON", "id", id, "error", err)
	}
}
