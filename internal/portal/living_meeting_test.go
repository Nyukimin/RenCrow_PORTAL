package portal

import (
	"encoding/json"
	"io"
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
		LatestOccurrence: &livingMeetingOccurrence{OccurrenceID: "occurrence-1", Status: "partial", Facilitator: "mio", ScheduledAt: "2026-12-05T12:00:00+09:00", Topic: stringPointer("猫🐈"), Proposer: stringPointer("れん")},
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
	if projected.LatestOccurrence.Topic == nil || *projected.LatestOccurrence.Topic != "猫🐈" || projected.LatestOccurrence.Proposer == nil || *projected.LatestOccurrence.Proposer != "れん" {
		t.Fatalf("meeting topic attribution projection = %#v", projected.LatestOccurrence)
	}
	bookProjection := validLivingMeetingProjection()
	bookProjection.LatestOccurrence.Status = "gathering"
	bookProjection.LatestOccurrence.ParticipantIDs = []string{"mio", "shiro", "kuro", "midori"}
	bookProjection.LatestOccurrence.BookTitle = stringPointer("猫と本")
	bookProjection.LatestOccurrence.LivingSeatedAcknowledged = boolPointer(false)
	bookProjection.LatestOccurrence.WorldSeatAssignments = []livingMeetingWorldSeatAssignment{
		{ActorID: "mio", SlotID: "meeting-sofa-left"}, {ActorID: "shiro", SlotID: "meeting-sofa-center"},
		{ActorID: "kuro", SlotID: "meeting-sofa-right"}, {ActorID: "midori", SlotID: "meeting-chaise"},
	}
	bookBody, err := json.Marshal(bookProjection)
	if err != nil {
		t.Fatal(err)
	}
	projectedBook, err := projectLivingMeeting(bookBody)
	if err != nil || projectedBook.LatestOccurrence.BookTitle == nil || *projectedBook.LatestOccurrence.BookTitle != "猫と本" {
		t.Fatalf("canonical book title projection = %#v, error = %v", projectedBook.LatestOccurrence, err)
	}
}

func boolPointer(value bool) *bool { return &value }

func TestLivingMeetingSeatAcknowledgementRequiresFourUniqueCanonicalAssignments(t *testing.T) {
	valid := livingMeetingSeatAcknowledgementRequest{Action: "confirm_living_seated", OccurrenceID: "book-1", Seats: map[string]string{
		"mio": "meeting-sofa-left", "shiro": "meeting-sofa-center", "kuro": "meeting-sofa-right", "midori": "meeting-chaise",
	}}
	if !validLivingMeetingSeatAcknowledgement(valid) {
		t.Fatal("valid four-actor seat acknowledgement was rejected")
	}
	for _, invalid := range []livingMeetingSeatAcknowledgementRequest{
		{Action: "confirm_living_seated", OccurrenceID: "book-1", Seats: map[string]string{"mio": "meeting-sofa-left"}},
		{Action: "confirm_living_seated", OccurrenceID: "book-1", Seats: map[string]string{"mio": "meeting-sofa-left", "shiro": "meeting-sofa-left", "kuro": "meeting-sofa-right", "midori": "meeting-chaise"}},
		{Action: "confirm_living_seated", OccurrenceID: "book-1", Seats: map[string]string{"mio": "meeting-sofa-left", "shiro": "meeting-sofa-center", "kuro": "meeting-sofa-right", "gin": "meeting-chaise"}},
		{Action: "confirm_living_seated", OccurrenceID: "book-1", Seats: map[string]string{"mio": "meeting-sofa-left", "shiro": "meeting-sofa-center", "kuro": "meeting-sofa-right", "midori": "desk-midori"}},
	} {
		if validLivingMeetingSeatAcknowledgement(invalid) {
			t.Fatalf("invalid seat acknowledgement was accepted: %+v", invalid)
		}
	}
}

