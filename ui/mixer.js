// Sound page. Uses the helpers in app.js, setupMixer() connects the events.
const PROFILES = {
  out: [
    ['footstep', 'Footsteps', 'Balanced. Easy on the ears in long sessions.'],
    ['step_open', 'Open field', 'Keeps the body and rustle of steps, cuts wind and engines.'],
    ['step_max', 'Maximum steps', 'The hardest setting. Explosions and music are almost gone.'],
    ['music', 'Music', 'Your headphone correction plus a little bass and clarity.'],
  ],
  in: [
    ['mic_broadcast', 'Broadcast', 'Full and clear.'],
    ['mic_natural', 'Natural', 'Only cuts desk rumble.'],
    ['mic_bright', 'Bright', 'Less bass, more treble.'],
  ],
};
const KINDS = { PK: 'Peak', LSC: 'Low shelf', HSC: 'High shelf', HP: 'Low cut', LP: 'High cut' };
let mixSide = 'out',
  strips = null,
  bandSel = -1;

// Small requests that don't reload the whole page
async function quick(op, body) {
  try {
    const r = await fetch('/api/' + op, { method: 'POST', headers: { 'X-N': token }, body: JSON.stringify(body) }),
      j = await r.json();
    if (j.error) toast(j.error);
    return j;
  } catch {
    return null;
  }
}

// --- Curve: same formula as newBiq in dsp.go ---
const FS = 48000;
function biquad(kind, fc, gain, q) {
  if (!(q > 0) || kind === 'HP' || kind === 'LP') q = Math.SQRT1_2;
  const A = Math.pow(10, gain / 40),
    w = (2 * Math.PI * fc) / FS,
    c = Math.cos(w),
    alpha = Math.sin(w) / (2 * q),
    t = 2 * Math.sqrt(A) * alpha;
  if (kind === 'LSC')
    return [
      A * (A + 1 - (A - 1) * c + t),
      2 * A * (A - 1 - (A + 1) * c),
      A * (A + 1 - (A - 1) * c - t),
      A + 1 + (A - 1) * c + t,
      -2 * (A - 1 + (A + 1) * c),
      A + 1 + (A - 1) * c - t,
    ];
  if (kind === 'HSC')
    return [
      A * (A + 1 + (A - 1) * c + t),
      -2 * A * (A - 1 + (A + 1) * c),
      A * (A + 1 + (A - 1) * c - t),
      A + 1 - (A - 1) * c + t,
      2 * (A - 1 - (A + 1) * c),
      A + 1 - (A - 1) * c - t,
    ];
  if (kind === 'HP') return [(1 + c) / 2, -(1 + c), (1 + c) / 2, 1 + alpha, -2 * c, 1 - alpha];
  if (kind === 'LP') return [(1 - c) / 2, 1 - c, (1 - c) / 2, 1 + alpha, -2 * c, 1 - alpha];
  return [1 + alpha * A, -2 * c, 1 - alpha * A, 1 + alpha / A, -2 * c, 1 - alpha / A];
}
function bandDb(k, f) {
  const [b0, b1, b2, a0, a1, a2] = k,
    w = (2 * Math.PI * f) / FS,
    c1 = Math.cos(w),
    c2 = Math.cos(2 * w),
    s1 = Math.sin(w),
    s2 = Math.sin(2 * w),
    nr = b0 + b1 * c1 + b2 * c2,
    ni = b1 * s1 + b2 * s2,
    dr = a0 + a1 * c1 + a2 * c2,
    di = a1 * s1 + a2 * s2;
  return 10 * Math.log10((nr * nr + ni * ni) / (dr * dr + di * di) + 1e-30);
}
const curveOf = s => {
  const k = s.bands.filter(b => b.on).map(b => biquad(b.kind, b.fc, (b.gain * (s.power || 100)) / 100, b.q));
  return f => k.reduce((d, x) => d + bandDb(x, f), 0);
};
function preampOf(s) {
  if (!s.auto) return s.preamp;
  const e = curveOf(s);
  let m = 0;
  for (let i = 0; i <= 480; i++) m = Math.max(m, e(20 * Math.pow(1000, i / 480)));
  return m > 0.05 ? -Math.ceil(m * 10 + 1) / 10 : 0;
}
const F0 = 20,
  F1 = 20000,
  DB = 14,
  LEFT = 34,
  BOTTOM = 20;
