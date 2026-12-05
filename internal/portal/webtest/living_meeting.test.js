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

test("HOUSE and LIVING both expose the meeting entry and the meeting view reads actual state", () => {
  assert.match(livingHTML, /id="house-tab"[^>]*>HOUSE/);
  assert.match(livingHTML, /id="living-tab"[^>]*>LIVING/);
  assert.match(livingHTML, /id="meeting-tab"[^>]*>会議/);
  assert.match(livingSource, /fetch\("\/api\/living\/meeting"/);
  assert.match(livingSource, /credentials: "same-origin"/);
});
