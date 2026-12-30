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

The first question to ask is **what can the institution already do?** The three institutions above have different answers:

| Institution | What it already does | What it needs from `geo` |
| --- | --- | --- |
| Historical society | Queries all the photographs in an album and can save an edit in a transaction. | Calculate the consequences of an edit before committing it. No second copy of the membership list is needed. |
| Museum with a hosted catalog | Retrieves an object and its scans but cannot update them. | Keep observations outside the catalog and join the results to the website by accession number. |
| Archive | Receives periodic exports and edits a spreadsheet. | Check the joins, report discrepancies and produce repeatable exports without requiring staff to write a program. |

The difference is not the geography. All three need to answer questions such as “Does any other image still refer to this place?” The difference is who can assemble the evidence for the calculation and who can act on the result.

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

“Parent” also means two different things here. Moving `IMG-002` to another album changes its parent in the catalog. Correcting the camera coordinates might change the geographic parent returned by `wof pip`. Neither change implies the other. In particular, running `wof repip` on an image is not a substitute for asking the catalog which album owns it.

#### Choosing a place by name

Suppose a catalog entry says only “Oakland”. A search might return several localities, a neighborhood and a cemetery. A cataloguer might use a postmark, a state name on the reverse of the card or the date of publication to choose between them. Store the chosen WOF ID with the relationship, not the position of the result in a search listing. If the evidence is insufficient, leave the entry for review rather than silently choosing the first result.

That is the work a proposed `geo resolve-place` interface would help with. Before writing one, try the Spelunker web interface. If it meets the cataloguer's needs, the only integration required might be a field in the cataloguing application for the selected ID. A spatial query takes a geometry, not a name, so installing a point-in-polygon server alone would not address this use case.

