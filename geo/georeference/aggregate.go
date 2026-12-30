package georeference

import (
	"context"
	"fmt"
	"slices"

	"github.com/sfomuseum/go-sfomuseum/v2/geo"
	"github.com/sfomuseum/go-sfomuseum/v2/internal/parallel"
	"github.com/tidwall/gjson"
	"github.com/whosonfirst/go-reader/v2"
	"github.com/whosonfirst/go-whosonfirst/v5/feature/constants"
	"github.com/whosonfirst/go-whosonfirst/v5/feature/properties"
	wof_reader "github.com/whosonfirst/go-whosonfirst/v5/reader"
)

func (r Reference) depicted() map[string]any {
	return map[string]any{
		geo.RESERVED_GEOREFERENCE_LABEL: r.Label,
		geo.RESERVED_WOF_DEPICTS:        r.Ids,
	}
}

func depictionReferences(body []byte) []Reference {

	refs := make([]Reference, 0)

	for _, ref := range gjson.GetBytes(body, "properties."+geo.RESERVED_GEOREFERENCE_DEPICTED).Array() {

		ids := make([]int64, 0)

		for _, place := range ref.Get(geo.RESERVED_WOF_DEPICTS).Array() {
			ids = append(ids, place.Int())
		}

		refs = append(refs, Reference{
			Label: ref.Get(geo.RESERVED_GEOREFERENCE_LABEL).String(),
			Ids:   ids,
		})
	}

	return refs
}

func loadPlaces(ctx context.Context, r reader.Reader, ids []int64) ([][]byte, error) {

	return parallel.Map(ctx, ids, func(id int64) ([]byte, error) {

		body, err := wof_reader.LoadBytes(ctx, r, id)

		if err != nil {
			return nil, fmt.Errorf("Failed to read place %d, %w", id, err)
		}

		return body, nil
	})
}

func aggregatePlaces(ids []int64, places [][]byte) ([]int64, []map[string]int64, error) {

	hiers, err := properties.MergeHierarchies(places...)

	if err != nil {
		return nil, nil, fmt.Errorf("Failed to merge hierarchies, %w", err)
	}

	belongsto := slices.Clone(ids)

	for _, h := range hiers {
		for _, id := range h {
			belongsto = append(belongsto, id)
		}
	}

	slices.Sort(belongsto)
	belongsto = slices.Compact(belongsto)
	belongsto = slices.DeleteFunc(belongsto, func(id int64) bool {
		return id == constants.EARTH
	})

	return belongsto, hiers, nil
}
