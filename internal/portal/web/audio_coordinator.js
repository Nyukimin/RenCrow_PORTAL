// Per-page audio coordinator decisions for the PORTAL browser page (fixed-Package minimal playback).
//
// Pure functions only: no DOM, timers or network. portal.js owns the existing single playback lane and the
// existing per-item seen set, applies these decisions and keeps the play count; this file only decides
// which effect an arriving audio item calls for, so the serialization and the duplicate rule can be tested
// without a browser.
//
// The coordinator is per page: one browser page owns one audio lane, so two audios of the same page never
// start at the same time and an audio that was admitted before is never started a second time.
(function (root, factory) {
  'use strict';
  const api = factory();
  if (typeof module === 'object' && module && module.exports) module.exports = api;
  if (root) root.RenCrowAudioCoordinator = api;
})(typeof window !== 'undefined' ? window : null, function () {
  'use strict';

  // decideAudioAdmission maps one arriving audio item to the effect portal.js must apply.
  //   lane free, unseen item  {action: 'start'}     take the single lane and play it now
  //   lane busy, unseen item  {action: 'queue'}     keep it queued; it starts when the lane is released
  //   item admitted before    {action: 'duplicate'} drop it; the same audio must not play twice
  // laneBusy and alreadySeen are the existing portal.js lane state, and the item is the existing
  // session|response|utterance|chunk identifier.
  function decideAudioAdmission(input) {
    const state = input || {};
    if (state.alreadySeen) return {action: 'duplicate'};
    return {action: state.laneBusy ? 'queue' : 'start'};
  }

  // decideAudioStart maps the state of the single lane at a start attempt — the first admitted item and
  // every queued item picked up after the lane was released — to the effect portal.js must apply.
  function decideAudioStart(input) {
    const state = input || {};
    return {action: state.laneBusy ? 'wait' : 'start'};
  }

  return {decideAudioAdmission, decideAudioStart};
});