For historical collections, a modern boundary is not necessarily evidence of the boundary at the time a photograph was taken. WOF spatial queries can filter by dates and record status. The [hierarchy resolver](https://github.com/whosonfirst/go-whosonfirst/blob/main/docs/SPATIAL.md#hierarchy-resolvers) normally excludes deprecated, superseded and non-current candidates. An institution should decide which records are appropriate for its question and record the cataloguer's choice separately from a suggested match.

#### Working locally or sharing a place index

An institution that needs local boundary queries could build a SQLite index with the upstream `wof` command. For example, given a checkout of the US administrative data:

```sh
wof index sql -spatial-tables \
    -database-uri 'sql://sqlite?dsn=places.db' \
    /path/to/whosonfirst-data-admin-us

wof pip -spatial-database-uri 'sqlite://sqlite?dsn=places.db' \
    -latitude 21.3069 -longitude -157.8583
```

`places.db` indexes WOF places, not the society's albums or observations. It can be rebuilt without losing the cataloguer's work. A Go application could query the index directly, or several applications could share `wof-spatial-http-server`. An institution that only looks up known IDs could skip the spatial index altogether. Check the available [WOF database options](https://github.com/whosonfirst/go-whosonfirst/blob/main/docs/DATABASES.md) before writing a separate place cache.

For example, a developer could start the upstream server with the same index and ask which boundaries contain the point:

```sh
wof-spatial-http-server -spatial-database-uri 'sqlite://sqlite?dsn=places.db'
```

From another terminal:

```sh
curl -s http://localhost:8080/api/point-in-polygon \
    -d '{"geometry":{"type":"Point","coordinates":[-157.8583,21.3069]}}'
```

The response lists matching places. The cataloguing application still has to decide which matches to display and whether to save one. The HTTP server also supports intersections. The upstream gRPC service is an alternative for point-in-polygon requests, but does not provide intersections.

For a small set of boundaries, an application could load the in-memory `rtree://` index at startup. SQLite avoids repeating that work each time. Read-only PMTiles can be useful for querying a large area without installing a local database of every place. Tile boundaries can clip geometries, however, and the tiles may omit properties such as `wof:hierarchy`. Do not assume a tile query supplies the complete place record needed to rebuild an album.

Consider an archive with 100,000 images referring to 3,000 distinct places. It could collect the distinct IDs before a batch run and read each place once. If it needs to work offline, it could keep the WOF records locally. The useful part of a proposed `geo cache-places` operation would be identifying **which** records the collection needs and reporting missing ones, not providing another implementation of WOF storage. A check for completeness should include named places represented only by points, not just the polygons used for boundary queries.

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

For example, the relationship portion of the two summaries might look like this:

```json
{
  "subject_id": "ALB-42",
  "references": {"depicts": [300, 301]}
}
```

After the proposed edit:

```json
{
  "subject_id": "ALB-42",
  "references": {"depicts": [301]}
}
```

These are excerpts, not a proposed replacement for the source spreadsheet. Neither tells us which image supplied Berkeley. If a researcher wants to know why Berkeley appears on the map, the application needs the original rows.

There is a limit to what this command can check. If the caller accidentally leaves `00018` out of the input, the calculator cannot distinguish an incomplete export from a one-image album. The caller must establish that it has the whole album before replacing a published summary. An interactive editor that only knows about one changed image needs a way to load its siblings first.

This is why a command that reads and writes JSON is worth trying before designing a database interface. An institution could assemble the input in Python, invoke the command and save the output with its existing software. JSON is an exchange format for that one operation. Neither the catalog nor the geographic tables need to be JSON documents, and the institution does not need to implement a Go reader or writer.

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

## What would a complete workflow look like?

Suppose the historical society cannot change its catalog application after all. It can export a CSV file and would like to maintain the album's geography on a laptop. Here is how the same edit might work from initial import through publication. As above, the `geo` commands, flags and output are examples of a possible interface, not commands available today. The examples use the same local test places `300` and `301`, not real WOF IDs to use in production.

### 1. Establish which images belong to which objects

The society could start with a separate SQLite file. Unlike `places.db`, this file would contain original cataloguing work and would need to be backed up.

```sh
geo init -database collection-geo.db
```

SQLite is useful for a first example because staff can copy the file, inspect the tables and apply related changes in a transaction without running a database server. The point of the example is not to require every institution to migrate to SQLite. The historical society with direct access to its tables could skip this step and the import entirely.

The smallest useful catalog export might be `relationships.csv`:

```csv
subject_id,depiction_id
ALB-42,IMG-001
ALB-42,IMG-002
```

```sh
geo import-collection -database collection-geo.db -input relationships.csv
```

If the catalog exports `accession_number` and `image_number`, the importer could accept those column names instead. Titles and filenames might be convenient for display, but neither is necessary for calculating the album's geography. A filename that changes when an image is rescanned is a poor substitute for a stable image key.

An object with no photographs has no row in this file. That is fine for calculating albums with images, but not for distinguishing an empty album from a missing one. A society that needs to make that distinction should supply an object list as well.

### 2. Record what the images show

The society could keep `references.csv` separately from the catalog export:

```csv
image_id,relationship,place_id
IMG-001,depicts,300
IMG-001,depicts,301
IMG-002,depicts,300
```

```sh
geo import-references -database collection-geo.db \
    -input references.csv -mode merge -dry-run
```

The preview should identify unknown images, malformed rows and unavailable places by row number. It should also show which albums would change. If the preview is correct, the cataloguer could repeat the command without `-dry-run`.

The importer needs to read both rows for `IMG-001` before replacing anything. Applying each row as a replacement would leave only Berkeley. Similarly, if 150 photographs in a 200-image album change, the importer could prepare all 150 edits, load the other 50 photographs and rebuild the album once.

Now suppose someone supplies just one row, `IMG-001,depicts,301`. What does that mean? Assume `IMG-001` also has a separately recorded `published_in` reference.

| Mode | Result for `IMG-001` |
| --- | --- |
| `merge` | Retain Oakland, Berkeley and `published_in`. Do not add Berkeley twice. |
| `replace-label` | Keep only Berkeley under `depicts`. Retain `published_in`. |
| `replace-all` | Keep only the supplied Berkeley reference. Remove `published_in` as well. |

None of these modes changes `IMG-002` or either camera position. An empty file should not clear the collection. Removing the last reference for a label needs an explicit instruction naming the image and label.

Camera information could arrive independently through `geo import-geotags`. If the source only records longitude and latitude, the importer should say whether it accepts a position without a target. It should not manufacture a bearing, distance or field of view. A cataloguer could add those measurements later using an interactive editor.

### 3. Inspect the result and preview a correction

With the original three references and both camera positions recorded, a cataloguer could ask why the album appears in Hawaii:

```sh
geo inspect -database collection-geo.db -subject-id ALB-42
```

```text
ALB-42

Location        Relationship    Images
San Francisco   camera          IMG-001
Honolulu        camera          IMG-002
Oakland         depicts         IMG-001, IMG-002
Berkeley        depicts         IMG-001
```

The cataloguer can now open `IMG-002` and check the postcard. The Honolulu point is not a mistake. If the aim is a map of places depicted, the correction belongs in the export settings, not in the camera record.

For a different correction, suppose the cataloguer decides that neither reference on `IMG-001` is justified. A preview of the proposed removal might say:

```text
IMG-001  Remove depicts: Oakland, Berkeley
ALB-42   Remove location: Berkeley
ALB-42   Retain Oakland: still depicted by IMG-002
ALB-42   Camera positions unchanged
```

The preview and the saved edit should use the same calculation. If someone changes `IMG-002` between preview and approval, check for that change and calculate again before saving. The remaining examples assume the cataloguer has not applied this correction.

### 4. Reconcile the next catalog export

The following month, the export lists `IMG-002` under `ALB-43` and omits `IMG-001` altogether:

```sh
geo sync-collection -database collection-geo.db \
    -input next-month.csv -dry-run
```

```text
IMG-002  Moved from ALB-42 to ALB-43
IMG-001  Missing from export; retain observations for review
ALB-42   Rebuild if move accepted
ALB-43   Rebuild if move accepted
```

If `IMG-002` is a stable collection-wide key, its camera position and place references follow the image. Assuming `IMG-001` is still a member, `ALB-42` loses Honolulu but retains Oakland. `ALB-43` gains a contribution from the Honolulu camera and the Oakland postcard. Rebuilding only the new album would leave Honolulu on the old album's map.

Before acting on the missing image, establish what the export represents. A file of records changed this month says nothing about unchanged images. Even a supposedly complete export might be missing a page of API results. Report the discrepancy and preserve the observations until the institution confirms a withdrawal or supplies a corrected export. If image keys are only unique within an album, require confirmation that this is a move rather than two different images.

### 5. Check the data independently of repairing it

```sh
geo validate -database collection-geo.db -format csv
```

Validation should answer two different questions: can we trust the inputs, and do the saved results still agree with them?

| Finding | What to do next |
| --- | --- |
| An observation names an unknown image or an image has two parents. | Check the catalog export and identifier mapping before changing membership. |
| A camera latitude is outside the range -90 to 90. | Check the source, including whether longitude and latitude were reversed. |
| A referenced place cannot be read. | Check the place source or local copy before concluding that the ID is wrong. |
| The same image, label and place occur twice. | Confirm a duplicate. Two different labels naming the same place are not duplicates. |
| An album's coordinates or ancestors differ from a fresh calculation. | Inspect the contributing images and the version of the place data, then rebuild if appropriate. |
| A WOF feature lists a missing alternate geometry or two labels would use the same filename. | Check the WOF files and labels. This check does not apply to the society's relational tables. |

Keep this report read-only. Rebuilding a summary can correct a stale result, but it cannot recover a missing observation or decide whether a cataloguer chose the right Oakland.

```sh
geo rebuild -database collection-geo.db -subject-id ALB-42
geo rebuild -database collection-geo.db -place-id 300
```

The first command would rebuild one album. The second would find every image referring to Oakland and rebuild the affected objects, for example after a correction to Oakland's representative coordinates. Looking only at the old coordinates would miss the reason for the change. The place ID is the link between the corrected record and the cataloguer's original decision.

### 6. Publish different views of the same observations

```sh
geo export -database collection-geo.db -record-type reference \
    -format csv > object_places.csv

geo export -database collection-geo.db -record-type subject \
    -relationship depicts -format geojson > depicted-places.geojson

geo export -database collection-geo.db -record-type subject \
    -format jsonl > search.jsonl
```

The CSV could let researchers follow a place reference back to an image. The map could show Oakland and Berkeley without either camera position. The search index could include ancestors so that a search for California finds the album even if no cataloguer explicitly entered California.

Filtering must happen while the relationships are still available. A combined `MultiPoint` cannot tell the exporter which points are camera positions. If a location is both depicted and a camera position, a map of depicted places should still include it.

The same distinction matters when an institution records a precise location for internal use but withholds it from publication. Apply the institution's publication rules before calculating public summaries and check the exported properties as well as the map coordinates. Omitting a point while publishing its exact place ID may still disclose the location.

## Which part should be built first?

Start with `geo calculate` and a small set of local WOF fixtures. Give the same inputs to the existing SFO Museum workflow and to a program that knows nothing about WOF collection files. Compare the results. This tests the central claim of the proposal before committing to a new database schema, server or set of command-line flags.

Next, make the result explainable and repeatable with inspection, validation and rebuilding. A useful first export would be the one a participating institution can actually consume. If that institution can already query its own catalog and save results, there may be no reason to build an importer for it.

Use the SQLite example to find out what a second institution would need when it cannot write to its catalog. Try importing a complete snapshot before tackling synchronization. A successful first import tells us very little about whether the software can safely handle a reassignment, a partial export or a withdrawn record a year later.

An interactive application could eventually expose the same operations over HTTP. For example, `GET /subjects/ALB-42/geography` could return the inspection report and `POST /subjects/ALB-42/preview` could calculate an edit without saving it. Those would be **collection** endpoints. They would not duplicate the WOF server's `/api/point-in-polygon` or `/api/intersects` endpoints. A desktop application could call the same functions directly without running either server.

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
