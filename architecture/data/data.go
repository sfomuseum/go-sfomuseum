package data

import (
	"embed"
)

// FS contains the embedded JSON data files for SFO architecture lookups.
//
//go:embed *.json
var FS embed.FS
