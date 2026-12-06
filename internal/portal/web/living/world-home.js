(function (global) {
  "use strict";

  var HOUSE_SHA256 = "602a80fee5ce300ecfd3bee8cb4b316f4b3c95a6fda207a14cc95e06aaac840e";
  var SNAPSHOT_FRESHNESS_MS = 5000;
  var RESIDENT_IDS = Object.freeze(["mio", "shiro", "kuro", "midori", "aka", "ao", "kin", "gin"]);
  var ROOM_LABELS = Object.freeze({
    living: "1F リビング",
    dining: "1F ダイニング",
    "stairs-ground": "1F 階段",
    "landing-second": "2F 踊り場",
    "stairs-attic": "2F 階段",
    "landing-attic": "屋根裏 踊り場",
    "hall-second": "2F 廊下",
    "hall-attic": "屋根裏 廊下",
    "upper-room-2-1": "2F 個室 1",
    "upper-room-2-2": "2F 個室 2",
    "upper-room-2-3": "2F 個室 3",
    "upper-room-2-4": "2F 個室 4",
    "upper-room-3-1": "3F 個室 1",
    "upper-room-3-2": "3F 個室 2",
    "upper-room-3-3": "3F 個室 3",
    "attic-window": "屋根裏 窓辺"
  });
  var MIRROR_POSES = Object.freeze({
    "mirror-greeting": "挨拶",
    "mirror-hero": "ヒーロー",
    "mirror-side": "横向き",
    "mirror-focus": "集中",
    "mirror-hands-on-hips": "腰に手",
    "mirror-over-shoulder": "振り返り",
    "mirror-open-arms": "両手を広げる",
    "mirror-bow": "お辞儀",
    "mirror-crossed-arms": "腕を組む",
    "mirror-hand-near-face": "顔に手を添える"
  });

  function finiteVector(value) {
    return Array.isArray(value) && value.length === 3 && value.every(function (part) {
      return typeof part === "number" && Number.isFinite(part);
    });
  }

  function validTimestamp(value) {
    return typeof value === "string" &&
      /^\d{4}-\d{2}-\d{2}[Tt]\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:[Zz]|[+-]\d{2}:\d{2})$/.test(value) &&
      Number.isFinite(Date.parse(value));
  }

  function validateSnapshot(snapshot) {
    if (!snapshot || typeof snapshot !== "object" || Array.isArray(snapshot)) throw new Error("WORLD snapshot is not an object");
    if (String(snapshot.scene_sha256 || "").toLowerCase() !== HOUSE_SHA256) throw new Error("WORLD snapshot HOUSE hash does not match");
    if (!Number.isSafeInteger(snapshot.state_seq) || snapshot.state_seq < 0) throw new Error("WORLD snapshot state_seq is invalid");
    if (!validTimestamp(snapshot.observed_at)) throw new Error("WORLD snapshot observed_at is invalid");
    if (!Array.isArray(snapshot.actors) || snapshot.actors.length > RESIDENT_IDS.length + 1) throw new Error("WORLD snapshot actors are invalid");

    var seen = new Set();
    var actors = snapshot.actors.map(function (actor) {
      if (!actor || typeof actor !== "object" || Array.isArray(actor) ||
          (!RESIDENT_IDS.includes(actor.id) && actor.id !== "lumina") || seen.has(actor.id)) {
        throw new Error("WORLD snapshot actor id is invalid");
      }
      seen.add(actor.id);
      if (typeof actor.room_id !== "string" || !Object.hasOwn(ROOM_LABELS, actor.room_id) || !finiteVector(actor.position)) {
        throw new Error("WORLD snapshot actor location is invalid");
      }
      if (actor.move_points !== undefined && (!Array.isArray(actor.move_points) || actor.move_points.length < 2 || actor.move_points.length > 256 || !actor.move_points.every(finiteVector))) {
        throw new Error("WORLD snapshot move_points are invalid");
      }
      if (actor.active_kind !== undefined && !["move", "sleep", "exercise", "mirror_pose", "fashion_show", "reading"].includes(actor.active_kind)) {
        throw new Error("WORLD snapshot active_kind is invalid");
      }
      if (actor.active_pose !== undefined && !Object.hasOwn(MIRROR_POSES, actor.active_pose)) {
        throw new Error("WORLD snapshot active_pose is invalid");
      }
      if (actor.activity_started_at !== undefined && !validTimestamp(actor.activity_started_at)) throw new Error("WORLD snapshot activity_started_at is invalid");
      if (actor.activity_due_at !== undefined && !validTimestamp(actor.activity_due_at)) throw new Error("WORLD snapshot activity_due_at is invalid");
      if (actor.target_room_id !== undefined && typeof actor.target_room_id !== "string") throw new Error("WORLD snapshot target_room_id is invalid");
      if (actor.target_slot_id !== undefined && (typeof actor.target_slot_id !== "string" || actor.target_slot_id.length === 0)) throw new Error("WORLD snapshot target_slot_id is invalid");
      if (actor.mirror_pose_completions !== undefined && (!Number.isSafeInteger(actor.mirror_pose_completions) || actor.mirror_pose_completions < 0)) {
        throw new Error("WORLD snapshot mirror_pose_completions is invalid");
      }
      var accepted = { id: actor.id, room_id: actor.room_id, position: actor.position.slice() };
      if (global.RenCrowCurrentActivity?.isValid(actor.current_activity, actor.id)) {
        accepted.current_activity = {
          kind: actor.current_activity.kind,
          label: actor.current_activity.label,
          phase: actor.current_activity.phase,
          revision: actor.current_activity.revision
        };
      }
      if (actor.id === "lumina") {
        if (!validTimestamp(actor.visit_until)) throw new Error("WORLD visitor expiration is invalid");
        accepted.visit_until = actor.visit_until;
      }
      var validSeat = isMeetingPlace(actor) || actor.seat_id === "desk-" + actor.id && actor.room_id === "living" ||
        Object.hasOwn(restSeats, actor.seat_id) && restSeats[actor.seat_id].room === actor.room_id;
      if (validSeat && !actor.active_kind) {
        accepted.seat_id = actor.seat_id;
        if (["type", "notes", "review", "talk"].includes(actor.seat_action) ||
            (actor.seat_action === "read" && Object.hasOwn(readingSeats, actor.seat_id)) ||
            (actor.seat_action === "relax" && (actor.id === "lumina" || Object.hasOwn(restSeats, actor.seat_id)))) accepted.seat_action = actor.seat_action;
      }
      ["active_kind", "active_pose", "activity_started_at", "activity_due_at", "target_room_id", "target_slot_id", "mirror_pose_completions"].forEach(function (key) {
        if (actor[key] !== undefined) accepted[key] = actor[key];
      });
      if (actor.move_points !== undefined) accepted.move_points = actor.move_points.map(function (point) { return point.slice(); });
      return accepted;
    });
    return {
      scene_sha256: HOUSE_SHA256,
      state_seq: snapshot.state_seq,
      observed_at: snapshot.observed_at,
      actors: actors
    };
  }

  function pathMetrics(points) {
    var lengths = [0];
    var total = 0;
    for (var index = 1; index < points.length; index += 1) {
      var a = points[index - 1];
      var b = points[index];
      total += Math.hypot(b[0] - a[0], b[1] - a[1], b[2] - a[2]);
      lengths.push(total);
    }
    return { lengths: lengths, total: total };
  }

  function samplePolyline(points, metrics, fraction) {
    if (!points || points.length < 2 || metrics.total <= 0) {
      var fixed = (points && points.length ? points[points.length - 1] : [0, 0, 0]).slice();
      return { position: fixed, tangent: [0, 0, 0], distance: 0, segmentIndex: 0 };
    }
    var distance = Math.max(0, Math.min(1, fraction)) * metrics.total;
    var segment = points.length - 2;
    for (var index = 0; index < points.length - 1; index += 1) {
      if (distance <= metrics.lengths[index + 1]) {
        segment = index;
        break;
      }
    }
    var start = points[segment];
    var end = points[segment + 1];
    var segmentLength = metrics.lengths[segment + 1] - metrics.lengths[segment];
    var segmentProgress = segmentLength <= 0 ? 1 : (distance - metrics.lengths[segment]) / segmentLength;
    var tangent = segmentLength <= 0 ? [0, 0, 0] : [
      (end[0] - start[0]) / segmentLength,
      (end[1] - start[1]) / segmentLength,
      (end[2] - start[2]) / segmentLength
    ];
    return {
      position: start.map(function (part, axis) { return part + (end[axis] - part) * segmentProgress; }),
      tangent: tangent,
      distance: distance,
      segmentIndex: segment
    };
  }

  // Display anchors from WORLD examples/house-105/home-layout.json for this scene hash.
  var beds = {
    mio: { room_id: "upper-room-2-1", position: [-10.65, 4.41, -1] },
    shiro: { room_id: "upper-room-2-2", position: [-4.7, 4.41, -1] },
    kuro: { room_id: "upper-room-2-3", position: [1.55, 4.41, -1] },
    midori: { room_id: "upper-room-2-4", position: [10.5, 4.41, -0.4] },
    aka: { room_id: "upper-room-3-1", position: [-9, 8.12, -1.05] },
    ao: { room_id: "upper-room-3-2", position: [-2.95, 7.71, -0.09] },
    kin: { room_id: "upper-room-3-3", position: [2.78, 7.675, -0.05] },
    gin: { room_id: "attic-window", position: [7.56, 7.71, -1.54] }
  };

  // Shared seating anchors from the same WORLD layout as the beds.
  var readingSeats = {
    "sofa": { room: "living", position: [3.05, 0.21, 0.09] },
    "sofa-guest": { room: "living", position: [4.67, 0.21, 0.09] },
    "dining": { room: "dining", position: [10.1, 0.21, 0.85] },
    "dining-guest": { room: "dining", position: [7.98, 0.21, 0.85] },
    "dining-aisle-north": { room: "dining", position: [7.98, 0.21, 2.15] },
    "dining-aisle-south": { room: "dining", position: [7.98, 0.21, -0.48] },
    "dining-window-north": { room: "dining", position: [10.1, 0.21, 2.15] },
    "dining-window-south": { room: "dining", position: [10.1, 0.21, -0.48] },
  };

  // Floor anchors match the five seat surfaces in the verified HOUSE model.
  var meetingSeats = {
    "meeting-sofa-left": [1.43, 0.21, 0.09], "meeting-sofa-center": [3.05, 0.21, 0.09],
    "meeting-sofa-right": [4.67, 0.21, 0.09], "meeting-chaise": [5.4, 0.21, 1.06],
    "meeting-stool": [0.85, 0.21, 1.84]
  };
  var restSeats = { ...readingSeats,
    "sofa-left": { room: "living", position: meetingSeats["meeting-sofa-left"] },
    "sofa-chaise": { room: "living", position: meetingSeats["meeting-chaise"] },
    "sofa-stool": { room: "living", position: meetingSeats["meeting-stool"] }
  };
  var meetingCoders = new Set(["aka", "ao", "kin", "gin"]);

  function isMeetingPlace(actor) {
    if (!actor || actor.room_id !== "living" || actor.active_kind) return false;
    if (RESIDENT_IDS.includes(actor.id) && actor.seat_id === "meeting-" + actor.id) return true;
    if (meetingCoders.has(actor.id)) return /^meeting-front-[1-4]$/.test(actor.seat_id);
    return (RESIDENT_IDS.includes(actor.id) || actor.id === "lumina") && Object.hasOwn(meetingSeats, actor.seat_id);
  }

  function isMeetingArrival(actor) {
    return Boolean(actor && actor.active_kind === "move" && actor.target_room_id === "living" &&
      isMeetingPlace({ id: actor.id, room_id: actor.target_room_id, seat_id: actor.target_slot_id }));
  }

  function isMeetingPresence(actor) {
    return isMeetingPlace(actor) || isMeetingArrival(actor);
  }

  function meetingPresenceActors(snapshot) {
    if (!snapshot || !Array.isArray(snapshot.actors)) return [];
    return snapshot.actors.filter(isMeetingPresence);
  }

  function seatReaders(actors) {
    var occupied = new Set(actors.map(actor => {
      if (actor.seat_id === "meeting-sofa-center") return "sofa";
      if (actor.seat_id === "meeting-sofa-right") return "sofa-guest";
      return actor.seat_id;
    }));
    var seats = Object.keys(readingSeats);
    return actors.map(function (actor, index) {
      var activity = actor.current_activity;
      if (isMeetingPresence(actor) || actor.id === "lumina" || activity?.kind !== "hobby" || activity.phase !== "active" || activity.label !== "読書中") return actor;
      var id = actor.seat_id;
      if (!Object.hasOwn(readingSeats, id)) {
        // A per-resident first choice keeps readers in place as other tasks change.
        id = occupied.has(seats[index]) ? seats.find(seat => !occupied.has(seat)) : seats[index];
      }
      if (!id) return actor;
      occupied.add(id);
      var seat = readingSeats[id];
      return { id: actor.id, room_id: seat.room, position: seat.position.slice(),
        seat_id: id, seat_action: "read", current_activity: activity };
    });
  }

  function residentDisplaySnapshot(snapshot, heartbeat, now, activeMeetingID) {
    var residents = new Map(snapshot?.actors.map(actor => [actor.id, actor]));
    var tasks = new Map(heartbeat.map(task => [task.actor_id, task]));
    var actors = RESIDENT_IDS.map(function (id) {
      var actor = residents.get(id);
      var task = tasks.get(id);
      if (isMeetingPresence(actor)) return actor;
      var activity = task?.current_activity;
      if (actor && activity?.kind === "rest" && (task.state === "running" || task.state === "waiting")) {
        return { ...actor, current_activity: activity,
          ...(actor.seat_id && Object.hasOwn(restSeats, actor.seat_id) && !actor.active_kind ? { seat_action: "relax" } : {}) };
      }
      if (!actor || task?.state !== "running" || !activity ||
          ["evaluating", "sleep"].includes(activity.kind) || activity.phase === "assigned") {
        return { id: id, ...beds[id], active_kind: "sleep" };
      }
      return { ...actor, current_activity: activity };
    });
    var visitor = residents.get("lumina");
    if (visitor && Date.parse(visitor.visit_until) > Date.parse(snapshot.observed_at)) {
      const occupied = new Set(actors.filter(isMeetingPlace).map(actor => actor.seat_id));
      const free = Object.keys(meetingSeats).filter(id => !occupied.has(id));
      if (activeMeetingID && free.length === 1 && !visitor.active_kind && !isMeetingPlace(visitor)) {
        const id = free[0];
        actors.push({ ...visitor, room_id: "living", position: meetingSeats[id].slice(), seat_id: id });
      } else {
        actors.push(visitor);
      }
    }
    return { scene_sha256: HOUSE_SHA256, state_seq: snapshot?.state_seq ?? 0,
      observed_at: snapshot?.observed_at ?? now, actors: seatReaders(actors) };
  }

  // Join measured WORLD paths at their shared waypoints. Keep this graph local
  // to the verified house; no movement request is sent to WORLD.
  function waypointGraph(paths) {
    var graph = new Map();
    function link(a, b) {
      var key = a.join(",");
      if (!graph.has(key)) graph.set(key, new Map());
      graph.get(key).set(b.join(","), b);
    }
    for (var path of paths) {
      for (var i = 1; i < path.length; i++) {
        link(path[i - 1], path[i]);
        link(path[i], path[i - 1]);
      }
    }
    return graph;
  }

  function walkPath(graph, start, destination, segment) {
    var goal = destination.join(",");
    var queue = [start];
    var previous = new Map([[start.join(","), null]]);
    for (var point of queue) {
      var key = point.join(",");
      if (key === goal) {
        var path = [];
        while (point) {
          path.push(point);
          point = previous.get(point.join(","));
        }
        return path.reverse();
      }
      // On a mid-stride change, rejoin the same corridor at either end.
      var neighbors = graph.get(key)?.values() || (point === start ? segment : []);
      for (var next of neighbors) {
        var nextKey = next.join(",");
        if (!previous.has(nextKey)) {
          previous.set(nextKey, point);
          queue.push(next);
        }
      }
    }
    return [];
  }

  function displayStop(actor) {
    return actor && (actor.active_kind === "sleep" || actor.seat_action === "read");
  }

  function createTimeline(paths = global.housePreviewData?.walkPaths || []) {
    var graph = waypointGraph(paths);
    var walks = new Map();
    var current = null;
    var receiptMonotonicMs = 0;
    var actorMetrics = new Map();

    function accept(rawSnapshot, receivedAtMonotonicMs, displayTime = receivedAtMonotonicMs) {
      var snapshot = validateSnapshot(rawSnapshot);
      var receivedAt = Number.isFinite(receivedAtMonotonicMs) ? receivedAtMonotonicMs : 0;
      var nextMetrics = new Map();
      snapshot.actors.forEach(function (actor) {
        var movement = actor.active_kind === "move" && Array.isArray(actor.move_points) &&
          validTimestamp(actor.activity_started_at) && validTimestamp(actor.activity_due_at) &&
          Date.parse(actor.activity_due_at) > Date.parse(actor.activity_started_at);
        if (movement) nextMetrics.set(actor.id, pathMetrics(actor.move_points));
      });
      var nextWalks = new Map();
      snapshot.actors.forEach(function (actor) {
        if (!displayStop(actor) || !graph.size) return;
        var walk = walks.get(actor.id);
        var goal = actor.position.join(",");
        if (walk && walk.goal === goal) {
          if (displayTime < walk.end) nextWalks.set(actor.id, walk);
          return;
        }
        var old = sample(actor.id, displayTime);
        if (!old || (!walk && !displayStop(old.actor)) || old.position.join(",") === goal) return;
        var segment = walk ? walk.points.slice(old.segmentIndex, old.segmentIndex + 2) : [];
        var points = walkPath(graph, old.position, actor.position, segment);
        if (points.length < 2) return;
        var metrics = pathMetrics(points);
        // Use the same walking speed (scene units per second) as the preview.
        var pace = global.housePreviewData?.residents.find(r => r.id === actor.id)?.pace || 1.12;
        nextWalks.set(actor.id, { goal, points, metrics, start: displayTime,
          end: displayTime + 1000 * metrics.total / pace, room: old.actor.room_id });
      });
      walks = nextWalks;
      current = snapshot;
      receiptMonotonicMs = receivedAt;
      actorMetrics = nextMetrics;
      return snapshot;
    }

    function sample(actorId, nowMonotonicMs) {
      if (!current) return null;
      var actor = current.actors.find(function (entry) { return entry.id === actorId; });
      if (!actor) return null;
      var observedAt = Date.parse(current.observed_at);
      var serverNow = observedAt + (Number.isFinite(nowMonotonicMs) ? nowMonotonicMs - receiptMonotonicMs : 0);
      if (actor.visit_until && serverNow >= Date.parse(actor.visit_until)) return null;
      var walk = walks.get(actorId);
      if (walk && nowMonotonicMs < walk.end) {
        var progress = (nowMonotonicMs - walk.start) / (walk.end - walk.start);
        var step = samplePolyline(walk.points, walk.metrics, progress);
        return { ...step, moving: true, serverNow, actor: {
          id: actorId, room_id: walk.room, target_room_id: actor.room_id,
          active_kind: "move", move_points: walk.points, position: step.position
        } };
      }
      var metrics = actorMetrics.get(actorId);
      if (!metrics || !metrics.total) {
        return { position: actor.position.slice(), tangent: [0, 0, 0], distance: 0, segmentIndex: 0, moving: false, serverNow: serverNow, actor: actor };
      }
      var startedAt = Date.parse(actor.activity_started_at);
      var dueAt = Date.parse(actor.activity_due_at);
      var progress = Math.max(0, Math.min(1, (serverNow - startedAt) / (dueAt - startedAt)));
      var sample = samplePolyline(actor.move_points, metrics, progress);
      return Object.assign(sample, { moving: progress < 1, progress: progress, serverNow: serverNow, actor: actor });
    }

    function isFresh(nowMonotonicMs) {
      if (!current || !Number.isFinite(nowMonotonicMs)) return false;
      var age = nowMonotonicMs - receiptMonotonicMs;
      return age >= 0 && age < SNAPSHOT_FRESHNESS_MS;
    }

    return Object.freeze({ accept: accept, sample: sample, isFresh: isFresh, snapshot: function () { return current; } });
  }

  function roomLabel(roomId) {
    return ROOM_LABELS[roomId] || roomId || "場所未取得";
  }

  function describeActor(actor) {
    var room = roomLabel(actor.room_id);
    if (isMeetingPlace(actor)) return "ソファの会議位置 · " + room;
    switch (actor.active_kind) {
      case "move":
        return actor.target_room_id && actor.target_room_id !== actor.room_id ? "移動中 → " + roomLabel(actor.target_room_id) : "移動中 · " + room;
      case "sleep":
        return "睡眠中 · " + room;
      case "exercise":
        return "運動中 · " + room;
      case "mirror_pose":
        return (MIRROR_POSES[actor.active_pose] || "ポーズ中") + " · " + (actor.mirror_pose_completions || 0) + "回 · " + room;
      case "fashion_show":
        return "ファッションショー中 · " + room;
      case "reading":
        return "読書中 · " + room;
      default:
        return "待機 · " + room;
    }
  }

  var api = Object.freeze({
    houseSHA256: HOUSE_SHA256,
    snapshotFreshnessMs: SNAPSHOT_FRESHNESS_MS,
    residentIds: RESIDENT_IDS,
    roomLabels: ROOM_LABELS,
    mirrorPoses: MIRROR_POSES,
    validateSnapshot: validateSnapshot,
    residentDisplaySnapshot: residentDisplaySnapshot,
    createTimeline: createTimeline,
    isMeetingPlace: isMeetingPlace,
    isMeetingArrival: isMeetingArrival,
    meetingPresenceActors: meetingPresenceActors,
    describeActor: describeActor,
    roomLabel: roomLabel
  });
  global.houseWorldHome = api;
  if (typeof module !== "undefined" && module.exports) module.exports = api;
})(typeof window !== "undefined" ? window : globalThis);
