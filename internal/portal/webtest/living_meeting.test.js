"use strict";

const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const webRoot = path.join(__dirname, "..", "web");
const livingSource = fs.readFileSync(path.join(webRoot, "living", "living.js"), "utf8");
const livingHTML = fs.readFileSync(path.join(webRoot, "living", "index.html"), "utf8");
const setMeetingView = livingSource.slice(
  livingSource.indexOf("  function setMeetingView("),
  livingSource.indexOf("\n  function renderMeetingState(", livingSource.indexOf("  function setMeetingView(")),
);
const stopMeetingPolling = livingSource.slice(
  livingSource.indexOf("  function stopMeetingPolling("),
  livingSource.indexOf("\n  async function loadMeetingState(", livingSource.indexOf("  function stopMeetingPolling(")),
);
const loadMeetingState = livingSource.slice(
  livingSource.indexOf("  async function loadMeetingState("),
  livingSource.indexOf("\n  function restoreSelection(", livingSource.indexOf("  async function loadMeetingState(")),
);
const newMeetingRequestID = livingSource.slice(
  livingSource.indexOf("  function newMeetingRequestID("),
  livingSource.indexOf("\n  async function submitMeetingConvene(", livingSource.indexOf("  function newMeetingRequestID(")),
);
const submitMeetingConvene = livingSource.slice(
  livingSource.indexOf("  async function submitMeetingConvene("),
  livingSource.indexOf("\n  function restoreSelection(", livingSource.indexOf("  async function submitMeetingConvene(")),
);
const meetingBubbleWithWorkTitle = livingSource.slice(
  livingSource.indexOf("  function meetingBubbleWithWorkTitle("),
  livingSource.indexOf("\n  function showWorldHomeSnapshot", livingSource.indexOf("  function meetingBubbleWithWorkTitle(")),
);
const seatAcknowledgementFunctions = livingSource.slice(
  livingSource.indexOf("  function bookMeetingSeatAcknowledgementTarget("),
  livingSource.indexOf("\n  function renderWorldResidents", livingSource.indexOf("  function bookMeetingSeatAcknowledgementTarget(")),
);

function navigationContext(initialSearch) {
  const classes = {scene: { hidden: false }, meeting: { hidden: true }};
  const elements = {
    "meeting-tab": { setAttribute(name, value) { this[name] = value; } },
    "house-tab": { setAttribute(name, value) { this[name] = value; } },
    "living-tab": { setAttribute(name, value) { this[name] = value; } },
  };
  const window = { location: { href: `https://portal.example/living${initialSearch}`, get search() { return new URL(this.href).search; } } };
  const history = {
    state: null,
    pushState(_state, _title, url) { window.location.href = String(url); },
    replaceState(_state, _title, url) { window.location.href = String(url); },
  };
  const context = {
    URL, URLSearchParams, window, history,
    document: { querySelector() { return classes.scene; } },
    meetingView: classes.meeting,
    meetingTab: elements["meeting-tab"], houseTab: elements["house-tab"], livingTab: elements["living-tab"],
    activeView: new URLSearchParams(initialSearch).get("view") === "workplace" ? "workplace" : "lcp", startMeetingPolling() {}, stopMeetingPolling() {},
    setView(view) { context.activeView = view; },
  };
  vm.createContext(context);
  vm.runInContext(`${setMeetingView}\nthis.openMeeting = () => setMeetingView(true, true);\nthis.closeMeeting = () => setMeetingView(false, true);`, context);
  return context;
}

test("meeting navigation returns to the LIVING view that opened it and preserves selection", () => {
  const context = navigationContext("?view=workplace&person=ao");
  context.openMeeting();
  let url = new URL(context.window.location.href);
  assert.equal(url.searchParams.get("view"), "meeting");
  assert.equal(url.searchParams.get("from"), "workplace");
  assert.equal(url.searchParams.get("person"), "ao");
  assert.equal(context.meetingView.hidden, false);
  context.closeMeeting();
  url = new URL(context.window.location.href);
  assert.equal(url.searchParams.get("view"), "workplace");
  assert.equal(url.searchParams.has("from"), false);
  assert.equal(url.searchParams.get("person"), "ao");
  assert.equal(context.meetingView.hidden, true);
});

