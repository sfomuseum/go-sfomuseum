# Geo Package Architecture

Technical reference for `github.com/sfomuseum/go-sfomuseum/v2/geo` and its subpackages.

## Package Map

| Package | Responsibility | Key Exports |
| --- | --- | --- |
| `geo` | Reserved WOF property-name constants | `RESERVED_GEOTAG_*`, `RESERVED_GEOREFERENCE_*`, `RESERVED_WOF_DEPICTS` |
| `geo/alt` | Alternate geometry struct, formatting (strips top-level `bbox`), and `MultiPoint` derivation | `WhosOnFirstAltFeature`, `FormatAltFeature`, `DeriveMultiPointGeometry` |
| `geo/geometry` | Geometry deduplication and concurrent centroid resolution from WOF IDs | `AddPointIfNotExist`, `DeriveMultiPointFromIds`, `DeriveMultiPointFromGeoms` |
| `geo/github` | Augments `githubapi://` and `githubapi-pr://` writer URIs with commit/PR query parameters | `Action`, `GeoreferenceAction`, `GeotagAction`, `UpdateWriterURIOptions`, `UpdateWriterURI` |
| `geo/writers` | Dual-writer wrapper (`Writer` + `MultiWriter` with in-memory capture) | `Writers`, `CreateWritersOptions`, `CreateWriters`, `(*Writers).AsFeatureCollection` |
| `geo/geotag` | Add/remove geotags and derive combined depiction/subject geometries | `Depiction`, `AddGeotagDepictionOptions`, `AddGeotagDepiction`, `RemoveGeotagDepictionOptions`, `RemoveGeotagDepiction`, `DeriveGeoreferenceCoords`, `DeriveGeometryForDepiction`, `DeriveGeometryForSubject` |
| `geo/georeference` | Assign/add/remove labeled place references, alt-label normalization, and subject recompilation | `Reference`, `AssignReferencesOptions`, `AssignReferences`, `AddReferences`, `RemoveAllReferences`, `GEOREF_ALT_PREFIX`, `DeriveAltLabel`, `DeriveAltLabelFromReference`, `SkipListItem`, `RecompileGeorefencesForSubjectOptions`, `RecompileGeorefencesForSubject` |
| `geo/app/geotag/{add,remove}` | CLI and AWS Lambda entry points for geotag operations | `DefaultFlagSet`, `Run`, `RunWithFlagSet` |
| `geo/app/georeference/{add,remove}` | CLI entry points for georeference assignment/removal | `RunOptions`, `DefaultFlagSet`, `RunOptionsFromFlagSet`, `Run`, `RunWithFlagSet`, `RunWithOptions` |
| `geo/app/georeference/subject/recompile` | CLI entry point for rebuilding subject `georef:*` properties | `RunOptions`, `DefaultFlagSet`, `RunOptionsFromFlagSet`, `Run`, `RunWithFlagSet`, `RunWithOptions` |

## Dependencies

- `github.com/paulmach/orb` / `orb/geojson` / `orb/planar` — geometry types and planar area centroids
- `github.com/sfomuseum/go-geojson-geotag/v2` — parsed `GeotagFeature` input (`PointOfView`, `Target`, `Camera.ParentId`, `Target.ParentId`)
- `github.com/tidwall/gjson` / `sjson` — direct JSON path reads and `bbox` deletion
- `github.com/whosonfirst/go-reader/v2` & `github.com/whosonfirst/go-writer/v3` — storage abstraction (`MultiWriter`, `NewIOWriterWithWriter`)
- `github.com/whosonfirst/go-writer-github/v3` — `EnsureGitHubAccessToken` for GitHub writer URIs
- `github.com/whosonfirst/go-whosonfirst/v5` — `export`, `format`, `feature/constants`, `feature/properties`, `reader`, `uri`, `writer`

## Key Implementation Details

### `geo/geometry.DeriveMultiPointFromIds`

