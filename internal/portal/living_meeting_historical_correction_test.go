package portal

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func historicalPortalFixture() livingHistoricalDailyCorrectionRequest {
	return livingHistoricalDailyCorrectionRequest{Action: livingHistoricalDailyCorrectionAction, OccurrenceKey: "sch_00000000-0000-4000-8000-000000000001|2000-01-02|08:00|Asia/Tokyo", ExpectedRunID: "run_00000000-0000-4000-8000-000000000002", ExpectedOriginalSHA256: strings.Repeat("a", 64), ExpectedMinutesArtifactID: "art_00000000-0000-4000-8000-000000000003"}
}
func historicalPortalRequest(t *testing.T, req livingHistoricalDailyCorrectionRequest) *http.Request {
	t.Helper()
	b, e := json.Marshal(req)
	if e != nil {
		t.Fatal(e)
	}
	r := httptest.NewRequest(http.MethodPost, "/api/living/meeting", strings.NewReader(string(b)))
	r.RemoteAddr = "127.0.0.1:12233"
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer fixture-owner")
	return r
}
func TestHistoricalCorrectionPortalAllowsOnlyExactOwnerForward(t *testing.T) {
	fixture := historicalPortalFixture()
	var calls atomic.Int64
	var reject atomic.Bool
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "POST" || r.URL.Path != "/viewer/living/meeting" || r.URL.RawQuery != "" || r.Header.Get("X-RenCrow-Client") != "RenCrow_PORTAL" || r.Header.Get(interactionProfileHeader) != "portal-living" || r.Header.Get("Authorization") != "Bearer fixture-owner" || r.Header.Get("Cookie") != "" || r.Header.Get(tailscaleUserLoginHeader) != "" {
			t.Error("unsafe forwarded identity")
			http.Error(w, "rejected", 500)
			return
		}
		var got livingHistoricalDailyCorrectionRequest
		if e := json.NewDecoder(r.Body).Decode(&got); e != nil || got != fixture {
			t.Error("wrong forwarded body")
		}
		if reject.Load() {
			http.Error(w, "unsafe private text", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(livingHistoricalDailyCorrectionResponse{RunID: fixture.ExpectedRunID, OccurrenceKey: fixture.OccurrenceKey, Status: "failed", RecordedAt: time.Now().UTC()})
	}))
	defer core.Close()
	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	cfg.AuthMode = AuthModeDisabled
	handler, e := NewHandler(cfg)
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*http.Request)
		status int
	}{
		{"LAN remote", func(r *http.Request) { r.RemoteAddr = "192.0.2.23:5432" }, http.StatusForbidden},
		{"spoofed https", func(r *http.Request) { r.RemoteAddr = "192.0.2.23:5432"; r.Header.Set("X-Forwarded-Proto", "https") }, http.StatusForbidden},
		{"cross-origin", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }, http.StatusForbidden},
		{"missing bearer", func(r *http.Request) { r.Header.Del("Authorization") }, http.StatusUnauthorized},
		{"duplicate bearer", func(r *http.Request) { r.Header.Add("Authorization", "Bearer other") }, http.StatusUnauthorized},
		{"bad media", func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }, http.StatusUnsupportedMediaType},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := historicalPortalRequest(t, fixture)
			tc.mutate(r)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status=%d want %d", w.Code, tc.status)
			}
		})
	}
	if calls.Load() != 0 {
		t.Fatal("blocked request escaped to CORE")
	}
	r := historicalPortalRequest(t, fixture)
	r.Header.Set("Cookie", "not-forwarded")
	r.Header.Set("X-RenCrow-Client", "spoofed")
	r.Header.Set(tailscaleUserLoginHeader, "not-forwarded")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != http.StatusOK || calls.Load() != 1 || strings.Contains(w.Body.String(), "fixture-owner") {
		t.Fatalf("owner correction unavailable or credential echoed %d", w.Code)
	}
	reject.Store(true)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, historicalPortalRequest(t, fixture))
	if w.Code != http.StatusUnauthorized || strings.Contains(w.Body.String(), "unsafe private text") {
		t.Fatal("CORE owner refusal mishandled")
	}
}
func TestHistoricalCorrectionPortalMaintainsTailscaleAuthAndRejectsArbitraryCorrection(t *testing.T) {
	fixture := historicalPortalFixture()
	var calls atomic.Int64
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_ = json.NewEncoder(w).Encode(livingHistoricalDailyCorrectionResponse{RunID: fixture.ExpectedRunID, OccurrenceKey: fixture.OccurrenceKey, Status: "failed", RecordedAt: time.Now().UTC()})
	}))
	defer core.Close()
	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	cfg.AuthMode = AuthModeTailscaleServe
	handler, e := NewHandler(cfg)
	if e != nil {
		t.Fatal(e)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, historicalPortalRequest(t, fixture))
	if w.Code != http.StatusUnauthorized || calls.Load() != 0 {
		t.Fatal("existing Tailscale auth bypassed")
	}
	for _, change := range []func(*livingHistoricalDailyCorrectionRequest){func(q *livingHistoricalDailyCorrectionRequest) { q.OccurrenceKey += "|arbitrary" }, func(q *livingHistoricalDailyCorrectionRequest) { q.ExpectedOriginalSHA256 = "bad" }, func(q *livingHistoricalDailyCorrectionRequest) { q.ExpectedRunID = "task_1" }} {
		q := fixture
		change(&q)
		r := historicalPortalRequest(t, q)
		r.Header.Set(tailscaleUserLoginHeader, "fictional@example.test")
		w = httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest {
			t.Fatal("arbitrary target accepted")
		}
	}
	if calls.Load() != 0 {
		t.Fatal("invalid request escaped to CORE")
	}
	r := historicalPortalRequest(t, fixture)
	r.Header.Set(tailscaleUserLoginHeader, "fictional@example.test")
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != http.StatusOK || calls.Load() != 1 {
		t.Fatal("authorized path failed")
	}
}
func TestHistoricalCorrectionPortalDoesNotFollowRedirect(t *testing.T) {
	fixture := historicalPortalFixture()
	var redirected atomic.Int64
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirected.Add(1) }))
	defer second.Close()
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, second.URL, http.StatusTemporaryRedirect)
	}))
	defer core.Close()
	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, e := NewHandler(cfg)
	if e != nil {
		t.Fatal(e)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, historicalPortalRequest(t, fixture))
	if w.Code == http.StatusOK || redirected.Load() != 0 {
		t.Fatal("redirect followed with owner authority")
	}
}
