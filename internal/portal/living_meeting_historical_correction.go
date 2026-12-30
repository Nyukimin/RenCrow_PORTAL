package portal

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const livingHistoricalDailyCorrectionAction = "correct_historical_daily_run"

var historicalRunIDPattern = regexp.MustCompile("^run_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
var historicalMinutesIDPattern = regexp.MustCompile("^art_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
var historicalDailyKeyPattern = regexp.MustCompile("^sch_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\\|([0-9]{4}-[0-9]{2}-[0-9]{2})\\|(08:00|12:00|17:00)\\|Asia/Tokyo$")
var historicalSHA256Pattern = regexp.MustCompile("^[0-9a-f]{64}$")

type livingHistoricalDailyCorrectionRequest struct {
	Action                    string `json:"action"`
	OccurrenceKey             string `json:"occurrence_key"`
	ExpectedRunID             string `json:"expected_run_id"`
	ExpectedOriginalSHA256    string `json:"expected_original_sha256"`
	ExpectedMinutesArtifactID string `json:"expected_minutes_artifact_id"`
}
type livingHistoricalDailyCorrectionResponse struct {
	RunID         string    `json:"run_id"`
	OccurrenceKey string    `json:"occurrence_key"`
	Status        string    `json:"status"`
	RecordedAt    time.Time `json:"recorded_at"`
}

func validLivingHistoricalDailyCorrection(r livingHistoricalDailyCorrectionRequest) bool {
	m := historicalDailyKeyPattern.FindStringSubmatch(r.OccurrenceKey)
	if len(m) != 3 || r.Action != livingHistoricalDailyCorrectionAction || !historicalRunIDPattern.MatchString(r.ExpectedRunID) || !historicalMinutesIDPattern.MatchString(r.ExpectedMinutesArtifactID) || !historicalSHA256Pattern.MatchString(r.ExpectedOriginalSHA256) {
		return false
	}
	_, e := time.Parse("2006-01-02", m[1])
	return e == nil
}
func historicalCorrectionLoopbackPeer(r *http.Request) bool {
	host, _, e := net.SplitHostPort(r.RemoteAddr)
	if e != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
func historicalCorrectionOwnerBearer(r *http.Request) (string, bool) {
	values := headerValues(r.Header, "Authorization")
	if len(values) != 1 {
		return "", false
	}
	scheme, token, ok := strings.Cut(values[0], " ")
	if !ok || scheme != "Bearer" || token == "" || len(token) > 512 || strings.IndexFunc(token, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0 {
		return "", false
	}
	return values[0], true
}
func (h *handler) serveLivingHistoricalDailyCorrection(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" || r.URL.ForceQuery || r.URL.RawPath != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid correction request"})
		return
	}
	if !sameOriginOrNonBrowser(r) || (r.Header.Get("Sec-Fetch-Site") != "" && r.Header.Get("Sec-Fetch-Site") != "same-origin") || !historicalCorrectionLoopbackPeer(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "historical correction requires protected local origin"})
		return
	}
	// Even when existing portal-wide auth is deliberately disabled for LAN
	// views, never acquire or inject a privileged owner token for the caller.
	// Only this named action forwards an explicitly supplied existing owner
	// Bearer to the exact local CORE owner verifier.
	bearer, ok := historicalCorrectionOwnerBearer(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "owner authorization required"})
		return
	}
	media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "application/json required"})
		return
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, livingMeetingRequestBodyLimit))
	decoder.DisallowUnknownFields()
	var input livingHistoricalDailyCorrectionRequest
	if e := decoder.Decode(&input); e != nil || decoder.Decode(new(any)) != io.EOF || !validLivingHistoricalDailyCorrection(input) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid correction request"})
		return
	}
	if h.coreURL == nil || h.livingHeartbeat == nil {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	ip := net.ParseIP(h.coreURL.Hostname())
	if ip == nil || !ip.IsLoopback() {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	b, e := json.Marshal(input)
	if e != nil {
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
	request, e := http.NewRequestWithContext(r.Context(), http.MethodPost, target.String(), bytes.NewReader(b))
	if e != nil {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-RenCrow-Client", "RenCrow_PORTAL")
	request.Header.Set(interactionProfileHeader, "portal-living")
	request.Header.Set("Authorization", bearer)
	// Do not let even a loopback redirect forward the owner credential to an
	// unrelated endpoint; this per-call client copy leaves other routes intact.
	client := *h.livingHeartbeat
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, e := client.Do(request)
	if e != nil {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "owner authorization required"})
		return
	case http.StatusBadRequest, http.StatusConflict:
		writeJSON(w, response.StatusCode, map[string]string{"error": "historical correction not accepted"})
		return
	}
	if response.StatusCode != http.StatusOK || response.ContentLength > livingMeetingRequestBodyLimit {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	result, e := io.ReadAll(io.LimitReader(response.Body, livingMeetingRequestBodyLimit+1))
	if e != nil || len(result) > livingMeetingRequestBodyLimit {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	reply := json.NewDecoder(bytes.NewReader(result))
	reply.DisallowUnknownFields()
	var got livingHistoricalDailyCorrectionResponse
	if e := reply.Decode(&got); e != nil || reply.Decode(new(any)) != io.EOF || got.RunID != input.ExpectedRunID || got.OccurrenceKey != input.OccurrenceKey || got.Status != "failed" || got.RecordedAt.IsZero() {
		writeLivingMeetingConveneUnavailable(w)
		return
	}
	writeJSON(w, http.StatusOK, got)
}
