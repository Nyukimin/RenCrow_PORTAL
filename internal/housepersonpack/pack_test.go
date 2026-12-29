package housepersonpack

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
	"testing/fstest"
)

func testPack() fstest.MapFS {
	b := []byte{'g', 'l', 'T', 'F', 2, 0, 0, 0, 12, 0, 0, 0}
	h := sha256.Sum256(b)
	m := manifest{Schema: 1, Models: map[string]string{}}
	f := fstest.MapFS{}
	for _, id := range modelIDs {
		m.Models[id] = hex.EncodeToString(h[:])
		f["models/"+id+".glb"] = &fstest.MapFile{Data: append([]byte{}, b...)}
	}
	raw, _ := json.Marshal(m)
	f["models/manifest.json"] = &fstest.MapFile{Data: raw}
	return f
}
func TestOptionalLocalPack(t *testing.T) {
	f := testPack()
	if p, e := Read(f, "models"); e != nil || len(p) != 6 {
		t.Fatalf("valid fixture: %v", e)
	}
	if _, e := Read(f, "missing"); e == nil {
		t.Fatal("absent pack treated as ready")
	}
	f["models/mio.glb"].Data[0] = 'x'
	if _, e := Read(f, "models"); e == nil {
		t.Fatal("invalid asset accepted")
	}
	f = testPack()
	f["models/extra.txt"] = &fstest.MapFile{}
	if _, e := Read(f, "models"); e == nil {
		t.Fatal("extra private content accepted")
	}
	f = testPack()
	delete(f, "models/midori.glb")
	if _, e := Read(f, "models"); e == nil {
		t.Fatal("missing asset accepted")
	}
}
