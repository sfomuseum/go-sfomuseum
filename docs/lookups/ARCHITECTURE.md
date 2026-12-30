# Lookup architecture

The public packages decide **what matches**. The shared [`internal/lookup`](../../internal/lookup/index.go) package decides **how to store and retrieve those matches**. There is already a generic index, but there is no single generic public lookup constructor. [Future work](#future-work) considers whether to share more code.

See [Concepts](CONCEPTS.md) for examples of ambiguous identifiers and [How lookups work](HOWITWORKS.md) for a complete construction and query sequence.

## Package map

| Package | Responsibility |
| --- | --- |
| [airfield](../../airfield/lookup.go), [architecture](../../architecture/lookup.go), [curatorial](../../curatorial/lookup.go) | Each defines a public `Lookup` interface and owns a separate `go-roster/v2` registry of constructors. |
| [aircraft](../../airfield/aircraft/lookup.go), [airlines](../../airfield/airlines/lookup.go), [airports](../../airfield/airports/lookup.go), [flights](../../airfield/flights/lookup.go) | Select an airfield provider within a particular category. The same `sfomuseum` scheme can select different constructors in different registries. |
| Provider packages below | Register constructors, choose sources, decode or compile records, supply `lookupCodes`, implement `Find` and `Append`. |
| [internal/lookup](../../internal/lookup/index.go) | `Index[T]` stores typed records, `Cache[T]` shares successful embedded builds and `Rows` passes records or an error through an initializer. |

The registry maps a scheme to a constructor, not a code to a record. The index maps a code to records, not a scheme to a constructor. Registering a new provider does not load its dataset.

## Providers

The source column describes URI construction. Some packages also expose constructors for readers or slices. For example, the flight provider accepts only `iterator` through its URI constructor but can initialize from precompiled records through its Go functions.

| Provider | Record | Indexed values | URI sources |
| --- | --- | --- | --- |
| [aircraft/icao](../../airfield/aircraft/icao/lookup.go) | `Aircraft` | Designator, manufacturer code | Embedded, GitHub |
| [aircraft/sfomuseum](../../airfield/aircraft/sfomuseum/lookup.go) | `Aircraft` | WOF and museum IDs, ICAO designator, Wikidata ID | Embedded, GitHub, iterator |
| [airlines/flysfo](../../airfield/airlines/flysfo/lookup.go) | `Airline` | IATA and ICAO codes, WOF ID | Embedded, GitHub |
| [airlines/sfomuseum](../../airfield/airlines/sfomuseum/lookup.go) | `Airline` | WOF and museum IDs, IATA and ICAO codes, ICAO callsign, Wikidata ID | Embedded, GitHub, iterator |
| [airports/sfomuseum](../../airfield/airports/sfomuseum/lookup.go) | `Airport` | WOF and museum IDs, IATA and ICAO codes, Wikidata ID | Embedded, GitHub, iterator |
| [flights/sfomuseum](../../airfield/flights/sfomuseum/lookup.go) | `Flight` | WOF ID, SFO Museum flight ID | Iterator |
| [galleries](../../architecture/galleries/lookup.go) | `Gallery` | WOF and museum IDs, map ID | Embedded, GitHub, iterator |
| [gates](../../architecture/gates/lookup.go) | `Gate` | Name, WOF ID | Embedded, GitHub, iterator |
| [terminals](../../architecture/terminals/lookup.go) | `Terminal` | Name, WOF ID, preferred and variant names, museum ID | Embedded, GitHub, iterator |
| [collection](../../curatorial/collection/lookup.go) | `Object` | WOF and museum IDs, accession number, call number | Embedded, GitHub, iterator |
| [exhibitions](../../curatorial/exhibitions/lookup.go) | `Exhibition` | WOF and museum IDs, qualified website ID | Embedded, GitHub, iterator |
| [publicart](../../curatorial/publicart/lookup.go) | `PublicArtWork` | WOF and museum object IDs, map ID | Embedded, GitHub, iterator |

Consult each provider's `lookupCodes` for exact prefixes and optional fields. For example, the exhibitions provider adds a nonzero website ID as `sfomuseum_www:exhibition_id=…`, not as another bare number. The two `Aircraft` types and the two `Airline` types belong to different packages. A FlySFO `*Airline` cannot be appended to an SFO Museum airline lookup.

## Initialization and ownership

The public registries expose the same method signatures:

```go
type Lookup interface {
    Find(context.Context, string) ([]any, error)
    Append(context.Context, any) error
}
```

Each provider knows the concrete type behind `any`. For instance, `GatesLookup` contains an `Index[Gate]`. The index holds two maps of type `map[string][]*T`:

| Map | When populated | Who can see it |
| --- | --- | --- |
| `base` | Once during construction, before use | All instances using the same cached embedded build, or just the instance built from a separate source |
| `added` | On the first and subsequent calls to `Append` | Only the instance receiving the call |

### How an initializer supplies records

There are two different kinds of function involved. A registry factory receives a URI and returns a lookup and an error. A provider initializer such as `GatesLookupFunc` has the signature `func(context.Context)`. It has no return values. How does its caller receive records or a decoding error?

1. `Index.Build` creates a destination for this invocation and puts it in a derived context under a private, typed key.
2. `Build` invokes the initializer synchronously with that context. The function produced by `lookup.Rows` assigns the records and error to that destination.
3. `Build` checks the error, rejects nil records and calls the provider's code function for each record. It skips empty strings and repeated aliases within that record.
4. After checking cancellation, `Build` assigns the completed map to `base`. An unsuccessful build does not publish a partially populated map.

The destination belongs to one call, not to the package. An initializer that never supplies a result fails with `Lookup initializer did not supply records`. A wrapper around an existing initializer must pass on the supplied context and finish the work before returning. Starting the initializer in a goroutine and returning immediately would violate that contract.

Reader timing also varies. The gate reader decodes and closes its input while preparing the callback. The ICAO aircraft reader does both when the callback runs. Treat the latter as a single-use reader, not a reusable source of fresh data. Both paths report decoding errors through the constructor.

### What is shared between instances?

`Cache.Load` locks the provider's embedded cache while checking or building its base. A failed first build leaves the cache empty so a later caller can retry. Once built, another embedded lookup can reuse that base without reopening the file. A GitHub, iterator or caller-supplied reader lookup builds its own index even if the embedded lookup was constructed first.

`Index.Append` and `Index.Find` use the instance mutex to protect additions. `Find` copies the slice of base matches and appends the instance's additional matches to that copy. Sorting the result cannot reorder the cache. The mutex does not make `Build` a safe way to replace an index while it is in use.

The copy stops at the pointers. For example, changing a returned gate's name from `A1` to `B2` would change the record without moving its entry to the `B2` key. Another embedded lookup could see the new name under `A1`. Concurrent mutation of that record could also race with a reader. Neither the cache mutex nor the instance mutex protects caller edits. Treat indexed records as read-only.

## Results and errors

The shared index returns matching pointers. The provider handles an empty result, any ordering and conversion to `[]any`. Airfield and curatorial providers use their respective `NotFound` types. The three architecture `Find` implementations return a formatted error for a missing code and sort matches using inception and cessation strings. That ordering is not a test of whether the record was active on a date.

For example, [the gate date helpers](../../architecture/gates/gates.go) first call `Find`. They wrap lookup errors and skip candidates whose dates cannot be compared, logging the comparison failure at debug level. After filtering, the single-gate helper returns `NotFound` for zero remaining candidates and `MultipleCandidates` for more than one. A missing key and a known key with no active gate are therefore different paths. The current-gate helper checks `IsCurrent == 1` instead of comparing dates.

`Append` checks cancellation and the concrete pointer type before indexing a record. Do not assume that passing a context to `Find` interrupts a query. The in-memory `Index.Find` takes only the code.

## Testing

From the repository root, run the gate isolation tests without a remote dataset:

```sh
go test -race ./architecture/gates -run '^(TestLookupIsolation|TestEmbeddedAppendIsolation)$'
```

[`TestLookupIsolation`](../../architecture/gates/lookup_test.go) cancels one construction, retries, checks an absent internal-looking key, supplies malformed JSON and builds a second dataset with the same gate name but a different ID. Checking the IDs catches a lookup that returns plausible results from the wrong source.

`TestEmbeddedAppendIsolation` appends a gate named `pointer:1`. That spelling has no special meaning: it must be found when explicitly indexed and absent from a second embedded lookup. Together these tests exercise the index through a provider. They do not exercise simultaneous readers and writers or the failure of an actual HTTP request. Running sequential tests with `-race` does not create those scenarios.

## Future work

**Proposal, not an API:** extend the internal package with small helpers where a change should apply to every caller. Keep the provider in charge of the sequence of operations. A shared toolkit and a framework that dictates how every lookup works have different costs.

### Which repetition is worth removing?

Eleven providers make a GitHub request, check its status and arrange for the body to be closed. If a non-200 response leaks a body, every caller needs the same fix. A shared fetch operation would give us one place to handle cancellation, response status and ownership, and one place to test those cases with a local HTTP server. It would not need a type parameter. The provider would still choose the URL and explain which dataset failed to load.

By contrast, gate and terminal lookups both index names and WOF IDs. Terminals also index preferred and variant names. Adding a historic name to the terminal lookup should not make it a gate alias. Two similar expressions here encode separate cataloguing decisions. Leaving both visible is often clearer than introducing a configurable naming policy.

| Candidate | Benefit of sharing | Cost or boundary |
| --- | --- | --- |
| HTTP and embedded file access | Consistent cleanup and error handling | Keep remote freshness and embedded caching separate. Say who closes each reader. |
| JSON decoding | One tested path for a conventional array of records | The architecture and FlySFO readers decode one JSON value with `UnmarshalDecode`; other readers use `UnmarshalRead`. Changing the treatment of trailing input can break existing files. |
| Typed loading | Return records and errors directly instead of communicating through a context value | Existing exported callbacks cannot change signature without breaking callers. Preserve their invocation and close timing. |
| Result conversion and append validation | Test conversion, wrong types and typed nil pointers once | Preserve provider-specific errors and avoid an extra conversion for callers that already have typed records. |
| Sorting | Share an ordering rule if providers actually require the same one | A date comparison, current status and the choice of a single candidate are different operations. |
| URI selection and compilation | Less repeated constructor code | Airfield has nested registries, flights require an iterator through the URI, and ICAO has no iterator branch. A universal constructor would have to describe all those exceptions. |

### Would a typed public lookup help?

A caller that explicitly chooses gates could benefit from `Find` returning `[]*gates.Gate` and `Append` accepting only `*gates.Gate`. That would move type checking to the compiler. A caller choosing a provider from a configuration file may still need the existing interface.

Go does not consider a method returning `[]*gates.Gate` to implement one returning `[]any`. A typed implementation would need a wrapper with a different method set to satisfy today's registry. The wrapper would still have to convert each result and check each appended value. Introducing both APIs would also mean maintaining and documenting both, even if they use the same index.

An easier experiment would be a typed internal loader:

```go
type Loader[T any] func(context.Context) ([]*T, error)
```

That signature makes failure visible to the caller. It does not specify whether to cache records, when to open a reader or how to compile a flight. Try it on a path that does not require another layer of callbacks. If the new path still has to pass through all the old machinery, retaining the existing code may be simpler.

### What could go wrong?

Sharing a fix also shares a regression. A change to alias deduplication could remove legitimate historical matches across several packages. A cache keyed only by record type could serve an embedded dataset instead of the caller's file. A generic normalizer could collapse distinct accession numbers. These failures can return plausible results rather than obvious errors.

There is a cost to following the code as well. If understanding a gate query requires tracing a URI dispatcher, a loader, a cache, an adapter and half a dozen optional callbacks, fewer lines in `gates/lookup.go` have not made the implementation easier to maintain. Nor does using generics guarantee faster queries: the existing index already uses a map, and converting or copying results still costs work.

### How to decide

1. Test the shared index directly with small in-memory records. Cover repeated aliases versus different records sharing a key, failed and canceled cache builds followed by retries, independent result ordering and concurrent `Find` and `Append` calls. Check the final matches as well as running the race detector.
2. Try one helper at a time with gates, SFO Museum airlines and collection objects. Preserve date ordering, both forms of airline URI, qualified identifiers and existing error types. For a fetch helper, exercise cancellation, malformed input and non-200 responses locally.
3. Check the exceptions before migrating the rest. Can ICAO keep its deferred reader behavior? Can flights use the helper without pretending to have embedded data? If not, let those providers opt out.
4. Keep the package internal unless another application demonstrates a need for a public API. A standalone module would add versioning, releases and coordinated dependency updates. A second consumer would help establish which parts are useful without the museum's URI conventions and datasets.

The measure of success is whether a common mistake can be corrected in one place while a change to how a gate, airline or object is identified can still be made in its own package.
