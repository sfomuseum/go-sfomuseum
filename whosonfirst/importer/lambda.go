package importer

import (
	"context"
	"fmt"
	"net/url"

	"github.com/aaronland/go-aws/v3/lambda"
)

// LAMBDA_SCHEME is the URI scheme registered for LambdaImporter.
const LAMBDA_SCHEME string = "lambda"

// LambdaImporter implements Importer by invoking an AWS Lambda function with an ImportEvent payload.
type LambdaImporter struct {
	Importer
	lambda_func *lambda.LambdaFunction
}

// ImportEvent is the JSON payload passed to the AWS Lambda function by LambdaImporter.ImportIDs.
type ImportEvent struct {
	// Ids is the list of Who's On First IDs to import.
	Ids []int64 `json:"ids"`
}

func init() {
	ctx := context.Background()
	RegisterImporter(ctx, LAMBDA_SCHEME, NewLambdaImporter)
}

// NewLambdaImporter returns a new LambdaImporter configured from uri.
// The URI host specifies the Lambda function name, and query parameters accept
// "region", "credentials", and "type" (defaulting to "Event").
func NewLambdaImporter(ctx context.Context, uri string) (Importer, error) {

	u, err := url.Parse(uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse URI, %w", err)
	}

	func_name := u.Host

	q := u.Query()

	region := q.Get("region")
	credentials := q.Get("credentials")
	func_type := q.Get("type")

	if func_type == "" {
		func_type = "Event"
	}

	lambda_uri := fmt.Sprintf("aws://%s?region=%s&credentials=%s&type=%s", func_name, region, credentials, func_type)

	lambda_func, err := lambda.NewLambdaFunction(ctx, lambda_uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to create new lambda function, %w", err)
	}

	i := &LambdaImporter{
		lambda_func: lambda_func,
	}

	return i, nil
}

// ImportIDs invokes the configured AWS Lambda function with an ImportEvent containing ids.
func (i *LambdaImporter) ImportIDs(ctx context.Context, ids ...int64) error {

	import_ev := ImportEvent{
		Ids: ids,
	}

	_, err := i.lambda_func.Invoke(ctx, import_ev)

	if err != nil {
		return fmt.Errorf("Failed to invoke Lambda function, %w", err)
	}

	return nil
}
