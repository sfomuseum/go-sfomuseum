module github.com/sfomuseum/go-sfomuseum/v2

go 1.27.5

require (
	github.com/aaronland/go-aws/v3 v3.7.4
	github.com/aaronland/go-http/v5 v5.1.0
	github.com/aaronland/go-json-query v0.3.1
	github.com/aaronland/go-roster/v2 v2.0.0
	github.com/aaronland/gocloud v1.3.8
	github.com/aws/aws-lambda-go v1.55.1
	github.com/corona10/goimagehash v1.1.0
	github.com/goccy/go-graphviz v0.2.10
	github.com/jtacoma/uritemplates v1.0.0
	github.com/mitchellh/go-wordwrap v1.0.1
	github.com/neurosnap/sentences v1.1.2
	github.com/paulmach/orb v0.15.0
	github.com/sfomuseum/go-database v0.0.24
	github.com/sfomuseum/go-edtf v1.3.0
	github.com/sfomuseum/go-edtf-http v0.0.5
	github.com/sfomuseum/go-flags v0.12.1
	github.com/sfomuseum/go-geojson-geotag/v2 v2.0.0
	github.com/tidwall/gjson v1.22.2
	github.com/tidwall/pretty v1.4.0
	github.com/tidwall/sjson v1.2.12
	github.com/whosonfirst/go-ioutil v1.0.2
	github.com/whosonfirst/go-reader-github/v2 v2.0.5
	github.com/whosonfirst/go-reader/v2 v2.1.1
	github.com/whosonfirst/go-whosonfirst/v5 v5.1.0
	github.com/whosonfirst/go-writer-github/v3 v3.1.3
	github.com/whosonfirst/go-writer/v3 v3.1.1
	gocloud.dev v0.51.0
	golang.org/x/net v0.65.0
	modernc.org/sqlite v1.64.0
)

