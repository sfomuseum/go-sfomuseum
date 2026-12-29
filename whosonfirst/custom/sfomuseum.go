package custom

import (
	"context"
	"fmt"
	"io"
	"maps"

	"github.com/whosonfirst/go-reader/v2"
	"github.com/whosonfirst/go-whosonfirst/v5/feature/properties"
	"github.com/whosonfirst/go-whosonfirst/v5/uri"
	"github.com/whosonfirst/go-writer/v3"
)

// SFOMuseumPropertiesOptions is a struct containing configuration options for updating Who's On First records with SFO Museum-specific properties.
type SFOMuseumPropertiesOptions struct {
	// DataReader is a github.com/whosonfirst/go-reader/v2.Reader instance used to read Who's On First records.
	DataReader reader.Reader
	// DataWriter is a github.com/whosonfirst/go-writer/v3.Writer instance used to write Who's On First records.
	DataWriter writer.Writer
	// PropertiesReader is a github.com/whosonfirst/go-reader/v2.Reader instance used to read SFO Museum properties.
	PropertiesReader reader.Reader
	// PropertiesWriter is a github.com/whosonfirst/go-writer/v3.Writer instance used to write SFO Museum properties.
	PropertiesWriter writer.Writer
	// CustomProperties is a map containing SFO Museum properties to append to a Who's On First record.
	CustomProperties map[string]any
}

// ApplySFOMuseumProperties updates one or more Who's On First records identified by 'ids' with SFO Museum specific properties.
func ApplySFOMuseumProperties(ctx context.Context, opts *SFOMuseumPropertiesOptions, ids ...int64) error {

	// TBD: Do this concurrently?

	for _, id := range ids {

		err := applySFOMuseumProperties(ctx, opts, id)

		if err != nil {
			return fmt.Errorf("Failed to apply sfomuseum properties for %d, %w", id, err)
		}
	}

	return nil
}

func applySFOMuseumProperties(ctx context.Context, opts *SFOMuseumPropertiesOptions, id int64) error {

	data_path, err := uri.Id2RelPath(id)

	if err != nil {
		return fmt.Errorf("Failed to derive path for %d, %w", id, err)
	}

	data_fh, err := opts.DataReader.Read(ctx, data_path)

	if err != nil {
		return fmt.Errorf("Failed read data for %s, %w", data_path, err)
	}

	data_body, err := io.ReadAll(data_fh)

	if err != nil {
		return fmt.Errorf("Failed to read feature body, %w", err)
	}

	data_pt, err := properties.Placetype(data_body)

	if err != nil {
		return fmt.Errorf("Failed to derive placetype for %d, %w", id, err)
	}

	props, err := EnsureCustomProperties(ctx, opts.PropertiesReader, opts.PropertiesWriter, id)

	if err != nil {
		return fmt.Errorf("Failed to read custom properties for %d, %w", id, err)
	}

	props["wof:repo"] = "sfomuseum-data-whosonfirst"

	switch data_pt {
	case "campus":
		props["sfomuseum:placetype"] = "airport"
	case "locality":
		props["sfomuseum:placetype"] = "city"
	default:
		props["sfomuseum:placetype"] = data_pt
	}

	if opts.CustomProperties != nil {

		maps.Copy(props, opts.CustomProperties)

	}

	props = ApplyEDTFFixes(ctx, data_body, props)

	err = WriteCustomProperties(ctx, opts.PropertiesWriter, id, props)

	if err != nil {
		return fmt.Errorf("Failed to write custom properties for %d, %w", id, err)
	}

	err = opts.PropertiesWriter.Flush(ctx)

	if err != nil {
		return fmt.Errorf("Failed to flush properties writer, %w", err)
	}

	err = opts.DataWriter.Flush(ctx)

	if err != nil {
		return fmt.Errorf("Failed to flush data writer, %w", err)
	}

	err = MergeCustomProperties(ctx, opts.PropertiesReader, opts.DataReader, opts.DataWriter, id)

	if err != nil {
		return fmt.Errorf("Failed to merge custom properties for %d, %w", id, err)
	}

	return nil
}
