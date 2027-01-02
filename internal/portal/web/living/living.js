(() => {
  "use strict";

  const living = document.querySelector(".living");
  const worldHome = window.houseWorldHome;
  const canvas = document.getElementById("scene");
  const jstClock = document.getElementById("jst-clock");
  const jstClockDate = document.getElementById("jst-clock-date");
  const jstClockTime = document.getElementById("jst-clock-time");
  const frame = document.getElementById("scene-frame");
  const houseTab = document.getElementById("house-tab");
  const livingTab = document.getElementById("living-tab");
  const meetingTab = document.getElementById("meeting-tab");
  const meetingView = document.getElementById("meeting-view");
  const meetingStatus = document.getElementById("meeting-status");
  const meetingDetails = document.getElementById("meeting-details");
  const meetingSummary = document.getElementById("meeting-summary");
  const meetingSlots = document.getElementById("meeting-slots");
  const meetingReturn = document.getElementById("meeting-return");
  const meetingConveneForm = document.getElementById("meeting-convene-form");
  const meetingTopicInput = document.getElementById("meeting-topic");
  const meetingConveneSubmit = document.getElementById("meeting-convene-submit");
  const meetingConveneStatus = document.getElementById("meeting-convene-status");
  const boardTab = document.getElementById("board-tab");
  const viewMotionToggle = document.getElementById("view-motion-toggle");
  const viewMotionState = document.getElementById("view-motion-state");
  const livingBoard = document.getElementById("living-board");
  const sceneName = document.getElementById("scene-view-name");
  const sceneContext = document.getElementById("scene-context-label");
  const selectedLabel = document.getElementById("selected-resident");
  const sceneStatus = document.getElementById("scene-load-status");
  const gameStatus = document.getElementById("living-game-status");
  const activeGameDialog = document.getElementById("living-active-game-dialog");
  const activeGameDialogDescription = document.getElementById("living-active-game-description");
  const activeGameOptions = document.getElementById("living-active-game-options");
  const motionToggle = document.getElementById("motion-toggle");
  const motionLabel = document.getElementById("motion-label");
  const markerToggle = document.getElementById("marker-toggle");
  const markerNote = document.getElementById("marker-note");
  const worldHomeToggle = document.getElementById("world-home-toggle");
  const worldHomeIndicator = document.getElementById("world-home-indicator");
  const worldHomeStatus = document.getElementById("world-home-status");
  const worldHomeObservedAt = document.getElementById("world-home-observed-at");
  const worldHomeBoardNote = document.getElementById("world-home-board-note");
  const livingJump = document.getElementById("living-jump");
  const cards = Array.from(document.querySelectorAll("[data-card]"));
  const groups = Array.from(document.querySelectorAll(".resident-group"));
  const filters = Array.from(document.querySelectorAll("[data-filter]"));
  // Keep the ordinary HOUSE free of the director. The existing, explicit motion review URL
  // gets controls inside the actual viewport, not an imitation room or a live-world command.
  if (new URLSearchParams(window.location.search).get("motion")==="preview" && !document.getElementById("motion-preview")) {
    const frame=document.getElementById("scene-frame");
    if(frame){
      const shell=document.createElement("details");shell.id="motion-preview";shell.className="house-director";
      shell.innerHTML='<summary>動作を試す（ローカル表示）</summary><form id="motion-preview-form">'+
        '<label>人物 <select name="character"><option value="mio">Mio</option><option value="lumina">Lumina</option><option value="midori">Midori</option><option value="shiro">Shiro</option><option value="kuro">Kuro</option></select></label>'+
        '<label>場所 <select name="seat"><option value="walk">歩行</option><option value="desk">机</option><option value="sofa">ソファ</option><option value="dining">食卓</option></select></label>'+
        '<label>動作 <select name="activity"></select></label><label>表情 <select name="expression"><option value="">動作に合わせる</option>'+["通常","喜び","笑顔","悲しみ","怒り","驚き","困惑","照れ","集中","眠気"].map((label,i)=>'<option value="'+i+'">'+label+'</option>').join("")+'</select></label><label><input type="checkbox" name="close" checked>近くで見る</label><button type="submit">再生</button>'+
        '<button type="button" id="motion-preview-seek">着席へ</button><button type="button" id="motion-preview-stop">終了</button><p id="motion-preview-status" role="status"></p></form>';
      frame.append(shell);
    }
  }
  const motionPreview = document.getElementById("motion-preview");
  const motionPreviewForm = document.getElementById("motion-preview-form");
  const motionPreviewStatus = document.getElementById("motion-preview-status");
  const names = new Map([
    ["mio", "Mio"], ["shiro", "Shiro"], ["kuro", "Kuro"], ["midori", "Midori"],
    ["aka", "Aka"], ["ao", "Ao"], ["kin", "Kin"], ["gin", "Gin"],
  ]);
  const systemMotionPreference = window.matchMedia?.("(prefers-reduced-motion: reduce)") || null;
  const viewMotionPreferenceKey = "rencrow-living-view-motion-v1";
  const validViews = new Set(["lcp", "workplace"]);
  const motionPreviewEnabled = new URLSearchParams(window.location.search).get("motion") === "preview";
  const worldHomeEnabled = living?.dataset.worldHomeEnabled === "true";
  const houseAssetVerified = living?.dataset.houseAssetVerified === "true" &&
    living?.dataset.houseSha256?.toLowerCase() === worldHome?.houseSHA256;
  const heartbeatActors = new Set(["mio", "shiro", "kuro", "midori", "aka", "ao", "kin", "gin"]);
  const heartbeatStates = new Set(["paused", "waiting", "checking", "running", "stopping"]);
  const heartbeatActivities = new Set(["board", "private", "game", "foreground", "routine", "task"]);
  const heartbeatRoutineAvailability = new Set(["available", "disabled", "unavailable"]);
  const heartbeatOngoingActivities = new Set(["rest", "sleep_window", "waiting", "moving_home", "sofa_reading", "sofa_chat", "dining_tea", "dining_tea_chat"]);
  const heartbeatSeatActivities = new Set(["sofa_reading", "sofa_chat", "dining_tea", "dining_tea_chat"]);
  const heartbeatActivityLabels = {
    board: "BOARD対応中",
    private: "個別タスク中",
    game: "ゲーム中",
    foreground: "会話対応中",
    routine: "日課中",
    task: "作業中",
  };
  const heartbeatStateLabels = {
    paused: "一時停止中",
    waiting: "待機中",
    checking: "確認中",
    running: "実行中",
    stopping: "停止中",
  };
  const heartbeatOngoingActivityLabels = {
    rest: "休憩中",
    sleep_window: "就寝時間",
    waiting: "次の活動を確認中",
    moving_home: "自室に移動中",
    sofa_reading: "ソファで読書中",
    sofa_chat: "ソファで会話中",
    dining_tea: "ダイニングでお茶中",
    dining_tea_chat: "ダイニングでお茶・会話中",
  };
  const worldHomeFetchTimeoutMs = 5000;
  const meetingStatusLabels = {
    scheduled: "開催予定", gathering: "集合中", reporting: "報告中", answering: "相談への回答中",
    finishing: "終了処理中", completed: "完了", partial: "一部未完了", missed: "未開催",
  };
  const meetingAttendanceLabels = { present: "参加", absent: "欠席", unknown: "未確認" };
  const meetingParticipants = new Map([
    ["mio", "Mio"], ["shiro", "Shiro"], ["kuro", "Kuro"], ["midori", "Midori"],
    ["aka", "Aka"], ["ao", "Ao"], ["kin", "Kin"], ["gin", "Gin"],
  ]);

  let activeView = "lcp";
  let selectedResidentId = null;
  let isPaused = false;
  let markerVisible = false;
  let scene = null;
  let worldHomeLive = false;
  let worldHomeLatest = null;
  let worldHomeReceivedAt;
  let worldHomeFresh = false;
  let formationOccurrence = "";
  let formationBookTitle = "";
  let renderedSeatAckTarget = null;
  let renderedSeatAckSignature = "";
  let renderedSeatAckAttempts = 0;
  let renderedSeatAckInFlight = false;
  let renderedSeatAckConfirmed = false;
  let renderedSeatAckTimer = null;
  let renderedSeatAckController = null;
  let renderedSeatAckGeneration = 0;
  let renderedSeatAckEvidence = [];
  let renderedSeatAckEvidenceAt = 0;
  let renderedSeatAckNextAttemptAt = 0;
  let nextFormationCheck = 0;
  let formationRequest = null;
  let worldHomePollTimer = null;
  let worldHomeRequestVersion = 0;
  let heartbeatBubbles = [];
  let heartbeatPollTimer = null;
  let heartbeatController = null;
  let heartbeatInFlight = false;
  let heartbeatGeneration = 0;
  let explicitViewMotion = null;
  let viewMotionEnabled = true;
  let gameActivationSequence = 0;
  let activeGameChoices = [];
  let meetingPollTimer = null;
  let meetingController = null;
  let meetingGeneration = 0;
  let meetingInFlight = false;
  let pendingMeetingConvene = null;
  let meetingConveneInFlight = false;

  function formatJST(date) {
    const formattedDate = new Intl.DateTimeFormat("ja-JP", {
      timeZone: "Asia/Tokyo",
      month: "long",
      day: "numeric",
      weekday: "short",
    }).format(date);
    const parts = new Map(new Intl.DateTimeFormat("ja-JP", {
      timeZone: "Asia/Tokyo",
      hour: "2-digit",
      minute: "2-digit",
      hourCycle: "h23",
    }).formatToParts(date).map((part) => [part.type, part.value]));
    return {
      date: formattedDate,
      time: `${parts.get("hour")}:${parts.get("minute")}`,
    };
  }

  function updateJSTClock() {
    if (!jstClock || !jstClockDate || !jstClockTime) return;
    const now = new Date();
    const formatted = formatJST(now);
    jstClockDate.textContent = formatted.date;
    jstClockTime.textContent = formatted.time;
    jstClock.dateTime = now.toISOString();
    window.setTimeout(updateJSTClock, 60_000 - now.getTime() % 60_000);
  }

  updateJSTClock();

  try {
    const saved = window.localStorage.getItem(viewMotionPreferenceKey);
    if (saved === "on" || saved === "off") explicitViewMotion = saved === "on";
  } catch {}
  viewMotionEnabled = explicitViewMotion ?? !(systemMotionPreference?.matches ?? false);

  function internalView(view) {
    return view === "workplace" ? "living" : "house";
  }

  function portalView(view) {
    return view === "workplace" || view === "living" ? "workplace" : "lcp";
  }

  function callScene(method, ...args) {
    if (scene && typeof scene[method] === "function") {
      try {
        scene[method](...args);
      } catch (error) {
        console.error(`House scene ${method} failed`, error);
        if (sceneStatus) sceneStatus.textContent = "シーン操作を反映できませんでした。";
      }
    }
  }

  function clearHeartbeatBubbles() {
    heartbeatBubbles = [];
    if (worldHomeLive) {
      renderWorldResidents();
      return;
    }
    callScene("setHeartbeatBubbles", heartbeatBubbles);
  }

  function stopLivingHeartbeat() {
    heartbeatGeneration += 1;
    if (heartbeatPollTimer !== null) window.clearTimeout(heartbeatPollTimer);
    heartbeatPollTimer = null;
    const controller = heartbeatController;
    heartbeatController = null;
    heartbeatInFlight = false;
    controller?.abort();
    clearHeartbeatBubbles();
  }

  function heartbeatPollingAllowed() {
    return Boolean(scene) && (worldHomeLive || activeView === "workplace") && document.visibilityState === "visible";
  }

  function presentHeartbeatResponse(payload) {
    const timestampPattern = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})$/;
    if (!payload || typeof payload.observed_at !== "string" || !timestampPattern.test(payload.observed_at) || !Number.isFinite(Date.parse(payload.observed_at)) || !Array.isArray(payload.agents) || payload.agents.length !== 8) {
      throw new TypeError("invalid living heartbeat response");
    }
    const seen = new Set();
    return payload.agents.map((agent) => {
      if (!agent || !heartbeatActors.has(agent.actor_id) || !heartbeatStates.has(agent.state) || seen.has(agent.actor_id)) {
        throw new TypeError("invalid living heartbeat agent");
      }
      if (agent.activity_kind !== undefined && !heartbeatActivities.has(agent.activity_kind)) {
        throw new TypeError("invalid living heartbeat activity");
      }
      if (agent.current_activity !== undefined && !window.RenCrowCurrentActivity?.isValid(agent.current_activity, agent.actor_id)) {
        throw new TypeError("invalid living heartbeat current activity");
      }
      if (agent.game_id !== undefined && typeof agent.game_id !== "string") {
        throw new TypeError("invalid living heartbeat game id");
      }
      const runningRoutine = agent.state === "running" && agent.activity_kind === "routine";
      if (agent.routine_availability !== undefined && (!heartbeatRoutineAvailability.has(agent.routine_availability) || (agent.state !== "waiting" && !runningRoutine))) {
        throw new TypeError("invalid living heartbeat routine availability");
      }
      const waitingRoutineActivity = agent.state === "waiting" && agent.routine_availability === "available";
      const runningRoutineMove = runningRoutine && agent.routine_availability === "available" && agent.ongoing_activity === "moving_home";
      const runningRoutinePassiveActivity = runningRoutine && agent.routine_availability === "available" &&
        ((agent.ongoing_activity === "rest" && agent.current_activity?.kind === "rest") ||
          (agent.ongoing_activity === "sleep_window" && agent.current_activity?.kind === "sleep"));
      const projectedSeatActivity = heartbeatSeatActivities.has(agent.ongoing_activity) &&
        agent.routine_availability === "available" &&
        (agent.state === "waiting" || runningRoutine) &&
        (agent.activity_kind === undefined || agent.activity_kind === "routine");
      const validOngoingActivity = heartbeatSeatActivities.has(agent.ongoing_activity)
        ? projectedSeatActivity
        : waitingRoutineActivity || runningRoutineMove || runningRoutinePassiveActivity;
      if (agent.ongoing_activity !== undefined && (!heartbeatOngoingActivities.has(agent.ongoing_activity) || !validOngoingActivity)) {
        throw new TypeError("invalid living heartbeat ongoing activity");
      }
      if (agent.routine_availability === "available" && agent.ongoing_activity === undefined) {
        throw new TypeError("missing living heartbeat ongoing activity");
      }
      if (agent.title !== undefined && agent.title !== null && typeof agent.title !== "string") {
        throw new TypeError("invalid living heartbeat title");
      }
      seen.add(agent.actor_id);
      const legacyLabel = runningRoutineMove
        ? heartbeatOngoingActivityLabels.moving_home
        : projectedSeatActivity
          ? heartbeatOngoingActivityLabels[agent.ongoing_activity]
        : agent.state === "waiting" && agent.routine_availability === "available"
        ? heartbeatOngoingActivityLabels[agent.ongoing_activity]
        : agent.state === "waiting" && agent.routine_availability === "disabled"
          ? "日課停止中"
          : agent.state === "waiting" && agent.routine_availability === "unavailable"
            ? "日課状態を取得できません"
            : agent.state === "running"
              ? agent.activity_kind === "game"
                ? (agent.game_id === "nethack" ? "Nethackで遊んでる" : "ゲームで遊んでる")
                : (heartbeatActivityLabels[agent.activity_kind] || heartbeatStateLabels.running)
              : heartbeatStateLabels[agent.state];
      const label = agent.current_activity?.label || legacyLabel;
      const titleIsPublic = agent.activity_kind === "private" && (agent.state === "running" || agent.state === "stopping");
      const title = titleIsPublic && typeof agent.title === "string"
        ? agent.title.replace(/[\u0000-\u001f\u007f]/g, " ").trim().slice(0, 120)
        : "";
      const projection = { state: agent.state, actor_id: agent.actor_id, actor_name: names.get(agent.actor_id) || agent.actor_id, label, title };
      if (agent.current_activity !== undefined) projection.current_activity = agent.current_activity;
      if (projectedSeatActivity || runningRoutinePassiveActivity) projection.ongoing_activity = agent.ongoing_activity;
      return projection;
    });
  }

  async function pollLivingHeartbeat(generation) {
    const controller = typeof AbortController === "function" ? new AbortController() : null;
    const timeout = controller && window.setTimeout(() => controller.abort(), worldHomeFetchTimeoutMs);
    heartbeatController = controller;
    heartbeatInFlight = true;
    try {
      if (typeof window.fetch !== "function") throw new TypeError("fetch unavailable");
      const response = await window.fetch("/api/living/heartbeat", {
        method: "GET",
        credentials: "same-origin",
        cache: "no-store",
        headers: { Accept: "application/json" },
        ...(controller ? { signal: controller.signal } : {}),
      });
      if (!response.ok) throw new Error("living heartbeat unavailable");
      const bubbles = presentHeartbeatResponse(await response.json());
      if (generation !== heartbeatGeneration || !heartbeatPollingAllowed()) return;
      heartbeatBubbles = bubbles;
      if (worldHomeLive) renderWorldResidents();
      else callScene("setHeartbeatBubbles", heartbeatBubbles);
    } catch {
      if (generation === heartbeatGeneration) clearHeartbeatBubbles();
    } finally {
      if (timeout != null) window.clearTimeout(timeout);
      if (heartbeatController === controller) {
        heartbeatController = null;
        heartbeatInFlight = false;
      }
      if (generation === heartbeatGeneration && heartbeatPollingAllowed()) {
        heartbeatPollTimer = window.setTimeout(() => {
          heartbeatPollTimer = null;
          syncLivingHeartbeat();
        }, 10_000);
      }
    }
  }

  function syncLivingHeartbeat() {
    if (!heartbeatPollingAllowed()) {
      stopLivingHeartbeat();
      return;
    }
    if (heartbeatInFlight || heartbeatPollTimer !== null) return;
    void pollLivingHeartbeat(heartbeatGeneration);
  }

  function updateBoardLink() {
    if (!boardTab) return;
    const configuredUrl = living?.dataset.boardUrl;
    if (!configuredUrl) {
      boardTab.removeAttribute("href");
      boardTab.setAttribute("aria-disabled", "true");
      boardTab.classList?.add("is-disabled");
      return;
    }

    try {
      const target = new URL(configuredUrl);
      target.searchParams.set("from", "living");
      target.searchParams.set("view", activeView);
      boardTab.href = target.href;
      boardTab.removeAttribute("aria-disabled");
      boardTab.classList?.remove("is-disabled");
    } catch (error) {
      console.error("BOARD URL could not be prepared", error);
      boardTab.removeAttribute("href");
      boardTab.setAttribute("aria-disabled", "true");
      boardTab.classList?.add("is-disabled");
    }
  }

  function setView(view, persist = true) {
    const nextView = portalView(view);
    if (nextView !== activeView) {
      gameActivationSequence += 1;
      if (typeof window.Event === "function") window.dispatchEvent(new window.Event("rencrow-portal-surface-changed"));
    }
    activeView = nextView;
    const isWorkplace = activeView === "workplace";
    houseTab?.setAttribute("aria-pressed", String(!isWorkplace));
    livingTab?.setAttribute("aria-pressed", String(isWorkplace));
    if (livingBoard) livingBoard.hidden = !isWorkplace;
    if (motionPreview) motionPreview.hidden = !(isWorkplace || motionPreviewEnabled) || !window.houseSDMotion;
    if (frame) frame.dataset.view = isWorkplace ? "living" : "house";
    if (sceneName) sceneName.textContent = isWorkplace ? "LIVING / 1階" : "HOUSE / 全景";
    if (sceneContext) sceneContext.textContent = isWorkplace ? "1階を眺める" : "家の全景を眺める";
    if (livingJump) {
      livingJump.innerHTML = isWorkplace
        ? '<span>全景を見る</span><span aria-hidden="true">↗</span>'
        : '<span>1階を見る</span><span aria-hidden="true">↗</span>';
      livingJump.setAttribute("aria-label", isWorkplace ? "HOUSE 全景へ切り替える" : "LIVING 1階へ切り替える");
    }
    callScene("setView", internalView(activeView));
    syncLivingHeartbeat();
    if (persist) saveSelection();
    else updateBoardLink();
  }

  function selectResident(id) {
    const candidate = id ? cards.find((card) => card.dataset.card === id && card.dataset.selectable === "true") : null;
    const hasSelectableResidents = cards.some((card) => heartbeatActors.has(card.dataset.card) && card.dataset.selectable === "true");
    selectedResidentId = id && heartbeatActors.has(id) && (!hasSelectableResidents || candidate) ? id : null;
    cards.forEach((card) => {
      if (card.dataset.selectable !== "true") return;
      card.setAttribute("aria-pressed", String(card.dataset.card === selectedResidentId));
    });
    if (selectedLabel) {
      selectedLabel.hidden = !selectedResidentId;
      selectedLabel.textContent = selectedResidentId ? names.get(selectedResidentId) : "";
    }
    callScene("selectResident", selectedResidentId);
    const character = motionPreviewForm?.elements.namedItem("character");
    if (character && id && Array.from(character.options).some(option => option.value === id)) {
      character.value = id;
      if (!motionPreview.hidden) motionPreview.open = true;
    }
  }

  function activeGamesForResident(payload, actorID) {
    if (!payload || payload.ok !== true || payload.source !== "local_observer" || !Array.isArray(payload.active_agent_sessions)) {
      throw new TypeError("active game registry unavailable");
    }
    if (!payload.active_agent_sessions.every((session) =>
      session && typeof session.game_id === "string" && session.game_id.trim() &&
      typeof session.session_id === "string" && session.session_id.trim() &&
      Array.isArray(session.personas) && session.personas.length > 0 &&
      session.personas.every((persona) => typeof persona === "string" && heartbeatActors.has(persona)) &&
      new Set(session.personas).size === session.personas.length &&
      (session.status === "launching" || session.status === "running")
    )) throw new TypeError("active game registry is malformed");
    return payload.active_agent_sessions.filter((session) => session.personas.includes(actorID));
  }

  function showGameStatus(message, isError = false) {
    if (!gameStatus) return;
    gameStatus.textContent = message;
    gameStatus.hidden = !message;
    gameStatus.dataset.error = String(Boolean(isError));
  }

  function gamesURL(session, actorID) {
    const url = new URL("/games", window.location.origin);
    url.searchParams.set("session", session.session_id);
    url.searchParams.set("game", session.game_id);
    url.searchParams.set("persona", actorID);
    return url.href;
  }

  function navigateToActiveGame(session, actorID) {
    window.location.assign(gamesURL(session, actorID));
  }

  function showActiveGameChoices(actorID, sessions) {
    activeGameChoices = sessions.slice();
    if (!activeGameDialog || !activeGameOptions || typeof activeGameDialog.showModal !== "function") {
      showGameStatus("複数のゲームが進行中です。ゲーム画面からsessionを選択してください。", true);
      return;
    }
    activeGameOptions.replaceChildren();
    if (activeGameDialogDescription) activeGameDialogDescription.textContent = `${names.get(actorID) || actorID}が参加中のゲームを選んでください。`;
    activeGameChoices.forEach((session) => {
      const button = document.createElement("button");
      button.type = "button";
      button.textContent = `${session.game_id} · ${session.session_id} · ${session.status}`;
      button.addEventListener("click", () => {
        if (!activeGameChoices.includes(session)) return;
        activeGameDialog.close();
        navigateToActiveGame(session, actorID);
      });
      activeGameOptions.append(button);
    });
    if (!activeGameDialog.open) activeGameDialog.showModal();
  }

  async function activateResident(id, toggleSelection = false) {
    if (!heartbeatActors.has(id)) return;
    selectResident(toggleSelection && selectedResidentId === id ? null : id);
    showGameStatus("");
    if (activeGameDialog?.open) activeGameDialog.close();
    const sequence = ++gameActivationSequence;
    if (activeView !== "workplace") return;
    try {
      const response = await window.fetch("/viewer/games/observer-api/games/sessions?limit=30", {
        method: "GET",
        credentials: "same-origin",
        cache: "no-store",
        headers: { Accept: "application/json" },
      });
      if (!response.ok) throw new Error("active game registry unavailable");
      const sessions = activeGamesForResident(await response.json(), id);
      if (sequence !== gameActivationSequence || activeView !== "workplace") return;
      if (sessions.length === 1) {
        navigateToActiveGame(sessions[0], id);
      } else if (sessions.length > 1) {
        showActiveGameChoices(id, sessions);
      } else {
        showGameStatus(`${names.get(id) || id}の進行中のゲームはありません。`);
      }
    } catch {
      if (sequence === gameActivationSequence) showGameStatus("進行中のゲームを確認できませんでした。もう一度お試しください。", true);
    }
  }

  function setPaused(paused) {
    isPaused = Boolean(paused);
    motionToggle?.setAttribute("aria-pressed", String(isPaused));
    motionToggle?.setAttribute("aria-label", isPaused ? "住人の動きを再開" : "住人の動きを一時停止");
    if (motionLabel) motionLabel.textContent = isPaused ? "動きを再開" : "動きを止める";
    callScene("setPaused", isPaused);
  }

  function setViewMotion(enabled, remember = false) {
    viewMotionEnabled = Boolean(enabled);
    if (remember) {
      explicitViewMotion = viewMotionEnabled;
      try {
        window.localStorage.setItem(viewMotionPreferenceKey, viewMotionEnabled ? "on" : "off");
      } catch {}
    }
    viewMotionToggle?.setAttribute("aria-pressed", String(viewMotionEnabled));
    if (viewMotionState) viewMotionState.textContent = viewMotionEnabled ? "ON" : "OFF";
    callScene("setCameraMotionEnabled", viewMotionEnabled);
  }

  function setMarker(visible) {
    markerVisible = Boolean(visible);
    markerToggle?.setAttribute("aria-pressed", String(markerVisible));
    markerToggle?.setAttribute("aria-label", markerVisible ? "8人の作業位置を非表示" : "8人の作業位置を表示");
    if (markerNote) markerNote.hidden = !markerVisible;
    callScene("setMarker", markerVisible);
  }

  function setWorldHomeStatus(message, unavailable = false) {
    if (worldHomeIndicator) worldHomeIndicator.textContent = worldHomeLive ? "WORLD 実データ" : "外観プレビュー";
    if (worldHomeStatus) worldHomeStatus.textContent = message;
    if (worldHomeStatus) worldHomeStatus.dataset.state = unavailable ? "unavailable" : worldHomeLive ? "live" : "preview";
    if (worldHomeBoardNote) {
      const lines = worldHomeLive
        ? ["所在地と活動はCOREの受信snapshotに基づきます。", "受信できない間は最終表示を保持します。"]
        : ["活動・作業・所在地・来訪情報は未取得です。", "外観プレビューは実際の状態を示しません。"];
      worldHomeBoardNote.replaceChildren(document.createTextNode(lines[0]), document.createElement("br"), document.createTextNode(lines[1]));
    }
  }

  async function refreshFormation(version) {
    if (formationRequest || performance.now() < nextFormationCheck) return;
    const controller = new AbortController();
    formationRequest = controller;
    const timer = window.setTimeout(() => controller.abort(), worldHomeFetchTimeoutMs);
    nextFormationCheck = performance.now() + 5000;
    let occurrenceID = "";
    let bookTitle = "";
    let seatAckTarget = null;
    try {
      const response = await fetch("/api/living/meeting", {
        credentials: "same-origin", cache: "no-store", signal: controller.signal
      });
      if (response.ok) {
        const { latest_occurrence: occurrence } = await response.json();
        seatAckTarget = bookMeetingSeatAcknowledgementTarget(occurrence);
        if (["gathering", "reporting", "answering", "finishing"].includes(occurrence?.status) &&
            typeof occurrence.occurrence_id === "string") {
          occurrenceID = occurrence.occurrence_id;
          if (typeof occurrence.book_title === "string" && occurrence.book_title.trim() === occurrence.book_title &&
              Array.from(occurrence.book_title).length > 0 && Array.from(occurrence.book_title).length <= 300) {
            bookTitle = occurrence.book_title;
          }
        }
      }
    } catch {
      // A failed read cannot establish that a meeting is in progress.
    } finally {
      window.clearTimeout(timer);
      if (formationRequest === controller) formationRequest = null;
    }
    if (worldHomeLive && version === worldHomeRequestVersion) {
      const seatAckTargetChanged = updateRenderedSeatAckTarget(seatAckTarget);
      if (occurrenceID === formationOccurrence && bookTitle === formationBookTitle && !seatAckTargetChanged) return;
      formationOccurrence = occurrenceID;
      formationBookTitle = bookTitle;
      renderWorldResidents();
    }
  }

  function bookMeetingSeatAcknowledgementTarget(occurrence) {
    if (!occurrence || occurrence.status !== "gathering" || typeof occurrence.occurrence_id !== "string" || !occurrence.occurrence_id ||
        typeof occurrence.book_title !== "string" || !occurrence.book_title.trim() || occurrence.living_seated_acknowledged !== false ||
        !Array.isArray(occurrence.participant_ids) || occurrence.participant_ids.length !== 4 ||
        !Array.isArray(occurrence.world_seat_assignments) || occurrence.world_seat_assignments.length !== 4) return null;
    const allowedActors = new Set(["mio", "shiro", "kuro", "midori"]);
    const allowedSeats = new Set(["meeting-sofa-left", "meeting-sofa-center", "meeting-sofa-right", "meeting-chaise", "meeting-stool"]);
    const participants = new Set(occurrence.participant_ids);
    if (participants.size !== 4 || [...participants].some(actorID => !allowedActors.has(actorID))) return null;
    const seats = Object.create(null);
    const occupied = new Set();
    for (const assignment of occurrence.world_seat_assignments) {
      if (!assignment || !participants.has(assignment.actor_id) || !allowedSeats.has(assignment.slot_id) ||
          Object.hasOwn(seats, assignment.actor_id) || occupied.has(assignment.slot_id)) return null;
      seats[assignment.actor_id] = assignment.slot_id;
      occupied.add(assignment.slot_id);
    }
    return Object.keys(seats).length === participants.size
      ? { occurrence_id: occurrence.occurrence_id, seats }
      : null;
  }

  function updateRenderedSeatAckTarget(target) {
    const entries = target ? Object.entries(target.seats).sort(([a], [b]) => a.localeCompare(b)) : [];
    const signature = target ? JSON.stringify([target.occurrence_id, entries]) : "";
    if (signature === renderedSeatAckSignature) return false;
    renderedSeatAckSignature = signature;
    renderedSeatAckTarget = target;
    renderedSeatAckAttempts = 0;
    renderedSeatAckInFlight = false;
    renderedSeatAckConfirmed = false;
    renderedSeatAckEvidence = [];
    renderedSeatAckEvidenceAt = 0;
    renderedSeatAckNextAttemptAt = 0;
    renderedSeatAckGeneration += 1;
    if (renderedSeatAckTimer !== null) window.clearTimeout(renderedSeatAckTimer);
    renderedSeatAckTimer = null;
    renderedSeatAckController?.abort();
    renderedSeatAckController = null;
    scene?.setRenderedLivingSeatObserver?.(target ? confirmRenderedLivingSeats : null, target ? Object.keys(target.seats) : []);
    return true;
  }

  function renderedSeatReportsMatchTarget(reports, target) {
    if (!Array.isArray(reports) || !target) return false;
    const seenActors = new Set();
    const seenSeats = new Set();
    for (const report of reports) {
      if (!report || !Object.hasOwn(target.seats, report.actor_id)) continue;
      if (report.sprite_visible !== true || report.bubble_visible !== true || report.bubble_label !== "会議中" ||
          typeof report.slot_id !== "string" || seenActors.has(report.actor_id) || seenSeats.has(report.slot_id) ||
          target.seats[report.actor_id] !== report.slot_id) return false;
      seenActors.add(report.actor_id);
      seenSeats.add(report.slot_id);
    }
    return seenActors.size === 4 && Object.keys(target.seats).every(actorID => seenActors.has(actorID));
  }

  function confirmRenderedLivingSeats(reports) {
    renderedSeatAckEvidence = Array.isArray(reports) ? reports : [];
    renderedSeatAckEvidenceAt = performance.now();
    if (!renderedSeatAckTarget || renderedSeatAckConfirmed || renderedSeatAckInFlight || renderedSeatAckTimer !== null ||
        performance.now() < renderedSeatAckNextAttemptAt ||
        !worldHomeLive || activeView !== "workplace" || document.visibilityState !== "visible" ||
        !renderedSeatReportsMatchTarget(renderedSeatAckEvidence, renderedSeatAckTarget)) return;
    void postRenderedLivingSeatAcknowledgement(renderedSeatAckGeneration);
  }

  async function postRenderedLivingSeatAcknowledgement(generation) {
    if (generation !== renderedSeatAckGeneration || !renderedSeatAckTarget || renderedSeatAckConfirmed ||
        performance.now() < renderedSeatAckNextAttemptAt ||
        !worldHomeLive || activeView !== "workplace" || document.visibilityState !== "visible" ||
        performance.now() - renderedSeatAckEvidenceAt > 1000 ||
        !renderedSeatReportsMatchTarget(renderedSeatAckEvidence, renderedSeatAckTarget)) return;
    const target = renderedSeatAckTarget;
    const controller = new AbortController();
    renderedSeatAckController = controller;
    renderedSeatAckAttempts = Math.min(renderedSeatAckAttempts + 1, 7);
    renderedSeatAckInFlight = true;
    const timer = window.setTimeout(() => controller.abort(), worldHomeFetchTimeoutMs);
    let retryable = false;
    try {
      const response = await fetch("/api/living/meeting", {
        method: "POST", credentials: "same-origin", cache: "no-store", signal: controller.signal,
        headers: { "Content-Type": "application/json", Accept: "application/json" },
        body: JSON.stringify({ action: "confirm_living_seated", occurrence_id: target.occurrence_id, seats: target.seats }),
      });
      if (response.status === 202) {
        const result = await response.json();
        if (result?.occurrence_id === target.occurrence_id && result.acknowledged === true && generation === renderedSeatAckGeneration) {
          renderedSeatAckConfirmed = true;
          scene?.setRenderedLivingSeatObserver?.(null, []);
        } else {
          retryable = true;
        }
      } else {
        retryable = true;
      }
    } catch {
      retryable = true;
    } finally {
      window.clearTimeout(timer);
      if (renderedSeatAckController === controller) renderedSeatAckController = null;
      if (generation === renderedSeatAckGeneration) renderedSeatAckInFlight = false;
    }
    if (retryable && generation === renderedSeatAckGeneration && renderedSeatAckTarget &&
        worldHomeLive && activeView === "workplace" && document.visibilityState === "visible") {
      const delay = Math.min(500 * (2 ** (renderedSeatAckAttempts - 1)), 30000);
      renderedSeatAckNextAttemptAt = performance.now() + delay;
      renderedSeatAckTimer = window.setTimeout(() => {
        renderedSeatAckTimer = null;
      }, delay);
    }
  }

  function renderWorldResidents() {
    if (!scene?.worldHomeReady?.()) return;
    const accepted = worldHome.residentDisplaySnapshot(worldHomeLatest, heartbeatBubbles, new Date().toISOString(), formationOccurrence);
    if (!scene.setWorldHomeSnapshot(accepted, worldHomeReceivedAt)) throw new Error("HOUSE resident display unavailable");
    if (!worldHomeFresh) scene.setWorldHomeSnapshotFresh(false);
    callScene("setMeetingGuests", worldHomeFresh ? formationOccurrence : "", accepted.actors.map(actor => actor.seat_id).filter(Boolean));
    const meetingBubbles = worldHeartbeatBubbleItems(accepted);
    const actors = new Map(accepted.actors.map((actor) => [actor.id, actor]));
    callScene("setHeartbeatBubbles", meetingBubbles.map(bubble => {
      const actor = actors.get(bubble.actor_id);
      const source = heartbeatBubbles.find(item => item.actor_id === bubble.actor_id);
      if (!formationOccurrence || !worldHome.isMeetingPlace(actor)) return bubble;
      return meetingBubbleWithWorkTitle(bubble, source, formationBookTitle);
    }));
    cards.forEach((card) => {
      const status = card.querySelector(".resident-status");
      const actor = actors.get(card.dataset.card);
      if (status) status.textContent = actor ? worldHome.describeActor(actor) : "WORLD 状態未取得";
    });
  }

  function meetingBubbleWithWorkTitle(bubble, source, bookTitle) {
    if (bookTitle || source?.current_activity?.kind !== "work" || source.current_activity.label === heartbeatActivityLabels.task) return bubble;
    return { ...bubble, title: source.current_activity.label };
  }

  function worldHeartbeatBubbleItems(accepted) {
    const awake = new Set(accepted.actors.filter(actor => actor.current_activity).map(actor => actor.id));
    const actors = new Map(accepted.actors.map((actor) => [actor.id, actor]));
    const meetingActors = new Map(worldHome.meetingPresenceActors(accepted).map(actor => [actor.id, actor]));
    const bubbles = heartbeatBubbles.filter(bubble => awake.has(bubble.actor_id)).map(bubble => {
      const actor = actors.get(bubble.actor_id);
      if (!meetingActors.has(actor.id)) return bubble;
      return { actor_id: actor.id, actor_name: bubble.actor_name, label: "会議中" };
    });
    const bubbleActors = new Set(bubbles.map(bubble => bubble.actor_id));
    meetingActors.forEach((actor) => {
      if (!bubbleActors.has(actor.id)) bubbles.push({
        actor_id: actor.id, actor_name: names.get(actor.id) || actor.id, label: "会議中",
      });
    });
    return bubbles;
  }

  function showWorldHomeSnapshot(snapshot) {
    const accepted = worldHome.validateSnapshot(snapshot);
    worldHomeLatest = accepted;
    void refreshFormation(worldHomeRequestVersion);
    worldHomeReceivedAt = performance.now();
    worldHomeFresh = true;
    renderWorldResidents();
    if (worldHomeObservedAt) {
      worldHomeObservedAt.textContent = `観測 ${new Date(accepted.observed_at).toLocaleString()}`;
      worldHomeObservedAt.hidden = false;
    }
    setWorldHomeStatus(`受信済み · seq ${accepted.state_seq}`);
  }

  function scheduleWorldHomePoll(version) {
    if (!worldHomeLive || version !== worldHomeRequestVersion) return;
    worldHomePollTimer = window.setTimeout(() => pollWorldHome(version), 1500);
  }

  async function pollWorldHome(version) {
    if (!worldHomeLive || version !== worldHomeRequestVersion) return;
    if (!houseAssetVerified) {
      setWorldHomeStatus("HOUSE asset hash未確認 · WORLD表示不可", true);
      return;
    }
    if (!scene?.worldHomeReady?.()) {
      setWorldHomeStatus("HOUSE読み込み待ち");
      scheduleWorldHomePoll(version);
      return;
    }
    if (!worldHomeLatest) renderWorldResidents();
    let timeoutTimer = null;
    const controller = typeof AbortController === "function" ? new AbortController() : null;
    try {
      const snapshotPromise = fetch("/api/living/world", {
        method: "GET",
        credentials: "same-origin",
        cache: "no-store",
        headers: { Accept: "application/json" },
        ...(controller ? { signal: controller.signal } : {}),
      }).then((response) => {
        if (!response.ok) throw new Error(`WORLD snapshot unavailable (${response.status})`);
        return response.json();
      });
      const timeoutPromise = new Promise((_resolve, reject) => {
        timeoutTimer = window.setTimeout(() => {
          controller?.abort();
          reject(new Error("WORLD snapshot timed out"));
        }, worldHomeFetchTimeoutMs);
      });
      const snapshot = await Promise.race([snapshotPromise, timeoutPromise]);
      if (!worldHomeLive || version !== worldHomeRequestVersion) return;
      showWorldHomeSnapshot(snapshot);
    } catch (error) {
      if (!worldHomeLive || version !== worldHomeRequestVersion) return;
      console.warn("WORLD HOUSE snapshot unavailable", error);
      worldHomeFresh = false;
      callScene("setWorldHomeSnapshotFresh", false);
      callScene("setMeetingGuests", "", []);
      if (worldHomeLatest && typeof worldHome !== "undefined" && typeof worldHeartbeatBubbleItems === "function") {
        const accepted = worldHome.residentDisplaySnapshot(worldHomeLatest, heartbeatBubbles, new Date().toISOString());
        callScene("setHeartbeatBubbles", worldHeartbeatBubbleItems(accepted));
      }
      setWorldHomeStatus(worldHomeLatest ? "接続不可 · 最終受信状態を保持" : "接続不可 · 自室で待機", true);
      if (!worldHomeLatest) {
        cards.forEach((card) => {
          const status = card.querySelector(".resident-status");
          if (status) status.textContent = "WORLD 状態未取得";
        });
      }
    } finally {
      if (timeoutTimer !== null) window.clearTimeout(timeoutTimer);
      scheduleWorldHomePoll(version);
    }
  }

  function setWorldHomeLive(enabled) {
    if (enabled && !worldHomeEnabled) return false;
    worldHomeLive = Boolean(enabled);
    worldHomeRequestVersion += 1;
    if (worldHomePollTimer !== null) window.clearTimeout(worldHomePollTimer);
    worldHomePollTimer = null;
    worldHomeToggle?.setAttribute("aria-pressed", String(worldHomeLive));
    if (worldHomeToggle) worldHomeToggle.textContent = worldHomeLive ? "プレビューへ戻る" : "WORLD 実データを見る";
    callScene("setWorldHomeMode", worldHomeLive);
    if (worldHomeLive) {
      setView("lcp", false);
      setWorldHomeStatus("接続中…");
      void pollWorldHome(worldHomeRequestVersion);
    } else {
      formationRequest?.abort();
      formationRequest = null;
      formationOccurrence = "";
      formationBookTitle = "";
      updateRenderedSeatAckTarget(null);
      nextFormationCheck = 0;
      callScene("setMeetingGuests", "", []);
      worldHomeLatest = null;
      worldHomeFresh = false;
      worldHomeReceivedAt = undefined;
      callScene("setHeartbeatBubbles", heartbeatBubbles);
      if (worldHomeObservedAt) worldHomeObservedAt.hidden = true;
      cards.forEach((card) => {
        const status = card.querySelector(".resident-status");
        if (status) status.textContent = "未取得";
      });
      setWorldHomeStatus("状況データ未接続");
    }
  }

  function setFilter(filter) {
    filters.forEach((button) => {
      const isActive = button.dataset.filter === filter;
      button.classList.toggle("is-active", isActive);
      button.setAttribute("aria-pressed", String(isActive));
    });
    groups.forEach((group) => {
      group.hidden = filter !== "all" && group.dataset.group !== filter;
    });
  }

  function saveSelection() {
    const url = new URL(window.location.href);
    url.searchParams.set("view", activeView);
    history.replaceState(history.state, "", url);
    updateBoardLink();
  }

  function setMeetingView(enabled, pushHistory = false, requestedReturnView = null) {
    const params = new URLSearchParams(window.location.search);
    const sceneSection = document.querySelector(".scene-section");
    const isMeeting = enabled;
    if (meetingView && (!meetingView.hidden) !== isMeeting) if (typeof window.Event === "function") window.dispatchEvent(new window.Event("rencrow-portal-surface-changed"));
    const returnView = requestedReturnView || (params.get("from") === "workplace" ? "workplace" : "lcp");
    if (!isMeeting) setView(returnView, false);
    if (isMeeting && !["lcp", "workplace"].includes(params.get("from"))) {
      params.set("from", activeView);
    }
    if (isMeeting) params.set("view", "meeting");
    else {
      params.set("view", returnView);
      params.delete("from");
    }
    const url = new URL(window.location.href);
    url.search = params.toString();
    (pushHistory ? history.pushState : history.replaceState).call(history, history.state, "", url);
    if (sceneSection) sceneSection.hidden = isMeeting;
    if (meetingView) meetingView.hidden = !isMeeting;
    meetingTab?.setAttribute("aria-pressed", String(isMeeting));
    houseTab?.setAttribute("aria-pressed", String(!isMeeting && activeView === "lcp"));
    livingTab?.setAttribute("aria-pressed", String(!isMeeting && activeView === "workplace"));
    if (isMeeting) startMeetingPolling();
    else stopMeetingPolling();
  }

  function renderMeetingState(meeting) {
    const validStatuses = new Set(Object.keys(meetingStatusLabels));
    const validAttendance = new Set(Object.keys(meetingAttendanceLabels));
    if (!meeting || !Object.hasOwn(meeting, "latest_occurrence") || !Array.isArray(meeting.participants) || meeting.participants.length !== 8) throw new Error("invalid meeting projection");
    const occurrence = meeting.latest_occurrence;
    if (occurrence !== null && (typeof occurrence.occurrence_id !== "string" || !occurrence.occurrence_id ||
        !validStatuses.has(occurrence.status) || !meetingParticipants.has(occurrence.facilitator_id) ||
        !Number.isFinite(Date.parse(occurrence.scheduled_at)))) throw new Error("invalid meeting occurrence projection");
    if (occurrence?.topic != null && (!occurrence.topic.trim() || Array.from(occurrence.topic.trim()).length > 300)) throw new Error("invalid meeting topic projection");
    if (occurrence?.book_title != null && (typeof occurrence.book_title !== "string" || !occurrence.book_title.trim() || occurrence.book_title.trim() !== occurrence.book_title || Array.from(occurrence.book_title).length > 300)) throw new Error("invalid book meeting title projection");
    if (occurrence?.proposer != null && occurrence.proposer !== "れん" && occurrence.proposer !== occurrence.facilitator_id) throw new Error("invalid meeting proposer projection");
    const seenParticipants = new Set();
    const rows = meeting.participants.flatMap((participant) => {
      if (!participant || !meetingParticipants.has(participant.participant_id) || seenParticipants.has(participant.participant_id) ||
          !Array.isArray(participant.slots) || participant.slots.length !== 3) {
        throw new Error("invalid meeting participant projection");
      }
      seenParticipants.add(participant.participant_id);
      return participant.slots.map((slot) => {
        if (!slot || typeof slot.slot_id !== "string" || !Number.isFinite(Date.parse(slot.scheduled_at)) || !validAttendance.has(slot.attendance_status) ||
            (slot.meeting_status != null && !validStatuses.has(slot.meeting_status))) throw new Error("invalid meeting slot projection");
        return { ...slot, participant_id: participant.participant_id, scheduled: new Intl.DateTimeFormat("ja-JP", {
          timeZone: "Asia/Tokyo", month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit", hourCycle: "h23",
        }).format(new Date(slot.scheduled_at)) };
      });
    });
    const occurrencePhase = occurrence && ["gathering", "reporting", "answering", "finishing"].includes(occurrence.status)
      ? "進行中"
      : (occurrence?.status === "scheduled" ? "開催前" : "終了済み");
    const topicSummary = occurrence?.topic ? `　お題: ${occurrence.topic}` : "";
    const proposerSummary = occurrence?.proposer ? `　提案者: ${occurrence.proposer}` : "";
    meetingSummary.textContent = occurrence
      ? `${occurrencePhase}の会議: ${meetingStatusLabels[occurrence.status]}　進行役: ${meetingParticipants.get(occurrence.facilitator_id)}${proposerSummary}${topicSummary}`
      : "会議はまだ開催されていません。次回の予定と確認済みの参加状況を表示します。";
    meetingSlots.replaceChildren(...rows.map((slot) => {
      const row = document.createElement("article");
      row.className = "meeting-view__slot";
      const heading = document.createElement("strong");
      heading.textContent = `${meetingParticipants.get(slot.participant_id)} · ${slot.scheduled}`;
      const detail = document.createElement("span");
      const slotStatus = slot.meeting_status ? `　${meetingStatusLabels[slot.meeting_status]}` : "";
      detail.textContent = `${slot.slot_id}　${meetingAttendanceLabels[slot.attendance_status]}${slotStatus}`;
      row.append(heading, detail);
      return row;
    }));
    meetingStatus.textContent = "最新の保存済み会議状況";
    meetingDetails.hidden = false;
  }

  function startMeetingPolling() {
    stopMeetingPolling();
    const generation = meetingGeneration;
    void loadMeetingState(generation);
    meetingPollTimer = window.setInterval(() => { void loadMeetingState(generation); }, 5000);
  }

  function stopMeetingPolling() {
    meetingGeneration += 1;
    if (meetingPollTimer !== null) window.clearInterval(meetingPollTimer);
    meetingPollTimer = null;
    meetingController?.abort();
    meetingController = null;
    meetingInFlight = false;
  }

  async function loadMeetingState(generation) {
    if (!meetingStatus || !meetingDetails || generation !== meetingGeneration || meetingInFlight) return;
    meetingInFlight = true;
    meetingDetails.hidden = true;
    meetingStatus.textContent = "会議状況を取得しています…";
    const controller = new AbortController();
    meetingController = controller;
    const timeout = window.setTimeout(() => controller.abort(), 5000);
    try {
      const response = await window.fetch("/api/living/meeting", {
        method: "GET", credentials: "same-origin", cache: "no-store", signal: controller.signal,
        headers: { Accept: "application/json" },
      });
      if (!response.ok) throw new Error("meeting state unavailable");
      const meeting = await response.json();
      if (generation === meetingGeneration) renderMeetingState(meeting);
    } catch {
      if (generation === meetingGeneration) meetingStatus.textContent = "会議状況を取得できません。時間をおいて再度お試しください。";
    } finally {
      window.clearTimeout(timeout);
      if (generation === meetingGeneration) {
        meetingController = null;
        meetingInFlight = false;
      }
    }
  }

  function newMeetingRequestID() {
    if (typeof window.crypto?.randomUUID === "function") return window.crypto.randomUUID();
    if (typeof window.crypto?.getRandomValues !== "function") throw new Error("secure UUID generation unavailable");
    const bytes = window.crypto.getRandomValues(new Uint8Array(16));
    bytes[6] = (bytes[6] & 0x0f) | 0x40;
    bytes[8] = (bytes[8] & 0x3f) | 0x80;
    const hex = Array.from(bytes, byte => byte.toString(16).padStart(2, "0")).join("");
    return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
  }

  async function submitMeetingConvene(event) {
    event.preventDefault();
    if (meetingConveneInFlight) return;
    if (!meetingTopicInput || !meetingConveneSubmit || !meetingConveneStatus) return;
    if (!pendingMeetingConvene) {
      const topic = meetingTopicInput.value.trim();
      const length = Array.from(topic).length;
      if (length < 1 || length > 300) {
        meetingConveneStatus.textContent = "話題は空欄にできません。300文字以内で入力してください。";
        return;
      }
      try {
        pendingMeetingConvene = { topic, request_id: newMeetingRequestID() };
      } catch {
        meetingConveneStatus.textContent = "安全な依頼IDを作成できません。対応ブラウザーでお試しください。";
        return;
      }
    }
    meetingTopicInput.value = pendingMeetingConvene.topic;
    meetingTopicInput.disabled = true;
    meetingConveneSubmit.disabled = true;
    meetingConveneInFlight = true;
    meetingConveneStatus.textContent = "会議を招集しています…";
    try {
      const response = await window.fetch("/api/living/meeting", {
        method: "POST", credentials: "same-origin", cache: "no-store",
        headers: { Accept: "application/json", "Content-Type": "application/json" },
        body: JSON.stringify(pendingMeetingConvene),
      });
      if (response.status === 400 || response.status === 409) {
        pendingMeetingConvene = null;
        meetingTopicInput.disabled = false;
        meetingConveneStatus.textContent = response.status === 400
          ? "お題を確認してください。1〜300文字で入力してください。"
          : "依頼IDとお題が一致しません。内容を確認して再送してください。";
        return;
      }
      if (response.status !== 202) throw new Error("meeting convene unavailable");
      const result = await response.json();
      if (result.request_id !== pendingMeetingConvene.request_id || result.topic !== pendingMeetingConvene.topic || result.proposer !== "れん") {
        throw new Error("meeting convene response did not match request");
      }
      meetingConveneStatus.textContent = `${result.proposer}が会議を招集しました。お題: ${result.topic}`;
      meetingTopicInput.value = "";
      meetingTopicInput.disabled = false;
      pendingMeetingConvene = null;
      void loadMeetingState(meetingGeneration);
    } catch {
      meetingConveneStatus.textContent = "結果を確認できません。再試行は同じ依頼IDで送信します。";
    } finally {
      meetingConveneInFlight = false;
      meetingConveneSubmit.disabled = false;
      meetingConveneSubmit.textContent = pendingMeetingConvene ? "同じ依頼IDで再試行" : "会議を招集";
    }
  }

  function restoreSelection() {
    const params = new URLSearchParams(window.location.search);
    const requestedView = params.get("view");
    const originatingView = params.get("from");
    setView(requestedView === "meeting" && validViews.has(originatingView)
      ? originatingView
      : (validViews.has(requestedView) ? requestedView : "lcp"), false);
    const residentID = params.get("person");
    if (residentID && heartbeatActors.has(residentID)) selectResident(residentID);
    if (requestedView === "meeting") setMeetingView(true, false);
  }

  houseTab?.addEventListener("click", () => {
    if (meetingView && !meetingView.hidden) setMeetingView(false, true, "lcp");
    else setView("lcp");
  });
  livingTab?.addEventListener("click", () => {
    if (meetingView && !meetingView.hidden) setMeetingView(false, true, "workplace");
    else setView("workplace");
  });
  meetingTab?.addEventListener("click", () => setMeetingView(true, true));
  meetingReturn?.addEventListener("click", () => setMeetingView(false, true));
  meetingConveneForm?.addEventListener("submit", submitMeetingConvene);
  window.addEventListener("popstate", () => {
    const params = new URLSearchParams(window.location.search);
    if (params.get("view") === "meeting") setMeetingView(true, false);
    else {
      setMeetingView(false, false);
      const view = params.get("view");
      if (validViews.has(view)) setView(view, false);
    }
  });
  document.addEventListener("visibilitychange", syncLivingHeartbeat);
  viewMotionToggle?.addEventListener("click", () => setViewMotion(!viewMotionEnabled, true));
  livingJump?.addEventListener("click", () => setView(activeView === "lcp" ? "workplace" : "lcp"));
  motionToggle?.addEventListener("click", () => setPaused(!isPaused));
  markerToggle?.addEventListener("click", () => setMarker(!markerVisible));
  worldHomeToggle?.addEventListener("click", () => setWorldHomeLive(!worldHomeLive));
  filters.forEach((button) => button.addEventListener("click", () => setFilter(button.dataset.filter)));
  cards.forEach((card) => {
    if (card.dataset.selectable !== "true" && card.dataset.card !== "lumina") return;
    card.addEventListener("click", () => {
      if (heartbeatActors.has(card.dataset.card)) void activateResident(card.dataset.card, true);
      else selectResident(selectedResidentId === card.dataset.card ? null : card.dataset.card);
    });
  });
  cards.forEach((card) => {
    const image = card.querySelector(".portrait img");
    if (!image) return;
    image.addEventListener("error", () => {
      image.hidden = true;
      image.closest(".portrait")?.classList.add("portrait--fallback");
    }, { once: true });
    image.addEventListener("load", () => {
      image.closest(".portrait")?.classList.add("portrait--loaded");
    }, { once: true });
  });
  restoreSelection();
  if (worldHomeToggle) worldHomeToggle.hidden = !worldHomeEnabled;
  setViewMotion(viewMotionEnabled);
  if (systemMotionPreference) {
    const followSystemMotion = (event) => {
      if (explicitViewMotion === null) setViewMotion(!event.matches);
    };
    if (typeof systemMotionPreference.addEventListener === "function") {
      systemMotionPreference.addEventListener("change", followSystemMotion);
    } else if (typeof systemMotionPreference.addListener === "function") {
      systemMotionPreference.addListener(followSystemMotion);
    }
  }

  for (const [kind,id] of [["read","house-sofa-read"],["rest","house-sofa-rest"]]) {
    const selector=document.getElementById(id);
    selector?.addEventListener("change",()=>callScene("setSofaDisplayStyle",kind,selector.value));
  }
  if (canvas && typeof window.createHouseScene === "function") {
    try {
      scene = window.createHouseScene(canvas, { cameraMotionEnabled: viewMotionEnabled, initialView: internalView(activeView), assetVersion: living.dataset.assetVersion, motionPreview: motionPreviewEnabled, manualMotion: true, houseAssetVerified, housePersonPackReady: living.dataset.housePersonPackReady === "true", houseSha256: living.dataset.houseSha256, onResidentActivate: id => { void activateResident(id); } });
      scene.setRenderedLivingSeatObserver?.(renderedSeatAckTarget && !renderedSeatAckConfirmed ? confirmRenderedLivingSeats : null,
        renderedSeatAckTarget && !renderedSeatAckConfirmed ? Object.keys(renderedSeatAckTarget.seats) : []);
      window.housePreview = scene;
      callScene("setView", internalView(activeView));
      callScene("setPaused", isPaused);
      callScene("selectResident", selectedResidentId);
      callScene("setMarker", markerVisible);
      callScene("setHeartbeatBubbles", heartbeatBubbles);
      syncLivingHeartbeat();
    } catch (error) {
      console.error("House scene initialization failed", error);
      if (sceneStatus) sceneStatus.textContent = error?.message || "シーンを読み込めませんでした。";
      window.housePreview = null;
    }
  } else {
    if (sceneStatus) sceneStatus.textContent = "WebGLシーンを読み込めません。BOARDの参加者選択は利用できます。";
    window.housePreview = null;
  }

  document.querySelectorAll("[data-game-actor]").forEach((button) => {
    button.addEventListener("click", () => { void activateResident(button.dataset.gameActor); });
  });

  if (scene && motionPreviewForm && window.houseSDMotion) {
    const character = motionPreviewForm.elements.namedItem("character");
    const seat = motionPreviewForm.elements.namedItem("seat");
    const activity = motionPreviewForm.elements.namedItem("activity");
    const close = motionPreviewForm.elements.namedItem("close");
    const seek = document.getElementById("motion-preview-seek");
    let resumeWorld = false;
    const button = motionPreviewForm.querySelector('button[type="submit"]');
    const face=motionPreviewForm.elements.namedItem("expression");
    face?.addEventListener("change",()=>scene.setMotionExpression?.(face.value===""?null:Number(face.value)));
    function refreshActivities() {
      activity.replaceChildren(...Object.entries(window.houseSDMotion.actions[seat.value]).map(([value, label]) => new Option(label, value)));
      seek.disabled = seat.value === "walk";
    }
    close.addEventListener("change", () => scene.setMotionCloseView(close.checked));
    seat.addEventListener("change", refreshActivities);
    motionPreviewForm.addEventListener("submit", async (event) => {
      event.preventDefault();
      button.disabled = true;
      motionPreviewStatus.textContent = "動作サンプルの素材を読み込み中";
      try {
        const wasLive = worldHomeLive;
        if (wasLive) {
          resumeWorld = true;
          setWorldHomeLive(false);
        }
        setView("workplace");
        if (await scene.startMotionPreview(character.value, seat.value, activity.value)) {
          scene.setMotionExpression?.(face?.value===""?null:Number(face?.value));
          scene.setMotionCloseView(close.checked);
          setPaused(false);
          motionPreviewStatus.textContent = "動作サンプルを表示中";
        } else {
          motionPreviewStatus.textContent = "部屋の準備後に再生できます";
        }
      } catch (error) {
        console.error("House motion preview could not start", error);
        motionPreviewStatus.textContent = "動作素材を読み込めませんでした";
      } finally {
        button.disabled = false;
      }
    });
    document.getElementById("motion-preview-stop").addEventListener("click", () => {
      scene.stopMotionPreview();
      if (resumeWorld) {
        resumeWorld = false;
        setWorldHomeLive(true);
        setView("workplace");
      }
      motionPreviewStatus.textContent = "動作サンプルを終了しました";
    });
    seek.addEventListener("click", () => {
      if (!scene.seekMotionPreview()) motionPreviewStatus.textContent = "再生後に着席中の動作へ進めます";
    });
    refreshActivities();
    motionPreview.hidden = activeView !== "workplace" && !motionPreviewEnabled;
    motionPreview.open = motionPreviewEnabled;
  }

  window.housePreviewUI = Object.freeze({ setView, selectResident, setPaused, setMarker, setWorldHomeLive });
  if (worldHomeEnabled && scene) {
    setWorldHomeLive(true);
    restoreSelection();
  }
  window.addEventListener("pageshow", restoreSelection);
})();
