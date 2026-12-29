package main

import (
	"context"
	"log"

	_ "github.com/whosonfirst/go-reader-github/v2"
	_ "github.com/whosonfirst/go-whosonfirst/v5/findingaid/reader"
	_ "gocloud.dev/runtimevar/awsparamstore"
	_ "gocloud.dev/runtimevar/constantvar"
	_ "gocloud.dev/runtimevar/filevar"

	"github.com/sfomuseum/go-sfomuseum/v2/geo/app/georeference/add"
)

func main() {

	ctx := context.Background()

	err := add.Run(ctx)

	if err != nil {
		log.Fatalf("Failed to add georeferences, %v", err)
	}
}
