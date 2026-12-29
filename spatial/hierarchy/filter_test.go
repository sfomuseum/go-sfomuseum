package hierarchy

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/whosonfirst/go-reader/v2"
	"github.com/whosonfirst/go-whosonfirst/v5/spatial/hierarchy/strategy"
	"github.com/whosonfirst/go-whosonfirst/v5/spr"
)

type stubSPR struct {
	spr.StandardPlacesResult
	id string
}

func (s *stubSPR) Id() string {
	return s.id
}

type mapReader struct {
	reader.Reader
	records map[string][]byte
}

func (r *mapReader) Read(ctx context.Context, uri string) (io.ReadSeekCloser, error) {

	body, ok := r.records[uri]

	if !ok {
		return nil, errors.New("not found")
	}

	return &nopReadSeekCloser{Reader: bytes.NewReader(body)}, nil
}

type nopReadSeekCloser struct {
	*bytes.Reader
}

func (n *nopReadSeekCloser) Close() error {
	return nil
}

func TestDefaultAndStrictStrategyNoMatch(t *testing.T) {

	ctx := context.Background()

	body := []byte(`{"properties":{"wof:id":1,"wof:name":"Gate A1","sfomuseum:placetype":"gate","sfo:level":2}}`)

	c := &strategy.Context{
		Body:       body,
		Candidates: []spr.StandardPlacesResult{},
		Reader:     &mapReader{records: map[string][]byte{}},
	}

	res, err := DefaultStrategy().Resolve(ctx, c)

	if err != nil {
		t.Fatalf("DefaultStrategy returned unexpected error: %v", err)
	}

	if res != nil {
		t.Fatalf("Expected nil resolution from DefaultStrategy, got %+v", res)
	}

	_, err = StrictStrategy().Resolve(ctx, c)

	if err == nil {
		t.Fatal("Expected error from StrictStrategy when no candidate matches")
	}
}

func TestDefaultStrategyMatchesParentAndLevel(t *testing.T) {

	ctx := context.Background()

	parentBody := []byte(`{
		"type": "Feature",
		"properties": {
			"wof:id": 200,
			"wof:name": "Terminal 1",
			"wof:country": "US",
			"wof:hierarchy": [{"campus_id": 10, "terminal_id": 200}],
			"sfomuseum:placetype": "terminal",
			"sfo:level": 2
		}
	}`)

	body := []byte(`{
		"type": "Feature",
		"properties": {
			"wof:id": 100,
			"wof:name": "Gate B1",
			"sfomuseum:placetype": "gate",
			"sfo:level": 2
		}
	}`)

	r := &mapReader{
		records: map[string][]byte{
			"200/200.geojson": parentBody,
		},
	}

	c := &strategy.Context{
		Body:       body,
		Candidates: []spr.StandardPlacesResult{&stubSPR{id: "200"}},
		Reader:     r,
	}

	res, err := DefaultStrategy().Resolve(ctx, c)

	if err != nil {
		t.Fatalf("Expected match, got error: %v", err)
	}

	if res == nil {
		t.Fatal("Expected non-nil resolution")
	}

	if res.ParentId == nil || *res.ParentId != 200 {
		t.Fatalf("Unexpected ParentId: %v", res.ParentId)
	}

	if res.Country == nil || *res.Country != "US" {
		t.Fatalf("Unexpected Country: %v", res.Country)
	}

	if len(res.Hierarchies) != 1 || res.Hierarchies[0]["terminal_id"] != 200 {
		t.Fatalf("Unexpected Hierarchies: %+v", res.Hierarchies)
	}
}

func TestChooseCandidateUnreadableDuplicateDoesNotPanic(t *testing.T) {

	ctx := context.Background()

	body := []byte(`{
		"type": "Feature",
		"properties": {
			"wof:id": 100,
			"wof:name": "Gate B1",
			"sfomuseum:placetype": "gate",
			"sfo:level": 2
		}
	}`)

	r := &mapReader{records: map[string][]byte{}}

	possible := []spr.StandardPlacesResult{
		&stubSPR{id: "999"},
		&stubSPR{id: "999"},
	}

	_, err := ChoosePointInPolygonCandidateStrict(ctx, r, body, possible)

	if err == nil {
		t.Fatal("Expected error when candidate cannot be loaded")
	}
}
