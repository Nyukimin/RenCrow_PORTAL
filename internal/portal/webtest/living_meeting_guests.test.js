"use strict";

const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");

const guests = require("../web/living/meeting-guests.js");
const webRoot = path.join(__dirname, "..", "web");

test("meeting guests get deterministic, unique dining seats for one occurrence", () => {
  const firstBrowser = guests.assignSeats("occurrence-2026-12-06", [], []);
  const secondBrowser = guests.assignSeats("occurrence-2026-12-06", [], []);
  assert.deepEqual(firstBrowser, secondBrowser);
  assert.deepEqual(firstBrowser.map(item => item.actorID), ["dots-comm", "muse-comm", "grok-comm"]);
  assert.equal(new Set(firstBrowser.map(item => item.seatID)).size, 3);
  for (const assignment of firstBrowser) {
    assert.match(assignment.seatID, /^dining(?:-guest|-aisle-north|-aisle-south|-window-north|-window-south)?$/);
  }
});

test("meeting guests avoid occupied seats and preserve unaffected assignments", () => {
  const initial = guests.assignSeats("occurrence-42", [], []);
  assert.equal(initial.length, 3);
  const blocked = initial[1];
  const updated = guests.assignSeats("occurrence-42", [blocked.seatID], initial);
  assert.equal(updated.some(item => item.seatID === blocked.seatID), false);
  assert.equal(updated.some(item => item.actorID === initial[0].actorID && item.seatID === initial[0].seatID), true);
  assert.equal(updated.some(item => item.actorID === initial[2].actorID && item.seatID === initial[2].seatID), true);
  assert.equal(new Set(updated.map(item => item.seatID)).size, updated.length);
  assert.deepEqual(guests.assignSeats("occurrence-42", ["unknown-seat"], initial), initial);
});

test("no active occurrence clears guests and only the three official BOARD actors are used", () => {
  assert.deepEqual(guests.assignSeats("", [], [{ actorID: "dots-comm", seatID: "dining" }]), []);
  assert.deepEqual(guests.guestActorIDs, ["dots-comm", "muse-comm", "grok-comm"]);
  const html = fs.readFileSync(path.join(webRoot, "living", "index.html"), "utf8");
  assert.match(html, /living\/meeting-guests\.js/);
});

test("scene layer creates three avatar sprites and hides them when the occurrence ends", () => {
  const children = [];
  const scene = {
    add(sprite) { sprite.parent = this; children.push(sprite); },
  };
  const loadedURLs = [];
  class TextureLoader {
    load(url) { loadedURLs.push(url); return { url }; }
  }
  class SpriteMaterial {
    constructor(options) { this.options = options; }
  }
  class Sprite {
    constructor(material) {
      this.material = material;
      this.userData = {};
      this.center = { set(x, y) { Object.assign(this, { x, y }); } };
      this.position = { set(x, y, z) { Object.assign(this, { x, y, z }); } };
      this.scale = { set(x, y, z) { Object.assign(this, { x, y, z }); } };
    }
  }
  const seats = new Map([
    ["dining", { x: 1, y: 0.2, z: 1 }], ["dining-guest", { x: 2, y: 0.2, z: 1 }],
    ["dining-aisle-north", { x: 3, y: 0.2, z: 1 }], ["dining-aisle-south", { x: 4, y: 0.2, z: 1 }],
    ["dining-window-north", { x: 5, y: 0.2, z: 1 }], ["dining-window-south", { x: 6, y: 0.2, z: 1 }],
  ]);
  const layer = guests.create({
    THREE: { TextureLoader, SpriteMaterial, Sprite, SRGBColorSpace: "srgb" },
    scene, readSeats: () => seats, assetRoot: "/assets/living/assets/", assetVersion: "v1&v=2",
  });
  layer.setMeetingGuests("occurrence-99", []);
  assert.equal(children.filter(sprite => sprite.visible).length, 3);
  assert.deepEqual(children.map(sprite => sprite.material.options.map.url).sort(), [
    "/assets/living/assets/seated-goro.webp?v=v1%26v%3D2",
    "/assets/living/assets/seated-kit.webp?v=v1%26v%3D2",
    "/assets/living/assets/seated-muse.webp?v=v1%26v%3D2",
  ]);
  assert.deepEqual(loadedURLs, children.map(sprite => sprite.material.options.map.url));
  layer.setMeetingGuests("", []);
  assert.equal(children.filter(sprite => sprite.visible).length, 0);
});
