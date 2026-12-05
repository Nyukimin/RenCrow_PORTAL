package portal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

const livingMeetingBodyLimit = 64 << 10

type livingMeetingOccurrence struct {
	OccurrenceID string `json:"occurrence_id"`
	Status       string `json:"status"`
	Facilitator  string `json:"facilitator_id"`
	ScheduledAt  string `json:"scheduled_at"`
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
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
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