Spawns one goroutine per input ID to load the record via `wof_reader.LoadBytes`. Resolution precedence for each feature:

1. `properties.geotag:latitude` and `properties.geotag:longitude`
2. `properties.lbl:latitude` and `properties.lbl:longitude`
3. Parsed GeoJSON geometry via `geometry.Geometry(body)`

Worker channels (`done_ch`, `err_ch`, `geom_ch`) are buffered to `len(ids)` so returning on the first worker error cannot leave remaining goroutines blocked on send. `DeriveMultiPointFromGeoms` then collapses the collected geometries into a deduplicated `orb.MultiPoint`.

### `geo/alt.FormatAltFeature`

Converts a `WhosOnFirstAltFeature` into a `geojson.Feature`, formats it using `github.com/whosonfirst/go-whosonfirst/v5/format.FormatFeature`, and removes the top-level `bbox` key with `sjson.DeleteBytes`.

### `geo/georeference.DeriveAltLabel`

Normalizes labels using two compiled regexes:
- `[^a-z0-9]` → `_` (after `strings.ToLower`)
- `__{1,}` → `_`

`DeriveAltLabelFromReference` uses `r.AltLabel` if set, otherwise `DeriveAltLabel(r.Label)`, and prepends `GEOREF_ALT_PREFIX` (`"georef_"`) if not already present.

### `geo/github.UpdateWriterURI`

| Scheme | Query parameters overwritten |
| --- | --- |
| `githubapi` | `new`, `update` → `"[<Author>] update <Action> data for %s"` |
| `githubapi-pr` | `pr-branch` (`"<Author>-<unix_ts>-<Action>-<id>"`), `pr-title`, `pr-description` (`"[<Author>] update <Action> data for <id>"`) |

Other schemes (e.g., `repo://`, `null://`, `stdout://`) are returned unchanged.

### `geo/writers.Writers`

`CreateWriters` allocates two `bytes.Buffer` + `bufio.Writer` pairs wrapped in `writer.NewIOWriterWithWriter`, combined with the principal writers via `writer.NewMultiWriter`. `AsFeatureCollection()` flushes both buffered writers and unmarshals the subject first, then the depiction:

- `features[0]` — updated subject feature
- `features[1]` — updated depiction feature
- `features[2..]` — appended by callers (e.g., alternate geometry features)

### `geo/geotag` Geometry Fallback

Both `DeriveGeometryForDepiction` and `DeriveGeometryForSubject` call `DeriveGeoreferenceCoords` first (`properties.georef:depictions`), append any unique camera point(s) (`geotag:camera_latitude`/`longitude`), and return:
- `nil` when 0 coordinates remain
- `orb.Point` when 1 coordinate remains
- `orb.MultiPoint` when 2+ coordinates remain

## Property Contracts & Known Discrepancies

1. **Reader/writer URI fields** — `AddGeotagDepictionOptions`, `RemoveGeotagDepictionOptions`, and `AssignReferencesOptions` accept `*URI` strings for writers rather than pre-built `writer.Writer` instances because `geo/github.UpdateWriterURI` mutates the URI before constructing the writer and `go-writer/v3` cloning is pending.
2. **Hardcoded image list in recompilation** — `RecompileGeorefencesForSubject` discovers a subject's depictions via `properties.millsfield:images`, coupling it to the SFO Museum schema.

## Testing Notes

| Package | Test File(s) | Coverage |
| --- | --- | --- |
| `geo/alt` | `alt_test.go` | Alternate feature formatting |
| `geo/geometry` | `geometry_test.go` | `AddPointIfNotExist`, `DeriveMultiPointFromIds` error return without blocking |
| `geo/georeference` | `alt_test.go`, `assign_test.go` | Alt label derivation and reference assignment |
| `geo/geotag` | `add_test.go`, `geotag_test.go` | Fixture-based `AddGeotagDepiction`, offline regression test ensuring `geotag:whosonfirst_camera` and `geotag:whosonfirst_target` stay separate |