require (
	cel.dev/expr v0.25.3 // indirect
	cloud.google.com/go v0.123.0 // indirect
	cloud.google.com/go/auth v0.24.1 // indirect
	cloud.google.com/go/auth/oauth2adapt v0.3.0 // indirect
	cloud.google.com/go/compute/metadata v0.10.0 // indirect
	cloud.google.com/go/iam v1.14.0 // indirect
	cloud.google.com/go/monitoring v1.31.0 // indirect
	cloud.google.com/go/storage v1.69.0 // indirect
	dario.cat/mergo v1.0.2 // indirect
	filippo.io/edwards25519 v1.2.0 // indirect
	github.com/Azure/azure-sdk-for-go/sdk/azcore v1.23.3 // indirect
	github.com/Azure/azure-sdk-for-go/sdk/internal v1.13.0 // indirect
	github.com/Azure/azure-sdk-for-go/sdk/storage/azblob v1.8.2 // indirect
	github.com/Azure/azure-sdk-for-go/sdk/storage/internal v0.1.0 // indirect
	github.com/GoogleCloudPlatform/opentelemetry-operations-go/exporter/metric v0.62.0 // indirect
	github.com/GoogleCloudPlatform/opentelemetry-operations-go/internal/resourcemapping v0.62.0 // indirect
	github.com/Microsoft/go-winio v0.6.2 // indirect
	github.com/ProtonMail/go-crypto v1.1.6 // indirect
	github.com/RoaringBitmap/roaring v1.5.0 // indirect
	github.com/aaronland/go-brooklynintegers-api/v2 v2.0.0 // indirect
	github.com/aaronland/go-http/v4 v4.1.0 // indirect
	github.com/aaronland/go-pagination v0.4.0 // indirect
	github.com/aaronland/go-pagination-sql v0.2.0 // indirect
	github.com/aaronland/go-roster v1.0.0 // indirect
	github.com/aaronland/go-string v1.1.0 // indirect
	github.com/akrylysov/algnhsa v1.1.0 // indirect
	github.com/andybalholm/brotli v1.3.0 // indirect
	github.com/apache/arrow-go/v18 v18.8.0 // indirect
	github.com/aws/aws-sdk-go-v2 v1.51.2 // indirect
	github.com/aws/aws-sdk-go-v2/aws/protocol/eventstream v1.8.2 // indirect
	github.com/aws/aws-sdk-go-v2/config v1.34.3 // indirect
	github.com/aws/aws-sdk-go-v2/credentials v1.22.3 // indirect
	github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue v1.21.11 // indirect
	github.com/aws/aws-sdk-go-v2/feature/dynamodb/expression v1.9.11 // indirect
	github.com/aws/aws-sdk-go-v2/feature/ec2/imds v1.20.17 // indirect
	github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager v0.6.10 // indirect
	github.com/aws/aws-sdk-go-v2/internal/configsources v1.5.20 // indirect
	github.com/aws/aws-sdk-go-v2/internal/endpoints/v2 v2.8.20 // indirect
	github.com/aws/aws-sdk-go-v2/internal/v4a v1.5.20 // indirect
	github.com/aws/aws-sdk-go-v2/service/cognitoidentity v1.44.3 // indirect
	github.com/aws/aws-sdk-go-v2/service/dynamodb v1.76.3 // indirect
	github.com/aws/aws-sdk-go-v2/service/dynamodbstreams v1.45.1 // indirect
	github.com/aws/aws-sdk-go-v2/service/iam v1.72.3 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/accept-encoding v1.13.32 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/checksum v1.11.21 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/endpoint-discovery v1.13.20 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/presigned-url v1.14.20 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/s3shared v1.21.2 // indirect
	github.com/aws/aws-sdk-go-v2/service/lambda v1.122.2 // indirect
	github.com/aws/aws-sdk-go-v2/service/s3 v1.119.3 // indirect
	github.com/aws/aws-sdk-go-v2/service/signin v1.16.3 // indirect
	github.com/aws/aws-sdk-go-v2/service/ssm v1.86.3 // indirect
	github.com/aws/aws-sdk-go-v2/service/sso v1.41.3 // indirect
	github.com/aws/aws-sdk-go-v2/service/ssooidc v1.46.3 // indirect
	github.com/aws/aws-sdk-go-v2/service/sts v1.57.3 // indirect
	github.com/aws/smithy-go v1.32.0 // indirect
	github.com/benbjohnson/clock v1.3.0 // indirect
	github.com/beorn7/perks v1.0.1 // indirect
	github.com/bits-and-blooms/bitset v1.13.0 // indirect
	github.com/bwmarrin/snowflake v0.3.0 // indirect
	github.com/cenkalti/backoff/v4 v4.3.0 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/clipperhouse/uax29/v2 v2.7.0 // indirect
	github.com/cloudflare/circl v1.6.3 // indirect
	github.com/cncf/xds/go v0.0.0-20260202195803-dba9d589def2 // indirect
	github.com/cyphar/filepath-securejoin v0.6.1 // indirect
	github.com/dhconnelly/rtreego v1.2.0 // indirect
	github.com/disintegration/imaging v1.6.2 // indirect
	github.com/dominikbraun/graph v0.23.0 // indirect
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/emirpasic/gods v1.18.1 // indirect
	github.com/envoyproxy/go-control-plane/envoy v1.40.1-0.20261014170222-9c4befd3c419 // indirect
	github.com/envoyproxy/protoc-gen-validate v1.3.3 // indirect
	github.com/felixge/httpsnoop v1.1.0 // indirect
	github.com/flopp/go-findfont v0.1.0 // indirect
	github.com/fogleman/gg v1.3.0 // indirect
	github.com/fsnotify/fsnotify v1.10.1 // indirect
	github.com/g8rswimmer/error-chain v1.0.0 // indirect
	github.com/go-git/gcfg v1.5.1-0.20230307220236-3a3c6141e376 // indirect
	github.com/go-git/go-billy/v5 v5.9.2 // indirect
	github.com/go-git/go-git/v5 v5.19.5 // indirect
	github.com/go-jose/go-jose/v4 v4.1.6 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/go-sql-driver/mysql v1.11.0 // indirect
	github.com/goccy/go-json v0.11.2 // indirect
	github.com/gogo/protobuf v1.3.2 // indirect
	github.com/golang/freetype v0.0.0-20170609003504-e2365dfdc4a0 // indirect
	github.com/golang/groupcache v0.0.0-20241129210726-2c02b8208cf8 // indirect
	github.com/google/flatbuffers v25.12.19+incompatible // indirect
	github.com/google/go-github/v93 v93.0.0 // indirect
	github.com/google/go-querystring v1.2.0 // indirect
	github.com/google/s2a-go v0.1.11 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/google/wire v0.7.0 // indirect
	github.com/googleapis/enterprise-certificate-proxy v0.3.24 // indirect
	github.com/googleapis/gax-go/v2 v2.27.0 // indirect
	github.com/hashicorp/errwrap v1.0.0 // indirect
	github.com/hashicorp/go-multierror v1.1.1 // indirect
	github.com/jbenet/go-context v0.0.0-20150711004518-d14ea06fba99 // indirect
	github.com/json-iterator/go v1.1.12 // indirect
	github.com/kevinburke/ssh_config v1.2.0 // indirect
	github.com/klauspost/compress v1.21.0 // indirect
	github.com/klauspost/cpuid/v2 v2.4.0 // indirect
	github.com/lib/pq v1.12.3 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/mattn/go-runewidth v0.0.20 // indirect
	github.com/mitchellh/colorstring v0.0.0-20190213212951-d06e56a500db // indirect
	github.com/modern-go/concurrent v0.0.0-20180306012644-bacd9c7ef1dd // indirect
	github.com/modern-go/reflect2 v1.0.2 // indirect
	github.com/mschoch/smat v0.2.0 // indirect
	github.com/munnerz/goautoneg v0.0.0-20191010083416-a7dc8b61c822 // indirect
	github.com/natefinch/atomic v1.0.1 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/nfnt/resize v0.0.0-20180221191011-83c6a9932646 // indirect
	github.com/opensearch-project/opensearch-go/v4 v4.8.3 // indirect
	github.com/parquet-go/bitpack v1.1.1 // indirect
	github.com/parquet-go/jsonlite v1.5.7 // indirect
	github.com/parquet-go/parquet-go v0.34.1 // indirect
	github.com/patrickmn/go-cache v2.1.0+incompatible // indirect
	github.com/paulmach/protoscan v0.2.1 // indirect
	github.com/peterstace/simplefeatures v0.60.0 // indirect
	github.com/pierrec/lz4/v4 v4.1.35 // indirect
	github.com/pjbgf/sha1cd v0.8.0 // indirect
	github.com/pkg/browser v0.0.0-20240102092130-5ac0b6a4141c // indirect
	github.com/pkg/errors v0.9.1 // indirect
	github.com/planetscale/vtprotobuf v0.6.1-0.20240319094008-0393e58bdf10 // indirect
	github.com/prometheus/client_golang v1.23.2 // indirect
	github.com/prometheus/client_model v0.6.3 // indirect
	github.com/prometheus/common v0.67.5 // indirect
	github.com/prometheus/procfs v0.19.2 // indirect
	github.com/protomaps/go-pmtiles v1.31.2 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/rs/cors v1.11.1 // indirect
	github.com/schollz/progressbar/v3 v3.13.1 // indirect
	github.com/sergi/go-diff v1.3.2-0.20230802210424-5b0b94c5c0d3 // indirect
	github.com/sfomuseum/go-csvdict/v2 v2.0.1 // indirect
	github.com/sfomuseum/go-parquet v0.6.2 // indirect
	github.com/sfomuseum/go-www-show/v2 v2.1.0 // indirect
	github.com/sfomuseum/id v1.0.0 // indirect
	github.com/skeema/knownhosts v1.3.1 // indirect
	github.com/spiffe/go-spiffe/v2 v2.9.0 // indirect
	github.com/tetratelabs/wazero v1.10.1 // indirect
	github.com/tidwall/geoindex v1.4.4 // indirect
	github.com/tidwall/geojson v1.4.6 // indirect
	github.com/tidwall/match v1.2.3 // indirect
	github.com/tidwall/rtree v1.3.1 // indirect
	github.com/twpayne/go-geom v1.6.1 // indirect
	github.com/webview/webview_go v0.0.0-20240831120633-6173450d4dd6 // indirect
	github.com/whosonfirst/go-rfc-5646 v0.1.0 // indirect
	github.com/whosonfirst/go-sanitize v1.0.0 // indirect
	github.com/whosonfirst/go-whosonfirst/v4 v4.13.1 // indirect
	github.com/xanzy/ssh-agent v0.3.3 // indirect
	github.com/zeebo/xxh3 v1.1.0 // indirect
	go.mongodb.org/mongo-driver/v2 v2.5.0 // indirect
	go.opentelemetry.io/auto/sdk v1.2.1 // indirect
	go.opentelemetry.io/contrib/detectors/gcp v1.47.0 // indirect
	go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc v0.72.0 // indirect
	go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp v0.72.0 // indirect
	go.opentelemetry.io/otel v1.47.0 // indirect
	go.opentelemetry.io/otel/log v1.47.0 // indirect
	go.opentelemetry.io/otel/metric v1.47.0 // indirect
	go.opentelemetry.io/otel/sdk v1.47.0 // indirect
	go.opentelemetry.io/otel/sdk/metric v1.47.0 // indirect
	go.opentelemetry.io/otel/trace v1.47.0 // indirect
	go.uber.org/ratelimit v0.3.1 // indirect
	go.yaml.in/yaml/v2 v2.4.3 // indirect
	golang.org/x/crypto v0.61.0 // indirect
	golang.org/x/exp v0.0.0-20261014143641-f0251eb4aa3e // indirect
	golang.org/x/image v0.45.0 // indirect
	golang.org/x/oauth2 v0.38.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/term v0.49.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	golang.org/x/time v0.16.0 // indirect
	golang.org/x/xerrors v0.0.0-20240903120638-7835f813f4da // indirect
	google.golang.org/api v0.308.0 // indirect
	google.golang.org/genproto v0.0.0-20261019180522-ce908d29299b // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20261019180522-ce908d29299b // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20261019180522-ce908d29299b // indirect
	google.golang.org/grpc v1.86.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
	gopkg.in/ini.v1 v1.68.0 // indirect
	gopkg.in/warnings.v0 v0.1.2 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
	zombiezen.com/go/sqlite v1.1.2 // indirect
)
