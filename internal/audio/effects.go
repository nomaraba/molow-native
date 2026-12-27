package audio

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dlcuy22/molo/dsp"
	"github.com/dlcuy22/molo/script"

	efffs "kasaw/assets/effects"
	eqpresets "kasaw/assets/presets/equalizer"
)

// EQPreset represents a bundled parametric EQ preset JSON file.
type EQPreset struct {
	Name   string             `json:"name"`
	Impl   string             `json:"impl"`
	Params map[string]float64 `json:"params"`
}

// RegisterBundledEffects extracts the embedded Lua DSP effect scripts into a
// temporary directory, compiles them via molo/script, and registers them into
// dsp.Default. It returns the number of effects loaded.
func RegisterBundledEffects() (int, error) {
	tmpDir, err := os.MkdirTemp("", "kasaw-effects-*")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(tmpDir)

	entries, err := fs.ReadDir(efffs.FS, ".")
	if err != nil {
		return 0, err
	}
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".lua") {
			continue
		}
		data, err := fs.ReadFile(efffs.FS, ent.Name())
		if err != nil {
			return 0, err
		}
		if err := os.WriteFile(filepath.Join(tmpDir, ent.Name()), data, 0o600); err != nil {
			return 0, err
		}
	}

	factories, err := script.LoadDir(tmpDir)
	if err != nil {
		return 0, err
	}
	loaded := 0
	for _, f := range factories {
		if err := script.Register(f); err != nil {
			// Ignore duplicate registration across tests/restarts.
			continue
		}
		loaded++
	}
	_ = dsp.Default
	return loaded, nil
}

// BundledEQPresets returns the 6 embedded parametric EQ presets sorted by filename.
func BundledEQPresets() ([]EQPreset, error) {
	entries, err := fs.ReadDir(eqpresets.FS, ".")
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})
	var out []EQPreset
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".json") {
			continue
		}
		data, err := fs.ReadFile(eqpresets.FS, ent.Name())
		if err != nil {
			return nil, err
		}
		var p EQPreset
		if err := json.Unmarshal(data, &p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}
