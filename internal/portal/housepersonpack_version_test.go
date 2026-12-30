package portal

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLivingAssetVersionUsesOneOptionalPackFingerprint(t *testing.T) {
	public, err := livingAssetVersionWithHousePack(nil)
	if err != nil {
		t.Fatal(err)
	}
	first, err := livingAssetVersionWithHousePack([]byte("verified manifest one"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := livingAssetVersionWithHousePack([]byte("verified manifest two"))
	if err != nil {
		t.Fatal(err)
	}
	if first == second || first == public || !strings.HasPrefix(first, public+"-") {
		t.Fatalf("invalid optional pack fingerprints: %q / %q / %q", public, first, second)
	}
	h, err := NewHandler(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	actual, err := livingAssetVersion()
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/living", nil))
	response := rec.Body.String()
	if !strings.Contains(response, "/assets/living/house-person.js?v="+actual) {
		t.Fatalf("rendered page and declared version differ: %q", actual)
	}
}
