package gates

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/whosonfirst/go-whosonfirst/v5/feature/properties"
	"github.com/whosonfirst/go-whosonfirst/v5/iterate"
	"github.com/whosonfirst/go-whosonfirst/v5/uri"
)

// CompileGatesData generates a list of Gate structs to be used as the source data for a GatesLookup instance.
// The list of gates is compiled by iterating over one or more sources. iterator_uri is a valid
// github.com/whosonfirst/go-whosonfirst/v5/iterate URI and iterator_sources are one or more source URIs to process.
func CompileGatesData(ctx context.Context, iterator_uri string, iterator_sources ...string) ([]*Gate, error) {

	lookup := make([]*Gate, 0)
	mu := new(sync.RWMutex)

	iter, err := iterate.NewIterator(ctx, iterator_uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to create iterator, %w", err)
	}

	for rec, err := range iter.Iterate(ctx, iterator_sources...) {

		if err != nil {
			return nil, err
		}

		select {
		case <-ctx.Done():
			rec.Body.Close()
			return nil, ctx.Err()
		default:
			// pass
		}

		if strings.HasSuffix(rec.Path, "~") {
			rec.Body.Close()
			continue
		}

		_, uri_args, err := uri.ParseURI(rec.Path)

		if err != nil {
			rec.Body.Close()
			return nil, fmt.Errorf("Failed to parse %s, %w", rec.Path, err)
		}

		if uri_args.IsAlternate {
			rec.Body.Close()
			continue
		}

		body, err := rec.ReadAllAndClose()

		if err != nil {
			return nil, fmt.Errorf("Failed to read %s, %w", rec.Path, err)
		}

		wof_id, err := properties.Id(body)

		if err != nil {
			return nil, fmt.Errorf("Failed to derive ID for %s, %w", rec.Path, err)
		}

		wof_name, err := properties.Name(body)

		if err != nil {
			return nil, fmt.Errorf("Failed to derive name for %s, %w", rec.Path, err)
		}

		fl, err := properties.IsCurrent(body)

		if err != nil {
			return nil, fmt.Errorf("Failed to determine is current for %s, %v", rec.Path, err)
		}

		inception := properties.Inception(body)
		cessation := properties.Cessation(body)

		g := &Gate{
			WhosOnFirstId: wof_id,
			Name:          wof_name,
			IsCurrent:     fl.Flag(),
			Inception:     inception,
			Cessation:     cessation,
		}

		mu.Lock()
		lookup = append(lookup, g)
		mu.Unlock()
	}

	return lookup, nil
}
