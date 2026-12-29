package xml

import (
	"embed"
)

// FS contains the embedded XML template files.
//
//go:embed *.xml
var FS embed.FS
