# How lookups work

There are two stages. Construction selects a provider, loads its records and builds or reuses an index. A query reads that index. In particular, `Find` on a GitHub-backed lookup does not make an HTTP request.

## 1. Register and select a provider

Suppose a program wants the gate records compiled into the executable:

```go
import (
    "context"
    "fmt"

    "github.com/sfomuseum/go-sfomuseum/v2/architecture"
    "github.com/sfomuseum/go-sfomuseum/v2/architecture/gates"
)

func printGates(ctx context.Context, code string) error {
    l, err := architecture.NewLookup(ctx, "gates://")

    if err != nil {
        return fmt.Errorf("Failed to load gates, %w", err)
    }

    results, err := l.Find(ctx, code)

    if err != nil {
        return fmt.Errorf("Failed to find gate %q, %w", code, err)
    }

    for _, result := range results {
        gate, ok := result.(*gates.Gate)

        if !ok {
            return fmt.Errorf("Expected *gates.Gate, got %T", result)
        }

        fmt.Println(gate.WhosOnFirstId, gate.Name, gate.Inception, gate.Cessation)
    }

    return nil
}
```

Importing `architecture/gates` runs its `init` function, which registers `gates.NewLookup` under the scheme `gates` with the architecture registry. `architecture.NewLookup` uses the scheme to select that constructor. The constructor interprets the rest of the URI.

The example needs a named import to refer to `*gates.Gate`. A program that only uses the registry can import the provider for registration alone:

```go
import _ "github.com/sfomuseum/go-sfomuseum/v2/architecture/gates"
```

Importing the registry alone does not register every implementation. If the scheme cannot be found, check imports before looking for a missing data file.

Airfield lookups have an additional choice. For example, `airfield.NewLookup(ctx, "airlines://sfomuseum/github")` selects [airlines](../../airfield/airlines/lookup.go), which rewrites the URI to `sfomuseum://github` and calls `airlines.NewAirlinesLookup`. The airline registry selects the SFO Museum provider, which fetches its airline data. An application already using the airline registry can start with the shorter URI. In either case it must import the provider.

## 2. Load a dataset

The [gate constructor](../../architecture/gates/lookup.go) has three source paths:

| URI | What happens during construction |
| --- | --- |
| `gates://` | Reuse the cached embedded index or open `gates.json` in `architecture/data` and build it. |
| `gates://github` | Request the configured remote JSON file, require HTTP 200 and decode the body into gate records. |
| `gates://iterator?uri=repo%3A%2F%2F&source=/data/gates` | Pass `repo://` and the source path to `CompileGatesData`. Repeat `source` for additional inputs. |

The iterator example assumes a suitable local repository and registered iterator. An iterator **compiles** records from source features. A reader of precompiled JSON expects the resulting list of gate records, not a directory of features. See [the architecture workflow](../architecture/HOWITWORKS.md) for how to refresh the embedded files.

The gate constructor takes the embedded path for any host other than `github` or `iterator`. For example, a misspelling of `github` can produce a successful lookup of the wrong dataset. Source support differs by provider; see the [provider table](ARCHITECTURE.md#providers).

## 3. Build an index from known records

To reproduce the [two gates example](CONCEPTS.md#records-codes-and-aliases) without relying on the current contents of an embedded file, supply the records directly. The following snippets share a function body with a `ctx context.Context` argument and an `error` result.

```go
records := []*gates.Gate{
    {Name: "A1", WhosOnFirstId: 101, Inception: "1983-01-01", Cessation: "1999-12-31"},
    {Name: "A1", WhosOnFirstId: 202, Inception: "2000-01-01", Cessation: ".."},
}

load := gates.NewLookupFuncWithGates(ctx, records)
l, err := gates.NewLookupWithLookupFunc(ctx, load)

if err != nil {
    return fmt.Errorf("Failed to index gates, %w", err)
}
```

`NewLookupFuncWithGates` prepares an initializer. It does not change any existing lookup. `NewLookupWithLookupFunc` creates a lookup and invokes the initializer. For each record the gate package supplies the name and WOF ID, and the shared index associates those strings with the record pointer.

For precompiled JSON, use `gates.NewLookupFuncWithReader(ctx, r)` in place of `NewLookupFuncWithGates`. It decodes and closes the reader before returning the initializer. A decoding error is reported when `NewLookupWithLookupFunc` consumes that initializer. Check the constructor error even if another gate lookup was already initialized successfully.

## 4. Find candidates and select a gate

```go
matches, err := l.Find(ctx, "A1")

if err != nil {
    return err
}

fmt.Println(len(matches)) // 2

gate, err := gates.FindGateForDateWithLookup(ctx, l, "A1", "1995-06-01")

if err != nil {
    return err
}

fmt.Println(gate.WhosOnFirstId) // 101
```

`Find` gets an independent slice of matching pointers. The gate implementation sorts the candidates by their inception and cessation strings and converts the slice to `[]any`. It returns an error if there are no matches.

The date helper answers a different question. It checks the date against the candidates' lifetimes. The `WithLookup` part matters: it uses the two records supplied above rather than opening the default gate dataset. Use `FindAllGatesForDateWithLookup` when the caller needs to examine all the candidates for that date.

## 5. Append a record and repeat the query

```go
err = l.Append(ctx, &gates.Gate{Name: "B2", WhosOnFirstId: 303})

if err != nil {
    return err
}

matches, err = l.Find(ctx, "303")

if err != nil {
    return err
}

fmt.Println(len(matches)) // 1
return nil
```

The gate implementation checks cancellation and requires a non-nil `*gates.Gate`. It computes the same aliases used during construction. Both `B2` and `303` now find the new record. The original `records` slice still contains two gates. Building another lookup from that slice will not include `B2`.

This also holds when two lookups share an embedded index. Sharing the original index avoids decoding and indexing the same file twice, but each lookup keeps its additions separately. [Architecture](ARCHITECTURE.md) describes what the mutex protects and why the records themselves must still be treated as read-only.
