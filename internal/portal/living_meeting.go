package portal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const livingMeetingBodyLimit = 64 << 10
const livingMeetingRequestBodyLimit = 4096

var livingMeetingRequestIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

type livingMeetingConveneRequest struct {
	BookTitle      string `json:"book_title,omitempty"`
	BoardThreadID  string `json:"board_thread_id,omitempty"`
	BoardChannelID string `json:"board_channel_id,omitempty"`
	FacilitatorID  string `json:"facilitator_id,omitempty"`
	Topic          string `json:"topic"`
	RequestID      string `json:"request_id"`
}

type livingMeetingConveneResponse struct {
	RequestID string `json:"request_id"`
	Topic     string `json:"topic"`
	Proposer  string `json:"proposer"`
}

type livingMeetingOccurrence struct {
	ParticipantIDs           []string                           `json:"participant_ids,omitempty"`
	BookTitle                *string                            `json:"book_title,omitempty"`
	WorldSeatAssignments     []livingMeetingWorldSeatAssignment `json:"world_seat_assignments,omitempty"`
	LivingSeatedAcknowledged *bool                              `json:"living_seated_acknowledged,omitempty"`
	OccurrenceID             string                             `json:"occurrence_id"`
	Status                   string                             `json:"status"`
	Facilitator              string                             `json:"facilitator_id"`
	ScheduledAt              string                             `json:"scheduled_at"`
	Topic                    *string                            `json:"topic,omitempty"`
	Proposer                 *string                            `json:"proposer,omitempty"`
}

type livingMeetingWorldSeatAssignment struct {
	ActorID string `json:"actor_id"`
	SlotID  string `json:"slot_id"`
}

type livingMeetingSeatAcknowledgementRequest struct {
	Action       string            `json:"action"`
	OccurrenceID string            `json:"occurrence_id"`
	Seats        map[string]string `json:"seats"`
}

type livingMeetingSeatAcknowledgementResponse struct {
	OccurrenceID string `json:"occurrence_id"`
	Acknowledged bool   `json:"acknowledged"`
}

type livingMeetingSlot struct {
	SlotID               string  `json:"slot_id"`
	ScheduledAt          string  `json:"scheduled_at"`
	OccurrenceID         *string `json:"occurrence_id"`
	MeetingStatus        *string `json:"meeting_status"`
	AttendanceStatus     string  `json:"attendance_status"`
	AttendanceObservedAt *string `json:"attendance_observed_at"`
}

type livingMeetingParticipant struct {
	ParticipantID string              `json:"participant_id"`
	Slots         []livingMeetingSlot `json:"slots"`
}

type livingMeetingResponse struct {
	LatestOccurrence *livingMeetingOccurrence   `json:"latest_occurrence"`
	Participants     []livingMeetingParticipant `json:"participants"`
}

func (h *handler) serveLivingMeeting(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodPost {
		h.serveLivingMeetingPost(w, r)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET, POST")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if r.URL.RawQuery != "" || r.URL.ForceQuery || r.URL.RawPath != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unexpected query"})
		return
	}
	if h.coreURL == nil {
		writeLivingMeetingUnavailable(w)
		return
	}
	coreIP := net.ParseIP(h.coreURL.Hostname())
	if coreIP == nil || !coreIP.IsLoopback() {
		writeLivingMeetingUnavailable(w)
		return
	}
	target := *h.coreURL
	target.Path = "/viewer/living/meeting"
	target.RawPath = ""
	target.RawQuery = ""
	target.ForceQuery = false
	target.Fragment = ""
	target.RawFragment = ""
	target.User = nil
	request, err := http.NewRequestWithContext(r.Context(), http.MethodGet, target.String(), nil)
	if err != nil {
		writeLivingMeetingUnavailable(w)
		return
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-RenCrow-Client", "RenCrow_PORTAL")
	request.Header.Set(interactionProfileHeader, "portal-living")
	response, err := h.livingHeartbeat.Do(request)
	if err != nil {
		writeLivingMeetingUnavailable(w)
		return
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.ContentLength > livingMeetingBodyLimit {
		writeLivingMeetingUnavailable(w)
		return
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, livingMeetingBodyLimit+1))
	if err != nil || len(body) > livingMeetingBodyLimit {
		writeLivingMeetingUnavailable(w)
		return
	}
	projected, err := projectLivingMeeting(body)
	if err != nil {
		writeLivingMeetingUnavailable(w)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	writeJSON(w, http.StatusOK, projected)
}

func (h *handler) serveLivingMeetingPost(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, livingMeetingRequestBodyLimit)
	body, err := io.ReadAll(r.Body)
	if err != nil || len(body) > livingMeetingRequestBodyLimit {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid meeting request"})
		return
	}
	var action struct {
		Action string `json:"action"`
	}
	_ = json.Unmarshal(body, &action)
	r.Body = io.NopCloser(bytes.NewReader(body))
	if action.Action == livingHistoricalDailyCorrectionAction {
		h.serveLivingHistoricalDailyCorrection(w, r)
		return
	}
	if action.Action == "confirm_living_seated" {
		h.serveLivingMeetingSeatAcknowledgement(w, r)
		return
	}
	h.serveLivingMeetingConvene(w, r)
}

