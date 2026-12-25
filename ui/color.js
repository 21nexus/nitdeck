// Color page and the battery display at the bottom left. Uses the helpers in app.js, setupColor() connects the events.
// Each look lists only what differs from neutral.
const LOOKS = [
  ['Vivid', { sat: 200, gamma: 108 }],
  ['Full blast', { sat: 300, high: -20 }],
  ['Competitive', { sat: 135, lift: 40, cont: 108 }],
  ['Clear', { sat: 145, gamma: 106, cont: 106 }],
  ['Night fight', { sat: 155, lift: 30, bright: 104 }],
  ['Shadow hunt', { lift: 100, shad: 40, sat: 120 }],
  ['Cinema', { warm: 12, cont: 108, sat: 108 }],
  ['Neon', { sat: 210, hue: -8, cont: 118, warm: -12 }],
  ['Grayscale', { sat: 1, cont: 110 }],
  ['Relaxed', { warm: 55, high: -35, bright: 90 }],
];
let colorTab = 'color';
function valueText(k, v) {
  if (k === 'gamma') return num(v / 100, 2);
  if (['warm', 'shw', 'hiw'].includes(k)) return v ? (v > 0 ? 'Warm ' : 'Cool ') + Math.abs(v) : 'Neutral';
  if (k === 'tint') return v ? (v > 0 ? 'Purple ' : 'Green ') + Math.abs(v) : 'Neutral';
  if (k === 'hue') return v + '°';
  if (['sat', 'vib', 'bright', 'cont', 'r', 'g', 'b', 'sr', 'sg', 'sb'].includes(k)) return `${v}%`;
  return v > 0 ? '+' + v : v < 0 ? '−' + -v : '0';
}
const sameCurve = (a, b) => Object.keys(NEUTRAL).every(k => (a[k] ?? NEUTRAL[k]) === (b[k] ?? NEUTRAL[k]));
function applyLook(o) {
  sweep();
  S.cfg.curve = { ...NEUTRAL, ...o };
  renderCurve();
  renderColor();
  drawScene();
  const c = { ...S.cfg.curve };
  send('curve', () => api('curve', { cfg: c }));
}
const thumbs = new Map();
let thumbBase;
function lookThumb(name, c) {
  // a small field scene in the colors of the look
  const key = name + JSON.stringify(c);
  if (thumbs.has(key)) return thumbs.get(key);
  if (!thumbBase) {
    thumbBase = makeCanvas(192, 108);
    const g = thumbBase.getContext('2d', { willReadFrequently: true });
    g.imageSmoothingQuality = 'high';
    g.drawImage(getScene('field'), 0, 0, 192, 108);
  }
  const t = makeCanvas(192, 108),
    d = thumbBase.getContext('2d').getImageData(0, 0, 192, 108);
  paint(d.data, curveLUT(c), colorMat(c));
  t.getContext('2d').putImageData(d, 0, 0);
  thumbs.set(key, t);
  return t;
}
let looksKey = '';
function renderLooks() {
  // built-in looks first, then the user's own
  const own = S.cfg.looks || [],
    key = JSON.stringify([own, S.cfg.curve]);
  if (key === looksKey) return;
  looksKey = key;
  const tile = (name, c) => {
    const on = sameCurve(c, S.cfg.curve),
      b = el('button', on ? 'on' : '');
    b.append(lookThumb(name, c), el('b', '', name));
    b.setAttribute('aria-pressed', on);
    if (S.monitors.length > 1 && affectsAll(c)) b.title = 'Affects all screens';
    b.onclick = () => applyLook(c);
    return b;
  };
  $('#looks').replaceChildren(
    ...LOOKS.map(g => tile(...g)),
    ...own.map(x => {
      const d = el('div', 'own-look'),
        s = el('button', 'look-del', '×');
      s.setAttribute('aria-label', `Delete the look ${x.name}`);
      s.onclick = () => api('look', { name: x.name, op: 'del' });
      d.append(tile(x.name, x.curve), s);
      return d;
    }),
  );
}
const REFRESH_COLORS = [
  ['ff0000', 'Red'],
  ['00ff00', 'Green'],
  ['0000ff', 'Blue'],
  ['000000', 'Black'],
  ['ffffff', 'White'],
  ['00ffff', 'Cyan'],
  ['ff00ff', 'Purple'],
  ['ffff00', 'Yellow'],
  ['808080', 'Gray'],
];
// Does this need the Windows filter that covers every screen? On NVIDIA the driver does vibrance and lower saturation.
const affectsAll = c => {
  const q = { ...NEUTRAL, ...c };
  if (S.satWay === 'nv') {
    q.vib = 100;
    q.sat = Math.max(100, q.sat);
  }
  return !colorMat(q).every((s, i) => s.every((v, j) => Math.abs(v - (i === j)) < 1e-6));
};
function renderColor() {
  const c = S.cfg.curve,
    g = L ? L.guard : S.guard;
  $('#filterNote').textContent =
    'This tab and saturation go through the Windows color filter. The game has to run in a borderless window, and the filter turns off in protected games.' +
    (S.satWay === 'nv' ? ' Vibrance stays on there, the NVIDIA driver handles it.' : '');
  const all = affectsAll(c);
  $('#colorWarn').hidden = !all || (!g && S.monitors.length < 2);
  $('#colorWarnText').textContent = g
    ? `${g} is running, so saturation is off.`
    : "This color affects every screen. Windows can't limit it to one monitor.";
  $$('#colorTabs button').forEach(b => {
    const on = b.dataset.v === colorTab;
    b.classList.toggle('on', on);
    b.setAttribute('aria-pressed', on);
  });
  $$('[data-nt]').forEach(d => (d.hidden = d.dataset.nt !== colorTab));
  $('#nightOn').checked = S.cfg.nightOn;
  $('#nightKey').textContent = S.cfg.keys.night.label;
  $$('#vision button').forEach(b => b.classList.toggle('on', +b.dataset.v === c.vision));
  renderLooks();
}
function renderCare() {
  const t = S.cfg.tone;
  $$('#refreshColors button').forEach(b => {
    const on = t.colors.includes(b.dataset.v);
    b.classList.toggle('on', on);
    b.setAttribute('aria-pressed', on);
  });
  const seconds = $('#refreshSeconds'),
    minutes = $('#refreshMinutes');
  if (document.activeElement !== seconds) seconds.value = t.seconds;
  if (document.activeElement !== minutes) minutes.value = t.minutes;
  showValue(seconds, `${seconds.value} s`);
  showValue(minutes, `${minutes.value} min`);
}
function setupColor() {
  $$('#vision button').forEach(b => (b.onclick = () => applyLook({ ...S.cfg.curve, vision: +b.dataset.v })));
  $('#colorTabs').onclick = e => {
    if (e.target.dataset.v) {
      colorTab = e.target.dataset.v;
      renderColor();
    }
  };
  $('#nightOn').onchange = e => {
    S.cfg.nightOn = e.target.checked;
    sweep();
    drawScene();
    api('night', { on: e.target.checked });
  };
  $('#lookDlg').onclose = () => {
    if ($('#lookDlg').returnValue === 'ok') api('look', { name: $('#lookName').value });
    $('#lookDlg').returnValue = '';
  };
  const setRefresh = o => {
    Object.assign(S.cfg.tone, o);
    renderCare();
    const c = { ...S.cfg.tone };
    send('tone', () => quick('tone', { cfg: c }));
  };
  REFRESH_COLORS.forEach(([k, name]) => {
    const b = el('button');
    b.style.setProperty('--c', '#' + k);
    b.dataset.v = k;
    b.title = name;
    b.setAttribute('aria-label', name);
    b.onclick = () => {
      const l = S.cfg.tone.colors,
        y = l.includes(k) ? l.filter(x => x !== k) : [...l, k];
      if (y.length) setRefresh({ colors: REFRESH_COLORS.map(t => t[0]).filter(x => y.includes(x)) });
    };
    $('#refreshColors').append(b);
  });
  $('#refreshSeconds').oninput = e => setRefresh({ seconds: +e.target.value });
  $('#refreshMinutes').oninput = e => setRefresh({ minutes: +e.target.value });
  $('#refreshStart').onclick = () => {
    toast('Leave the mouse alone. Move it to stop.');
    setTimeout(() => quick('tone', { on: true, cfg: S.cfg.tone }), 1500);
  };
}

