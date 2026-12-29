package placetypes

import (
	"context"
	"fmt"

	wof_placetypes "github.com/whosonfirst/go-whosonfirst/v5/placetypes"
)

// SFOMuseumDefinition implements the github.com/whosonfirst/go-whosonfirst/v5/placetypes.Definition
// interface for SFO Museum placetypes.
type SFOMuseumDefinition struct {
	wof_placetypes.Definition
	spec *wof_placetypes.WOFPlacetypeSpecification
	prop string
	uri  string
}

func init() {
	ctx := context.Background()
	wof_placetypes.RegisterDefinition(ctx, "sfomuseum", NewSFOMuseumDefinition)
}

// NewSFOMuseumDefinition returns a new SFOMuseumDefinition configured with the SFO Museum
// placetype specification and the "sfomuseum:placetype" property name.
func NewSFOMuseumDefinition(ctx context.Context, uri string) (wof_placetypes.Definition, error) {

	spec, err := SFOMuseumPlacetypeSpecification()

	if err != nil {
		return nil, fmt.Errorf("Failed to create default WOF placetype specification, %w", err)
	}

	s := &SFOMuseumDefinition{
		spec: spec,
		prop: "sfomuseum:placetype",
		uri:  uri,
	}

	return s, nil
}

// Specification returns the SFO Museum WOFPlacetypeSpecification.
func (s *SFOMuseumDefinition) Specification() *wof_placetypes.WOFPlacetypeSpecification {
	return s.spec
}

// Property returns the GeoJSON property name used for SFO Museum placetypes.
func (s *SFOMuseumDefinition) Property() string {
	return s.prop
}

// URI returns the URI used to instantiate this definition.
func (s *SFOMuseumDefinition) URI() string {
	return s.uri
}
