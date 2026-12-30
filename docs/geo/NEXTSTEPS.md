# Using `geo` with other collections

**Proposal:** Make it possible for another institution to use `geo` without converting its object and image records to Who's On First (WOF) GeoJSON. Keep WOF as the source of geographic information for the first implementation.

This is a possible sequence of work, not a description of an available API. [Concepts](CONCEPTS.md), [How It Works](HOWITWORKS.md) and [Architecture](ARCHITECTURE.md) describe the current package.

## What would success look like?

Imagine a historical society with an album identified as `ALB-42`. Its collections database links the album to two photographs:

| Image | Camera location | Places depicted |
| --- | --- | --- |
| `IMG-001` | San Francisco | Oakland, Berkeley |
| `IMG-002` | Honolulu | Oakland |

The distance between Honolulu and Oakland is intentional. `IMG-002` is a photograph taken in Honolulu of a postcard showing Oakland. The cataloguer can record both where the photograph was taken and what the postcard depicts without implying that Oakland was visible from Honolulu.

The society wants to publish a map of the album. Its catalog already knows which images belong to the album. It should not have to duplicate that information in a `millsfield:images` property or assign numeric WOF IDs to the photographs.

The society could store camera positions and labeled place references in separate tables keyed by its existing image IDs. `geo` would resolve the referenced WOF places and calculate the album's four distinct locations. If a cataloguer removes the references from `IMG-001`, Berkeley should disappear from the album, Oakland should remain through `IMG-002`, and both camera positions should survive.

The society could export GeoJSON for its map without ever storing its catalog records as GeoJSON. SFO Museum should be able to perform the same edit using its existing files, commands and Go entry points.

## How might an institution use it?

The following examples describe proposed integrations, not features of the current readers and writers. In each case, the catalog determines which images belong to an object. The institution chooses where to keep geographic observations and what to publish.

### A historical society with a relational database

Suppose the society stores the album in an `objects` table and each photograph in an `images` table. A cataloguer opens `IMG-001` and removes its two place references. The application could find the album and its photographs with two queries:

```sql
SELECT object_id FROM images WHERE image_id = 'IMG-001';
SELECT image_id FROM images WHERE object_id = 'ALB-42';
```

