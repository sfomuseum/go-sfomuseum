package javascript

import (
	"embed"
)

// FS contains the embedded JavaScript template files.
//
//go:embed *.js
var FS embed.FS
