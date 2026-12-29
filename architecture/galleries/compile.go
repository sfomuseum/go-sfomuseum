package galleries

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/tidwall/gjson"
	"github.com/whosonfirst/go-whosonfirst/v5/feature/properties"
	"github.com/whosonfirst/go-whosonfirst/v5/iterate"
	"github.com/whosonfirst/go-whosonfirst/v5/uri"
)

// CompileGalleriesData generates a list of Gallery structs to be used as the source data for a GalleriesLookup instance.
// The list of galleries is compiled by iterating over one or more sources. iterator_uri is a valid
// github.com/whosonfirst/go-whosonfirst/v5/iterate URI and iterator_sources are one or more source URIs to process.
func CompileGalleriesData(ctx context.Context, iterator_uri string, iterator_sources ...string) ([]*Gallery, error) {

	lookup := make([]*Gallery, 0)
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
			return nil, fmt.Errorf("Failed load feature from %s, %w", rec.Path, err)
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

		sfomid_rsp := gjson.GetBytes(body, "properties.sfomuseum:gallery_id")

		if !sfomid_rsp.Exists() {
			return nil, fmt.Errorf("Missing sfomuseum:gallery_id property (%s)", rec.Path)
		}

		mapid_rsp := gjson.GetBytes(body, "properties.sfomuseum:map_id")
		inception_rsp := gjson.GetBytes(body, "properties.edtf:inception")
		cessation_rsp := gjson.GetBytes(body, "properties.edtf:cessation")

		g := &Gallery{
			WhosOnFirstId: wof_id,
			SFOMuseumId:   sfomid_rsp.Int(),
			MapId:         mapid_rsp.String(),
			Name:          wof_name,
			Inception:     inception_rsp.String(),
			Cessation:     cessation_rsp.String(),
			IsCurrent:     fl.Flag(),
		}

		mu.Lock()
		lookup = append(lookup, g)
		mu.Unlock()
	}

	return lookup, nil
}