const scales = cv => {
  const w = cv.width,
    h = cv.height,
    W = w - LEFT - 8,
    H = h - BOTTOM - 8;
  return {
    x: f => LEFT + (Math.log(f / F0) / Math.log(F1 / F0)) * W,
    y: d => 8 + H / 2 - (d / DB) * (H / 2),
    f: x => F0 * Math.pow(F1 / F0, Math.max(0, Math.min(1, (x - LEFT) / W))),
    d: y => ((8 + H / 2 - y) / (H / 2)) * DB,
  };
};
const sideCfg = () => S.cfg.mix[mixSide];
const noGain = b => b.kind === 'HP' || b.kind === 'LP';
const signed = v => (v > 0 ? '+' : v < 0 ? '−' : '') + num(Math.abs(v), 1).replace(/[.,]0$/, '');
let eqShown = [],
  eqFrame = 0; // the curve slides from the old profile to the new one
function drawEq(glide = true) {
  const cv = $('#eqc'),
    cw = Math.round(cv.clientWidth);
  if (!cw) return;
  if (cv.width !== cw) cv.width = cw;
  const g = cv.getContext('2d'),
    w = cv.width,
    h = cv.height,
    o = scales(cv),
    s = sideCfg(),
    e = curveOf(s),
    y0 = o.y(0);
  g.clearRect(0, 0, w, h);
  g.font = '12px ' + FONT;
  g.lineWidth = 1;
  g.textAlign = 'center';
  const ranges =
    mixSide === 'out'
      ? [
          [20, 60, 'Rumble'],
          [60, 250, 'Bass'],
          [250, 1000, 'Body'],
          [1000, 4000, 'Steps, speech'],
          [4000, 9000, 'Rustle'],
          [9000, 20000, 'Treble'],
        ]
      : [
          [20, 80, 'Hum'],
          [80, 250, 'Fullness'],
          [250, 900, 'Boxiness'],
          [900, 5000, 'Clarity'],
          [5000, 9000, 's, sh'],
          [9000, 20000, 'Air'],
        ];
  ranges.forEach(([a, b, t], i) => {
    t = translate(t);
    const x0 = o.x(a),
      x1 = o.x(b);
    if (i % 2) {
      g.fillStyle = 'rgba(255,255,255,.022)';
      g.fillRect(x0, 8, x1 - x0, h - BOTTOM - 8);
    }
    if (x1 - x0 > g.measureText(t).width + 6) {
      g.fillStyle = '#77777f';
      g.fillText(t, (x0 + x1) / 2, 22);
    }
  });
  for (const f of [50, 100, 200, 500, 1000, 2000, 5000, 10000]) {
    g.strokeStyle = '#1d1d20';
    g.beginPath();
    g.moveTo(o.x(f), 8);
    g.lineTo(o.x(f), h - BOTTOM);
    g.stroke();
    g.fillStyle = '#8b8b93';
    g.fillText(f >= 1000 ? f / 1000 + 'k' : f, o.x(f), h - 5);
  }
  g.textAlign = 'right';
  for (const d of [-12, -6, 0, 6, 12]) {
    g.strokeStyle = d ? '#1d1d20' : '#3d3d43';
    g.beginPath();
    g.moveTo(LEFT, o.y(d));
    g.lineTo(w - 8, o.y(d));
    g.stroke();
    g.fillStyle = '#8b8b93';
    g.fillText(d > 0 ? '+' + d : d, LEFT - 6, o.y(d) + 4);
  }
  const goal = [];
  for (let x = LEFT; x <= w - 8; x += 2) goal.push(Math.max(-DB, Math.min(DB, e(o.f(x)))));
  cancelAnimationFrame(eqFrame);
  const differs = eqShown.length === goal.length && goal.some((v, i) => Math.abs(v - eqShown[i]) > 0.05),
    animate = glide && differs && S.cfg.fx && !calm.matches;
  eqShown = goal.map((v, i) => (animate ? eqShown[i] + (v - eqShown[i]) * 0.24 : v));
  if (animate) eqFrame = requestAnimationFrame(() => drawEq());
  const points = eqShown.map((d, i) => [LEFT + i * 2, o.y(d)]);
  if (mixSide === 'out' && s.preset.includes('step')) {
    g.fillStyle = '#' + accent;
    g.fillRect(o.x(1500), 8, o.x(4500) - o.x(1500), 2);
    g.textAlign = 'center';
    g.fillStyle = '#' + accent;
    g.fillText(translate('Footsteps are here'), (o.x(1500) + o.x(4500)) / 2, h - BOTTOM - 8);
  }
  g.beginPath();
  g.moveTo(LEFT, y0);
  points.forEach(p => g.lineTo(...p));
  g.lineTo(w - 8, y0);
  g.fillStyle = accentA(0.14);
  g.fill();
  g.beginPath();
  points.forEach((p, i) => g[i ? 'lineTo' : 'moveTo'](...p));
  g.strokeStyle = '#' + accent;
  g.lineWidth = 2.5;
  g.stroke();
  s.bands.forEach((b, i) => {
    const x = o.x(b.fc),
      y = o.y(noGain(b) ? 0 : Math.max(-DB, Math.min(DB, b.gain))),
      a = i === bandSel;
    g.globalAlpha = b.on ? 1 : 0.35;
    g.save();
    g.translate(x, y);
    g.rotate(Math.PI / 4);
    g.fillStyle = a ? '#fff' : '#' + accent;
    g.strokeStyle = '#0b0b0c';
    g.lineWidth = 2;
    const r = a ? 6.5 : 5;
    g.fillRect(-r, -r, r * 2, r * 2);
    g.strokeRect(-r, -r, r * 2, r * 2);
    g.restore();
    g.globalAlpha = 1;
  });
}
function showBand() {
  const k = $('#eqBand'),
    s = sideCfg(),
    b = s.bands[bandSel];
  k.hidden = !b;
  if (!b) return;
  k.replaceChildren();
  const kind = el('select');
  Object.entries(KINDS).forEach(([v, t]) => kind.append(new Option(t, v, false, v === b.kind)));
  kind.setAttribute('aria-label', 'Type');
  kind.onchange = () => {
    b.kind = kind.value;
    if (noGain(b)) b.gain = 0;
    eqChanged(true);
  };
  const field = (label, v, min, max, step, f) => {
    const l = el('label'),
      i = el('input');
    i.type = 'number';
    Object.assign(i, { min, max, step, value: v });
    i.onchange = () => {
      f(Math.max(min, Math.min(max, +i.value || 0)));
      eqChanged(true);
    };
    l.append(el('span', '', label), i);
    return l;
  };
  k.append(
    kind,
    field('Hz', Math.round(b.fc), 20, 20000, 1, v => (b.fc = v)),
  );
  if (!noGain(b))
    k.append(
      field('dB', +b.gain.toFixed(1), -24, 24, 0.5, v => (b.gain = v)),
      field('Q', +(+b.q).toFixed(2), 0.1, 12, 0.1, v => (b.q = v || 1)),
    );
  k.append(
    smallButton(b.on ? 'Skip' : 'Undo', () => {
      b.on = !b.on;
      eqChanged(true);
    }),
    smallButton('Delete', () => {
      s.bands.splice(bandSel, 1);
      bandSel = -1;
      eqChanged(true);
    }),
  );
}
function showPreamp() {
  const v = preampOf(sideCfg());
  $('#preamp').textContent = signed(v) + ' dB';
  $('#preampNote').textContent =
    v < 0
      ? "Overall volume drops by this much so the boosted parts don't clip. Turn up the Windows volume to make up for it."
      : 'Nothing is boosted, so the volume stays as it is.';
}
// Equalizer APO reads its file again on every change, so at most about ten times a second.
function eqChanged(redraw) {
  drawEq(false);
  showPreamp();
  if (redraw) showBand();
  const m = S.cfg.mix;
  send('mix', async () => {
    await quick('mix', { mix: m });
    await new Promise(z => setTimeout(z, 80));
  });
}
// Sends a waiting band change first, then this request, so quick clicks don't overwrite each other.
function afterMix(f) {
  const q = queues.mix,
    pending = q && q.on && q.f;
  send('mix', async () => {
    if (pending) await pending();
    await f();
  });
}
function pickPreset(o) {
  bandSel = -1;
  const b = { side: mixSide, ...o };
  afterMix(() => api('mixpreset', b));
}
function setupEq() {
  const cv = $('#eqc');
  let dragging = false;
  const pos = e => {
    const r = cv.getBoundingClientRect();
    return [((e.clientX - r.left) * cv.width) / r.width, ((e.clientY - r.top) * cv.height) / r.height];
  };
  const hit = ([x, y]) => {
    const o = scales(cv);
    let best = -1,
      u = 18;
    sideCfg().bands.forEach((b, i) => {
      const d = Math.hypot(o.x(b.fc) - x, o.y(noGain(b) ? 0 : Math.max(-DB, Math.min(DB, b.gain))) - y);
      if (d < u) {
        u = d;
        best = i;
      }
    });
    return best;
  };
  cv.onpointerdown = e => {
    bandSel = hit(pos(e));
    dragging = bandSel >= 0;
    if (dragging) cv.setPointerCapture(e.pointerId);
    drawEq();
    showBand();
  };
  cv.onpointermove = e => {
    const q = pos(e);
    if (!dragging) {
      cv.style.cursor = hit(q) >= 0 ? 'grab' : 'default';
      return;
    }
    const o = scales(cv),
      b = sideCfg().bands[bandSel];
    if (!b) return;
    b.fc = Math.round(Math.max(20, Math.min(20000, o.f(q[0]))));
    if (!noGain(b)) b.gain = Math.round(Math.max(-DB, Math.min(DB, o.d(q[1]))) * 2) / 2;
    eqChanged(true);
  };
  cv.onpointerup = cv.onpointercancel = () => {
    dragging = false;
  };
  cv.ondblclick = e => {
    const q = pos(e),
      i = hit(q),
      s = sideCfg(),
      o = scales(cv);
    if (i >= 0) {
      s.bands.splice(i, 1);
      bandSel = -1;
    } else if (s.bands.length < 20) {
      s.bands.push({ on: true, kind: 'PK', fc: Math.round(o.f(q[0])), gain: Math.round(o.d(q[1]) * 2) / 2, q: 1.2 });
      bandSel = s.bands.length - 1;
    }
    eqChanged(true);
  };
  cv.addEventListener(
    'wheel',
    e => {
      const b = sideCfg().bands[bandSel];
      if (!b || noGain(b)) return;
      e.preventDefault();
      b.q = Math.round(Math.max(0.2, Math.min(10, b.q * (e.deltaY < 0 ? 1.12 : 0.89))) * 100) / 100;
      eqChanged(true);
    },
    { passive: false },
  );
  cv.onkeydown = e => {
    const s = sideCfg();
    if (e.key === 'Tab') return;
    let b = s.bands[bandSel];
    if (e.key === 'Enter') {
      e.preventDefault();
      bandSel = (bandSel + 1) % s.bands.length;
      drawEq();
      showBand();
      return;
    }
    if (!b) return;
    const d = { ArrowLeft: ['fc', 0.97], ArrowRight: ['fc', 1.03], ArrowUp: ['gain', 0.5], ArrowDown: ['gain', -0.5] }[
      e.key
    ];
    if (d) {
      e.preventDefault();
      if (d[0] === 'fc') b.fc = Math.round(Math.max(20, Math.min(20000, b.fc * d[1])));
      else if (!noGain(b)) b.gain = Math.max(-DB, Math.min(DB, b.gain + d[1]));
      eqChanged(true);
    }
  };
  new ResizeObserver(() => {
    if (S && page === 'sound') drawEq();
  }).observe(cv);
}