test("HOUSE selection exits the meeting and returns to HOUSE", () => {
  const context = navigationContext("?view=meeting&from=workplace&person=ao");
  context.closeMeeting = () => context.setMeetingView(false, true, "lcp");
  context.closeMeeting();
  const url = new URL(context.window.location.href);
  assert.equal(url.searchParams.get("view"), "lcp");
  assert.equal(url.searchParams.has("from"), false);
});

test("meeting polling reports failures and ignores results after navigation", async () => {
  let finishFetch;
  let rendered = false;
  const meetingStatus = { textContent: "" };
  const meetingDetails = { hidden: false };
  const context = {
    meetingStatus, meetingDetails, meetingGeneration: 4, meetingInFlight: false, meetingController: null, meetingPollTimer: null,
    window: {
      fetch() { return new Promise(resolve => { finishFetch = resolve; }); },
      setTimeout() { return 1; }, clearTimeout() {}, clearInterval() {},
    },
    AbortController,
    renderMeetingState() { rendered = true; },
  };
  vm.createContext(context);
  vm.runInContext(`${stopMeetingPolling}\n${loadMeetingState}\nthis.poll = generation => loadMeetingState(generation);\nthis.stop = () => stopMeetingPolling();`, context);
  const pending = context.poll(4);
  context.stop();
  finishFetch({ ok: true, json: async () => ({}) });
  await pending;
  assert.equal(rendered, false);
  assert.equal(context.meetingDetails.hidden, true);

  context.meetingGeneration = 9;
  context.meetingInFlight = false;
  context.window.fetch = async () => { throw new Error("offline"); };
  await context.poll(9);
  assert.match(context.meetingStatus.textContent, /取得できません/);
});

test("convene retries reuse one secure request ID and only send the topic", async () => {
  const requestID = "2dd3b6a4-7f09-4d83-8f34-d0c316e6c550";
  const requestBodies = [];
  let attempt = 0;
  const meetingTopicInput = { value: "  猫🐈  ", disabled: false };
  const meetingConveneSubmit = { disabled: false, textContent: "会議を招集" };
  const meetingConveneStatus = { textContent: "" };
  const context = {
    meetingTopicInput, meetingConveneSubmit, meetingConveneStatus, pendingMeetingConvene: null, meetingGeneration: 0, meetingConveneInFlight: false,
    window: {
      crypto: { randomUUID: () => requestID },
      fetch: async (_url, options) => {
        requestBodies.push(JSON.parse(options.body));
        attempt += 1;
        if (attempt === 1) throw new Error("ambiguous network failure");
        return { status: 202, json: async () => ({ ...JSON.parse(options.body), proposer: "れん" }) };
      },
    },
    loadMeetingState() {},
  };
  vm.createContext(context);
  vm.runInContext(`${newMeetingRequestID}\n${submitMeetingConvene}\nthis.submit = event => submitMeetingConvene(event);`, context);
  await context.submit({ preventDefault() {} });
  assert.equal(context.pendingMeetingConvene.request_id, requestID);
  assert.equal(meetingTopicInput.disabled, true);
  assert.match(meetingConveneStatus.textContent, /同じ依頼ID/);
  await context.submit({ preventDefault() {} });
  assert.deepEqual(requestBodies, [
    { topic: "猫🐈", request_id: requestID },
    { topic: "猫🐈", request_id: requestID },
  ]);
  assert.equal(context.pendingMeetingConvene, null);
  assert.equal(meetingTopicInput.disabled, false);
  assert.match(meetingConveneStatus.textContent, /れん/);
});

