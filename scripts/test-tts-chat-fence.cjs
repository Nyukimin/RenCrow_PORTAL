const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const ui = fs.readFileSync(path.join(__dirname, '../internal/portal/web/portal.js'),'utf8');
function functions(from,to){
  return ui.slice(ui.indexOf('  function '+from),ui.indexOf('  function '+to));
}
const state = {
  mode:'chat', viewerClientID:'owner', acceptedControlSnapshot:{runtimeEpoch:'e',playbackGeneration:7},
  surfaceClaimConfirmed:true, surfaceReady:true, latestAvatarSpeaker:'mio',
  api:x=>x, controlPayload:e=>e.payload, normalizeActor:x=>x,
  ttsControl:{enabled:true,queue:[],sessionResponses:new Map(),responseItems:new Map(),seenChunks:new Set(),responseCounts:new Map(),completedResponses:new Set()},
  playNextTTS:()=>{},maybeAcknowledgeTTS:()=>{},
};
vm.createContext(state);
state.audioCoordinator = require('../internal/portal/web/audio_coordinator.js');
vm.runInContext(
  functions('audioCoordinatorDecision','audioCoordinatorStartDecision')+
  functions('resolveTTSAudioURL','stopTTSMeter')+
  functions('handleTTSEvent','finishTTSItem'),
  state,
);
const fixture={type:'tts.audio_chunk',runtime_epoch:'e',playback_generation:7,payload:{session_id:'s',public_playback_ref:'p',audio_viewer_client_id:'owner',chunk_index:0,utterance_id:'u',audio_path:'sample.wav'}};
state.handleTTSEvent({...fixture, runtime_epoch:undefined}); assert.equal(state.ttsControl.queue.length,0);
state.handleTTSEvent({...fixture,playback_generation:6}); assert.equal(state.ttsControl.queue.length,0);
state.handleTTSEvent({...fixture,payload:{...fixture.payload,audio_viewer_client_id:'other'}}); assert.equal(state.ttsControl.queue.length,0);
state.ttsControl.enabled=false;state.handleTTSEvent(fixture);assert.equal(state.ttsControl.queue.length,0);
state.ttsControl.enabled=true;state.handleTTSEvent(fixture);state.handleTTSEvent(fixture);assert.equal(state.ttsControl.queue.length,1);
assert.equal(state.ttsControl.queue[0].url,'/viewer/tts/audio?path=sample.wav');
state.handleTTSEvent({...fixture,type:'tts.session_completed'}); assert(state.ttsControl.completedResponses.has('p'));
assert.match(ui,/public_playback_ref: item\.responseId/);
console.log('PASS missing/stale fence, wrong viewer, TTS OFF, deduplication, audio route and completion correlation');
