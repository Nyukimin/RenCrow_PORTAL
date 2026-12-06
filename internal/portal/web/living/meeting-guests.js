(function (global) {
  "use strict";

  var SEAT_IDS = Object.freeze([
    "dining", "dining-guest", "dining-aisle-north", "dining-aisle-south",
    "dining-window-north", "dining-window-south"
  ]);
  var GUESTS = Object.freeze([
    Object.freeze({ actorID: "dots-comm", asset: "seated-kit.webp", hip: [.55, .23] }),
    Object.freeze({ actorID: "muse-comm", asset: "seated-muse.webp", hip: [.50, .22] }),
    Object.freeze({ actorID: "grok-comm", asset: "seated-goro.webp", hip: [.53, .175] })
  ]);

  function occurrenceRandom(occurrenceID) {
    var seed = 2166136261;
    for (var index = 0; index < occurrenceID.length; index += 1) {
      seed ^= occurrenceID.charCodeAt(index);
      seed = Math.imul(seed, 16777619);
    }
    if (seed === 0) seed = 0x6d2b79f5;
    return function () {
      seed ^= seed << 13;
      seed ^= seed >>> 17;
      seed ^= seed << 5;
      return (seed >>> 0) / 0x100000000;
    };
  }

  function shuffle(items, random) {
    for (var index = items.length - 1; index > 0; index -= 1) {
      var other = Math.floor(random() * (index + 1));
      var value = items[index];
      items[index] = items[other];
      items[other] = value;
    }
    return items;
  }

  function assignSeats(activeOccurrenceID, occupiedSeatIDs, priorAssignments) {
    if (typeof activeOccurrenceID !== "string" || activeOccurrenceID.trim() === "") return [];
    var occupied = new Set(Array.isArray(occupiedSeatIDs) ? occupiedSeatIDs : []);
    var prior = new Map(Array.isArray(priorAssignments)
      ? priorAssignments.filter(function (item) { return item && typeof item.actorID === "string" && typeof item.seatID === "string"; })
        .map(function (item) { return [item.actorID, item.seatID]; })
      : []);
    var assignments = new Map();
    var usedSeats = new Set();

    GUESTS.forEach(function (guest) {
      var seatID = prior.get(guest.actorID);
      if (SEAT_IDS.includes(seatID) && !occupied.has(seatID) && !usedSeats.has(seatID)) {
        assignments.set(guest.actorID, seatID);
        usedSeats.add(seatID);
      }
    });

    var freeSeats = shuffle(SEAT_IDS.filter(function (seatID) {
      return !occupied.has(seatID) && !usedSeats.has(seatID);
    }), occurrenceRandom(activeOccurrenceID));
    GUESTS.forEach(function (guest) {
      if (assignments.has(guest.actorID) || freeSeats.length === 0) return;
      var seatID = freeSeats.pop();
      assignments.set(guest.actorID, seatID);
      usedSeats.add(seatID);
    });
    return GUESTS.filter(function (guest) { return assignments.has(guest.actorID); })
      .map(function (guest) { return { actorID: guest.actorID, seatID: assignments.get(guest.actorID) }; });
  }

  function create(options) {
    options = options || {};
    var THREE = options.THREE;
    var scene = options.scene;
    var readSeats = options.readSeats;
    var assetRoot = typeof options.assetRoot === "string" ? options.assetRoot : "";
    var assetVersion = typeof options.assetVersion === "string" && options.assetVersion !== "" ? "?v=" + encodeURIComponent(options.assetVersion) : "";
    if (!THREE || !scene || typeof readSeats !== "function" || typeof THREE.TextureLoader !== "function") {
      throw new Error("meeting guest layer requires THREE, scene, and seat reader");
    }

    var textureLoader = new THREE.TextureLoader();
    var textures = new Map();
    var sprites = new Map();
    var activeOccurrenceID = "";
    var assignments = [];

    function textureFor(guest) {
      if (!textures.has(guest.actorID)) {
        var texture = textureLoader.load(assetRoot + guest.asset + assetVersion);
        texture.colorSpace = THREE.SRGBColorSpace;
        textures.set(guest.actorID, texture);
      }
      return textures.get(guest.actorID);
    }

    function spriteFor(guest) {
      if (!sprites.has(guest.actorID)) {
        var sprite = new THREE.Sprite(new THREE.SpriteMaterial({
          map: textureFor(guest), color: 0xffffff, transparent: true, alphaTest: 0.04,
          depthWrite: false, toneMapped: false
        }));
        sprite.name = "meeting-guest-" + guest.actorID;
        sprite.center.set(...guest.hip);
        sprite.renderOrder = 6;
        sprite.visible = false;
        sprites.set(guest.actorID, sprite);
      }
      return sprites.get(guest.actorID);
    }

    function setMeetingGuests(occurrenceID, occupied) {
      var nextID = typeof occurrenceID === "string" ? occurrenceID.trim() : "";
      var nextOccupied = Array.isArray(occupied) ? occupied.filter(function (seatID) {
        return typeof seatID === "string" && SEAT_IDS.includes(seatID);
      }) : [];
      if (!nextID) {
        activeOccurrenceID = "";
        assignments = [];
      } else {
        var previous = nextID === activeOccurrenceID ? assignments : [];
        assignments = assignSeats(nextID, nextOccupied, previous);
        activeOccurrenceID = nextID;
      }

      sprites.forEach(function (sprite) { sprite.visible = false; });
      var seatMap = readSeats();
      assignments.forEach(function (assignment) {
        var guest = GUESTS.find(function (item) { return item.actorID === assignment.actorID; });
        var seat = seatMap && typeof seatMap.get === "function" ? seatMap.get(assignment.seatID) : null;
        if (!guest || !seat) return;
        var sprite = spriteFor(guest);
        sprite.userData.seat = seat;
        sprite.visible = true;
        if (sprite.parent !== scene) scene.add(sprite);
      });
      return assignments.map(function (assignment) { return { actor_id: assignment.actorID, seat_id: assignment.seatID }; });
    }

    function positionSprites(camera) {
      sprites.forEach(function (sprite) {
        if (!sprite.visible) return;
        const image = sprite.material.map.image;
        if (!image?.width || !image.height) return;
        const seat = sprite.userData.seat;
        const height = 1.22;
        sprite.scale.set(height * image.width / image.height, height, 1);
        // Preserve the projected hip contact while clearing the chair rim at the toes.
        sprite.position.setFromMatrixColumn(camera.matrixWorld, 2)
          .multiplyScalar(seat.radius + height * sprite.center.y);
        sprite.position.x += seat.pulledX;
        sprite.position.y += seat.y;
        sprite.position.z += seat.z;
      });
    }

    function snapshot() {
      return assignments.map(({actorID, seatID}) => {
        const sprite = sprites.get(actorID);
        return { actor_id:actorID, seat_id:seatID, visible:Boolean(sprite?.visible && sprite.material.map.image?.width) };
      });
    }

    return Object.freeze({ setMeetingGuests, positionSprites, snapshot, sprites: () => sprites.values() });
  }

  var api = Object.freeze({ assignSeats: assignSeats, create: create, guestActorIDs: GUESTS.map(function (guest) { return guest.actorID; }) });
  global.RenCrowMeetingGuests = api;
  if (typeof module !== "undefined" && module.exports) module.exports = api;
})(typeof window !== "undefined" ? window : globalThis);
