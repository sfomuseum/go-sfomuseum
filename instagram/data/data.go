package data

import (
	_ "embed"
)

// English contains the embedded English sentence tokenizer training data.
//
//go:embed english.json
var English []byte
