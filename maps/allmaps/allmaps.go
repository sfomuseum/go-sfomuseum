package allmaps

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/tidwall/gjson"
)

// DeriveAnnotationId fetches an Allmaps map annotation URL under annotations.allmaps.org/maps/
// and returns its annotation ID derived from "body._allmaps.id".
func DeriveAnnotationId(allmaps_url string) (string, error) {

	u, err := url.Parse(allmaps_url)

	if err != nil {
		return "", err
	}

	if u.Host != "annotations.allmaps.org" {
		return "", fmt.Errorf("Invalid host")
	}

	if strings.HasPrefix(u.Path, "/maps/") {

		body, err := fetchURL(allmaps_url)

		if err != nil {
			return "", fmt.Errorf("Failed to read body, %w", err)
		}

		id_rsp := gjson.GetBytes(body, "body._allmaps.id")

		if !id_rsp.Exists() {
			return "", fmt.Errorf("Body missing image ID")
		}

		image_id := filepath.Base(id_rsp.String())
		return image_id, nil
	}

	return "", fmt.Errorf("Unsupported URL")
}

// DeriveImageId extracts the Allmaps image ID from an annotations.allmaps.org URL.
// For /images/*.geojson URLs it derives the ID from the filename; for /maps/ URLs it
// fetches the annotation JSON and reads "body._allmaps.image.id".
func DeriveImageId(allmaps_url string) (string, error) {

	u, err := url.Parse(allmaps_url)

	if err != nil {
		return "", err
	}

	if u.Host != "annotations.allmaps.org" {
		return "", fmt.Errorf("Invalid host")
	}

	// https://annotations.allmaps.org/images/c157f0e8c25aa123.geojson

	if strings.HasPrefix(u.Path, "/images/") {

		fname := filepath.Base(u.Path)
		ext := filepath.Ext(u.Path)

		switch ext {
		case ".geojson":
			image_id := strings.Replace(fname, ext, "", 1)
			return image_id, nil
		default:
			return "", fmt.Errorf("Unsupported URL")
		}
	}

	// https://annotations.allmaps.org/maps/a0c0c652e49f4596

	if strings.HasPrefix(u.Path, "/maps/") {

		body, err := fetchURL(allmaps_url)

		if err != nil {
			return "", fmt.Errorf("Failed to read body, %w", err)
		}

		id_rsp := gjson.GetBytes(body, "body._allmaps.image.id")

		if !id_rsp.Exists() {
			return "", fmt.Errorf("Body missing image ID")
		}

		image_id := filepath.Base(id_rsp.String())
		return image_id, nil
	}

	return "", fmt.Errorf("Unsupported URL")
}
