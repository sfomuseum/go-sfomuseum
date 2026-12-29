package campus

import (
	"context"
	"fmt"
	"io"
	_ "log/slog"
	"strings"

	"github.com/whosonfirst/go-reader/v2"
)

// Element represents an architectural element within the SFO airport campus hierarchy.
type Element interface {
	// Id returns the Who's On First ID for this element.
	Id() int64
	// AltId returns the alternate SFO or SFO Museum identifier for this element.
	AltId() string
	// Placetype returns the placetype string for this element.
	Placetype() string
	// Walk invokes the callback function for each child element.
	Walk(context.Context, ElementCallbackFunc) error
	// AsTree writes an indented text representation of this element and its descendants to the writer.
	AsTree(context.Context, reader.Reader, io.Writer, int) error
}

// ElementCallbackFunc is a callback function invoked for each Element during a Walk traversal.
type ElementCallbackFunc func(context.Context, Element) error

func elementTree(ctx context.Context, el Element, r reader.Reader, wr io.Writer, indent int) error {

	fmt.Fprintf(wr, "%s%s\n", strings.Repeat("\t", indent), treeLabel(ctx, r, el))

	cb := func(ctx context.Context, other_el Element) error {
		return other_el.AsTree(ctx, r, wr, indent+1)
	}

	return el.Walk(ctx, cb)
}
