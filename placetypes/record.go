package placetypes

// This remains TBD... specifically in order to merge with WOF spec
// or even just to be able to reference "core" parents we'll need to
// maintain parity with WOFPlacetype struct

// SFOMuseumPlacetypeRecord represents a single SFO Museum placetype definition entry.
type SFOMuseumPlacetypeRecord struct {
	// Id is the unique numeric identifier for the placetype.
	Id int64 `json:"sfomuseum:id"`
	// Name is the canonical machine-readable name of the placetype.
	Name string `json:"sfomuseum:name"`
	// Role is the Who's On First placetype role associated with the placetype.
	Role string `json:"sfomuseum:role"`
	// Label is the human-readable label for the placetype.
	Label string `json:"sfomuseum:label"`
	// Parent is the list of valid parent placetype names.
	Parent []string `json:"sfomuseum:parent"`
	// Concordances maps external namespace identifiers to corresponding placetype identifiers.
	Concordances map[string]string `json:"sfomuseum:concordances"`
}