// --- Batteries ---
const BATTERY_ICONS = {
  mouse:
    '<path d="M12 2.5c-3.6 0-6 2.7-6 6.3v6.4c0 3.6 2.4 6.3 6 6.3s6-2.7 6-6.3V8.8c0-3.6-2.400-6.3-6-6.3z"/><path d="M12 6.500v4"/>',
  keyboard:
    '<rect x="1.500" y="6" width="21" height="12" rx="1.500"/><path d="M5 10h.1M8.500 10h.1M12 10h.1M15.500 10h.1M19 10h.1M7.500 14.500h9"/>',
  headset:
    '<path d="M4 15v-3a8 8 0 0 1 16 0v3"/><rect x="2.800" y="13.500" width="4.200" height="7" rx="1.400"/><rect x="17" y="13.500" width="4.200" height="7" rx="1.400"/>',
  other: '<rect x="3" y="7" width="16" height="10" rx="1.500"/><path d="M21.500 10.500v3"/>',
};
let batteryKey = '';
function drawBatteries() {
  const l = (L && L.batteries) || [],
    y = JSON.stringify(l);
  if (y === batteryKey) return;
  batteryKey = y;
  $('#batteries').replaceChildren(
    ...l.map(p => {
      const d = el('span', p.charge ? 'charging' : p.pct <= 20 ? 'low' : '');
      if (p.sleep) d.classList.add('asleep');
      d.innerHTML = `<svg viewBox="0 0 24 24" aria-hidden="true">${BATTERY_ICONS[p.kind] || BATTERY_ICONS.other}</svg>`;
      d.append(el('b', '', p.pct));
      if (p.charge)
        d.insertAdjacentHTML(
          'beforeend',
          '<svg class="bolt" viewBox="0 0 10 16" aria-hidden="true"><path d="M6 0 0 9h4l-1 7 7-10H6z"/></svg>',
        );
      d.title = `${p.name}: ${p.pct}%${p.charge ? ', charging' : p.sleep ? ', asleep' : ''}`;
      d.setAttribute('aria-label', d.title);
      return d;
    }),
  );
}
