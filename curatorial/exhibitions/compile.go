package exhibitions

import (
	"context"
	"fmt"

	"github.com/tidwall/gjson"
	"github.com/whosonfirst/go-whosonfirst/v5/feature/properties"
	"github.com/whosonfirst/go-whosonfirst/v5/iterate"
	"github.com/whosonfirst/go-whosonfirst/v5/uri"
)

// CompileExhibitionsData iterates over the Who's On First records described by
// iterator_uri and iterator_sources and compiles non-alternate records into a slice of Exhibition values.
func CompileExhibitionsData(ctx context.Context, iterator_uri string, iterator_sources ...string) ([]*Exhibition, error) {

	lookup := make([]*Exhibition, 0)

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
			return nil, fmt.Errorf("Failed to read '%s', %w", rec.Path, err)
		}

		wofid_rsp := gjson.GetBytes(body, "properties.wof:id")
		sfomid_rsp := gjson.GetBytes(body, "properties.sfomuseum:exhibition_id")

		if !wofid_rsp.Exists() {
			return nil, fmt.Errorf("'%s' is missing wof:id property", rec.Path)
		}

		if !sfomid_rsp.Exists() {
			return nil, fmt.Errorf("'%s' is missing sfomuseum:exhibition_id property", rec.Path)
		}

		name_rsp := gjson.GetBytes(body, "properties.wof:name")

		is_current, err := properties.IsCurrent(body)

		if err != nil {
			return nil, fmt.Errorf("Failed to derive is current for %s, %w", rec.Path, err)
		}

		w := &Exhibition{
			WhosOnFirstId: wofid_rsp.Int(),
			SFOMuseumId:   sfomid_rsp.Int(),
			Name:          name_rsp.String(),
			IsCurrent:     is_current.Flag(),
		}

		www_rsp := gjson.GetBytes(body, "properties.sfomuseum_www:exhibition_id")

		if www_rsp.Exists() {
			w.SFOMuseumWWWId = www_rsp.Int()
		}

		lookup = append(lookup, w)
	}

	return lookup, nil
}
