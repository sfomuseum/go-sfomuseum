# Lookup concepts

A lookup answers “Which records in this dataset match this code?” It does not necessarily answer “Which record should I use?”

Consider a photograph of a departure board. The caption identifies a flight, an airline and gate `A1`. Which gate should appear on a historical map? The name on the board is a useful starting point, but it may have been used for more than one physical gate. The date of the photograph matters.

## Records, codes and aliases

A **record** represents one entry in a particular dataset. A **code** is a string that can be used to find it. Different codes for the same record are **aliases**. They need not be different spellings of a name. A gate name and a numeric Who's On First (WOF) ID are aliases if both lead to the same gate record.

Suppose a dataset contains these two gates. The IDs and dates are illustrative.

| Name | WOF ID | Inception | Cessation |
| --- | --- | --- | --- |
| A1 | 101 | 1983-01-01 | 1999-12-31 |
| A1 | 202 | 2000-01-01 | .. |

The gate lookup indexes each record under its name and the decimal representation of its WOF ID:

```text
"101"  ->  first gate
"202"  ->  second gate
"A1"   ->  first gate, second gate
```

This works in both directions: one record can have several codes and one code can lead to several records. The two matches for `A1` are not duplicates. Removing either would make it impossible to identify the correct gate for some photographs.

`Find` returns candidates. For a photograph taken in 1995, use a date-aware function such as `gates.FindGateForDateWithLookup`. For a question about the airport today, use `gates.FindCurrentGateWithLookup`. Taking the first or last result is not a substitute for either question. See [why time matters](../architecture/CONCEPTS.md) for more about the lifetime of airport features.

## Which kind of identifier?

Sometimes a code is ambiguous for a different reason. Imagine two collection objects:

| Object | WOF ID | SFO Museum object ID | Accession number |
| --- | --- | --- | --- |
| Photograph | 123 | 456 | 1987.042 |
| Postcard | 789 | 123 | 1987.043 |

The [collection lookup](../../curatorial/collection/lookup.go) indexes both plain values and certain **qualified** values. A qualifier says which identifier system the caller means.

| Code passed to `Find` | Matches in this example |
| --- | --- |
| `123` | Both objects |
| `wof:id=123` | Photograph |
| `sfomuseum:object_id=123` | Postcard |
| `1987.043` | Postcard |
| `sfomuseum:accession_number=1987.043` | Postcard |

If a CSV column is explicitly a WOF ID, keeping that information when looking up an object avoids an unnecessary ambiguity. If the column just says “ID”, choosing the first result might silently attach a photograph to the wrong object.

`wof:id=123` is a literal key, not a query expression. The collection package creates that key. The gate package does not. Passing `wof:id=101` to the gate lookup above would not find the first gate; passing `101` would.

The shared index does not trim whitespace, change case, remove leading zeroes or search parts of strings. `00123` and `123` are distinct keys. Whether both should identify the same record is a decision for the package that supplies the codes.

## Which dataset?

A **provider** is the implementation that knows how to read one kind of record and which codes to index. A **source** is where that provider gets its records. Choosing another provider can change the meaning of a query. Choosing another source can change which records are available.

For example, the FlySFO and SFO Museum airline providers both index IATA codes. The SFO Museum provider also indexes qualified codes such as `iata:code=UA` and ICAO callsigns. A failed search for a qualified code in the FlySFO lookup does not establish that the airline is absent.

Similarly, an embedded dataset reflects the data compiled into the executable. A GitHub lookup fetches a file when the lookup is created. Neither checks for changes each time `Find` is called. When two applications disagree, compare their providers and source data before investigating the index.

## What changes when a record is appended?

`Append` adds another record to one lookup in memory. It does not update the source file, change another lookup's matches or replace a previous record with the same ID. Appending another `A1` makes it another candidate. Appending the same record twice can also produce two matches.

This differs from repeating an alias **within a single record**. If an object's WOF ID and museum ID are both `123`, that record contributes only once to the plain key `123` when indexed. Its two qualified keys remain distinct.

Treat records as read-only after handing them to a lookup, including the pointers returned by `Find`. Changing a gate's `Name` does not rebuild the index. The gate could still be found under its old name and could appear changed to another caller sharing the record.

Continue with [How lookups work](HOWITWORKS.md) for a self-contained example or [Architecture](ARCHITECTURE.md) for the provider and code reference.