// --- Channel strips ---
const ledLevel = p => Math.max(0, Math.min(1, (20 * Math.log10(p + 1e-6) + 54) / 54));
const stripEls = {}; // id: elements
function makeStrip(s) {
  const d = el('div', 'strip'),
    label = el('b'),
    sub = el('small'),
    g = el('div', 'strip-body'),
    L1 = el('i', 'led'),
    L2 = el('i', 'led'),
    f = el('input'),
    v = el('output'),
    m = el('button', 'mute', 'Mute');
  f.type = 'range';
  f.min = 0;
  f.max = 100;
  const n = { d, label, sub, L1, L2, f, v, m, held: 0 };
  L1.append(el('u'));
  L2.append(el('u'));
  g.append(L1, f, L2);
  d.append(label, sub, g, v, m);
  return n;
}
function drawDesk() {
  if (!strips) return;
  const order = ['out', 'app', 'in'],
    l = [...strips].sort((a, b) => order.indexOf(a.kind) - order.indexOf(b.kind)),
    host = $('#desk'),
    ids = l.map(s => s.id).join('|');
  if (host.dataset.k !== ids) {
    host.dataset.k = ids;
    for (const k in stripEls) if (!l.some(s => s.id === k)) delete stripEls[k];
    host.replaceChildren(
      ...l.map(s => {
        const n = (stripEls[s.id] ||= makeStrip(s));
        bindStrip(n, s.id);
        return n.d;
      }),
    );
    if (!l.length) host.append(el('p', 'empty', 'No sound device found. Are your headphones plugged in?'));
  }
  for (const s of l) {
    const n = stripEls[s.id];
    n.d.classList.toggle('off', s.mute);
    n.label.textContent = { out: 'Headphones', in: 'Microphone' }[s.kind] || s.name;
    n.sub.textContent = s.kind === 'app' ? '' : s.name.replace(/^.*\((.*)\)$/, '$1').replace(/ \d+\w\w Gen$/, '');
    n.d.title = s.name;
    n.L1.style.setProperty('--m', ledLevel(s.peak));
    n.L2.style.setProperty('--m', ledLevel(s.peak2));
    if (Date.now() - n.held > 700 && document.activeElement !== n.f) n.f.value = s.vol;
    fillTrack(n.f);
    n.v.textContent = `${n.f.value}%`;
    n.m.classList.toggle('on', s.mute);
    n.m.setAttribute('aria-pressed', s.mute);
    n.f.setAttribute('aria-label', `${n.label.textContent} volume`);
  }
}
function bindStrip(n, id) {
  n.f.oninput = () => {
    n.held = Date.now();
    const v = +n.f.value,
      s = strips.find(x => x.id === id);
    if (s) s.vol = v;
    send('vol-' + id, () => quick('vol', { id, v }));
    drawDesk();
  };
  n.m.onclick = () => {
    const s = strips.find(x => x.id === id);
    if (!s) return;
    s.mute = !s.mute;
    quick('mute', { id, on: s.mute });
    drawDesk();
  };
}

