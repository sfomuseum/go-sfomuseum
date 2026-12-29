package data

import (
	"embed"
)

// FS is an embedded filesystem containing the curatorial JSON lookup data files.
//
//go:embed *.json
var FS embed.FS
