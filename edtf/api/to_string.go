package api

import (
	"encoding/json/v2"
	"net/http"

	"github.com/aaronland/go-http/v5/sanitize"
	"github.com/sfomuseum/go-sfomuseum/v2/edtf"
)

// ToEDTFStringHandler returns an http.HandlerFunc that converts the "date" query parameter
// into an EDTF date string and writes it as JSON.
func ToEDTFStringHandler() (http.HandlerFunc, error) {

	fn := func(rsp http.ResponseWriter, req *http.Request) {

		date_str, err := sanitize.GetString(req, "date")

		if err != nil {
			http.Error(rsp, err.Error(), http.StatusBadRequest)
			return
		}

		if date_str == "" {
			http.Error(rsp, "Empty '?date=' parameter", http.StatusBadRequest)
			return
		}

		edtf_str, err := edtf.ToEDTFString(date_str)

		if err != nil {
			http.Error(rsp, err.Error(), http.StatusInternalServerError)
			return
		}

		rsp.Header().Set("Content-Type", "application/json")

		err = json.MarshalWrite(rsp, edtf_str)

		if err != nil {
			http.Error(rsp, err.Error(), http.StatusInternalServerError)
			return
		}

		return
	}

	h := http.HandlerFunc(fn)
	return h, nil
}
