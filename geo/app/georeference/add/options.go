package add

import (
	"context"
	"flag"
	"fmt"

	"github.com/sfomuseum/go-flags/flagset"
	"github.com/sfomuseum/go-sfomuseum/v2/geo/georeference"
)

// subject: a collection object, for example
// depiction: an image of a collection object, for example

// RunOptions defines configuration options for the georeference add application.
type RunOptions struct {
	// Mode specifies the execution mode (for example "cli").
	Mode string
	// Verbose enables debug logging when true.
	Verbose bool
	// SubjectReaderURI is a whosonfirst/go-reader/v2.Reader URI for reading subject records.
	SubjectReaderURI string
	// SubjectWriterURI is a whosonfirst/go-writer/v3.Writer URI for writing subject records.
	SubjectWriterURI string
	// DepictionReaderURI is a whosonfirst/go-reader/v2.Reader URI for reading depiction records.
	DepictionReaderURI string
	// DepictionWriterURI is a whosonfirst/go-writer/v3.Writer URI for writing depiction records.
	DepictionWriterURI string
	// WhosOnFirstReaderURI is a whosonfirst/go-reader/v2.Reader URI for reading Who's On First records.
	WhosOnFirstReaderURI string
	// SFOMuseumReaderURI is a whosonfirst/go-reader/v2.Reader URI for reading SFO Museum records.
	SFOMuseumReaderURI string
	// GitHubAccessTokenURI is a gocloud.dev/runtimevar URI providing a GitHub access token.
	GitHubAccessTokenURI string
	// References is the list of georeference records to assign.
	References []*georeference.Reference
	// Depictions is the list of depiction Who's On First IDs to update.
	Depictions []int64
}

// RunOptionsFromFlagSet parses 'fs', applies environment variable overrides, and returns a populated RunOptions instance.
func RunOptionsFromFlagSet(ctx context.Context, fs *flag.FlagSet) (*RunOptions, error) {

	flagset.Parse(fs)

	err := flagset.SetFlagsFromEnvVars(fs, "SFOMUSEUM")

	if err != nil {
		return nil, fmt.Errorf("Failed to set flags from environment variables, %w", err)
	}

	refs, err := georeference.MultiKeyValueStringsToReferences(references)

	if err != nil {
		return nil, fmt.Errorf("Failed to derive references from flags, %w", err)
	}

	opts := &RunOptions{
		Mode:                 mode,
		Verbose:              verbose,
		SubjectReaderURI:     subject_reader_uri,
		SubjectWriterURI:     subject_writer_uri,
		DepictionReaderURI:   depiction_reader_uri,
		DepictionWriterURI:   depiction_writer_uri,
		WhosOnFirstReaderURI: whosonfirst_reader_uri,
		SFOMuseumReaderURI:   sfomuseum_reader_uri,
		GitHubAccessTokenURI: access_token_uri,
		Depictions:           depictions,
		References:           refs,
	}

	return opts, nil
}
