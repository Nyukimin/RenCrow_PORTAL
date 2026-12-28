"use strict";

const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");

const scene = require("../web/living/scene.js");
const sceneSource = fs.readFileSync(path.join(__dirname, "../web/living/scene.js"), "utf8");

const heightsCm = { mio: 158, lumina: 165, midori: 166, shiro: 184, kuro: 187 };

test("applies each SD height ratio once to initial and HOUSE-loaded avatar heights", () => {
  for (const [id, centimeters] of Object.entries(heightsCm)) {
    for (const baseHeight of [1.35, 1.62]) {
      assert.ok(Math.abs(scene.avatarHeightFor(id, baseHeight) - baseHeight * centimeters / 165) < 1e-12, id);
    }
  }
  assert.equal(scene.avatarHeightFor("aka", 1.35), 1.35);
  assert.equal(scene.avatarHeightFor("ao", 1.62), 1.62);
  assert.equal(scene.avatarHeightFor("kin", 1.62), 1.62);
  assert.equal(scene.avatarHeightFor("gin", 1.62), 1.62);
});

test("corrects standing and walking pixels to the target crown-to-sole length", () => {
  const crownToSolePx = { mio: 294.74, midori: 296.80, shiro: 299.43, kuro: 299.32, lumina: 314 };
  for (const [id, sourceLength] of Object.entries(crownToSolePx)) {
    const standingTexture = { userData: { direction: "front" } };
    const standingCorrection = scene.spriteScaleCorrectionFor(id, standingTexture, {});
    assert.ok(Math.abs(sourceLength * standingCorrection - 314) < 1e-10, id + " standing");

    const walkTexture = {};
    const walkingResident = { motionTexture: walkTexture, walkSource: standingTexture };
    const walkingCorrection = scene.spriteScaleCorrectionFor(id, walkTexture, walkingResident);
    assert.ok(Math.abs(sourceLength * walkingCorrection - 314) < 1e-10, id + " walking");
  }
});

test("leaves seated, activity, sleep, and unmeasured sprite scales unchanged", () => {
  const seatedTexture = { userData: {} };
  const seatedResident = { motionTexture: seatedTexture, walkSource: null };
  assert.equal(scene.spriteScaleCorrectionFor("mio", seatedTexture, seatedResident), 1);
  assert.equal(scene.spriteScaleCorrectionFor("mio", { userData: {} }, {}), 1);
  assert.equal(scene.spriteScaleCorrectionFor("mio", {}, {}), 1);
  assert.equal(scene.spriteScaleCorrectionFor("aka", { userData: { direction: "front" } }, {}), 1);
});

test("uses effective height for initial residents, the visitor, loaded sprites, and Lumina preview", () => {
  assert.match(sceneSource, /height: avatarHeightFor\(resident\.id, INITIAL_AVATAR_HEIGHT\)/);
  assert.match(sceneSource, /height:\s*avatarHeightFor\("lumina", INITIAL_AVATAR_HEIGHT\)/);
  assert.match(sceneSource, /resident\.height = avatarHeightFor\(resident\.id, avatarHeight\)/);
  assert.match(sceneSource, /visitor\.height = avatarHeightFor\(visitor\.id, avatarHeight\)/);
  assert.match(sceneSource, /id === visitor\.id \? visitor\.height/);
  assert.match(sceneSource, /var correction = spriteScaleCorrectionFor\(resident\.id, texture, resident\)/);
  assert.match(sceneSource, /resident\.mesh\.scale\.set\(resident\.height \* aspect \* correction, resident\.height \* correction, 1\)/);
  assert.match(sceneSource, /\(contact\[1\] - 1 \+ SPRITE_FOOT_INSET\) \* mesh\.scale\.y/);
});
