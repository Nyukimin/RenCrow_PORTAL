'use strict';
// Behavior test for web/audio_coordinator.js. Run by the Go test TestPageAudioCoordinatorDecisions
// (internal/portal/audio_coordinator_test.go); needs only Node.js, no npm packages.

const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const sourcePath = path.join(__dirname, '..', 'web', 'audio_coordinator.js');
const {decideAudioAdmission, decideAudioStart} = require(sourcePath);

let failures = 0;
function check(name, fn) {
  try {
    fn();
  } catch (error) {
    failures += 1;
    console.error(`[NG] ${name}\n${error && error.stack || error}`);
    return;
  }
  console.log(`[OK] ${name}`);
}

check('a free lane admits an audio that was not admitted before', () => {
  assert.deepEqual(decideAudioAdmission({laneBusy: false, alreadySeen: false}), {action: 'start'});
});

check('a busy lane queues the next audio of the page instead of starting it', () => {
  assert.deepEqual(decideAudioAdmission({laneBusy: true, alreadySeen: false}), {action: 'queue'});
});

check('an audio that was admitted before is dropped whatever the lane does', () => {
  assert.deepEqual(decideAudioAdmission({laneBusy: false, alreadySeen: true}), {action: 'duplicate'});
  assert.deepEqual(decideAudioAdmission({laneBusy: true, alreadySeen: true}), {action: 'duplicate'});
});

check('a start attempt waits while the single lane is taken', () => {
  assert.deepEqual(decideAudioStart({laneBusy: true}), {action: 'wait'});
  assert.deepEqual(decideAudioStart({laneBusy: false}), {action: 'start'});
});

check('missing input is treated as a free lane with an audio that was not admitted before', () => {
  assert.deepEqual(decideAudioAdmission(undefined), {action: 'start'});
  assert.deepEqual(decideAudioStart(undefined), {action: 'start'});
});

// The page lane exactly as portal.js runs it: the seen set and the per-response count are portal.js's,
// the queue and the single lane are portal.js's, and only the decision comes from audio_coordinator.js.
function makePageLane() {
  const lane = {busy: false, seen: new Set(), counts: new Map()};
  const queue = [];
  const started = [];
  const startNext = () => {
    if (!queue.length) return;
    if (decideAudioStart({laneBusy: lane.busy}).action === 'wait') return;
    lane.busy = true;
    started.push(queue.shift());
  };
  const admit = (key, responseID) => {
    const decision = decideAudioAdmission({laneBusy: lane.busy, alreadySeen: lane.seen.has(key)});
    if (decision.action === 'duplicate') return decision;
    lane.seen.add(key);
    lane.counts.set(responseID, (lane.counts.get(responseID) || 0) + 1);
    queue.push(key);
    if (decision.action === 'start') startNext();
    return decision;
  };
 return {
   admit,
   release: () => { lane.busy = false; startNext(); },
   started,
   playCount: (responseID) => lane.counts.get(responseID) || 0,
 };
}

check('one page plays one audio at a time and starts the queued one on release', () => {
  const lane = makePageLane();
  assert.equal(lane.admit('session-1|response-1|utterance-1|0', 'response-1').action, 'start');
  assert.equal(lane.admit('session-1|response-1|utterance-1|1', 'response-1').action, 'queue');
  assert.deepEqual(lane.started, ['session-1|response-1|utterance-1|0'], 'the queued audio does not start while the first one plays');
  lane.release();
  assert.deepEqual(lane.started, [
    'session-1|response-1|utterance-1|0',
    'session-1|response-1|utterance-1|1',
  ], 'the queued audio starts only after the lane was released');
  assert.equal(lane.playCount('response-1'), 2, 'both admitted audios of the response are counted');
});

check('a second audio cannot take the lane while the first one is playing', () => {
  const lane = makePageLane();
  lane.admit('session-1|response-1|utterance-1|0', 'response-1');
  lane.admit('session-1|response-2|utterance-2|0', 'response-2');
  assert.deepEqual(lane.started, ['session-1|response-1|utterance-1|0'], 'only the first audio is playing');
  assert.equal(lane.playCount('response-2'), 1, 'the second audio is admitted and counted, but not started');
  lane.release();
  assert.deepEqual(lane.started.slice(1), ['session-1|response-2|utterance-2|0'], 'the second audio starts in order');
});

check('the same audio is never started twice on one page', () => {
  const lane = makePageLane();
  assert.equal(lane.admit('session-1|response-1|utterance-1|0', 'response-1').action, 'start');
  assert.equal(lane.admit('session-1|response-1|utterance-1|0', 'response-1').action, 'duplicate');
  assert.deepEqual(lane.started, ['session-1|response-1|utterance-1|0'], 'the duplicate does not start');
  lane.release();
  assert.deepEqual(lane.started, ['session-1|response-1|utterance-1|0'], 'the duplicate does not start later either');
  assert.equal(lane.playCount('response-1'), 1, 'the play count counts the admitted audio once');
});

check('browser global is published and module.exports is not required there', () => {
  const sandbox = {window: {}};
  vm.runInNewContext(fs.readFileSync(sourcePath, 'utf8'), sandbox, {filename: sourcePath});
  const api = sandbox.window.RenCrowAudioCoordinator;
  assert.equal(typeof api.decideAudioAdmission, 'function');
  assert.equal(typeof api.decideAudioStart, 'function');
  assert.equal(api.decideAudioAdmission({laneBusy: true, alreadySeen: false}).action, 'queue');
});

if (failures > 0) {
  console.error(`[NG] ${failures} check(s) failed`);
  process.exit(1);
}
console.log('[OK] all checks passed');