The application would read the camera positions from `image_geotags` and the following rows from `image_references`. The place IDs are illustrative, as in [Concepts](CONCEPTS.md#image-ids-and-place-ids).

| `image_id` | `relationship` | `place_id` |
| --- | --- | --- |
| `IMG-001` | `depicts` | `300` (Oakland) |
| `IMG-001` | `depicts` | `301` (Berkeley) |
| `IMG-002` | `depicts` | `300` (Oakland) |

Before changing any rows, the application could ask `geo` to preview the album with the first two references omitted. The preview would show three locations: the two camera positions and Oakland. If the cataloguer accepts, the application would delete the two rows for `IMG-001` and replace the album's calculated coordinates in `object_locations` in one transaction. It would not edit the `objects`, `images` or `image_geotags` tables.

The distinction matters for the next edit. If someone later removes the Oakland reference from `IMG-002`, the application can establish that no photograph still depicts Oakland. A list of album coordinates alone could not answer that question.

### A museum with read-only access to its catalog

Suppose a museum uses a hosted collections system. It can retrieve an object and its media through an API but cannot add fields or write records back. A response might look like this:

```json
{
  "accessionNumber": "1987.042.001",
  "title": "First flight cover",
  "media": [
    {"key": "scan-front", "view": "Recto"},
    {"key": "scan-back", "view": "Verso"}
  ]
}
```

The museum could run a separate cataloguing tool backed by a small local database. If media keys are unique only within an object, the tool would use the accession number and media key together to identify each scan.

1. A cataloguer selects the front scan and identifies San Francisco as the flight's origin. On the back scan, a postmark identifies Honolulu as the destination.
2. The tool stores two labeled references, `flight_from` and `flight_to`, with their WOF place IDs. Neither reference says where the envelope was scanned.
3. The tool passes the observations for both scans to `geo`. It receives the distinct locations, the places grouped by relationship and their geographic ancestors.
4. The museum's website joins those results to the catalog entry by accession number. It can display “San Francisco to Honolulu” and offer a geographic search without storing a GeoJSON feature in the hosted catalog.

The catalog remains the authority on membership. If a later API response moves the back scan to another object, the tool would need to reconcile the scan's identity and rebuild both affected summaries. A failed or incomplete API request should not be interpreted as an empty media list.

### An archive that distributes spreadsheets

An archive might receive two CSV exports each month: `objects.csv` and `images.csv`. Staff could maintain a third file, `references.csv`, independently of those exports:

```csv
image_id,relationship,place_id
00017,depicts,300
00018,depicts,301
```

A batch job could read image keys as text, join them to the object keys in `images.csv`, resolve the numeric place IDs and use `geo` to rebuild each object's summary. It could publish an `object_places.csv` for researchers and generate GeoJSON only for the online map.

If `00017` disappears from the next export, the job should flag the unmatched reference for review rather than silently attaching it to `17` or deleting the cataloguer's work. Rebuilding from the same exports and references should yield the same associations without accumulating duplicate rows.

## What needs to be separated?

The existing readers and writers let callers choose **where** to store records. Much of the processing still assumes **how** those records are organized. A database reader can supply bytes, for example, but it currently has to manufacture a WOF-style document before `geo` can discover an image's parent.

| Question | Current convention | Proposed responsibility |
| --- | --- | --- |
| Which images belong to this object? | `millsfield:images` on the subject | The collection supplies its membership list. |
| Which object does an image represent? | `wof:parent_id` or `geotag:subject` | The collection resolves the relationship. |
| How is a record identified? | Numeric IDs and WOF relative paths | The collection uses its native keys. The WOF file implementation handles paths. |
| Where is a referenced place? | WOF coordinates, geometry and `wof:hierarchy` | A place lookup supplies coordinates and ancestry. |
| Who supplied the geometry? | `src:geom` values beginning with `sfomuseum` | The institution supplies the attribution. The calculation identifies the method. |
| How is a field of view preserved? | A `geotag-fov` alternate file listed in `src:geom_alt` | The storage implementation saves the line and its relationship to the image. |
| What happens when no locations remain? | `DefaultGeometry` or a feature loaded through `SFOMuseumReader` | The caller chooses a fallback or an explicit absence of geometry. |

The geographic calculations should not need repository names, filename conventions, GitHub branch names or a complete catalog record. Conversely, a storage implementation should not have to decide whether removing one image's reference also removes a place from the album.

## Which tools would an institution need?

An institution that can supply the observations for an object and save the results might need only one new command. An archive working from spreadsheets might also need help importing, checking and publishing its data. Neither should have to build a geographic search service.

### What already exists?

This repository has `sfom-geotag-build-update` to prepare an edit, `sfom-geotag-add` and `sfom-geotag-remove` to edit camera information, and `sfom-georef-add` and `sfom-georef-remove` to edit place references. `sfom-georef-recompile-subject` rebuilds subject summaries. Keep those commands for existing users. Reuse the calculations behind them rather than asking another institution to manufacture WOF collection records to run them.

For the places themselves, start with the [spatial tools in `go-whosonfirst`](https://github.com/whosonfirst/go-whosonfirst/blob/main/docs/SPATIAL.md). The following are upstream tools, not proposed additions to this repository.

| Question | Existing tool or service |
| --- | --- |
| We already know the WOF ID. Where is the place? | Read the place record by ID using a WOF reader or the spatial HTTP server's `GET /data/{id}` with a source that supplies full records. Use its coordinates and hierarchy. |
| We only have the name “Oakland”. Which one? | Search a [Spelunker](https://github.com/whosonfirst/go-whosonfirst/blob/main/docs/SPELUNKER.md) index. Let the cataloguer review the candidates and record the selected ID. |
| Which places contain the camera position? | Use `wof pip` to resolve a parent and hierarchy, or query `POST /api/point-in-polygon` for matching places. |
| Which boundaries intersect a field of view? | Use `wof intersects` or `POST /api/intersects` with the field-of-view geometry. An intersection is a candidate for review, not proof of what the photograph shows. |
| How do we update the geographic hierarchies of WOF records? | Use `wof repip`. This does not determine which images belong to an album or rebuild the album from those images. |

For `IMG-002`, a point-in-polygon query at the camera could put the photograph in Honolulu. It could never tell us that the postcard shows Oakland. That association comes from the cataloguer. Conversely, given the WOF ID for Oakland, there is no need to run a point-in-polygon query to retrieve its record.

An institution that needs local boundary queries could build a SQLite index with the upstream `wof` command. For example, given a checkout of the US administrative data:

```sh
wof index sql -spatial-tables \
    -database-uri 'sql://sqlite?dsn=places.db' \
    /path/to/whosonfirst-data-admin-us

wof pip -spatial-database-uri 'sqlite://sqlite?dsn=places.db' \
    -latitude 21.3069 -longitude -157.8583
```

`places.db` indexes WOF places, not the society's albums or observations. It can be rebuilt without losing the cataloguer's work. A Go application could query the index directly, or several applications could share `wof-spatial-http-server`. An institution that only looks up known IDs could skip the spatial index altogether. Check the available [WOF database options](https://github.com/whosonfirst/go-whosonfirst/blob/main/docs/DATABASES.md) before writing a separate place cache.

### Start with a calculation, not a database

The `geo` commands below are hypothetical. The first could read one object's complete set of observations from standard input and write a summary to standard output:

```sh
geo calculate < observations.json > summary.json
```

For example, the archive could join its two spreadsheets and supply just the following data, using the illustrative place IDs above:

```json
{
  "subject_id": "ALB-42",
  "depictions": [
    {"id": "00017", "references": {"depicts": [300]}},
    {"id": "00018", "references": {"depicts": [301]}}
  ]
}
```

With a configured WOF reader, the command would return the object key, distinct coordinates, place IDs grouped by relationship and geographic ancestors. It would not edit the catalog or save observations. A failed lookup should identify the image and place on standard error and exit unsuccessfully rather than emit an incomplete summary.

The input describes the whole object, not just the image being edited. To preview removing Oakland, the archive could pass an empty `depicts` list for `00017` and keep `00018` in the input. Berkeley should remain. The archive could compare the two results before deciding whether to change its spreadsheet.

### Add collection tools as needed

| Proposed operation | When it would help |
| --- | --- |
| `geo init` | Create the separate geographic tables in the SQLite example below. Skip this if the institution already stores observations. |
| `geo import-collection` | Read a two-column `subject_id,depiction_id` CSV when the catalog cannot supply relationships on demand. Preserve keys such as `00017` as text. |
| `geo sync-collection` | Preview new, missing and reassigned images. Rebuild both objects after a move. Distinguish a complete export from a partial update and flag unmatched observations rather than deleting them. |
| `geo import-references` and `geo import-geotags` | Validate a batch before saving it. For references, explicitly choose whether to merge, replace a label or replace all references. Rebuild each affected object once. |
| `geo inspect` | Explain which images and relationships contributed each location. For `ALB-42`, show both sources of Oakland and identify Honolulu as a camera position. |
| `geo validate` | Report missing images, unresolved places, invalid coordinates and stale summaries without changing records. |
| `geo rebuild` | Extend subject recompilation to recalculate selected objects, all objects affected by a changed place, or the whole collection. Preserve the original observations. |
| `geo export` | Publish selected relationships as CSV for the catalog, JSON Lines for a search index or GeoJSON for a map. A map of depicted places need not publish camera positions. |

These operations need not be separate executables. A cataloguing application could call the same Go functions to preview and save an edit. A scheduled job could synchronize and validate exports. Keep authentication, field mappings and decisions about what to publish with the institution's application.

## A possible sequence of work

### 1. Isolate the collection conventions

Start with subject recompilation in [`geo/georeference/subject.go`](../../geo/georeference/subject.go). It already takes a subject, gathers its images and returns a proposed update without writing it. That makes it a useful first place to separate reading from calculation.

Introduce a way to ask the collection for an object's image IDs. Keep reading `millsfield:images` as the SFO Museum implementation. A second implementation could query a relationship table. Making the property name configurable would help another JSON-based catalog, but would not address a relationship stored outside the object record.

Next, isolate the reverse lookup used when editing a depiction. Keep the existing single-parent behavior for the first implementation. If a collection reports several parents, report that limitation rather than silently updating only the first.

Move the SFO Museum geometry source strings into the existing workflow's defaults. Let another institution supply its own attribution without changing the meaning of `geotag` or `georef`. Keep repository paths and service URLs in application configuration.

**Milestone:** Recompile the same album using an embedded image list and a separately supplied membership list. Both produce the same geographic result. Existing callers need no configuration changes.

### 2. Separate observations from calculated results

Represent the information used in a calculation independently of the document it came from. An image can supply a camera position, target, field of view and labeled groups of place IDs. A subject summary contains the contributing images, places grouped by relationship, ancestors and combined geometry.

Keep those two kinds of information distinct. A summary cannot tell us which photograph supplied Oakland, and a fallback point does not establish that any photograph depicts the fallback location. Rebuild a summary from the contributing records rather than using the old summary as another input.

Extract the calculations incrementally, starting with the grouping and deduplication in [`geo/georeference/aggregate.go`](../../geo/georeference/aggregate.go) and the geometry helpers in [`geo/geometry`](../../geo/geometry). Keep `orb` geometry values. A point or a line can be used by a database application without requiring a GeoJSON document.

Keep WOF place IDs numeric and separate from collection keys. Preserve distinctions such as `IMG-001` versus `IMG-1`. Only the code that finds, associates or saves records needs to know their identifiers.

**Milestone:** Calculate the example album's geography entirely in memory, without a reader, writer, JSON property path or alternate filename. Match the existing WOF workflow for the same inputs. Try `geo calculate` as the first command: it would read the input and resolve places before calling the in-memory calculation.

### 3. Calculate an edit before saving it

Use the same sequence for geotagging and georeferencing:

1. Load the edited image's geographic information and find its subject.
2. Apply the proposed edit in memory, preserving unrelated associations.
3. Gather the other images and substitute the edited version for its stored version. This is the role of `SkipList` in today's subject recompilation.
4. Resolve the required places and calculate the image and subject results.
5. Return a description of what to create, update or retire. Let the caller inspect it or pass it to a writer.

The WOF implementation would translate the result into principal features, alternate files, property updates and deprecations. Existing entry points would continue to perform the writes and return their documented `FeatureCollection` responses. A database implementation could apply the same logical edit in a transaction.

Calculating first prevents a failed place lookup from leaving a half-written edit. It does not make separate repository writes atomic. Keep that distinction explicit, and document how to recover from a failed write. For concurrent edits, a store that supports record versions could reject a stale update and request a fresh calculation.

**Milestone:** A caller can preview an edit without writing anything. A failed calculation produces no writes. Applying a successful edit through the WOF implementation preserves the existing record and response formats.

### 4. Prove the design with a small relational collection

Build a local SQLite example before committing to a new public interface. Use ordinary tables for objects, images and their relationships. Store geographic information separately so the example can also demonstrate how to work alongside a read-only collections management system.

| Example table | Contents |
| --- | --- |
| `object_images` | Native object and image keys |
| `image_geotags` | Camera, target, field of view and related measurements |
| `image_references` | Image key, relationship label and WOF place ID |
| `object_locations` | Distinct coordinates calculated for each object |

Use local WOF fixtures for the place lookup. Apply an edit, close the database, reopen it and rebuild the album from stored observations. Compare that result with the WOF-backed album. The database implementation should not need to invent a `wof:repo`, a `wof:placetype` or an alternate geometry filename.

**Milestone:** Both implementations pass the same behavioral tests. Differences are confined to how records are read, identified and saved. Use the example to decide which interfaces merit public support.

## How to test the roadmap

Keep the [existing regression tests](ARCHITECTURE.md#testing) as the compatibility checks for SFO Museum. Add a shared set of scenarios that compares geographic meaning rather than serialized bytes. Run each scenario against both storage implementations.

| Scenario | What to verify |
| --- | --- |
| Replace a camera position | The old point disappears unless another image still contributes it. Named places and sibling cameras remain. |
| Remove a shared place from one image | The other image still contributes the place and its ancestors. |
| Change one relationship | Other labels survive, even when two labels refer to the same place. |
| Remove the last association | The selected fallback policy is honored. A fallback is not counted as a reference. |
| Edit before storage reflects a previous write | The proposed image contributes once, without its stale stored geometry. |
| Resolve an unavailable place | The caller receives an error and no writes occur. |
| Rebuild after saving | The stored observations reproduce the same coordinates, relationships and ancestors. |
| Use text identifiers | Distinct native keys remain distinct and are never sent to the WOF place reader. |

Test the proposed command with local place fixtures. Compare its output with the in-memory result, including the removal of Oakland from the archive example. Check that an unknown place produces a nonzero exit status and no summary. For synchronization, verify that a partial export cannot erase observations and that moving an image updates both objects.

Keep format-specific assertions separate. The WOF tests should check property names, alternate labels, deprecation and response order. The SQLite tests should check that a failed transaction leaves both image and subject data unchanged.

## Questions to defer until there is a concrete use case

- **Should every association appear on the map?** A studio photograph of a specimen might be taken in San Francisco even though the specimen was collected in the Galápagos. Recording both facts need not mean mapping both points.
- **Can an object have its own geographic assertions?** A painting's place of creation belongs to the work, not necessarily to any digital reproduction. Recompiling from images must not erase independently catalogued facts.
- **Can an image belong to several objects?** Supporting this requires deciding which subjects to rebuild and what to do if only some updates succeed.
- **Are other geographic authorities needed?** A second gazetteer would require a way to distinguish place identifiers, interpret ancestry and choose representative coordinates. It is not necessary to demonstrate support for a non-WOF collection.

The first useful release would let a second institution keep its own catalog, identifiers and storage while using WOF for places. Broader support should follow demonstrated needs rather than become a prerequisite for that release.
