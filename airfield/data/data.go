package data

import (
	"embed"
)

// FS embeds the precompiled JSON lookup data files used by airfield packages.
//
//go:embed *.json
var FS embed.FS
