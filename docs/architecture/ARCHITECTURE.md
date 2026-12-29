# Architecture Package Technical Reference

Technical reference for `github.com/sfomuseum/go-sfomuseum/v2/architecture` and its subpackages.

## Package Map

| Package | Responsibility | Key Exports |
| --- | --- | --- |
| `architecture` | Lookup interface and `go-roster/v2` URI registry | `Lookup`, `LookupInitializationFunc`, `RegisterLookup`, `NewLookup` |
| `architecture/data` | Embedded compiled JSON lookup datasets | `FS` (`galleries.json`, `gates.json`, `terminals.json`) |
| `architecture/galleries` | Gallery model, lookup, iterator compiler, geometry helper | `Gallery`, `GalleriesLookup`, `GalleriesLookupFunc`, `NewLookup*`, `CompileGalleriesData`, `Find*Gallery*`, `Find*Galleries*`, `GeometryForGalleryIDs`, `NotFound`, `MultipleCandidates` |
| `architecture/gates` | Gate model, lookup, iterator compiler | `Gate`, `Gates`, `GatesLookup`, `GatesLookupFunc`, `NewLookup*`, `CompileGatesData`, `Find*Gate*`, `Find*Gates*`, `NotFound`, `MultipleCandidates` |
| `architecture/terminals` | Terminal model, lookup, iterator compiler | `Terminal`, `Terminals`, `TerminalsLookup`, `TerminalsLookupFunc`, `NewLookup*`, `CompileTerminalsData`, `Find*Terminal*`, `Find*Terminals*`, `NotFound`, `MultipleCandidates` |
| `architecture/campus` | SQLite-backed SFO campus tree & traversal | `Element`, `ElementCallbackFunc`, `Campus`, `Complex`, `Terminal`, `BoardingArea`, `Gate`, `Checkpoint`, `Gallery`, `CommonArea`, `Garage`, `Hotel`, `Museum`, `ObservationDeck`, `PublicArt`, `FIRST_SFO_COMPLEX`, `WARN_IS_CURRENT`, `NewDatabaseWithIterator`, `DeriveComplex`, `Derive*` |

## Dependencies

- `github.com/aaronland/go-roster/v2` — generic `roster.Registry[Lookup]`
- `github.com/sfomuseum/go-database/sql` — SQLite connection helper
- `github.com/sfomuseum/go-edtf` & `github.com/sfomuseum/go-edtf/cmp` — EDTF constants (`edtf.OPEN`) and `IsBetween` date matching
- `github.com/paulmach/orb` / `orb/geojson` / `orb/planar` — `MultiPoint` derivation, area centroids, and GeoJSON `FeatureCollection` output
- `github.com/tidwall/gjson` — JSON property extraction
- `github.com/whosonfirst/go-reader/v2` — feature loading for `AsGeoJSONLayers`, `AsTree`, and `GeometryForGalleryIDs`
- `github.com/whosonfirst/go-whosonfirst/v5` — `database/sql/indexer`, `database/sql/tables`, `iterate`, `reader`
- `modernc.org/sqlite` — pure-Go SQLite driver (no CGO required)

## Indexed Keys by Lookup Package

| Package | Keys indexed in `appendData` |
| --- | --- |
| `galleries` | `wof:id`, `sfomuseum:id`, `map_id` (if non-empty) |
| `gates` | `wof:name`, `wof:id` |
| `terminals` | `wof:name`, `wof:id`, `name:preferred[]`, `name:variant[]`, `sfomuseum:terminal_id` (if non-empty) |

All three lookup files use `encoding/json/v2` with `jsontext.NewDecoder` + `json.UnmarshalDecode` (rather than `json.UnmarshalRead`) because the current embedded JSON files in `architecture/data/` contain trailing bytes after the closing `]`.

## Concurrency & Initialization

