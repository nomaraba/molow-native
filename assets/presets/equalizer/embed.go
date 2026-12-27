// Package equalizer embeds the bundled parametric EQ preset JSON files.
package equalizer

import "embed"

// FS holds the embedded equalizer preset JSON files.
//
//go:embed *.json
var FS embed.FS
