package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFeature(t *testing.T, source string, id, parent int) {

	t.Helper()
	dir := filepath.Join(source, "data")
	err := os.MkdirAll(dir, 0755)
	if err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"type":"Feature","id":%d,"properties":{"wof:id":%d,"wof:name":"Feature %d","wof:parent_id":%d},"geometry":null}`, id, id, id, parent)
	err = os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.geojson", id)), []byte(body), 0600)
	if err != nil {
		t.Fatal(err)
	}
}

func TestViewer(t *testing.T) {

	repo := t.TempDir()
	writeFeature(t, repo, 0, -1)
	for i := 1; i <= defaultMaxChildNodes; i++ {
		writeFeature(t, repo, i, 0)
	}
	app, err := NewApp(t.Context(), Options{Sources: []string{repo}})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	request := func(method, path string, status int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest(method, path, nil))
		if w.Code != status {
			t.Fatalf("%s %s: got %d: %.300s", method, path, w.Code, w.Body.String())
		}
		return w
	}
	index := request("GET", "/", 200).Body.String()
	if !strings.Contains(index, `name="id"`) || !strings.Contains(index, `action="reload"`) || !strings.Contains(index, `href="id/0"`) {
		t.Fatal("Missing index navigation")
	}
	if request("GET", "/index?id=0", 302).Header().Get("Location") != "id/0" {
		t.Fatal("Startup ID overrode navigation")
	}
	const path = "/id/0?children=true&depth=1"
	const reload = "/reload?id=0&depth=1&children=true"
	page := request("GET", path, 200).Body.String()
	if !strings.Contains(page, `action="reload?id=0&amp;depth=1&amp;children=true"`) || !strings.Contains(page, "Feature 10") || strings.Contains(page, `class="children"`) {
		t.Fatal("Expected child nodes and a reload form preserving the view")
	}
	writeFeature(t, repo, defaultMaxChildNodes+1, 0)
	request("GET", "/reload", http.StatusMethodNotAllowed)
	redirect := request("POST", reload, http.StatusSeeOther)
	if redirect.Header().Get("Location") != strings.TrimPrefix(path, "/") {
		t.Fatalf("Lost view: %s", redirect.Header().Get("Location"))
	}
	page = request("GET", path, 200).Body.String()
	nodes := strings.Index(page, `id="graph-pane"`)
	children := strings.Index(page, `class="children"`)
	sidebar := strings.Index(page, `class="sidebar"`)
	if nodes < 0 || children <= nodes || sidebar <= children {
		t.Fatal("Expected the child list between the graph and sidebar")
	}
	if strings.Count(page, `<li><a href="id/`) != defaultMaxChildNodes+1 || strings.Contains(page, `xlink:href="id/10"`) {
		t.Fatal("Expected linked children instead of child nodes")
	}
	if strings.Contains(request("GET", "/id/0", 200).Body.String(), `class="children"`) {
		t.Fatal("Child list visible without requesting children")
	}
	previous := app.current.Load()
	err = os.WriteFile(filepath.Join(repo, "data", "99.geojson"), []byte("{"), 0600)
	if err != nil {
		t.Fatal(err)
	}
	request("POST", reload, 500)
	if app.current.Load() != previous {
		t.Fatal("Failed reload replaced the working graph")
	}
}

func TestDuplicateChildren(t *testing.T) {

	a, b := t.TempDir(), t.TempDir()
	writeFeature(t, a, 1, 0)
	writeFeature(t, b, 1, 0)
	writeFeature(t, a, 2, 0)
	writeFeature(t, b, 2, 1)
	data, err := loadRecords(t.Context(), Options{IteratorURI: "repo://", Sources: []string{a, b}})
	if err != nil {
		t.Fatal(err)
	}

	children := data.children(0)
	if len(children) != 1 || children[0].ID != 1 || len(data.children(1)) != 0 || !data.conflicts[2] || data.records[2] != nil {
		t.Fatal("Duplicate documents created ambiguous or repeated child edges")
	}
	if !data.visibleIDs(1, 1, nil)[0] {
		t.Fatal("Lost parent ID zero")
	}
}

func TestMountedViewer(t *testing.T) {

	repo := t.TempDir()
	writeFeature(t, repo, 1, -1)
	writeFeature(t, repo, 2, 1)
	writeFeature(t, repo, 3, 2)
	writeFeature(t, repo, 4, 2)
	path := filepath.Join(repo, "data", "2.geojson")
	err := os.WriteFile(path, []byte(`{"properties":{"wof:id":2,"wof:parent_id":1,"wof:placetype":"venue","example:kind":"station"}}`), 0600)
	if err != nil {
		t.Fatal(err)
	}
	opts := Options{
		Sources: []string{repo}, StartID: 3, MaxChildNodes: 1,
		PlacetypeProperty: "example:kind",
		IsRoot:            func(rec *Record) bool { return rec.PreferredPlacetype == "station" },
		StopAtParent:      func(rec *Record) bool { return rec.ID == 2 },
	}
	viewer, err := NewApp(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer viewer.Close()
	mux := http.NewServeMux()
	mux.Handle("/graph/", http.StripPrefix("/graph", viewer))
	request := func(method, path string, status int) *httptest.ResponseRecorder {
		t.Helper()
		rsp := httptest.NewRecorder()
		mux.ServeHTTP(rsp, httptest.NewRequest(method, "/graph/"+path, nil))
		if rsp.Code != status {
			t.Fatalf("%s: got %d, expected %d", path, rsp.Code, status)
		}
		return rsp
	}
	if request("GET", "", 302).Header().Get("Location") != "id/3" {
		t.Fatal("Startup redirect escaped the mount")
	}
	index := request("GET", "index", 200).Body.String()
	if !strings.Contains(index, "(station)") || strings.Contains(index, "Feature 1") {
		t.Fatal("Custom index selection failed")
	}
	page := request("GET", "id/3?depth=1", 200).Body.String()
	for _, fragment := range []string{`<base href="../">`, `href="id/2"`, `href="raw/3"`, `src="static/leaflet/leaflet.js"`, "station (venue)"} {
		if !strings.Contains(page, fragment) {
			t.Errorf("Missing %s", fragment)
		}
	}
	if strings.Contains(page, "Feature 1") {
		t.Error("Supplementary traversal crossed the configured boundary")
	}
	if !strings.Contains(request("GET", "id/2?children=true", 200).Body.String(), `class="children"`) {
		t.Error("Custom child limit was ignored")
	}
	request("GET", "static/viewer.css", 200)
	request("GET", "raw/3", 200)
	if request("POST", "reload", 303).Header().Get("Location") != "index" {
		t.Fatal("Reload redirect escaped the mount")
	}
}
