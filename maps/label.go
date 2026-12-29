package maps

import (
	"fmt"

	"github.com/tidwall/gjson"
)

// DeriveLabel returns the "properties.sfomuseum:uri" value from the GeoJSON feature in 'body'.
func DeriveLabel(body []byte) (string, error) {

	uri_rsp := gjson.GetBytes(body, "properties.sfomuseum:uri")

	if !uri_rsp.Exists() {
		return "", fmt.Errorf("Missing sfomuseum:uri")
	}

	label := uri_rsp.String()
	return label, nil
}