- Each lookup package keeps package-level `lookup_table *sync.Map`, `lookup_idx int64`, `lookup_mu sync.Mutex`, `lookup_init sync.Once`, and `lookup_init_err error`.
- `appendData` acquires `lookup_mu` around the slice read-modify-write loop to prevent data races under concurrent `Append`.
- Cancellation during initialization sets `lookup_init_err = ctx.Err()` before returning, preventing a poisoned `sync.Once` with a `nil` table.
- Because of `sync.Once`, the first `NewLookup` call in a process determines the active table for subsequent calls in that package.

## SQLite Queries in `architecture/campus`

- **Child lookup** (`campus/database.go`):
  ```sql
  SELECT s.id FROM spr s, geojson g
  WHERE s.id=g.id AND s.parent_id=?
    AND JSON_EXTRACT(g.body, '$.properties."sfomuseum:placetype"')=?
  ```
- **Supersession walk** (`campus/complex.go`):
  ```sql
  SELECT DISTINCT(superseded_by_id) FROM supersedes WHERE superseded_id = ?
  ```
  Recurses on a single match; returns an error on multiple matches.

## Known Issues & Quirks

1. **Unchecked `OpenWithURI` error (`campus/database.go:34`)** — `db, err := sfom_sql.OpenWithURI(ctx, db_uri.String())` does not check `err` before passing `db` to `NewGeoJSONTableWithDatabaseAndOptions`.
2. **Wrong JSON tag on `Campus.PublicArt` (`campus/campus.go:22`)** — Tagged `json:"buildings,omitempty"` instead of `json:"publicart,omitempty"`.
3. **JSON tag typo on `Terminal.SFOMuseumId` (`terminals/terminals.go:20`)** — Tagged `json:"sfomuseum:terminal_id,omityempty"` (`omityempty` instead of `omitempty`).
4. **`FindAll*ForDateWithLookup` returns at most one result in `gates` and `terminals`** — Both `gates.go` and `terminals.go` `break` after the first date match. Only `galleries.FindAllGalleriesForDateWithLookup` collects all matches and disambiguates by `IsCurrent == 1` then `Inception == date`.
5. **Swallowed recursive `Walk` errors (`campus/complex.go`)** — `AsGeoJSONLayers` and `DeriveAltLookup` ignore the error returned by recursive `el.Walk(ctx, cb)` calls.
6. **Trailing bytes in embedded JSON** — `architecture/data/{galleries,gates,terminals}.json` have trailing data after the top-level JSON array. Regenerating them with truncation (`os.O_TRUNC`) would allow switching back to `json.UnmarshalRead`.
7. **Missing `supersedes` lineage helpers** — Only `campus/complex.go` traverses `supersedes`; `galleries`, `gates`, and `terminals` rely on shared string codes rather than linked-list ID traversal.
8. **Missing campus/garage/hotel derivation** — `Campus`, `Garage`, and `Hotel` structs and `Walk` methods exist, but only `DeriveComplex` is implemented (`DeriveCampus`, `DeriveGarages`, and `DeriveHotels` are absent).
9. **`observationdeck` missing from `placetypes/placetypes.json`** — The MW19 design maps `arcade` → `observationdeck` with `enclosure` (`gallery`) having `arcade` as a parent (matching `architecture/campus`), but `observationdeck` is not yet defined in `placetypes/placetypes.json`.

## Testing Notes

| Package | Test File(s) | Coverage |
| --- | --- | --- |
| `architecture/galleries` | `errors_test.go`, `galleries_test.go`, `lookup_test.go` | Error types, current & historical date lookup, lookup construction |
| `architecture/gates` | `errors_test.go`, `gates_test.go`, `lookup_test.go` | Error types, current & historical date lookup, lookup construction |
| `architecture/terminals` | `errors_test.go`, `terminals_test.go`, `lookup_test.go` | Error types, current & historical date lookup, lookup construction |
| `architecture/campus` | *(none)* | No unit tests yet |
