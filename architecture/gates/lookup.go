package gates

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"

	"github.com/sfomuseum/go-sfomuseum/v2/architecture"
	"github.com/sfomuseum/go-sfomuseum/v2/architecture/data"
	"github.com/sfomuseum/go-sfomuseum/v2/internal/lookup"
)

// DATA_JSON is the filename of the embedded precompiled gates JSON data file.
const DATA_JSON string = "gates.json"

var embedded lookup.Cache[Gate]

// GatesLookupFunc populates the lookup table when invoked.
type GatesLookupFunc func(context.Context)

// GatesLookup implements architecture.Lookup backed by SFO Museum gate data.
type GatesLookup struct {
	index lookup.Index[Gate]
	architecture.Lookup
}

func init() {
	ctx := context.Background()
	architecture.RegisterLookup(ctx, "gates", NewLookup)
}

// NewLookup returns an architecture.Lookup instance backed by SFO Museum gate data.
// By default it loads precompiled embedded data from DATA_JSON (for example, "gates://").
// Supported URI host variants also include:
//
//	gates://github
//
// Loads remote data from https://raw.githubusercontent.com/sfomuseum/go-sfomuseum-architecture/main/data/gates.json.
//
//	gates://iterator?uri={URI}&source={SOURCE}
//
// Compiles data at runtime using a github.com/whosonfirst/go-whosonfirst/v5/iterate iterator.
func NewLookup(ctx context.Context, uri string) (architecture.Lookup, error) {

	u, err := url.Parse(uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse URI, %w", err)
	}

	// Reminder: u.Scheme is used by the architecture.Lookup constructor

	switch u.Host {
	case "iterator":

		q := u.Query()

		iterator_uri := q.Get("uri")
		iterator_sources := q["source"]

		return NewLookupFromIterator(ctx, iterator_uri, iterator_sources...)

	case "github":

		data_url := fmt.Sprintf("https://raw.githubusercontent.com/sfomuseum/go-sfomuseum-architecture/main/data/%s", DATA_JSON)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, data_url, nil)

		if err != nil {
			return nil, fmt.Errorf("Failed to create request for remote data from Github, %w", err)
		}

		rsp, err := http.DefaultClient.Do(req)

		if err != nil {
			return nil, fmt.Errorf("Failed to load remote data from Github, %w", err)
		}

		if rsp.StatusCode != http.StatusOK {
			rsp.Body.Close()
			return nil, fmt.Errorf("Failed to load remote data from Github, status %d", rsp.StatusCode)
		}

		lookup_func := NewLookupFuncWithReader(ctx, rsp.Body)
		return NewLookupWithLookupFunc(ctx, lookup_func)

	default:

		l := &GatesLookup{}
		err = embedded.Load(ctx, &l.index, func() error {
			fs := data.FS
			fh, err := fs.Open(DATA_JSON)

			if err != nil {
				return fmt.Errorf("Failed to load local precompiled data, %w", err)
			}

			return l.index.Build(ctx, NewLookupFuncWithReader(ctx, fh), lookupCodes)
		})

		if err != nil {
			return nil, err
		}

		return l, nil
	}
}

// NewLookupFuncWithReader decodes JSON gate data from r (closing r immediately)
// and returns a GatesLookupFunc that populates the lookup table when invoked.
func NewLookupFuncWithReader(ctx context.Context, r io.ReadCloser) GatesLookupFunc {

	defer r.Close()

	var gates_list []*Gate

	dec := jsontext.NewDecoder(r)
	err := json.UnmarshalDecode(dec, &gates_list)

	if err != nil {
		return lookup.Rows[Gate](nil, err)
	}

	return NewLookupFuncWithGates(ctx, gates_list)
}

// NewLookupFuncWithGates returns a GatesLookupFunc that populates the lookup table
// with gates_list when invoked.
func NewLookupFuncWithGates(ctx context.Context, gates_list []*Gate) GatesLookupFunc {

	return lookup.Rows(gates_list, nil)
}

// NewLookupWithLookupFunc returns an architecture.Lookup instance initialized using lookup_func.
func NewLookupWithLookupFunc(ctx context.Context, lookup_func GatesLookupFunc) (architecture.Lookup, error) {

	l := &GatesLookup{}
	err := l.index.Build(ctx, lookup_func, lookupCodes)

	if err != nil {
		return nil, err
	}

	return l, nil
}

// NewLookupFromIterator compiles gate data from iterator_sources using iterator_uri
// and returns an architecture.Lookup instance initialized with that data.
func NewLookupFromIterator(ctx context.Context, iterator_uri string, iterator_sources ...string) (architecture.Lookup, error) {

	gates_list, err := CompileGatesData(ctx, iterator_uri, iterator_sources...)

	if err != nil {
		return nil, fmt.Errorf("Failed to compile gates data, %w", err)
	}

	lookup_func := NewLookupFuncWithGates(ctx, gates_list)
	return NewLookupWithLookupFunc(ctx, lookup_func)
}

// Find returns all *Gate records matching code, sorted by inception and cessation dates.
func (l *GatesLookup) Find(ctx context.Context, code string) ([]any, error) {

	gates := l.index.Find(code)

	if len(gates) == 0 {
		return nil, fmt.Errorf("Code '%s' not found", code)
	}

	sort.Slice(gates, func(i, j int) bool {

		inception_i := gates[i].Inception
		cessation_i := gates[i].Cessation

		inception_j := gates[j].Inception
		cessation_j := gates[j].Cessation

		date_i := fmt.Sprintf("%s - %s", inception_i, cessation_i)
		date_j := fmt.Sprintf("%s - %s", inception_j, cessation_j)

		return date_i < date_j
	})

	gates_list := make([]any, len(gates))

	for idx, g := range gates {
		gates_list[idx] = g
	}

	return gates_list, nil
}

// Append indexes data (expected to be *Gate) into the lookup table.
func (l *GatesLookup) Append(ctx context.Context, data any) error {

	if ctx.Err() != nil {
		return ctx.Err()
	}

	record, ok := data.(*Gate)

	if !ok || record == nil {
		return fmt.Errorf("Expected *Gate, got %T", data)
	}

	l.index.Append(record, lookupCodes(record))
	return nil
}

func lookupCodes(data *Gate) []string {

	str_wofid := strconv.FormatInt(data.WhosOnFirstId, 10)

	possible_codes := []string{
		data.Name,
		str_wofid,
	}

	return possible_codes
}