test("definitive CORE 400 and 409 responses unlock the topic and clear the request ID", async () => {
  for (const [status, message] of [
    [400, /お題を確認/],
    [409, /依頼IDとお題/],
  ]) {
    const meetingTopicInput = { value: "会議のお題", disabled: false };
    const meetingConveneSubmit = { disabled: false, textContent: "会議を招集" };
    const meetingConveneStatus = { textContent: "" };
    const context = {
      meetingTopicInput, meetingConveneSubmit, meetingConveneStatus, pendingMeetingConvene: null, meetingGeneration: 0, meetingConveneInFlight: false,
      window: { crypto: { randomUUID: () => "2dd3b6a4-7f09-4d83-8f34-d0c316e6c550" }, fetch: async () => ({ status }) },
      loadMeetingState() {},
    };
    vm.createContext(context);
    vm.runInContext(`${newMeetingRequestID}\n${submitMeetingConvene}\nthis.submit = event => submitMeetingConvene(event);`, context);
    await context.submit({ preventDefault() {} });
    assert.equal(context.pendingMeetingConvene, null);
    assert.equal(meetingTopicInput.disabled, false);
    assert.match(meetingConveneStatus.textContent, message);
  }
});

test("simultaneous form submits issue only one request", async () => {
  let resolveRequest;
  let calls = 0;
  const meetingTopicInput = { value: "会議のお題", disabled: false };
  const meetingConveneSubmit = { disabled: false, textContent: "会議を招集" };
  const meetingConveneStatus = { textContent: "" };
  const context = {
    meetingTopicInput, meetingConveneSubmit, meetingConveneStatus, pendingMeetingConvene: null, meetingGeneration: 0, meetingConveneInFlight: false,
    window: {
      crypto: { randomUUID: () => "2dd3b6a4-7f09-4d83-8f34-d0c316e6c550" },
      fetch: (_url, options) => {
        calls += 1;
        return new Promise(resolve => { resolveRequest = () => resolve({
          status: 202,
          json: async () => ({ ...JSON.parse(options.body), proposer: "れん" }),
        }); });
      },
    },
    loadMeetingState() {},
  };
  vm.createContext(context);
  vm.runInContext(`${newMeetingRequestID}\n${submitMeetingConvene}\nthis.submit = event => submitMeetingConvene(event);`, context);
  const first = context.submit({ preventDefault() {} });
  await context.submit({ preventDefault() {} });
  assert.equal(calls, 1);
  resolveRequest();
  await first;
});

