package properties

import (
	"errors"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// EnsurePlacetype copies `properties.sfomuseum:placetype` into `wof:placetype_alt`.
// It returns an error if `properties.sfomuseum:placetype` is missing.
func EnsurePlacetype(feature []byte) ([]byte, error) {

	rsp := gjson.GetBytes(feature, "properties.sfomuseum:placetype")

	if !rsp.Exists() {
		return feature, errors.New("missing sfomuseum:placetype")
	}

	pt_alt := []string{
		rsp.String(),
	}

	return sjson.SetBytes(feature, "wof:placetype_alt", pt_alt)
}

// EnsureIsSFO sets `sfomuseum:is_sfo` to -1 when `properties.sfomuseum:is_sfo` is missing.
func EnsureIsSFO(feature []byte) ([]byte, error) {

	rsp := gjson.GetBytes(feature, "properties.sfomuseum:is_sfo")

	if rsp.Exists() {
		return feature, nil
	}

	return sjson.SetBytes(feature, "sfomuseum:is_sfo", -1)
}