func TestLivingMeetingSeatAcknowledgementRelaysOnlyTheExplicitRequest(t *testing.T) {
	var received livingMeetingSeatAcknowledgementRequest
	var gotPath, gotClient, gotProfile string
	coreCalls := 0
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		coreCalls++
		gotPath, gotClient, gotProfile = r.URL.Path, r.Header.Get("X-RenCrow-Client"), r.Header.Get(interactionProfileHeader)
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Errorf("decode CORE acknowledgement: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, `{"occurrence_id":"book-1","acknowledged":true}`)
	}))
	defer core.Close()
	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	body := `{"action":"confirm_living_seated","occurrence_id":"book-1","seats":{"mio":"meeting-sofa-left","shiro":"meeting-sofa-center","kuro":"meeting-sofa-right","midori":"meeting-chaise"}}`
	crossOrigin := httptest.NewRequest(http.MethodPost, "http://portal.example/api/living/meeting", strings.NewReader(body))
	crossOrigin.Header.Set("Origin", "http://attacker.example")
	crossOrigin.Header.Set("Content-Type", "application/json")
	crossRecorder := httptest.NewRecorder()
	handler.ServeHTTP(crossRecorder, crossOrigin)
	if crossRecorder.Code != http.StatusForbidden || coreCalls != 0 {
		t.Fatalf("cross-origin acknowledgement status=%d CORE calls=%d", crossRecorder.Code, coreCalls)
	}
	request := httptest.NewRequest(http.MethodPost, "http://portal.example/api/living/meeting", strings.NewReader(body))
	request.Header.Set("Origin", "http://portal.example")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-RenCrow-Client", "spoofed")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusAccepted || !strings.Contains(recorder.Body.String(), `"acknowledged":true`) {
		t.Fatalf("acknowledgement status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if coreCalls != 1 || gotPath != "/viewer/living/meeting" || gotClient != "RenCrow_PORTAL" || gotProfile != "portal-living" ||
		received.Action != "confirm_living_seated" || received.OccurrenceID != "book-1" || len(received.Seats) != 4 {
		t.Fatalf("CORE acknowledgement request=%+v path=%q client=%q profile=%q", received, gotPath, gotClient, gotProfile)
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
		{method: http.MethodDelete, target: "/api/living/meeting", want: http.StatusMethodNotAllowed},
		{method: http.MethodGet, target: "/api/living/meeting?scope=all", want: http.StatusBadRequest},
		{method: http.MethodPost, target: "/api/living/meeting", want: http.StatusUnsupportedMediaType},
	} {
		recorder := httptest.NewRecorder()
		target := tc.target
		if tc.method == http.MethodPost {
			target = "http://portal.example" + tc.target
		}
		request := httptest.NewRequest(tc.method, target, nil)
		if tc.method == http.MethodPost {
			request.Header.Set("Origin", "http://portal.example")
		}
		handler.serveLivingMeeting(recorder, request)
		if recorder.Code != tc.want {
			t.Errorf("%s %s status=%d, want %d", tc.method, tc.target, recorder.Code, tc.want)
		}
	}
}

