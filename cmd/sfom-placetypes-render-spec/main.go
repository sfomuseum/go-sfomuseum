package main

import (
	"flag"
	"log"

	"github.com/sfomuseum/go-sfomuseum/v2/placetypes"
	"github.com/whosonfirst/go-whosonfirst/v5/placetypes/draw"
)

func main() {

	path := flag.String("path", "placetypes.png", "...")

	flag.Parse()

	spec, err := placetypes.SFOMuseumPlacetypeSpecification()

	if err != nil {
		log.Fatalf("Failed to load specification, %v", err)
	}

	err = draw.DrawPlacetypesGraphToFile(spec, *path)

	if err != nil {
		log.Fatalf("Failed to draw placetypes graph, %v", err)
	}
}
