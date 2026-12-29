package recompile

import (
	"context"
	"flag"
	"fmt"

	"github.com/sfomuseum/go-flags/flagset"
)

// subject: a collection object, for example
// depiction: an image of a collection object, for example

// RunOptions defines configuration options for the georeference subject recompile application.
type RunOptions struct {
	// Verbose enables debug logging when true.
	Verbose bool
	// SubjectReaderURI is a whosonfirst/go-reader/v2.Reader URI for reading subject records.
	SubjectReaderURI string
	// SubjectWriterURI is a whosonfirst/go-writer/v3.Writer URI for writing subject records.
	SubjectWriterURI string
	// DepictionReaderURI is a whosonfirst/go-reader/v2.Reader URI for reading depiction records.
	DepictionReaderURI string
	// WhosOnFirstReaderURI is a whosonfirst/go-reader/v2.Reader URI for reading Who's On First records.
	WhosOnFirstReaderURI string
	// SFOMuseumReaderURI is a whosonfirst/go-reader/v2.Reader URI for reading SFO Museum records.
	SFOMuseumReaderURI string
	// GitHubAccessTokenURI is a gocloud.dev/runtimevar URI providing a GitHub access token.
	GitHubAccessTokenURI string
	// SubjectIds is the list of subject Who's On First IDs to recompile.
	SubjectIds []int64
	// IteratorURI is a github.com/whosonfirst/go-whosonfirst/v5/iterate.Iterator URI used to discover records to recompile.
	IteratorURI string
	// IteratorSources are the positional source arguments passed to the iterator.
	IteratorSources []string
	// DefaultGeometryFeatureId is the Who's On First ID of the feature whose centroid is used as a fallback geometry.
	DefaultGeometryFeatureId int64
}

// RunOptionsFromFlagSet parses 'fs', applies environment variable overrides, and returns a populated RunOptions instance.
func RunOptionsFromFlagSet(ctx context.Context, fs *flag.FlagSet) (*RunOptions, error) {

	flagset.Parse(fs)

	err := flagset.SetFlagsFromEnvVars(fs, "SFOMUSEUM")

	if err != nil {
		return nil, fmt.Errorf("Failed to set flags from environment variables, %w", err)
	}

	iterator_sources := fs.Args()

	opts := &RunOptions{
		Verbose:                  verbose,
		SubjectReaderURI:         subject_reader_uri,
		SubjectWriterURI:         subject_writer_uri,
		DepictionReaderURI:       depiction_reader_uri,
		WhosOnFirstReaderURI:     whosonfirst_reader_uri,
		SFOMuseumReaderURI:       sfomuseum_reader_uri,
		GitHubAccessTokenURI:     access_token_uri,
		SubjectIds:               subject_ids,
		DefaultGeometryFeatureId: default_geometry_feature_id,
		IteratorURI:              iterator_uri,
		IteratorSources:          iterator_sources,
	}

	return opts, nil
}
