// build-update emits a JSON-encoded `geotag.Depiction` struct to STDOUT derived from command-line flags and a "geotag"
// GeoJSON Feature read from STDIN.
//
//	$> cat fixtures/geotag/1527827539.geojson | bin/build-depiction-update -depiction-id 1527827539 -parent-id 1159396131 | jq
package main

import (
	"encoding/json/v2"
	"flag"
	"fmt"
	"log"
	"os"

	geojson "github.com/sfomuseum/go-geojson-geotag/v2"
	geotag "github.com/sfomuseum/go-sfomuseum/v2/geo/geotag"
)

func main() {

	depiction_id := flag.Int64("depiction-id", -1, "A valid Who's On First ID of the record being depicted.")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "build-update emits a JSON-encoded `geotag.Depiction` struct to STDOUT derived from command-line flags and a \"geotag\" GeoJSON Feature read from STDIN.\n")
		fmt.Fprintf(os.Stderr, "Usage:\n\t %s [options]\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Valid options are:\n")
		flag.PrintDefaults()
	}

	flag.Parse()

	var f *geojson.GeotagFeature

	err := json.UnmarshalRead(os.Stdin, &f)

	if err != nil {
		log.Fatalf("Failed to decode geotag feature, %v", err)
	}

	update := &geotag.Depiction{
		DepictionId: *depiction_id,
		Feature:     f,
	}

	err = json.MarshalWrite(os.Stdout, update)

	if err != nil {
		log.Fatalf("Failed to encode depiction update feature, %v", err)
	}

}
