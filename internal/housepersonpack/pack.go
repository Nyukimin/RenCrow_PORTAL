// Package housepersonpack verifies an optional, explicitly supplied local renderer asset set.
// It does not fetch private assets or change portal authority.
package housepersonpack

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
)

const EmbeddedDir = "web/living/assets/house-sd3"

var modelIDs = [...]string{"mio", "lumina", "midori", "shiro", "kuro"}

type manifest struct {
	Schema int               `json:"schema"`
	Models map[string]string `json:"models"`
}

// Read validates exactly the expected ordinary files. A missing pack is optional; an
// invalid pack is an error and must never become an alternate public asset source.
func Read(fsys fs.FS, dir string) (map[string][]byte, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	if len(entries) != len(modelIDs)+1 {
		return nil, fmt.Errorf("incomplete model set")
	}
	for _, e := range entries {
		info, er := e.Info()
		if er != nil {
			return nil, er
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("not a regular asset: %s", e.Name())
		}
	}
	raw, err := fs.ReadFile(fsys, path.Join(dir, "manifest.json"))
	if err != nil {
		return nil, err
	}
	var m manifest
	if json.Unmarshal(raw, &m) != nil || m.Schema != 1 || len(m.Models) != len(modelIDs) {
		return nil, fmt.Errorf("invalid model manifest")
	}
	files := map[string][]byte{"manifest.json": raw}
	for _, id := range modelIDs {
		name := id + ".glb"
		b, err := fs.ReadFile(fsys, path.Join(dir, name))
		if err != nil {
			return nil, err
		}
		if len(b) < 12 || string(b[:4]) != "glTF" || binary.LittleEndian.Uint32(b[4:8]) != 2 || uint64(binary.LittleEndian.Uint32(b[8:12])) != uint64(len(b)) {
			return nil, fmt.Errorf("invalid model %s", name)
		}
		sum := sha256.Sum256(b)
		if hex.EncodeToString(sum[:]) != m.Models[id] {
			return nil, fmt.Errorf("model digest mismatch: %s", name)
		}
		files[name] = b
	}
	return files, nil
}
