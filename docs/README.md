# Documentation

## Who's On First

[Relationships](RELATIONSHIPS.md) explains how parent IDs, hierarchies and supersession describe places and their histories, including how one event can span several architectural phases.

The [Who's On First graph package](https://github.com/whosonfirst/go-whosonfirst/tree/main/graph) indexes the relationships declared by each source document. [Validating architecture data](architecture/VALIDATING.md) explains how the museum interprets those relationships and which corrections it can make.

Until the graph packages are available in the pinned dependency, use a Go workspace containing both this module and the `go-whosonfirst` checkout with `graph` and `graph/app`. For a checkout in `work/go-whosonfirst`, run `go work init . ./work/go-whosonfirst` if you don't already have a `go.work` file.

### Browsing relationships

`sfom-arch-graph` shares its flags and server with [`wof experimental graph`](https://github.com/whosonfirst/go-whosonfirst/blob/main/wof/experimental/README.md). The museum command prefers `sfomuseum:placetype`, selects current airports, terminals and buildings for the index, and stops supplementary parent traversal at a museum airport or WOF campus. Both commands accept `-max-child-nodes` and `-placetype-property`.

For the generic viewer, which uses `wof:placetype` and lists records without resolvable parents, run `go run ./work/go-whosonfirst/cmd/wof experimental graph work/sfomuseum-data-architecture`. Experimental commands may change without notice and have no guarantee of backwards compatibility between releases.

For the museum viewer:

```sh
go run ./cmd/sfom-arch-graph \
    work/sfomuseum-data-architecture work/sfomuseum-data-exhibition
```

The viewer opens an index of current airports, terminals and buildings. Enter a Who's On First ID on any page or click a graph node to center the view. `-id` optionally opens a particular record at startup. **Reload graph** rereads the same sources with the original iterator and returns to the current view, preserving the hop count and child visibility. If loading fails the previous relationship index remains in use. The raw GeoJSON and map read local files directly, so edits can appear there before a reload.

**Show children** uses direct `wof:parent_id` declarations, not every hierarchy mention. Up to ten children appear as nodes. For larger groups the viewer lists links, 100 per page. With iterator sources, copies with matching indexed declarations and museum placetype share one node, using the first copy for raw data. Conflicting copies are listed on the index and can be inspected by ID; the viewer does not choose one copy's parent or raw file.

For Who's On First Parquet files, use `-iterator-uri parquet://` followed by the file path. For iterators without local repository files the viewer retains the selected GeoJSON documents in memory until reload. For large sources, consider an SQL index instead.

### Browsing an experimental SQL graph database

From the workspace root, build an index once, then open it without supplying an iterator or source paths:

```sh
go run ./work/go-whosonfirst/cmd/wof index sql -graph-tables \
    -database-uri 'sql://sqlite?dsn=work/architecture.db' \
    work/sfomuseum-data-architecture

go run ./cmd/sfom-arch-graph -database-uri 'sql://sqlite?dsn=work/architecture.db' \
    -id 1745882337
```

Without `-id`, enter an ID on the landing page. The viewer queries the current neighborhood on demand; it does not enumerate roots or rebuild the database. The [experimental graph tables](https://github.com/whosonfirst/go-whosonfirst/blob/main/docs/DATABASES.md#graph-databases-experimental) store one principal feature per ID. Keep using the original source repositories for validation and duplicate detection.

### Embedding the viewer

The [graph/app package](https://github.com/whosonfirst/go-whosonfirst/tree/main/graph/app) provides an `http.Handler`. It loads records and owns the Graphviz renderer, but does not start a server or open a browser. For example, in a function that owns the lifetime of an HTTP server:

```go
// Import graph_app "github.com/whosonfirst/go-whosonfirst/v5/graph/app".
viewer, err := graph_app.NewApp(ctx, graph_app.Options{
    Sources: []string{"work/sfomuseum-data-architecture"},
})
if err != nil {
    return fmt.Errorf("Failed to create viewer, %w", err)
}
defer viewer.Close()

mux := http.NewServeMux()
mux.Handle("/graph/", http.StripPrefix("/graph", viewer))
return http.ListenAndServe("localhost:8080", mux)
```

Open `/graph/` to browse. Navigation, reloads, SVG links and static assets stay under that prefix. Close the viewer only after the server has finished handling requests, not when a route registration helper returns.

By default the viewer uses `repo://`, labels records with `wof:placetype` and indexes records without a resolvable direct parent. Set `PlacetypeProperty` to prefer a different property in labels and groups. `IsRoot` replaces the index selection rule; `StopAtParent` stops the extra walk up the parent chain after depth-limited traversal. These callbacks receive read-only records and may run concurrently. The museum command supplies both rules. `MaxChildNodes` changes the ten-child cutoff, and `StartID` selects an optional initial record.

## Lookups

| Document | Contents |
| --- | --- |
| [Concepts](lookups/CONCEPTS.md) | Records, aliases, ambiguous codes and the difference between finding candidates and choosing one. |
| [How it works](lookups/HOWITWORKS.md) | Follow a gate lookup from registration to a query and an append. |
| [Architecture](lookups/ARCHITECTURE.md) | Provider reference, shared index, initialization, concurrency, testing and [future work](lookups/ARCHITECTURE.md#future-work). |
