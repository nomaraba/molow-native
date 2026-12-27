// Package effects embeds the bundled Lua DSP effect scripts.
package effects

import "embed"

// FS holds the embedded Lua DSP effect files.
//
//go:embed *.lua
var FS embed.FS