// Same keys as ownKey in mixer.go.
const ownBands = (s, k) => (s.own || {})[mixSide === 'in' ? k : k + '@' + s.phone];
function fillDevices(d, which) {
  const s = S.cfg.mix[which],
    l = S.audio.filter(x => x.render === (which === 'out') && x.active && !x.cable),
    o = l.find(x => x.focus);
  d.replaceChildren(
    new Option(o ? `Automatic: ${o.card || o.full}` : 'Choose a device', ''),
    ...l.map(x => new Option(x.full, x.id, false, x.id === s.dev)),
  );
}
const stepList = (l, ...b) => {
  const o = el('ol', 'steps');
  l.forEach(t => o.append(el('li', '', t)));
  const a = el('div', 'actions');
  b.forEach(([t, k, hot]) => {
    const d = el('button', 'btn' + (hot ? ' hot' : ''), t);
    if (k === 'check') d.onclick = () => api('state');
    else d.dataset.open = k;
    a.append(d);
  });
  return [o, a];
};

// --- Page ---
function renderMixer() {
  const M = S.cfg.mix,
    eq = mixSide === 'out' || mixSide === 'in';
  $$('#mixTabs button').forEach(b => b.setAttribute('aria-selected', b.dataset.m === mixSide));
  $$('[data-mt]').forEach(d => (d.hidden = d.dataset.mt !== (eq ? 'eq' : mixSide)));
  const interfaces = S.audio.filter(d => d.focus && d.active),
    z = [
      ['Interface', interfaces.length ? interfaces[0].card || interfaces[0].full : 'Not plugged in', interfaces.length],
      ['Driver', { windows: 'Windows', focusrite: 'Focusrite' }[S.driver] || 'Not found', S.driver],
      ['Equalizer APO', S.apo ? 'Installed' : 'Not installed', S.apo],
      ['Headphone output', S.attached.out ? 'Connected' : 'Not connected', S.attached.out],
    ],
    hasInterface = interfaces.length || S.driver;
  if (!hasInterface) z.splice(0, 2);
  $('#driverBox').hidden = !hasInterface;
  const key = JSON.stringify(z);
  $('#chain').hidden = mixSide !== 'setup' && z.every(x => x[2]);
  if ($('#chain').dataset.k !== key) {
    $('#chain').dataset.k = key;
    $('#chain').replaceChildren(
      ...z.map(([a, b, ok]) => {
        const d = el('li', ok ? 'ok' : '');
        d.append(el('span', '', a), el('b', '', b));
        return d;
      }),
    );
  }
  if (eq) {
    const s = sideCfg(),
      l = PROFILES[mixSide],
      profile = l.find(p => p[0] === s.preset) || l[0];
    $('#eqTitle').textContent = mixSide === 'out' ? phoneName() : 'Microphone';
    $('#phoneChange').hidden = mixSide !== 'out';
    $('#eqOn').checked = M.on && s.on;
    $('#eqNote').textContent = !S.apo
      ? 'You need Equalizer APO to hear this, see the Setup tab.'
      : !S.attached[mixSide]
        ? "Equalizer APO isn't attached to this device, see the Setup tab."
        : profile[2];
    const power = $('#eqPower');
    if (document.activeElement !== power || !busy('mix')) power.value = s.power;
    showValue(power, `${power.value}%`);
    $('#eqProfiles').replaceChildren(
      ...l.map(([k, t, n]) => {
        const b = el('button', k === s.preset ? 'on' : '');
        b.append(el('b', '', t + (ownBands(s, k) ? ' *' : '')), el('span', '', n));
        b.setAttribute('aria-pressed', k === s.preset);
        if (ownBands(s, k)) b.title = 'Changed by you';
        b.onclick = () => pickPreset({ name: k });
        return b;
      }),
    );
    const d = $('#eqDev');
    if (document.activeElement !== d) fillDevices(d, mixSide);
    $('#eqReset').disabled = !ownBands(s, s.preset);
    $('#swapRow').hidden = mixSide !== 'out';
    $('#swap').checked = M.swap;
    $('#eqPanel').classList.toggle('off', !(M.on && s.on));
    drawEq();
    showBand();
    showPreamp();
  }
  if (mixSide === 'setup') {
    const attached = S.apo && S.attached.out;
    $('#apoSteps').replaceChildren(
      ...(!S.apo
        ? [
            el(
              'p',
              'note',
              'A free, open source sound processor that runs inside the Windows audio path. It sits in the background like a driver.',
            ),
            ...stepList(
              [
                'Download and install it.',
                'In the list that opens, tick the devices your headphones and microphone are plugged into.',
                'Restart the PC and open Nitdeck.',
              ],
              ['Download Equalizer APO', 'apo', true],
              ['I installed it, check', 'check'],
            ),
          ]
        : attached
          ? [
              el('p', 'ok', 'Installed and attached to the headphone output.'),
              ...stepList(
                [],
                ['Open the device selector', 'selector'],
                ['Allow writing', 'allow'],
                ['Check', 'check'],
              ).slice(1),
            ]
          : [
              el(
                'p',
                'missing',
                'Installed, but not attached to the headphone output. Windows drops the link when the driver changes.',
              ),
              ...stepList(
                [
                  'Open the device selector, tick the devices your headphones and microphone are plugged into and press OK.',
                  'Restart the PC.',
                ],
                ['Open the device selector', 'selector', true],
                ['Check', 'check'],
              ),
            ]),
    );
    $('#driverNote').textContent =
      S.driver === 'focusrite'
        ? 'The Focusrite driver is installed. If you remove it, unplug the Scarlett and plug it back in. Windows switches to its own driver and Nitdeck moves your settings to the new device within a few seconds. After that, tick the Scarlett once more in the device selector.'
        : S.driver === 'windows'
          ? "You're on the driver that comes with Windows, so you don't need the Focusrite app. If it still crackles, turn off USB sleep."
          : "The Scarlett isn't showing up right now.";
    $('#apoText').textContent = S.apotext || '';
  }
  drawDesk();
}
let meterTimer = 0;
// Runs only while the Sound page is open.
async function pollMeters() {
  clearTimeout(meterTimer);
  if (page !== 'sound' || !S) return;
  if (!document.hidden) {
    try {
      const r = await fetch('/api/strips', { headers: { 'X-N': token } });
      if (r.ok) strips = await r.json();
      if (page === 'sound') drawDesk();
    } catch {}
  }
  clearTimeout(meterTimer);
  meterTimer = setTimeout(pollMeters, 80);
}
function setupMixer() {
  setupEq();
  $('#mixTabs').onclick = e => {
    const m = e.target.dataset.m;
    if (m) {
      mixSide = m;
      bandSel = -1;
      renderMixer();
      if (m === 'setup') api('state');
    }
  };
  $('#eqOn').onchange = e => {
    const on = e.target.checked,
      side = mixSide;
    sideCfg().on = on;
    if (on) S.cfg.mix.on = true;
    renderMixer();
    afterMix(() => api('mixon', { side, on }));
  };
  $('#swap').onchange = e => {
    const on = e.target.checked;
    S.cfg.mix.swap = on;
    afterMix(() => api('mixon', { side: 'swap', on }));
  };
  $('#eqReset').onclick = () => pickPreset({ op: 'reset' });
  $('#eqDev').onchange = e => {
    const v = e.target.value;
    e.target.blur();
    api('mixdev', { side: mixSide, id: v });
  };
  $('#eqPower').oninput = e => {
    sideCfg().power = +e.target.value;
    showValue(e.target, `${e.target.value}%`);
    eqChanged();
  };
  const usb = async on => {
    const r = await api('crackle', { on });
    if (r && !r.error) toast(on ? 'USB sleep turned off' : 'USB sleep turned back on');
  };
  $('#usbFix').onclick = () => usb(true);
  $('#usbUndo').onclick = () => usb(false);
  $('#apoCopy').onclick = () => copyText($('#apoText').textContent, 'Copied');
  document.addEventListener('click', e => {
    const o = e.target.closest('[data-open]');
    if (o) api('open', { op: o.dataset.open });
  });
}
