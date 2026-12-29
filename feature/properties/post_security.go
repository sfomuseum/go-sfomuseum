package properties

import (
	"github.com/tidwall/gjson"
)

// PostSecurity returns the `sfomuseum:post_security` value for 'body', or -1 if it cannot be determined.
func PostSecurity(body []byte) int {

	rsp := gjson.GetBytes(body, "properties.sfomuseum:post_security")

	if !rsp.Exists() {
		return -1
	}

	return int(rsp.Int())
}
