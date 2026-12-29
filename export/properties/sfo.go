package properties

import (
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// EnsureSFOLevel ensures `properties.sfo:level` is encoded as an integer if present.
func EnsureSFOLevel(feature []byte) ([]byte, error) {

	path := "properties.sfo:level"

	rsp := gjson.GetBytes(feature, path)

	if !rsp.Exists() {
		return feature, nil
	}

	return sjson.SetBytes(feature, path, rsp.Int())
}
