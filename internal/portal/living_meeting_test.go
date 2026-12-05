package portal

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func validLivingMeetingProjection() livingMeetingResponse {
	actors := []string{"mio", "shiro", "kuro", "midori", "aka", "ao", "kin", "gin"}
	participants := make([]livingMeetingParticipant, 0, len(actors))
	for _, actor := range actors {
		participants = append(participants, livingMeetingParticipant{
			ParticipantID: actor,
			Slots: []livingMeetingSlot{
				{SlotID: "08:00", ScheduledAt: "2026-12-05T08:00:00+09:00", AttendanceStatus: "unknown"},
				{SlotID: "12:00", ScheduledAt: "2026-12-05T12:00:00+09:00", OccurrenceID: stringPointer("occurrence-1"), MeetingStatus: stringPointer("partial"), AttendanceStatus: "present", AttendanceObservedAt: stringPointer("2026-12-05T12:03:00+09:00")},
				{SlotID: "17:00", ScheduledAt: "2026-12-05T17:00:00+09:00", AttendanceStatus: "unknown"},
			},
		})
	}
	return livingMeetingResponse{
		LatestOccurrence: &livingMeetingOccurrence{OccurrenceID: "occurrence-1", Status: "partial", Facilitator: "mio", ScheduledAt: "2026-12-05T12:00:00+09:00"},
		Participants:     participants,
	}
}

func stringPointer(value string) *string { return &value }

func TestProjectLivingMeetingValidatesCanonicalPublicProjection(t *testing.T) {
	body, err := json.Marshal(validLivingMeetingProjection())
	if err != nil {
		t.Fatal(err)
	}
	projected, err := projectLivingMeeting(body)
	if err != nil {
		t.Fatalf("valid meeting projection rejected: %v", err)
	}
	if len(projected.Participants) != 8 || len(projected.Participants[0].Slots) != 3 || projected.LatestOccurrence.Status != "partial" {
		t.Fatalf("projected meeting = %#v", projected)
	}
}

func TestProjectLivingMeetingAcceptsConfiguredFacilitatorAndRejectsUnknown(t *testing.T) {
	for _, testCase := range []struct {
		name        string
		facilitator string
		wantValid   bool
	}{
		{name: "configured participant", facilitator: "shiro", wantValid: true},
		{name: "unknown actor", facilitator: "external", wantValid: false},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			projection := validLivingMeetingProjection()
			projection.LatestOccurrence.Facilitator = testCase.facilitator
			body, err := json.Marshal(projection)
			if err != nil {
				t.Fatal(err)
			}
			_, err = projectLivingMeeting(body)
			if (err == nil) != testCase.wantValid {
				t.Fatalf("projectLivingMeeting error=%v, wantValid=%t", err, testCase.wantValid)
			}
		})
	}
}

func TestProjectLivingMeetingRejectsMalformedOrPrivateProjection(t *testing.T) {
	valid, err := json.Marshal(validLivingMeetingProjection())
	if err != nil {
		t.Fatal(err)
	}
	var malformed livingMeetingResponse
	if err := json.Unmarshal(valid, &malformed); err != nil {
		t.Fatal(err)
	}
	malformed.Participants[0].Slots[0].AttendanceStatus = "absent"
	malformed.Participants[0].Slots[0].AttendanceObservedAt = nil
	malformed.Participants[0].Slots[0].MeetingStatus = stringPointer("invented")
	badStatus, _ := json.Marshal(malformed)
	if _, err := projectLivingMeeting(badStatus); err == nil {
		t.Fatal("unknown meeting status was accepted")
	}
	if _, err := projectLivingMeeting(append(valid[:len(valid)-1], []byte(`,"private_payload":"secret"}`)...)); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("unknown private field error = %v", err)
	}
}

func TestLivingMeetingRelayUsesAuthenticatedLivingIdentity(t *testing.T) {
	coreCalls := 0
	var gotPath, gotClient, gotProfile, gotAuthorization, gotCookie, gotActor string
	body, err := json.Marshal(validLivingMeetingProjection())
	if err != nil {
		t.Fatal(err)
	}
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		coreCalls++
		gotPath, gotClient = r.URL.Path, r.Header.Get("X-RenCrow-Client")
		gotProfile = r.Header.Get(interactionProfileHeader)
		gotAuthorization, gotCookie, gotActor = r.Header.Get("Authorization"), r.Header.Get("Cookie"), r.Header.Get(authenticatedActorHeader)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}))
	defer core.Close()
	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	cfg.AuthMode = AuthModeTailscaleServe
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	unauthenticated := httptest.NewRecorder()
	handler.ServeHTTP(unauthenticated, httptest.NewRequest(http.MethodGet, "/api/living/meeting", nil))
	if unauthenticated.Code != http.StatusUnauthorized || coreCalls != 0 {
		t.Fatalf("unauthenticated meeting status=%d CORE calls=%d", unauthenticated.Code, coreCalls)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/living/meeting", nil)
	request.Header.Set(tailscaleUserLoginHeader, "ren@example.test")
	request.Header.Set("Authorization", "Bearer browser-secret")
	request.Header.Set("Cookie", "session=browser-secret")
	request.Header.Set("X-RenCrow-Client", "spoofed-client")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("authenticated meeting status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if coreCalls != 1 || gotPath != "/viewer/living/meeting" || gotClient != "RenCrow_PORTAL" || gotProfile != "portal-living" {
		t.Fatalf("meeting CORE identity calls=%d path=%q client=%q profile=%q", coreCalls, gotPath, gotClient, gotProfile)
	}
	if gotAuthorization != "" || gotCookie != "" || gotActor != "" {
		t.Fatalf("browser credentials or actor identity reached CORE: authorization=%q cookie=%q actor=%q", gotAuthorization, gotCookie, gotActor)
	}
	if strings.Contains(recorder.Body.String(), "Authorization") || strings.Contains(recorder.Body.String(), "browser-secret") {
		t.Fatalf("browser credential escaped in meeting response: %s", recorder.Body.String())
	}
}

func TestLivingMeetingRejectsQueryAndNonGet(t *testing.T) {
	handler := &handler{}
	for _, tc := range []struct {
		method string
		target string
		want   int
	}{
		{method: http.MethodPost, target: "/api/living/meeting", want: http.StatusMethodNotAllowed},
		{method: http.MethodGet, target: "/api/living/meeting?scope=all", want: http.StatusBadRequest},
	} {
		recorder := httptest.NewRecorder()
		handler.serveLivingMeeting(recorder, httptest.NewRequest(tc.method, tc.target, nil))
		if recorder.Code != tc.want {
			t.Errorf("%s %s status=%d, want %d", tc.method, tc.target, recorder.Code, tc.want)
		}
	}
}
