package github

import (
	"context"
	"fmt"
	"net/url"
	"time"
)

// Action identifies the type of geo update being written to GitHub.
type Action int

// String returns the string name for the Action, or an empty string if unknown.
func (a Action) String() string {

	switch a {
	case GeoreferenceAction:
		return "georeference"
	case GeotagAction:
		return "geotag"
	default:
		return ""
	}
}

const (
	// GeoreferenceAction identifies a georeference update action.
	GeoreferenceAction = Action(iota)
	// GeotagAction identifies a geotag update action.
	GeotagAction
)

// UpdateWriterURIOptions configures query parameters added by UpdateWriterURI for GitHub writer URIs.
type UpdateWriterURIOptions struct {
	// WhosOnFirstId is the Who's On First ID being updated.
	WhosOnFirstId int64
	// Author is the name of the person or process performing the update.
	Author string
	// Action is the type of geo update being performed.
	Action Action
}

// UpdateWriterURI augments githubapi:// and githubapi-pr:// writer URIs with commit message or pull request query parameters derived from 'opts'.
func UpdateWriterURI(ctx context.Context, opts *UpdateWriterURIOptions, writer_uri string) (string, error) {

	wr_u, err := url.Parse(writer_uri)

	if err != nil {
		return "", fmt.Errorf("Failed to parse URI, %w", err)
	}

	switch wr_u.Scheme {

	case "githubapi":

		update_msg := fmt.Sprintf("[%s] update %s data for ", opts.Author, opts.Action)
		update_msg = update_msg + "%s" // I wish I knew how to include a literal '%s' in fmt.Sprintf...

		wr_q := wr_u.Query()

		wr_q.Del("new")
		wr_q.Del("update")

		wr_q.Set("new", update_msg)
		wr_q.Set("update", update_msg)

		// branch...
		wr_u.RawQuery = wr_q.Encode()

	case "githubapi-pr":

		title := fmt.Sprintf("[%s] update %s data for %d", opts.Author, opts.Action, opts.WhosOnFirstId)
		description := title

		now := time.Now()
		ts := now.Unix()

		branch := fmt.Sprintf("%s-%d-%s-%d", opts.Author, ts, opts.Action, opts.WhosOnFirstId)

		wr_q := wr_u.Query()

		wr_q.Del("pr-branch")
		wr_q.Del("pr-title")
		wr_q.Del("pr-description")

		wr_q.Set("pr-branch", branch)
		wr_q.Set("pr-title", title)
		wr_q.Set("pr-description", description)

		// branch...
		wr_u.RawQuery = wr_q.Encode()
	}

	return wr_u.String(), nil
}