func TestDecodeLivingMeetingConveneRequestTrimsAndValidatesUnicodeTopicAndUUID(t *testing.T) {
	validID := "2dd3b6a4-7f09-4d83-8f34-d0c316e6c550"
	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "trimmed unicode", body: `{"topic":"  猫🐈  ","request_id":"` + validID + `"}`, want: "猫🐈"},
		{name: "empty topic", body: `{"topic":"   ","request_id":"` + validID + `"}`},
		{name: "too many code points", body: `{"topic":"` + strings.Repeat("猫", 301) + `","request_id":"` + validID + `"}`},
		{name: "non v4 id", body: `{"topic":"topic","request_id":"2dd3b6a4-7f09-1d83-8f34-d0c316e6c550"}`},
		{name: "unknown field", body: `{"topic":"topic","request_id":"` + validID + `","proposer":"attacker"}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, "/api/living/meeting", strings.NewReader(tc.body))
			decoded, err := decodeLivingMeetingConveneRequest(recorder, request)
			if tc.want == "" {
				if err == nil {
					t.Fatalf("invalid body accepted: %#v", decoded)
				}
				return
			}
			if err != nil || decoded.Topic != tc.want || decoded.RequestID != validID {
				t.Fatalf("decoded=%#v err=%v", decoded, err)
			}
		})
	}
}

func TestLivingMeetingConveneRelayEnforcesSameOriginAndUsesStableRequestID(t *testing.T) {
	requestID := "2dd3b6a4-7f09-4d83-8f34-d0c316e6c550"
	var coreCalls int
	var received livingMeetingConveneRequest
	var gotPath, gotClient, gotProfile, gotAuthorization, gotCookie string
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		coreCalls++
		gotPath, gotClient, gotProfile = r.URL.Path, r.Header.Get("X-RenCrow-Client"), r.Header.Get(interactionProfileHeader)
		gotAuthorization, gotCookie = r.Header.Get("Authorization"), r.Header.Get("Cookie")
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Errorf("decode CORE request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(livingMeetingConveneResponse{RequestID: received.RequestID, Topic: received.Topic, Proposer: "れん"})
	}))
	defer core.Close()
	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	cfg.AuthMode = AuthModeTailscaleServe
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	post := func(origin, fetchSite string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, "http://portal.example/api/living/meeting", strings.NewReader(`{"topic":"  猫🐈  ","request_id":"`+requestID+`"}`))
		request.Header.Set(tailscaleUserLoginHeader, "ren@example.test")
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", origin)
		request.Header.Set("Sec-Fetch-Site", fetchSite)
		request.Header.Set("Authorization", "Bearer browser-secret")
		request.Header.Set("Cookie", "session=browser-secret")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder
	}
	if rejected := post("https://attacker.example", "cross-site"); rejected.Code != http.StatusForbidden || coreCalls != 0 {
		t.Fatalf("cross-origin status=%d CORE calls=%d", rejected.Code, coreCalls)
	}
	for retry := 0; retry < 2; retry++ {
		recorder := post("http://portal.example", "same-origin")
		if recorder.Code != http.StatusAccepted {
			t.Fatalf("attempt %d status=%d body=%s", retry+1, recorder.Code, recorder.Body.String())
		}
		var response livingMeetingConveneResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode accepted response: %v", err)
		}
		if response.RequestID != requestID || response.Topic != "猫🐈" || response.Proposer != "れん" {
			t.Fatalf("accepted response=%#v", response)
		}
	}
	if coreCalls != 2 || received != (livingMeetingConveneRequest{Topic: "猫🐈", RequestID: requestID}) || gotPath != "/viewer/living/meeting" || gotClient != "RenCrow_PORTAL" || gotProfile != "portal-living" {
		t.Fatalf("CORE relay calls=%d request=%#v path=%q client=%q profile=%q", coreCalls, received, gotPath, gotClient, gotProfile)
	}
	if gotAuthorization != "" || gotCookie != "" {
		t.Fatalf("browser credentials reached CORE: authorization=%q cookie=%q", gotAuthorization, gotCookie)
	}
}

func TestLivingMeetingConveneRelayMapsDefinitiveErrorsSafely(t *testing.T) {
	for _, tc := range []struct {
		name       string
		coreStatus int
		wantBody   string
	}{
		{name: "invalid request", coreStatus: http.StatusBadRequest, wantBody: `{"error":"invalid meeting topic"}`},
		{name: "conflict", coreStatus: http.StatusConflict, wantBody: `{"error":"request id conflict"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.coreStatus)
				_, _ = w.Write([]byte(`{"private":"CORE detail"}`))
			}))
			defer core.Close()
			cfg := DefaultConfig()
			cfg.CoreURL = core.URL
			handler, err := NewHandler(cfg)
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodPost, "http://portal.example/api/living/meeting", strings.NewReader(`{"topic":"topic","request_id":"2dd3b6a4-7f09-4d83-8f34-d0c316e6c550"}`))
			request.Header.Set("Origin", "http://portal.example")
			request.Header.Set("Content-Type", "application/json")
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != tc.coreStatus || strings.TrimSpace(recorder.Body.String()) != tc.wantBody || strings.Contains(recorder.Body.String(), "CORE detail") {
				t.Fatalf("status=%d body=%s, want status=%d body=%s without upstream detail", recorder.Code, recorder.Body.String(), tc.coreStatus, tc.wantBody)
			}
		})
	}
}
