package app

import (
	"context"
	"path/filepath"
	"sort"

	"github.com/sfomuseum/go-sfomuseum/v2/graph"
	"github.com/tidwall/gjson"
)

// Record adds display metadata to one indexed document.
type Record struct {
	*graph.Record
	FilePath           string
	PreferredPlacetype string
}

type snapshot struct {
	stopAtParent func(*Record) bool
	index        *graph.Graph
	records      map[int64]*Record
	conflicts    map[int64]bool
}

func loadRecords(ctx context.Context, opts Options) (*snapshot, error) {

	data := &snapshot{records: make(map[int64]*Record), conflicts: make(map[int64]bool)}
	data.stopAtParent = opts.StopAtParent
	index, err := graph.Load(ctx, opts.IteratorURI, opts.Sources, func(doc *graph.Record, body []byte) error {
		pt := ""
		if opts.PlacetypeProperty != "" {
			pt = gjson.GetBytes(body, "properties."+opts.PlacetypeProperty).String()
		}
		if data.conflicts[doc.ID] {
			return nil
		}
		first := data.records[doc.ID]
		if first != nil {
			if first.PreferredPlacetype != pt || !first.SameDeclarations(*doc) {
				data.conflicts[doc.ID] = true
				delete(data.records, doc.ID)
			}
			return nil
		}
		rec := &Record{Record: doc, PreferredPlacetype: pt}
		if opts.IteratorURI == "repo://" && filepath.IsLocal(doc.Path) {
			rec.FilePath = filepath.Join(doc.Source, "data", doc.Path)
		}
		data.records[doc.ID] = rec
		return nil
	})
	if err != nil {
		return nil, err
	}
	data.index = index
	return data, nil
}

func (rec *Record) displayPlacetype() string {

	if rec.PreferredPlacetype != "" {
		return rec.PreferredPlacetype
	}
	return rec.Placetype
}

func (data *snapshot) children(id int64) []*Record {

	var children []*Record
	for _, doc := range data.index.Children(id) {
		rec := data.records[doc.ID]
		// Only the representative of equivalent copies contributes a node.
		if rec != nil && rec.Record == doc {
			children = append(children, rec)
		}
	}
	sort.Slice(children, func(i, j int) bool {
		if children[i].Name != children[j].Name {
			return children[i].Name < children[j].Name
		}
		return children[i].ID < children[j].ID
	})
	return children
}