test("HOUSE and LIVING both expose the meeting entry and the meeting view reads actual state", () => {
  assert.match(livingHTML, /id="house-tab"[^>]*>HOUSE/);
  assert.match(livingHTML, /id="living-tab"[^>]*>LIVING/);
  assert.match(livingHTML, /id="meeting-tab"[^>]*>会議/);
  assert.match(livingHTML, /<label for="meeting-topic">お題<\/label>/);
  assert.match(livingHTML, /<span>提案者: れん<\/span>/);
  assert.match(livingSource, /fetch\("\/api\/living\/meeting"/);
  assert.match(livingSource, /credentials: "same-origin"/);
});

test("book meeting bubbles omit work titles while daily meeting bubbles retain them", () => {
  const context = { heartbeatActivityLabels: { task: "作業中" } };
  vm.runInNewContext(`${meetingBubbleWithWorkTitle}\nthis.titleFor = (...args) => JSON.stringify(meetingBubbleWithWorkTitle(...args));`, context);
  const bubble = { actor_id: "mio", label: "会議中" };
  const source = { current_activity: { kind: "work", label: "本の資料を確認中" } };
  assert.deepEqual(JSON.parse(context.titleFor(bubble, source, "猫と本")), bubble, "book occurrence title stays the visible bubble label");
  assert.deepEqual(JSON.parse(context.titleFor(bubble, source, "")), { ...bubble, title: source.current_activity.label },
    "daily meeting keeps its descriptive work title");
});

test("only a visible four-seat rendered report can trigger bounded idempotent acknowledgement retries", async () => {
  const occurrence = {
    occurrence_id: "book-occurrence", status: "gathering", book_title: "猫と本", participant_ids: ["mio", "shiro", "kuro", "midori"],
    world_seat_assignments: [
      { actor_id: "mio", slot_id: "meeting-sofa-left" }, { actor_id: "shiro", slot_id: "meeting-sofa-center" },
      { actor_id: "kuro", slot_id: "meeting-sofa-right" }, { actor_id: "midori", slot_id: "meeting-chaise" },
    ], living_seated_acknowledged: false,
  };
  let now = 100;
  let nextTimerID = 0;
  const timers = [];
  const requests = [];
  const statuses = [409, 409, 409, 409, 409, 409, 202];
  const context = {
    window: {
      setTimeout(fn, delay) { const timer = { id: ++nextTimerID, fn, delay }; timers.push(timer); return timer.id; },
      clearTimeout(id) { const index = timers.findIndex(timer => timer.id === id); if (index >= 0) timers.splice(index, 1); },
    },
    document: { visibilityState: "visible" }, performance: { now: () => now }, AbortController,
    worldHomeFetchTimeoutMs: 1000, worldHomeLive: true, activeView: "workplace", scene: null,
    renderedSeatAckTarget: null, renderedSeatAckSignature: "", renderedSeatAckAttempts: 0,
    renderedSeatAckInFlight: false, renderedSeatAckConfirmed: false, renderedSeatAckTimer: null,
    renderedSeatAckController: null, renderedSeatAckGeneration: 0, renderedSeatAckEvidence: [], renderedSeatAckEvidenceAt: 0,
    renderedSeatAckNextAttemptAt: 0,
    fetch: async (_url, options) => {
      requests.push(options.body);
      const status = statuses.shift();
      return { status, json: async () => ({ occurrence_id: "book-occurrence", acknowledged: true }) };
    },
  };
  vm.createContext(context);
  vm.runInContext(`${seatAcknowledgementFunctions}\nthis.targetFor = bookMeetingSeatAcknowledgementTarget;\nthis.setTarget = updateRenderedSeatAckTarget;\nthis.report = confirmRenderedLivingSeats;`, context);
  const target = context.targetFor(occurrence);
  assert.ok(target, "book gathering metadata yields a canonical seat target");
  assert.equal(context.targetFor({ ...occurrence, living_seated_acknowledged: true }), null);
  assert.equal(context.targetFor({ ...occurrence, status: "reporting" }), null);
  assert.equal(context.targetFor({ ...occurrence, book_title: undefined }), null);
  context.setTarget(target);
  const reports = Object.entries(target.seats).map(([actor_id, slot_id]) => ({
    actor_id, slot_id, sprite_visible: true, bubble_visible: true, bubble_label: "会議中",
  }));
  const laggingKuro = reports.map(report => report.actor_id === "kuro" ? { ...report, sprite_visible: false } : report);
  context.document.visibilityState = "hidden";
  context.report(reports);
  context.document.visibilityState = "visible";
  context.report(laggingKuro);
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(requests.length, 0, "GET metadata and three visible seats cannot acknowledge while Kuro lags");

  context.report(reports);
  await new Promise(resolve => setImmediate(resolve));
  const staleRetry = timers.shift();
  now += 1001;
  staleRetry.fn();
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(requests.length, 1, "a retry timer cannot reuse stale seat-render evidence");
  context.report(reports);
  await new Promise(resolve => setImmediate(resolve));
  while (timers.length) {
    const timer = timers.shift();
    now += timer.delay;
    timer.fn();
    context.report(reports);
    await new Promise(resolve => setImmediate(resolve));
  }
  assert.equal(requests.length, 7, "a slow gathering remains retryable beyond the initial retry window");
  assert.ok(requests.every(body => body === requests[0]), "every retry reuses the exact idempotent acknowledgement payload");
  assert.deepEqual(JSON.parse(requests[0]), {
    action: "confirm_living_seated", occurrence_id: "book-occurrence", seats: JSON.parse(JSON.stringify(target.seats)),
  });
  assert.equal(context.renderedSeatAckConfirmed, true);
  context.report(reports);
  assert.equal(requests.length, 7, "confirmed acknowledgement stops further requests");
});
