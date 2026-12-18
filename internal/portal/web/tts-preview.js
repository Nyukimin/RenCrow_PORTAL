(async () => {
  'use strict';
  // A trusted PORTAL render may expose this capability after authorization.
  // Bearer tokens, owner headers and arbitrary destinations are never used here.
  let verdict;
  try { verdict = await fetch('/api/tts-preview', {credentials:'same-origin',cache:'no-store'}); } catch { return; }
  if (verdict.status !== 204) return;
  const mount = document.body.appendChild(document.createElement('aside'));
  mount.setAttribute('aria-label','読み上げ');
  if (!mount) return;
  const form = document.createElement('form');
  form.innerHTML = '<label>読み上げる文 <input required maxlength="120"></label> <button>読み上げ</button> <button type="button" disabled>停止</button> <output role="status"></output>';
  const [play, stop] = form.querySelectorAll('button');
  const input = form.querySelector('input');
  const status = form.querySelector('output');
  const audio = document.createElement('audio');
  audio.controls = true;
  mount.append(form, audio);
  let controller = null;
  let objectURL = '';
  function reset(message = '') {
    if (controller) controller.abort();
    controller = null;
    audio.pause();
    audio.removeAttribute('src');
    if (objectURL) URL.revokeObjectURL(objectURL);
    objectURL = '';
    play.disabled = false;
    stop.disabled = true;
    status.value = message;
  }
  stop.addEventListener('click', () => reset('停止しました'));
  audio.addEventListener('ended', () => reset('再生完了'));
  audio.addEventListener('error', () => { if (controller) reset('再生できませんでした' + (audio.error ? ' (media ' + audio.error.code + ')' : '')); });
  window.addEventListener('pagehide', () => reset());
  window.addEventListener('popstate', () => reset());
  window.addEventListener('rencrow-portal-surface-changed', () => reset());
  document.addEventListener('visibilitychange', () => { if (document.hidden) reset(); });
  form.addEventListener('submit', async event => {
    event.preventDefault();
    const text = input.value.trim();
    if (controller || !text || Array.from(text).length > 120) return;
    const request = new AbortController();
    controller = request;
    play.disabled = true;
    stop.disabled = false;
    status.value = '変換中';
    try {
      const response = await fetch('/api/tts-preview', {
        method:'POST', signal:request.signal, credentials:'same-origin',
        headers:{'Content-Type':'application/json'}, body:JSON.stringify({text}),
      });
      if (!response.ok || response.headers.get('content-type')?.split(';')[0] !== 'audio/wav') throw Error('TTS unavailable');
      const blob = await response.blob();
      if (controller !== request) return;
      objectURL = URL.createObjectURL(blob);
      audio.src = objectURL;
      await audio.play();
      if (controller === request) status.value = '再生中';
    } catch {
      if (controller === request) reset('読み上げできませんでした');
    }
  });
})();
