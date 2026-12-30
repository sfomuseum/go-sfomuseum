# How the Geo Package Works

Start with [Geo Package Concepts](CONCEPTS.md) for the distinction between a subject, a depiction and a referenced place. This guide follows an edit from the initial read through the returned GeoJSON. See [Architecture](ARCHITECTURE.md) for package responsibilities and regression tests.

## Calculation, Write Order and Return Order

The edited image contributes to the subject's geometry. That dependency does **not** mean the image must be saved first. The package can use the proposed edit in memory while the reader still sees the old record.

| Operation | Write order | Returned result |
| --- | --- | --- |
| Add or replace a geotag | Changed subject, changed depiction, field of view | `FeatureCollection`: subject, depiction, field of view |
| Remove a geotag | Deprecated field of view if listed, depiction, subject | `FeatureCollection`: subject, depiction |
| Assign or remove georeferences | New or replaced alternates, changed depiction, changed subject | `FeatureCollection`: subject, depiction |
| Recompile a subject | No writes by the library function | Change flag, subject bytes, error |

The write order describes calls to the writers. Some destinations publish changes only when the writer closes. The order of features in a response is **not** a log of writes.

## Add or Replace a Geotag

[`AddGeotagDepiction`](../../geo/geotag/add.go) receives a depiction ID and a geotag feature containing a camera point and field of view.

1. **Find the records.** Create the writers, read the depiction and follow `wof:parent_id` to its subject. Load the camera and target parent places when specified.
2. **Collect camera locations.** Include the edited image once in the subject's `geotag:depictions`. Use the incoming camera point for that image rather than its stored point. Read the other tagged images for their camera positions, camera parents, targets and ancestors.
3. **Resolve named places.** Read `georef:depicted` on the subject and edited depiction. Look up the place IDs, not the image IDs in `georef:depictions`.
4. **Update the subject.** Combine the distinct camera and place coordinates. Keep camera and target IDs in separate arrays and collect the associated parent and ancestor IDs. Write the subject if it changed.
5. **Update the depiction.** Store the camera and target coordinates, angle, bearing, distance, parent IDs and `geotag:subject`. Combine the new camera position with the image's referenced places. Include `geotag-fov` in `src:geom_alt` without dropping other labels. Write the depiction if it changed.
6. **Save the field of view.** Format the `LineString` and write it separately. Close the writers and append the alternate feature to the two principal features in the response.

The camera point describes where the photographer stood. The field of view describes what they could see. The midpoint of that line is not a substitute for the camera position.

## Remove a Geotag

[`RemoveGeotagDepiction`](../../geo/geotag/remove.go) calculates what remains **before** writing any of the records.

1. Read the depiction and save its `geotag:subject` ID before deleting the geotag properties.
2. If `src:geom_alt` lists `geotag-fov`, remove that label, read the alternate and prepare a copy with `edtf:deprecated` set to today's date. Leave unrelated labels alone.
3. Remove the depiction's `geotag:*` properties **in memory**, then derive its geometry from the remaining place references. Otherwise the old camera point would still be an input to the calculation.
4. Read the subject. Walk its `geotag:depictions`, skipping the edited image even if its stored version still has a camera point. Rebuild the image list, camera IDs, target IDs and ancestor IDs from the remaining tagged images. Combine their camera points with the subject's referenced places.
5. For each record independently, use `DefaultGeometry` if no coordinates remain. If a fallback is needed but none was supplied, return an error. When the last geotag is gone, leave the subject without `geotag:*` properties.
6. Write the prepared alternate if present, then the depiction and subject. Close the writers and return the two principal features.

## Assign or Remove Georeferences

[`AssignReferences`](../../geo/georeference/assign.go) implements both `AddReferences` and `RemoveAllReferences`. **An empty reference list means remove all georeferences from this depiction.** It is not a no-op. An individual reference with no IDs is invalid.

1. **Validate the request.** Check that every reference has a label and IDs. Derive the final alternate labels and reject duplicates before writing.
2. **Plan what to retain.** Read the depiction, its repository, `wof:parent_id` and active alternate labels. For a nonempty request, replace the supplied relationships and keep unrelated ones. For removal, exclude all `georef_` alternates but keep other kinds of alternate geometry.
3. **Read the inputs.** Load retained alternates and referenced places. Merge place hierarchies and collect distinct place and ancestor IDs for `georef:whosonfirst_belongsto`.
4. **Build the depiction in memory.** Construct one `MultiPoint` alternate per incoming relationship from place centroids. Combine those points with retained geometry, using the camera coordinates for `geotag-fov` when available. If there are no alternates, take the default feature's centroid and hierarchies together.
5. **Recompile the subject.** Read the parent and pass the proposed depiction geometry and references in `SkipList`. The procedure below runs before any alternate or principal record is written.
6. **Persist the edit.** Create the writers, write the incoming alternates, then write the changed principal records. Close the writers and return the subject and depiction. Retained alternates are inputs, not files to rewrite.

## Recompile a Subject

[`RecompileGeorefencesForSubject`](../../geo/georeference/subject.go) can also run independently, for example after editing images outside the application. Its input is the subject body, not an instruction to write it.

1. **Identify the images.** Combine `millsfield:images`, `geotag:depictions` and the keys of `SkipList`. Sort and deduplicate the IDs. This includes images that contribute only a camera location.
2. **Choose one version of each image.** If the ID is in `SkipList`, use that entry instead of reading the image. Otherwise load the stored depiction. The name means “skip the read,” not “skip the image.”
3. **Group the places.** Collect distinct place IDs under each relationship in `georef:depicted`. Include an image in `georef:depictions` only if it contributes at least one referenced place.
4. **Select contributing geometries.** An image contributes if it has references or is still geotagged. An untagged image whose final reference was removed does not contribute its fallback point.
5. **Resolve ancestry and geometry.** Load the referenced places, merge their hierarchies and include their ancestors in `georef:whosonfirst_belongsto`. Combine the selected geometries, keeping individual points from a `MultiPoint` and removing duplicate coordinates. If no image contributes geometry, use `DefaultGeometryFeatureId` to obtain the subject's fallback centroid and hierarchies.
6. **Return the result.** Compare the calculated properties with the subject, update `georef:lastmodified` only on change, and return `(hasChanged, updatedBody, error)`. The caller decides whether to write.

## Storage and Failure Boundaries

[`geo/writers`](../../geo/writers/writers.go) sends each principal write to its destination and an in-memory buffer. This allows the response to contain the formatted record even when a remote reader cannot see the write yet. For operations that skip unchanged records, `AsFeatureCollectionWithDefaults` fills the corresponding response slot from the supplied record body. This is separate from choosing a **geographic** fallback.

The writes are not a transaction. A later write or close can fail after an earlier write succeeded. Separate requests editing the same subject are not serialized. When diagnosing an interrupted edit, compare the stored depiction, its active alternates and the subject rather than assuming all three changed together.

## Application Entry Points

`geo/app/geotag/{add,remove}` exposes CLI and AWS Lambda modes. `geo/app/georeference/{add,remove}` and `geo/app/georeference/subject/recompile` provide CLI entry points. The wrappers configure readers, writer URIs and GitHub access where applicable. The standalone recompilation command is responsible for saving changed subjects.
