(function () {
  'use strict';
  var presentation = null;
  var session = null;
  var manifest = null;
  var bodyEl = document.getElementById('story-body');
  var choicesEl = document.getElementById('choices');
  var statusEl = document.getElementById('status');
  var subtitleEl = document.getElementById('story-subtitle');
  var imageEl = document.getElementById('story-image');

  // Single playback lane for this page: the lane state, the per-item seen set and the queue live here, and
  // only the decision comes from audio_coordinator.js (decideAudioAdmission / decideAudioStart).
  var lane = {busy: false, seen: new Set(), counts: new Map()};
  var laneQueue = [];

  function setStatus(msg) { statusEl.textContent = msg; }
  function log(event, data) { console.log('[dev-story-player] ' + event + ' ' + JSON.stringify(data)); }
  function assetUrl(assetPath) { return '/api/dev-story-player/' + assetPath; }

  function loadPresentation() {
    return fetch('/api/dev-story-player/presentation.json').then(function (res) {
      if (!res.ok) throw new Error('presentation load failed: ' + res.status);
      return res.json();
    });
  }

  // The package documents split the data: presentation.json carries the bodies and manifest.json carries
  // the structural facts (choice options and the asset refs pinned by sha256). Both are read from the dev
  // data root and merged per scene, so the page renders what the fixed package itself declares.
  function loadManifest() {
    return fetch('/api/dev-story-player/manifest.json').then(function (res) {
      if (!res.ok) throw new Error('manifest load failed: ' + res.status);
      return res.json();
    });
  }

  function applyManifestScene(scene) {
    if (!manifest || !scene) return;
    var m = (manifest.scenes || []).find(function (s) { return s.scene_id === scene.scene_id; });
    if (!m) return;
    var assets = {};
    (manifest.assets || []).forEach(function (a) { assets[a.asset_id] = a; });
    scene.choice = m.choice || null;
    scene.choices = (m.choice && m.choice.options) || [];
    scene.voice_assets = (m.asset_refs || []).map(function (id) { return assets[id] ? assets[id].path : null; })
      .filter(function (p) { return !!p; });
    log('manifest-scene', {scene_id: scene.scene_id, choice_id: m.choice ? m.choice.choice_id : null, voice_assets: scene.voice_assets});
  }

  function loadSession() {
    return fetch('/api/dev-story-player/session').then(function (res) {
      if (!res.ok) return null;
      return res.json();
    }).catch(function () { return null; });
  }


  function findScene(sceneId) {
    if (!presentation || !presentation.scenes) return null;
    return presentation.scenes.find(function (s) { return s.scene_id === sceneId; }) || null;
  }

  function currentScene() {
    if (session && session.current_scene_id) return findScene(session.current_scene_id);
    return presentation && presentation.scenes ? presentation.scenes[0] : null;
  }

  function sceneChoiceId(scene) {
    if (!scene) return null;
    return scene.choice_id || (scene.choice && scene.choice.choice_id) || null;
  }

  function startNext() {
    if (!laneQueue.length) return;
    var decision = window.RenCrowAudioCoordinator.decideAudioStart({laneBusy: lane.busy});
    log('decideAudioStart', {laneBusy: lane.busy, action: decision.action, queue: laneQueue.slice()});
    if (decision.action === 'wait') return;
    lane.busy = true;
    playLaneAudio(laneQueue.shift());
  }

  function admitAudio(assetPath) {
    var alreadySeen = lane.seen.has(assetPath);
    var decision = window.RenCrowAudioCoordinator.decideAudioAdmission({laneBusy: lane.busy, alreadySeen: alreadySeen});
    log('decideAudioAdmission', {item: assetPath, laneBusy: lane.busy, alreadySeen: alreadySeen, action: decision.action});
    if (decision.action === 'duplicate') return;
    lane.seen.add(assetPath);
    lane.counts.set(assetPath, (lane.counts.get(assetPath) || 0) + 1);
    laneQueue.push(assetPath);
    if (decision.action === 'start') startNext();
  }

  function playLaneAudio(item) {
    var audio = new Audio(assetUrl(item));
    audio.addEventListener('playing', function () {
      log('audio-playing', {item: item, playCount: lane.counts.get(item)});
    });
    audio.addEventListener('ended', function () {
      log('audio-ended', {item: item, currentTime: audio.currentTime, playCount: lane.counts.get(item)});
      lane.busy = false;
      startNext();
    });
    log('lane-start', {item: item, playCount: lane.counts.get(item), queued: laneQueue.slice()});
    audio.play().catch(function (err) {
      log('audio-play-error', {item: item, error: err.message});
      lane.busy = false;
      startNext();
    });
  }

  function hashAsset(assetPath) {
    return fetch(assetUrl(assetPath)).then(function (res) {
      if (!res.ok) throw new Error('asset fetch failed: ' + res.status);
      return res.arrayBuffer();
    }).then(function (buf) {
      return window.crypto.subtle.digest('SHA-256', buf);
    }).then(function (digest) {
      var bytes = new Uint8Array(digest);
      var hex = '';
      for (var i = 0; i < bytes.length; i++) hex += ('0' + bytes[i].toString(16)).slice(-2);
      log('asset-sha256', {asset: assetPath, sha256: hex});
      return hex;
    }).catch(function (err) {
      log('asset-sha256-error', {asset: assetPath, error: err.message});
      return null;
    });
  }

  function renderImage(assetPath) {
    if (!assetPath) {
      imageEl.hidden = true;
      return;
    }
    imageEl.src = assetUrl(assetPath);
    imageEl.hidden = false;
    log('render-image', {asset: assetPath, hidden: imageEl.hidden});
  }

  function renderScene(scene) {
    if (!scene) return;
    bodyEl.textContent = scene.body || '';
    subtitleEl.textContent = scene.subtitle || '';
    renderImage(scene.image);
    choicesEl.innerHTML = '';
    if (scene.choices) {
      scene.choices.forEach(function (choice) {
        var btn = document.createElement('button');
      btn.textContent = choice.label || choice.option_id;
      btn.addEventListener('click', function () { choose(choice.option_id, choice.label || choice.option_id); });
      choicesEl.appendChild(btn);
      });
    }
    log('render-scene', {scene_id: scene.scene_id, body: scene.body, subtitle: scene.subtitle, image: scene.image || null});
    (scene.voice_assets || []).forEach(function (assetPath) {
      hashAsset(assetPath).then(function () { admitAudio(assetPath); });
    });
  }

  // 状態計算と保存はownerだけが行う。ブラウザは実際にクリックした選択値（option_id）だけを
  // 既存dev routeへ渡し、ownerが返した状態（session）で描画する（PORTALはポインタのみ・二重永続化しない）。
  function postAction(action, optionId) {
    var body = {action: action};
    if (optionId !== undefined && optionId !== null && optionId !== '') body.option_id = optionId;
    return fetch('/api/dev-story-player/session', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    }).then(function (res) {
      return res.json().catch(function () { return {}; }).then(function (result) {
        log('action-response', {
          action: action,
          http_status: res.status,
          status: result.status || null,
          owner_exit_code: result.owner_exit_code,
          owner_command: result.owner_command || null,
          detail: result.detail || null,
          session: result.session || null
        });
        return result;
      });
    });
  }

  function renderOwnerState(action, result) {
    if (!result || !result.session) {
      setStatus('error: ' + action + ' not applied: owner status ' + (result ? result.status : 'no response'));
      return;
    }
    session = result.session;
    setStatus('owner status: ' + result.status);
    renderScene(currentScene());
  }

  function choose(optionId, label) {
    setStatus('choosing...');
    var scene = currentScene();
    var option = scene ? (scene.choices || []).find(function (c) { return c.option_id === optionId; }) : null;
    if (!scene || !option) {
      setStatus('error: choose failed: no such option on the current scene');
      return Promise.resolve();
    }
    log('choose-clicked', {label: label || null, option_id: option.option_id, from_scene_id: scene.scene_id});
    return postAction('choose', option.option_id).then(function (result) {
      log('choose-accepted', {label: label || null, option_id: option.option_id, from_scene_id: scene.scene_id, owner_status: result.status, session: result.session || null});
      renderOwnerState('choose', result);
    });
  }

  function playVoice(url) {
    var audio = new Audio(url);
    audio.addEventListener('play', function () {
      if (window.RenCrowAudioCoordinator) {
        var decision = window.RenCrowAudioCoordinator.decideAudioStart({ laneBusy: false });
        if (decision.action === 'wait') { audio.pause(); return; }
      }
    });
    audio.play().catch(function (err) { setStatus('voice play error: ' + err.message); });
  }

  function advance() {
    setStatus('advancing...');
    return postAction('advance').then(function (result) { renderOwnerState('advance', result); });
  }

  function resume() {
    setStatus('resuming...');
    return postAction('resume').then(function (result) {
      log('resume-accepted', {owner_status: result.status, session: result.session || null});
      renderOwnerState('resume', result);
    });
  }

  loadPresentation().then(function (p) {
    presentation = p;
    return loadManifest();
  }).then(function (m) {
    manifest = m;
    (presentation.scenes || []).forEach(applyManifestScene);
    return loadSession();
  }).then(function (s) {
    if (s && s.current_scene_id) {
      return resume();
    }
    session = null;
    return renderScene(presentation.scenes ? presentation.scenes[0] : null);
  }).catch(function (err) { setStatus('error: ' + err.message); });

  window.storyPlayerAdvance = advance;
  window.storyPlayerChoose = choose;
})();