func (h *handler) serveLivingMeetingSeatAcknowledgement(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" || r.URL.ForceQuery || r.URL.RawPath != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unexpected query"})
		return
	}
	if !sameOriginOrNonBrowser(r) || (r.Header.Get("Sec-Fetch-Site") != "" && r.Header.Get("Sec-Fetch-Site") != "same-origin") {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "cross-origin meeting request is not allowed"})
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "application/json required"})
		return
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var requested livingMeetingSeatAcknowledgementRequest
	if err := decoder.Decode(&requested); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid meeting acknowledgement"})
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF || !validLivingMeetingSeatAcknowledgement(requested) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid meeting acknowledgement"})
		return
	}
	if h.coreURL == nil {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	coreIP := net.ParseIP(h.coreURL.Hostname())
	if coreIP == nil || !coreIP.IsLoopback() {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	body, err := json.Marshal(requested)
	if err != nil {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	target := *h.coreURL
	target.Path = "/viewer/living/meeting"
	target.RawPath = ""
	target.RawQuery = ""
	target.ForceQuery = false
	target.Fragment = ""
	target.RawFragment = ""
	target.User = nil
	request, err := http.NewRequestWithContext(r.Context(), http.MethodPost, target.String(), bytes.NewReader(body))
	if err != nil {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-RenCrow-Client", "RenCrow_PORTAL")
	request.Header.Set(interactionProfileHeader, "portal-living")
	response, err := h.livingHeartbeat.Do(request)
	if err != nil {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusBadRequest {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid meeting acknowledgement"})
		return
	}
	if response.StatusCode == http.StatusConflict {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "meeting seat acknowledgement conflict"})
		return
	}
	if response.StatusCode != http.StatusAccepted || response.ContentLength > livingMeetingRequestBodyLimit {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, livingMeetingRequestBodyLimit+1))
	if err != nil || len(responseBody) > livingMeetingRequestBodyLimit {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	var acknowledged livingMeetingSeatAcknowledgementResponse
	responseDecoder := json.NewDecoder(bytes.NewReader(responseBody))
	responseDecoder.DisallowUnknownFields()
	if err := responseDecoder.Decode(&acknowledged); err != nil || responseDecoder.Decode(new(any)) != io.EOF ||
		acknowledged.OccurrenceID != requested.OccurrenceID || !acknowledged.Acknowledged {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	writeJSON(w, http.StatusAccepted, acknowledged)
}

func validLivingMeetingSeatAcknowledgement(request livingMeetingSeatAcknowledgementRequest) bool {
	if request.Action != "confirm_living_seated" || request.OccurrenceID == "" || len(request.OccurrenceID) > 256 || len(request.Seats) != 4 {
		return false
	}
	actors := map[string]bool{"mio": true, "shiro": true, "kuro": true, "midori": true}
	seats := map[string]bool{
		"meeting-sofa-left": true, "meeting-sofa-center": true, "meeting-sofa-right": true,
		"meeting-chaise": true, "meeting-stool": true,
	}
	used := make(map[string]bool, len(request.Seats))
	for actorID, seatID := range request.Seats {
		if !actors[actorID] || !seats[seatID] || used[seatID] {
			return false
		}
		used[seatID] = true
	}
	return true
}

func projectLivingMeeting(body []byte) (livingMeetingResponse, error) {
	var received livingMeetingResponse
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&received); err != nil {
		return livingMeetingResponse{}, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return livingMeetingResponse{}, fmt.Errorf("trailing meeting projection data")
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(body, &envelope); err != nil {
		return livingMeetingResponse{}, err
	}
	if _, ok := envelope["latest_occurrence"]; !ok {
		return livingMeetingResponse{}, fmt.Errorf("missing latest meeting occurrence field")
	}
	var rawParticipants []json.RawMessage
	if err := json.Unmarshal(envelope["participants"], &rawParticipants); err != nil {
		return livingMeetingResponse{}, err
	}
	for _, rawParticipant := range rawParticipants {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(rawParticipant, &fields); err != nil {
			return livingMeetingResponse{}, err
		}
		if _, ok := fields["participant_id"]; !ok {
			return livingMeetingResponse{}, fmt.Errorf("missing meeting participant identity")
		}
		var rawSlots []json.RawMessage
		if err := json.Unmarshal(fields["slots"], &rawSlots); err != nil {
			return livingMeetingResponse{}, err
		}
		for _, rawSlot := range rawSlots {
			var slotFields map[string]json.RawMessage
			if err := json.Unmarshal(rawSlot, &slotFields); err != nil {
				return livingMeetingResponse{}, err
			}
			for _, name := range []string{"slot_id", "scheduled_at", "occurrence_id", "meeting_status", "attendance_status", "attendance_observed_at"} {
				if _, ok := slotFields[name]; !ok {
					return livingMeetingResponse{}, fmt.Errorf("missing meeting slot field %q", name)
				}
			}
		}
	}
	actors := map[string]bool{"mio": true, "shiro": true, "kuro": true, "midori": true, "aka": true, "ao": true, "kin": true, "gin": true}
	allowedStatus := map[string]bool{"scheduled": true, "gathering": true, "reporting": true, "answering": true, "finishing": true, "completed": true, "partial": true, "missed": true}
	allowedAttendance := map[string]bool{"present": true, "absent": true, "unknown": true}
	if len(received.Participants) != len(actors) {
		return livingMeetingResponse{}, fmt.Errorf("invalid meeting participant count")
	}
	if received.LatestOccurrence != nil {
		occurrence := received.LatestOccurrence
		if occurrence.OccurrenceID == "" || !allowedStatus[occurrence.Status] || !actors[occurrence.Facilitator] || !validMeetingTime(occurrence.ScheduledAt) {
			return livingMeetingResponse{}, fmt.Errorf("invalid latest meeting occurrence")
		}
		if occurrence.Topic != nil && (strings.TrimSpace(*occurrence.Topic) != *occurrence.Topic || utf8.RuneCountInString(*occurrence.Topic) < 1 || utf8.RuneCountInString(*occurrence.Topic) > 300) {
			return livingMeetingResponse{}, fmt.Errorf("invalid latest meeting topic")
		}
		if occurrence.BookTitle != nil && (strings.TrimSpace(*occurrence.BookTitle) != *occurrence.BookTitle || utf8.RuneCountInString(*occurrence.BookTitle) < 1 || utf8.RuneCountInString(*occurrence.BookTitle) > 300) {
			return livingMeetingResponse{}, fmt.Errorf("invalid latest book meeting title")
		}
		if err := validateLivingMeetingSeatProjection(occurrence); err != nil {
			return livingMeetingResponse{}, err
		}
		seen := make(map[string]bool, len(occurrence.ParticipantIDs))
		for _, id := range occurrence.ParticipantIDs {
			if !actors[id] || seen[id] {
				return livingMeetingResponse{}, fmt.Errorf("invalid occurrence participant")
			}
			seen[id] = true
		}
		if len(seen) > 0 && !seen[occurrence.Facilitator] {
			return livingMeetingResponse{}, fmt.Errorf("facilitator absent from roster")
		}
		if occurrence.Proposer != nil && *occurrence.Proposer != "れん" && *occurrence.Proposer != occurrence.Facilitator {
			return livingMeetingResponse{}, fmt.Errorf("invalid latest meeting proposer")
		}
	}
	seenParticipants := make(map[string]bool, len(actors))
	for _, participant := range received.Participants {
		if !actors[participant.ParticipantID] || seenParticipants[participant.ParticipantID] || len(participant.Slots) != 3 {
			return livingMeetingResponse{}, fmt.Errorf("invalid meeting participant projection")
		}
		seenParticipants[participant.ParticipantID] = true
		seenSlots := make(map[string]bool, 3)
		for _, slot := range participant.Slots {
			if !validMeetingSlotID(slot.SlotID) || seenSlots[slot.SlotID] || !validMeetingTime(slot.ScheduledAt) || !allowedAttendance[slot.AttendanceStatus] {
				return livingMeetingResponse{}, fmt.Errorf("invalid meeting slot projection")
			}
			seenSlots[slot.SlotID] = true
			if slot.MeetingStatus != nil && !allowedStatus[*slot.MeetingStatus] {
				return livingMeetingResponse{}, fmt.Errorf("invalid meeting slot status")
			}
			if slot.OccurrenceID != nil && *slot.OccurrenceID == "" {
				return livingMeetingResponse{}, fmt.Errorf("invalid meeting slot occurrence")
			}
			if slot.MeetingStatus != nil && slot.OccurrenceID == nil {
				return livingMeetingResponse{}, fmt.Errorf("meeting slot status has no occurrence")
			}
			if slot.AttendanceObservedAt != nil && !validMeetingTime(*slot.AttendanceObservedAt) {
				return livingMeetingResponse{}, fmt.Errorf("invalid meeting attendance observation time")
			}
		}
	}
	return received, nil
}

func validateLivingMeetingSeatProjection(occurrence *livingMeetingOccurrence) error {
	if occurrence == nil {
		return nil
	}
	if occurrence.BookTitle == nil {
		if len(occurrence.WorldSeatAssignments) > 0 || occurrence.LivingSeatedAcknowledged != nil {
			return fmt.Errorf("seat acknowledgement metadata has no book meeting")
		}
		return nil
	}
	if len(occurrence.ParticipantIDs) != 4 || len(occurrence.WorldSeatAssignments) != 4 || occurrence.LivingSeatedAcknowledged == nil {
		return fmt.Errorf("invalid book meeting seat assignment projection")
	}
	participants := make(map[string]bool, len(occurrence.ParticipantIDs))
	for _, actorID := range occurrence.ParticipantIDs {
		switch actorID {
		case "mio", "shiro", "kuro", "midori":
		default:
			return fmt.Errorf("invalid book meeting participant")
		}
		if participants[actorID] {
			return fmt.Errorf("duplicate book meeting participant")
		}
		participants[actorID] = true
	}
	allowedSeats := map[string]bool{
		"meeting-sofa-left": true, "meeting-sofa-center": true, "meeting-sofa-right": true,
		"meeting-chaise": true, "meeting-stool": true,
	}
	seenActors := make(map[string]bool, len(occurrence.WorldSeatAssignments))
	seenSeats := make(map[string]bool, len(occurrence.WorldSeatAssignments))
	for _, assignment := range occurrence.WorldSeatAssignments {
		if !participants[assignment.ActorID] || seenActors[assignment.ActorID] || !allowedSeats[assignment.SlotID] || seenSeats[assignment.SlotID] {
			return fmt.Errorf("invalid book meeting world seat assignment")
		}
		seenActors[assignment.ActorID] = true
		seenSeats[assignment.SlotID] = true
	}
	if len(seenActors) != len(participants) {
		return fmt.Errorf("book meeting seat assignments do not match participants")
	}
	return nil
}

func (h *handler) serveLivingMeetingConvene(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" || r.URL.ForceQuery || r.URL.RawPath != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unexpected query"})
		return
	}
	if !sameOriginOrNonBrowser(r) || (r.Header.Get("Sec-Fetch-Site") != "" && r.Header.Get("Sec-Fetch-Site") != "same-origin") {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "cross-origin meeting request is not allowed"})
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "application/json required"})
		return
	}
	requestBody, err := decodeLivingMeetingConveneRequest(w, r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid meeting request"})
		return
	}
	if h.coreURL == nil {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	coreIP := net.ParseIP(h.coreURL.Hostname())
	if coreIP == nil || !coreIP.IsLoopback() {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	body, err := json.Marshal(requestBody)
	if err != nil {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	target := *h.coreURL
	target.Path = "/viewer/living/meeting"
	target.RawPath = ""
	target.RawQuery = ""
	target.ForceQuery = false
	target.Fragment = ""
	target.RawFragment = ""
	target.User = nil
	request, err := http.NewRequestWithContext(r.Context(), http.MethodPost, target.String(), bytes.NewReader(body))
	if err != nil {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-RenCrow-Client", "RenCrow_PORTAL")
	request.Header.Set(interactionProfileHeader, "portal-living")
	response, err := h.livingHeartbeat.Do(request)
	if err != nil {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusBadRequest {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid meeting topic"})
		return
	}
	if response.StatusCode == http.StatusConflict {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "request id conflict"})
		return
	}
	if response.StatusCode != http.StatusAccepted || response.ContentLength > livingMeetingRequestBodyLimit {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, livingMeetingRequestBodyLimit+1))
	if err != nil || len(responseBody) > livingMeetingRequestBodyLimit {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	projected, err := projectLivingMeetingConveneResponse(responseBody, requestBody)
	if err != nil {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	writeJSON(w, http.StatusAccepted, projected)
}

func decodeLivingMeetingConveneRequest(w http.ResponseWriter, r *http.Request) (livingMeetingConveneRequest, error) {
	r.Body = http.MaxBytesReader(w, r.Body, livingMeetingRequestBodyLimit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var request livingMeetingConveneRequest
	if err := decoder.Decode(&request); err != nil {
		return livingMeetingConveneRequest{}, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return livingMeetingConveneRequest{}, fmt.Errorf("trailing meeting request data")
	}
	request.Topic = strings.TrimSpace(request.Topic)
	if request.BookTitle != "" || request.BoardThreadID != "" || request.BoardChannelID != "" || request.FacilitatorID != "" {
		if request.Topic == "" {
			request.Topic = request.BookTitle
		}
		if request.BookTitle != request.Topic || strings.TrimSpace(request.BoardThreadID) != request.BoardThreadID || request.BoardThreadID == "" || strings.TrimSpace(request.BoardChannelID) != request.BoardChannelID || request.BoardChannelID == "" {
			return livingMeetingConveneRequest{}, fmt.Errorf("invalid book meeting destination")
		}
		switch request.FacilitatorID {
		case "mio", "shiro", "kuro", "midori":
		default:
			return livingMeetingConveneRequest{}, fmt.Errorf("invalid book meeting facilitator")
		}
	}
	if utf8.RuneCountInString(request.Topic) < 1 || utf8.RuneCountInString(request.Topic) > 300 || !livingMeetingRequestIDPattern.MatchString(request.RequestID) {
		return livingMeetingConveneRequest{}, fmt.Errorf("invalid meeting topic or request id")
	}
	return request, nil
}

func projectLivingMeetingConveneResponse(body []byte, requested livingMeetingConveneRequest) (livingMeetingConveneResponse, error) {
	var response livingMeetingConveneResponse
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&response); err != nil {
		return livingMeetingConveneResponse{}, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return livingMeetingConveneResponse{}, fmt.Errorf("trailing meeting convene response data")
	}
	proposer := "れん"
	if requested.BookTitle != "" {
		proposer = requested.FacilitatorID
	}
	if response.RequestID != requested.RequestID || response.Topic != requested.Topic || response.Proposer != proposer {
		return livingMeetingConveneResponse{}, fmt.Errorf("meeting convene response does not match request")
	}
	return response, nil
}

func validMeetingTime(value string) bool {
	_, err := time.Parse(time.RFC3339, value)
	return err == nil
}

func validMeetingSlotID(value string) bool {
	parsed, err := time.Parse("15:04", value)
	return err == nil && parsed.Format("15:04") == value
}

func writeLivingMeetingUnavailable(w http.ResponseWriter) {
	writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "living meeting unavailable"})
}

func writeLivingMeetingConveneUnavailable(w http.ResponseWriter) {
	writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "meeting convene unavailable"})
}
