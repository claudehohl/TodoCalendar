// Package translations holds the texts of the interface, one JSON file per
// language, named after its language code (en.json, de.json, pt-BR.json).
//
// A new language is one new file here and nothing else: the program finds
// it by itself (internal/lang). docs/translating.md explains the format.
package translations

import "embed"

//go:embed *.json
var Files embed.FS
