# How the Architecture Package Works

This document explains how lookups, data compilation, and the SQLite-backed campus hierarchy fit together inside `architecture/`.

## 1. Lookup Workflow (`galleries`, `gates`, `terminals`)

```
Caller (e.g., FindCurrentGate / FindGateForDate)
        │
        ▼
architecture.NewLookup(ctx, uri)  ──►  roster.Registry[Lookup]
        │
        ├── default (embed.FS) ──► architecture/data/*.json
        ├── host == "github"   ──► HTTP GET raw.githubusercontent.com/...
        └── host == "iterator" ──► Compile*Data (go-whosonfirst/v5/iterate)
        │
        ▼
sync.Once initializes package-level *sync.Map (pointer indirection)
        │
        ▼
Find(ctx, code) ──► resolves pointers ──► sorts by inception/cessation
        │
        ▼
Filter by mz:is_current == 1  OR  edtf/cmp.IsBetween(date, inception, cessation)
```

Each concrete lookup package follows the same lifecycle:

1. **Registration** — `init()` calls `architecture.RegisterLookup(ctx, "<scheme>", NewLookup)`.
2. **Loading** — `NewLookup` chooses the source based on `u.Host`:
   - `iterator`: invokes `CompileGalleriesData` / `CompileGatesData` / `CompileTerminalsData` to scan GeoJSON records with `go-whosonfirst/v5/iterate`, closing each record body immediately via `rec.ReadAllAndClose()`.
   - `github`: fetches the raw JSON with `http.NewRequestWithContext`, checks `StatusCode == http.StatusOK`, and passes `rsp.Body` to `NewLookupFuncWithReader`.
   - default: opens the embedded JSON file from `architecture/data.FS`.
3. **Indexing** — A `sync.Once` populates a package-level `*sync.Map`. Each record is stored under `"pointer:<id>"`, and every indexed key (WOF ID, name, SFO Museum ID, preferred/variant names, map ID) maps to a `[]string` of pointer keys, guarded by a package-level `sync.Mutex`.
   - If `ctx` is canceled before indexing finishes, `lookup_init_err` is set to `ctx.Err()` so callers get an error instead of a `nil` table.
4. **Querying** — `Find(ctx, code)` resolves the pointer keys, sorts matches by `"<inception> - <cessation>"`, and returns `[]any`. The typed helpers (`FindCurrent*`, `Find*ForDate`, `FindAll*ForDate`) cast results and apply current/EDTF filtering.

## 2. Campus Hierarchy Workflow (`architecture/campus`)

The `campus` subpackage builds the full SFO hierarchy from a WOF data repository using a temporary or persistent SQLite database:

```
WOF GeoJSON repo(s)
        │
        ▼  NewDatabaseWithIterator (go-whosonfirst/v5/database/sql/indexer)
SQLite tables: geojson, supersedes, spr
        │
        ▼  DeriveComplex(ctx, db, complexID)
Find most recent complex via `supersedes` (if complexID == 0)
        │
        ▼  Recursively query `spr.parent_id` + JSON_EXTRACT(sfomuseum:placetype)
*campus.Complex tree
        │
        ├── AsJSON(ctx, wr)            ──► JSON serialization
        ├── AsTree(ctx, r, wr, indent) ──► indented text dump
        ├── AsGeoJSONLayers(ctx, r)    ──► map[placetype]*geojson.FeatureCollection
        └── DeriveAltLookup(ctx)       ──► map[sfo:id]wof:id
```

1. **Index into SQLite** — `NewDatabaseWithIterator` opens a SQLite database via `modernc.org/sqlite` (no CGO required), creates the `geojson`, `supersedes`, and `spr` tables, and indexes the source URIs across `runtime.NumCPU()` workers.
2. **Resolve the root complex** — `DeriveComplex(ctx, db, 0)` recursively follows `superseded_by_id` in the `supersedes` table starting from `FIRST_SFO_COMPLEX` (`1159396329`).
3. **Populate children** — Each `Derive*` helper calls `findChildIDs(ctx, db, parent_id, placetype)`, loads each feature from `geojson`, skips deprecated records (`edtf:deprecated` non-empty), warns on unexpected `mz:is_current != 1` values when cessation is empty or open, and recurses downward.
4. **Consume via `Element`** — Because every node implements `Element`, `Walk`, `AsTree`, `AsGeoJSONLayers`, and `DeriveAltLookup` traverse the whole tree uniformly.

## 3. Refreshing Embedded Data

The top-level `Makefile` runs `cmd/compile-galleries-data`, `cmd/compile-gates-data`, and `cmd/compile-terminals-data` to regenerate the JSON files in `architecture/data/`. Those JSON files are compiled into Go binaries via `//go:embed *.json` in `architecture/data/data.go`.
