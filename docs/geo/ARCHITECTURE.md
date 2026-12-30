# Geo Package Architecture

Technical reference for `github.com/sfomuseum/go-sfomuseum/v2/geo` and its subpackages. See [Concepts](CONCEPTS.md) for example records and [How It Works](HOWITWORKS.md) for the order of reads, calculations and writes.

## Package Map

| Package | Responsibility | Key Exports |
| --- | --- | --- |
| `geo` | Reserved WOF property-name constants | `RESERVED_GEOTAG_*`, `RESERVED_GEOREFERENCE_*`, `RESERVED_WOF_DEPICTS` |
| `geo/alt` | Alternate geometry struct, formatting (strips top-level `bbox`), and `MultiPoint` derivation | `WhosOnFirstAltFeature`, `FormatAltFeature`, `DeriveMultiPointGeometry` |
| `geo/geometry` | Geometry deduplication and concurrent centroid resolution from WOF IDs | `AddPointIfNotExist`, `DeriveMultiPointFromIds`, `DeriveMultiPointFromGeoms` |
| `geo/github` | Augments `githubapi://` and `githubapi-pr://` writer URIs with commit/PR query parameters | `Action`, `GeoreferenceAction`, `GeotagAction`, `UpdateWriterURIOptions`, `UpdateWriterURI` |
| `geo/writers` | Destination writers and in-memory capture of principal records | `Writers`, `CreateWritersOptions`, `CreateWriters`, `AsFeatureCollection`, `AsFeatureCollectionWithDefaults`, `Close` |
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

`DeriveMultiPointFromGeoms` keeps each point of a `MultiPoint`, takes the planar centroid of other geometries and removes duplicate points. This differs from building a labeled georeference alternate: `AssignReferences` uses `properties.Centroid` for each named place in the reference.

### Concurrent reads and aggregation

[`internal/parallel.Map`](../../internal/parallel/map.go) coordinates reads of images, alternate files and places. Each worker sends one result containing its input position and either a value or an error. Receiving that result also signals completion. The caller can therefore associate a place with the correct reference even when reads finish out of order.

The channel has room for one result per input. Cancellation lets the caller return without leaving workers blocked on delivery. Otherwise the helper waits for all results and joins errors with `errors.Join`. It starts one goroutine per input; it does not limit the number of concurrent reads.

[`aggregate.go`](../../geo/georeference/aggregate.go) handles the shared place data. It reads labeled references from depiction properties, loads place records, merges `wof:hierarchy` entries and produces a sorted, deduplicated list of direct and ancestor IDs excluding Earth. Both depiction assignment and subject recompilation use this logic.

### `geo/alt.FormatAltFeature`

Converts a `WhosOnFirstAltFeature` into a `geojson.Feature`, formats it using `github.com/whosonfirst/go-whosonfirst/v5/format.FormatFeature`, and removes the top-level `bbox` key with `sjson.DeleteBytes`.

### `geo/georeference.DeriveAltLabel`

Normalizes labels using two compiled regexes:
- `[^a-z0-9]` → `_` (after `strings.ToLower`)
- `__{1,}` → `_`

`DeriveAltLabelFromReference` uses `r.AltLabel` if set, otherwise `DeriveAltLabel(r.Label)`, and prepends `GEOREF_ALT_PREFIX` (`"georef_"`) if not already present. Assignment rejects duplicate property labels and duplicate final alternate labels before writing.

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
- `features[2]` — the field of view, appended by `AddGeotagDepiction` only

`AsFeatureCollectionWithDefaults` uses the supplied record body when its buffer is empty because the record was unchanged. It does not re-read the destination.

### `geo/geotag` Geometry Fallback

Both `DeriveGeometryForDepiction` and `DeriveGeometryForSubject` resolve places from `georef:depicted` (labeled `wof:depicts` arrays on images, a label-to-IDs map on subjects). `georef:depictions` contains image IDs, not place IDs. The helpers append any remaining unique camera points and return:
- `nil` when 0 coordinates remain
- `orb.Point` when 1 coordinate remains
- `orb.MultiPoint` when 2+ coordinates remain

## Reader and Writer Contracts

| Input | What it supplies |
| --- | --- |
| `DepictionReader` | Principal image records and their alternate files |
| `SubjectReader` | Parent object records; standalone recompilation takes the subject bytes directly |
| `WhosOnFirstReader` | Camera and target parents, named places and their hierarchies |
| `SFOMuseumReader` | The default feature identified by `DefaultGeometryFeatureId` for georeference operations |
| `SkipList` | Replacement geometry and labeled references keyed by image ID, not place ID |

The geotag removal path takes `DefaultGeometry` directly. Writer options take URIs so `geo/github` can add operation-specific metadata before constructing the writers.

## Testing

From the repository root, run the package tests with Go's race detector:

```sh
go test -mod=vendor -race ./geo/...
```

The tests use repository fixtures, in-memory readers and `null://` destinations. The writer buffers let tests inspect the returned GeoJSON without publishing records. The most useful checks compare the contents of **both** principal records, not just whether an edit returned an error.

| Test | What it checks |
| --- | --- |
| `geotag/TestGeotagDepiction`, `TestUpdateDepiction` | A fixture can be decoded and encoded, and adding a geotag returns three features with the expected subject and image links. |
| `geotag/TestAddGeotagDepictionPreservesCameraAndTarget` | The test feeds the output of an addition into removal, including the field-of-view file. It checks camera and target IDs separately and compares coordinates before and after removal. The sibling camera and referenced places must survive. |
| `geotag/TestRemoveGeotagPreservesSiblingAndPlaces` | Removing one camera leaves the other image's ID, camera, target and ancestors on the subject. The edited image retains its referenced place but loses its camera latitude. |
| `georeference/TestAssignReferences` | An edit with two retained alternates and a sibling image completes with all expected coordinates, the retained `via` association and the deduplicated ancestor IDs. |
| `georeference/TestRemoveLastReference` | Both records receive the default coordinates and two hierarchy entries. The subject's list of georeferenced images is empty. |
| `georeference/TestDeriveAltLabel`, `TestReferenceCollisions` | Label normalization produces the expected filenames. Both derived and explicitly supplied duplicate alternate labels are rejected. |
| `geometry/TestAddPointIfNotExist` | Repeated coordinates contribute only one point. |
| `geometry/TestDeriveMultiPointFromIdsErrorReturnsPromptly`, `georeference/TestRecompileGeorefencesForSubjectErrorReturnsPromptly` | Failing readers produce an error within two seconds rather than leaving the caller waiting for workers. |
| `writers/TestCreateWritersAsFeatureCollectionAndClose` | Both principal writes can be collected into a two-feature response and the writers close successfully. |
| `alt/TestFormatAltFeature` | The fixture can be decoded, formatted and parsed again. A difference from the expected JSON is logged, not treated as a test failure. |

The race detector checks for conflicting memory access during these runs. It does not tell you whether a coordinate was dropped, a reference was assigned to the wrong image or an operation stopped making progress. The explicit record comparisons and time limits check those behaviors. The local tests do not exercise remote publication or simultaneous edits by separate clients.
