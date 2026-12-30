package terminals

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	_ "log"
	"net/http"
	"net/url"
	"sort"
	"strconv"

	"github.com/sfomuseum/go-sfomuseum/v2/architecture"
	"github.com/sfomuseum/go-sfomuseum/v2/architecture/data"
	"github.com/sfomuseum/go-sfomuseum/v2/internal/lookup"
)

// DATA_JSON is the filename of the embedded precompiled terminals JSON data file.
const DATA_JSON string = "terminals.json"

var embedded lookup.Cache[Terminal]

// TerminalsLookupFunc populates the lookup table when invoked.
type TerminalsLookupFunc func(context.Context)

// TerminalsLookup implements architecture.Lookup backed by SFO Museum terminal data.
type TerminalsLookup struct {
	index lookup.Index[Terminal]
	architecture.Lookup
}

func init() {
	ctx := context.Background()
	architecture.RegisterLookup(ctx, "terminals", NewLookup)
}

// NewLookup returns an architecture.Lookup instance backed by SFO Museum terminal data.
// By default it loads precompiled embedded data from DATA_JSON (for example, "terminals://").
// Supported URI host variants also include:
//
//	terminals://github
//
// Loads remote data from https://raw.githubusercontent.com/sfomuseum/go-sfomuseum-architecture/main/data/terminals.json.
//
//	terminals://iterator?uri={URI}&source={SOURCE}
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

		l := &TerminalsLookup{}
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

// NewLookupFuncWithReader decodes JSON terminal data from r (closing r immediately)
// and returns a TerminalsLookupFunc that populates the lookup table when invoked.
func NewLookupFuncWithReader(ctx context.Context, r io.ReadCloser) TerminalsLookupFunc {

	defer r.Close()

	var terminals_list []*Terminal

	dec := jsontext.NewDecoder(r)
	err := json.UnmarshalDecode(dec, &terminals_list)

	if err != nil {
		return lookup.Rows[Terminal](nil, err)
	}

	return NewLookupFuncWithTerminals(ctx, terminals_list)
}

// NewLookupFuncWithTerminals returns a TerminalsLookupFunc that populates the lookup table
// with terminals_list when invoked.
func NewLookupFuncWithTerminals(ctx context.Context, terminals_list []*Terminal) TerminalsLookupFunc {

	return lookup.Rows(terminals_list, nil)
}

// NewLookupWithLookupFunc returns an architecture.Lookup instance initialized using lookup_func.
func NewLookupWithLookupFunc(ctx context.Context, lookup_func TerminalsLookupFunc) (architecture.Lookup, error) {

	l := &TerminalsLookup{}
	err := l.index.Build(ctx, lookup_func, lookupCodes)

	if err != nil {
		return nil, err
	}

	return l, nil
}

// NewLookupFromIterator compiles terminal data from iterator_sources using iterator_uri
// and returns an architecture.Lookup instance initialized with that data.
func NewLookupFromIterator(ctx context.Context, iterator_uri string, iterator_sources ...string) (architecture.Lookup, error) {

	terminals_list, err := CompileTerminalsData(ctx, iterator_uri, iterator_sources...)

	if err != nil {
		return nil, fmt.Errorf("Failed to compile terminals data, %w", err)
	}

	lookup_func := NewLookupFuncWithTerminals(ctx, terminals_list)
	return NewLookupWithLookupFunc(ctx, lookup_func)
}

// Find returns all *Terminal records matching code, sorted by inception and cessation dates.
func (l *TerminalsLookup) Find(ctx context.Context, code string) ([]any, error) {

	terminals := l.index.Find(code)

	if len(terminals) == 0 {
		return nil, fmt.Errorf("Code '%s' not found", code)
	}

	sort.Slice(terminals, func(i, j int) bool {

		inception_i := terminals[i].Inception
		cessation_i := terminals[i].Cessation

		inception_j := terminals[j].Inception
		cessation_j := terminals[j].Cessation

		date_i := fmt.Sprintf("%s - %s", inception_i, cessation_i)
		date_j := fmt.Sprintf("%s - %s", inception_j, cessation_j)

		return date_i < date_j
	})

	terminals_list := make([]any, len(terminals))

	for idx, t := range terminals {
		terminals_list[idx] = t
	}

	return terminals_list, nil
}

// Append indexes data (expected to be *Terminal) into the lookup table.
func (l *TerminalsLookup) Append(ctx context.Context, data any) error {

	if ctx.Err() != nil {
		return ctx.Err()
	}

	record, ok := data.(*Terminal)

	if !ok || record == nil {
		return fmt.Errorf("Expected *Terminal, got %T", data)
	}

	l.index.Append(record, lookupCodes(record))
	return nil
}

func lookupCodes(data *Terminal) []string {

	str_wofid := strconv.FormatInt(data.WhosOnFirstId, 10)

	possible_codes := []string{
		data.Name,
		str_wofid,
	}

	for _, n := range data.PreferredNames {
		possible_codes = append(possible_codes, n)
	}

	for _, n := range data.VariantNames {
		possible_codes = append(possible_codes, n)
	}

	if data.SFOMuseumId != "" {
		possible_codes = append(possible_codes, data.SFOMuseumId)
	}

	return possible_codes
}
