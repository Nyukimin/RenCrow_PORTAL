package portal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestPageAudioCoordinatorDecisions runs the Node.js behavior test of web/audio_coordinator.js, the
// per-page audio coordinator the fixed-Package minimal playback contract gives to PORTAL: one page owns
// one audio lane, so two audios of the same page never start at the same time and an audio that was
// admitted before is never started a second time.
// Node.js is preinstalled on GitHub-hosted runners. Where CI is set a missing node fails the test; on a
// developer machine without node it is skipped, because the repository has no other JavaScript toolchain.
func TestPageAudioCoordinatorDecisions(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("node is required in CI to test web/audio_coordinator.js: %v", err)
		}
		t.Skipf("node not found; skipping web/audio_coordinator.js behavior test: %v", err)
	}
	script, err := filepath.Abs(filepath.Join("webtest", "audio_coordinator.test.js"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, script)
	cmd.Dir = filepath.Dir(script)
	out, err := cmd.CombinedOutput()
	t.Logf("%s", out)
	if err != nil {
		t.Fatalf("node audio_coordinator.test.js failed: %v\n%s", err, out)
	}
}

// TestPortalLoadsAudioCoordinatorBeforePortalScript pins that the coordinator reaches the page through the
// existing static asset route, and before portal.js, which reads window.RenCrowAudioCoordinator at start.
func TestPortalLoadsAudioCoordinatorBeforePortalScript(t *testing.T) {
	page, err := webFiles.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	body := string(page)
	coordinatorIndex := strings.Index(body, `<script src="/assets/audio_coordinator.js" defer></script>`)
	portalIndex := strings.Index(body, `<script src="/assets/portal.js" defer></script>`)
	if coordinatorIndex < 0 || portalIndex < 0 || coordinatorIndex >= portalIndex {
		t.Fatal("audio_coordinator.js must load before portal.js, which reads window.RenCrowAudioCoordinator at start")
	}

	handler, err := NewHandler(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/audio_coordinator.js", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/assets/audio_coordinator.js status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "decideAudioAdmission") {
		t.Fatal("/assets/audio_coordinator.js does not serve the per-page audio coordinator")
	}
}

// TestPortalAudioStartPathUsesPageCoordinator pins that portal.js asks the per-page coordinator at the two
// decisions it already owns: the admission of an arriving audio item, and the start attempt that takes the
// single lane. The effects (queue, lane, fetch, play, ACK) stay in portal.js and are unchanged.
func TestPortalAudioStartPathUsesPageCoordinator(t *testing.T) {
	script, err := webFiles.ReadFile("web/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	body := string(script)
	if !strings.Contains(body, "if (audioCoordinator) return audioCoordinator.decideAudioAdmission(input);") {
		t.Error("portal.js must ask audio_coordinator.js for the admission decision")
	}
	if !strings.Contains(body, "if (audioCoordinator) return audioCoordinator.decideAudioStart(input);") {
		t.Error("portal.js must ask audio_coordinator.js for the start decision")
	}

	admission := sliceBetween(t, body, "const admission = audioCoordinatorDecision(", "\n  }\n\n  function finishTTSItem")
	for _, marker := range []string{
		"{laneBusy: ttsControl.playing, alreadySeen: ttsControl.seenChunks.has(chunkKey)}",
		"if (admission.action === 'duplicate') return;",
		"if (admission.action === 'start') playNextTTS();",
	} {
		if !strings.Contains(admission, marker) {
			t.Errorf("handleTTSEvent admission marker %q is missing", marker)
		}
	}

	start := sliceBetween(t, body, "function playNextTTS() {", "const item = ttsControl.queue.shift();")
	if !strings.Contains(start, "if (audioCoordinatorStartDecision({laneBusy: ttsControl.playing}).action === 'wait') return;") {
		t.Error("playNextTTS must not take the single audio lane while the coordinator says the lane is taken")
	}

	complete := sliceBetween(t, body, "const complete = (status, error) => {", "(async () => {")
	for _, marker := range []string{"ttsControl.playing = false;", "playNextTTS();"} {
		if !strings.Contains(complete, marker) {
			t.Errorf("complete() release marker %q is missing", marker)
		}
	}
}

// TestFixedPackageCapabilityEntryPointsAreExistingOnes pins the entry points this unit uses. The four
// capabilities that already have one stay on them: body and subtitle display on the existing conversation
// events, image assets on the existing static asset route (checked above), voice playback on the existing
// audio endpoint and its ACK. Choice acceptance and resume have no PORTAL entry point and no route was
// added for them here, which is why they stay unwired pending the §13.6/§13.7 decisions.
func TestFixedPackageCapabilityEntryPointsAreExistingOnes(t *testing.T) {
	for _, entry := range []struct{ capability, method, path string }{
		{"body and subtitle display", http.MethodGet, "/viewer/conversation/events"},
		{"voice audio playback", http.MethodGet, "/viewer/tts/audio"},
		{"voice audio playback ACK", http.MethodPost, "/viewer/tts/playback-ack"},
	} {
		if !portalEndpointAllowed(ModeChat, entry.method, entry.path) {
			t.Errorf("%s must stay on the existing entry point %s %s", entry.capability, entry.method, entry.path)
		}
	}

	handler, err := NewHandler(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/viewer/storyplayer/choose", "/viewer/storyplayer/resume"} {
		if portalEndpointAllowed(ModeChat, http.MethodPost, path) {
			t.Errorf("%s must not have become an entry point in this unit", path)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404 (no route added by this unit)", path, rec.Code)
		}
	}
}
