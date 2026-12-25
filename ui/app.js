// Shared helpers, the server connection and every page except Sound and Color.
const $ = (s, e = document) => e.querySelector(s),
  $$ = (s, e = document) => [...e.querySelectorAll(s)];
const el = (t, c, m) => {
  const e = document.createElement(t);
  if (c) e.className = c;
  if (m !== undefined) e.textContent = m;
  return e;
};
const token = location.hash.slice(1),
  app = $('#app');
// S: full state from the server, L: the short live status, heat: the panel map
let S = null,
  L = null,
  heat = null,
  page = 'home',
  settingsTab = 'general',
  crossTab = 'app',
  cross = null,
  ownPng = null;
// 2.5 in English, 2,5 in Turkish
const num = (v, digits) => (S.cfg.lang === 'tr' ? v.toFixed(digits).replace('.', ',') : v.toFixed(digits));
const view = { half: false, zoom: 3, care: 'zones' };

// --- Server ---
let failures = 0;
async function api(op, body) {
  let r;
  try {
    r = await fetch('/api/' + op, {
      method: body ? 'POST' : 'GET',
      headers: { 'X-N': token },
      body: body && JSON.stringify(body),
    });
  } catch {
    if (++failures > 1) $('#closed').hidden = false;
    return null;
  }
  if (!r.ok) {
    if (r.status === 403) $('#closed').hidden = false;
    return null;
  }
  failures = 0;
  $('#closed').hidden = true;
  const j = await r.json();
  if (j && j.cfg) {
    S = j;
    if (j.error) toast(j.error);
    render();
  }
  return j;
}
let toastTimer;
function toast(m) {
  const t = $('#toast');
  t.textContent = m;
  t.classList.add('on');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => t.classList.remove('on'), 3400);
}
// While dragging, only the last value is sent.
const queues = {},
  busy = k => queues[k] && queues[k].on;
function send(k, f) {
  const q = (queues[k] ||= {});
  q.f = f;
  if (q.on) return;
  q.on = true;
  (async () => {
    while (q.f) {
      const g = q.f;
      q.f = null;
      await g();
    }
    q.on = false;
    render();
  })();
}

// --- Names ---
const NAMES = {
  pic: ['Entertain', 'Graphic', 'Eco', 'Game', 'RPG', 'RTS', 'FPS', 'Sports', 'Original', 'Custom'],
  eye: ['Off', 'Low', 'High'],
  sync: ['Off', 'On'],
  light: ['Off', 'On'],
  effect: ['Aurora', 'Rotating aurora', 'Comet', 'Static', 'Rainbow', 'Breathing'],
  tone: {
    1: 'sRGB',
    2: 'Panel native',
    3: '4000K',
    4: '5000K',
    5: '6500K',
    6: '7500K',
    7: '8200K',
    8: '9300K',
    9: '10000K',
    10: '11500K',
    11: 'Custom 1',
    12: 'Custom 2',
    13: 'Custom 3',
  },
  toneLevels: ['Cool', 'Standard', 'Warm 1', 'Warm 2', 'Natural'],
  aim: ['Off', 'A, blue', 'A, red', 'A, white', 'B, blue', 'B, red', 'B, white'],
};
const toneNames = () => ((S.vals.tone.opts || []).every(o => o <= 4) ? NAMES.toneLevels : NAMES.tone);
const nameOf = (k, v) => ((k === 'tone' ? toneNames() : NAMES[k]) || {})[v] ?? v;
// Samsung doesn't publish these, so they are marked until the first try works.
const UNPUBLISHED = ['pic', 'be', 'eye', 'sync'];
const SHORTCUTS = {
  panel: 'Open or close the panel',
  up: 'Brightness up',
  down: 'Brightness down',
  cross: 'Crosshair',
  mode: 'Next mode',
  black: 'Black screen',
  night: 'Night vision',
};

// --- Pages ---
const STAGE_PAGES = ['home', 'color', 'crosshair', 'care'];
function goTo(p, target) {
  page = p;
  $$('section').forEach(s => s.classList.toggle('on', s.id === p));
  $$('#nav>button').forEach(b => b.setAttribute('aria-current', b.dataset.p === p));
  app.classList.toggle('doc', !STAGE_PAGES.includes(p));
  app.classList.toggle('home', p === 'home');
  $$('#cards>*').forEach(d => (d.hidden = d.dataset.k !== p));
  $('#pageTitle').textContent = $(`#nav>button[data-p=${p}]`).textContent;
  moveNav();
  sweep();
  $('#main').scrollTop = 0;
  renderUnder();
  render();
  if (p === 'care') loadHeat();
  if (p === 'settings') loadLog();
  pollMeters();
  if (target) {
    const e = $(target, $('#' + p));
    if (e) {
      const d = e.closest('details');
      if (d) d.open = true;
      e.scrollIntoView({ block: 'center' });
      e.classList.remove('flash');
      void e.offsetWidth;
      e.classList.add('flash');
    }
  }
}
function moveNav() {
  const d = $(`#nav>button[data-p=${page}]`),
    i = $('#navMark');
  i.style.transform = `translateY(${d.offsetTop}px)`;
  i.style.height = d.offsetHeight + 'px';
}
addEventListener('resize', moveNav);
// A line runs across the small screen once: the picture changed.
function sweep() {
  const g = $('.glass');
  g.classList.remove('sweep');
  void g.offsetWidth;
  g.classList.add('sweep');
}
$$('#nav>button').forEach(b => b.insertAdjacentHTML('afterbegin', icon(b.dataset.p)));
$('#scan').innerHTML = icon('scan');
$('#nav').onclick = e => {
  const p = e.target.dataset.p;
  if (p) goTo(p);
};
$('#settingsTabs').onclick = e => {
  if (e.target.dataset.a) {
    settingsTab = e.target.dataset.a;
    renderSettings();
  }
};
const segment = (o, current, f) => {
  const d = el('div', 'seg');
  for (const [v, t] of o) {
    const b = el('button', v === current ? 'on' : '', t);
    b.setAttribute('aria-pressed', v === current);
    b.onclick = () => f(v);
    d.append(b);
  }
  return d;
};
function renderUnder() {
  const u = $('#under'),
    right = $('#headActions');
  u.replaceChildren();
  right.replaceChildren();
  if (!S) return;
  if (page === 'home') {
    const m = selected();
    if (m) right.append(el('span', 'dim', `${m.name}, ${m.w} x ${m.h}, ${m.hz} Hz${m.hdr === 2 ? ', HDR on' : ''}`));
    if (m && m.maxHz > m.hz + 1) {
      const b = el('button', 'btn small', `Switch to ${m.maxHz} Hz`);
      b.onclick = () => {
        settingsTab = 'general';
        goTo('settings', '#hz');
      };
      right.append(b);
    }
  } else if (page === 'color') {
    const k = smallButton('Compare', () => {
      view.half = !view.half;
      renderUnder();
      drawScene();
    });
    k.classList.toggle('on', view.half);
    k.setAttribute('aria-pressed', view.half);
    right.append(
      k,
      smallButton('Save this look', () => {
        $('#lookName').value = '';
        $('#lookDlg').showModal();
      }),
      smallButton('Reset', () => applyLook({})),
    );
  } else if (page === 'crosshair') {
    u.append(
      segment(
        [
          [1, 'Actual size'],
          [3, '3x'],
          [6, '6x'],
        ],
        view.zoom,
        v => {
          view.zoom = v;
          renderUnder();
          drawScene();
        },
      ),
    );
    if (crossTab === 'monitor') u.append(el('p', 'note', 'Just an example. The monitor draws the real shape.'));
  } else if (page === 'care') {
    const t = el('button', 'btn small', 'Burn-in test');
    t.onclick = startTest;
    u.append(
      segment(
        [
          ['zones', 'Current screen'],
          ['map', 'Panel map'],
        ],
        view.care,
        v => {
          view.care = v;
          renderUnder();
          loadHeat();
        },
      ),
      t,
    );
    if (view.care === 'map') {
      const p = el('p', 'note');
      p.id = 'heatNote';
      p.style.maxWidth = '60ch';
      u.append(p);
      showHeat();
    }
  }
}

// --- Panel map ---
async function loadHeat() {
  if (page === 'care' && view.care === 'map') {
    heat = await api('heat');
    showHeat();
  }
  drawScene();
}
function showHeat() {
  const p = $('#heatNote');
  if (!p) return;
  if (!heat || heat.hours < 0.02) {
    p.textContent = S.cfg.map
      ? 'Nothing here yet. The parts of the panel that work the hardest show up while Nitdeck runs.'
      : 'The map is off. You can turn it on in the list on the right.';
    return;
  }
  const time = heat.hours < 1 ? `${Math.round(heat.hours * 60)} min` : `${num(heat.hours, 1)} h`,
    where = heat.bar ? 'the bottom strip' : `the ${heat.zone} of the screen`,
    advice = heat.bar && !S.barHidden ? ' Hiding or dimming the taskbar helps.' : '';
  p.textContent = `Watched for ${time}. The most used part is ${where}, ${num(heat.ratio, 1)} times the average.${advice} Games and full screen videos aren't counted.`;
  const b = el('button', 'btn small', 'Reset the map');
  b.onclick = async () => {
    await api('heatreset', {});
    loadHeat();
  };
  p.append(' ', b);
}

// --- Stage ---
const screenEl = $('#screen'),
  screenCtx = screenEl.getContext('2d', { willReadFrequently: true });
const selected = () => S && S.monitors.find(m => m.id === S.selected),
  calm = matchMedia('(prefers-reduced-motion:reduce)');
const briRatio = () => {
  const b = S && S.vals.bri;
  return b ? b.v / b.max : 0.6;
};
const moving = () => S && S.cfg.fx && !calm.matches && !S.guard;
function drawScene(t = 0) {
  if (!S || !STAGE_PAGES.includes(page)) return;
  const c = S.cfg;
  if (page === 'home') drawShowcase(screenCtx, t || performance.now(), briRatio(), c.curve.warm, moving());
  if (page === 'color') {
    const scene = getScene(c.nightOn ? 'street' : 'field'),
      light = 0.25 + 0.75 * briRatio(),
      seen = seenCurve(c),
      x = view.half ? W / 2 : 0;
    applyLUT(screenCtx, scene, curveLUT({}, light), 0, x);
    applyLUT(screenCtx, scene, curveLUT(seen, light), x, W, seen);
    if (view.half) {
      screenCtx.fillStyle = '#fff';
      screenCtx.fillRect(x - 1, 0, 2, H);
    }
  }
  if (page === 'crosshair' && cross) {
    const aim = crossTab === 'monitor';
    drawRange(
      screenCtx,
      aim ? aimSample() : cross,
      aim ? 1 : c.cross.alpha / 100,
      view.zoom,
      aim ? null : ownPng,
      aim ? 0 : c.cross.x,
      aim ? 0 : c.cross.y,
    );
  }
  if (page === 'care')
    if (view.care === 'zones') drawZones(screenCtx, L && L.live, c);
    else if (heat) drawHeat(screenCtx, heat);
    else screenCtx.clearRect(0, 0, W, H);
}
const aimSample = () => {
  const s = (S.vals.aim && S.vals.aim.v) || S.cfg.aim.style,
    r = ['3b7bff', 'ff2d3d', 'ffffff'][(s - 1) % 3];
  return parseCode(`N1;plus;8;4;2;0;0;0;${r}`);
};
let lastFrame = 0;
(function loop(t) {
  requestAnimationFrame(loop);
  if (document.hidden || page !== 'home' || !moving() || t - lastFrame < 32) return;
  lastFrame = t;
  drawScene(t);
})(0);
$('#stage').onpointermove = e => {
  if (!moving()) return;
  const r = $('#stage').getBoundingClientRect(),
    w = $('#twin');
  w.style.setProperty('--ry', ((e.clientX - r.left) / r.width - 0.5) * 9 + 'deg');
  w.style.setProperty('--rx', (0.5 - (e.clientY - r.top) / r.height) * 6 + 'deg');
};
$('#stage').onpointerleave = () => {
  $('#twin').style.setProperty('--rx', '0deg');
  $('#twin').style.setProperty('--ry', '0deg');
};

// --- Brightness steps ---
const ramp = $('#ramp'),
  RAMP_STEPS = 50;
for (let i = 0; i < RAMP_STEPS; i++) {
  const b = el('i');
  b.style.height = 20 + (80 * i) / RAMP_STEPS + '%';
  ramp.append(b);
}
function setBri(v, write) {
  const b = S.vals.bri;
  if (!b) return;
  v = Math.max(0, Math.min(b.max, Math.round(v)));
  if (write && v === b.v) return;
  b.v = v;
  if (write) send('v-bri', () => api('set', { k: 'bri', v }));
  drawRamp();
  renderValues();
  drawScene();
}
function drawRamp() {
  const b = S.vals.bri,
    k = b ? b.v / b.max : 0;
  app.style.setProperty('--b', k);
  $('#briN').textContent = b ? b.v : S.scanned && !S.scanning ? 'n/a' : '--';
  $('#briM').textContent = b ? '/ ' + b.max : '';
  $$('i', ramp).forEach((e, i) => e.classList.toggle('on', !!b && i < Math.round(k * RAMP_STEPS)));
  ramp.setAttribute('aria-valuemin', 0);
  ramp.setAttribute('aria-valuemax', b ? b.max : 0);
  ramp.setAttribute('aria-valuenow', b ? b.v : 0);
  ramp.setAttribute('aria-disabled', !b);
}
const dragBri = e => {
  const r = ramp.getBoundingClientRect();
  setBri(((e.clientX - r.left) / r.width) * S.vals.bri.max, true);
};
ramp.onpointerdown = e => {
  if (S && S.vals.bri) {
    ramp.setPointerCapture(e.pointerId);
    dragBri(e);
  }
};
ramp.onpointermove = e => {
  if (ramp.hasPointerCapture(e.pointerId)) dragBri(e);
};
const wheelBri = e => {
  if (S && S.vals.bri) {
    e.preventDefault();
    setBri(S.vals.bri.v + (e.deltaY < 0 ? 1 : -1) * Math.max(1, S.vals.bri.max / 50), true);
  }
};
ramp.addEventListener('wheel', wheelBri, { passive: false });
$('.num').addEventListener('wheel', wheelBri, { passive: false });
ramp.onkeydown = e => {
  const b = S && S.vals.bri,
    d = { ArrowUp: 1, ArrowRight: 1, ArrowDown: -1, ArrowLeft: -1, PageUp: 5, PageDown: -5, Home: -999, End: 999 }[
      e.key
    ];
  if (b && d) {
    e.preventDefault();
    setBri(b.v + d, true);
  }
};

// --- Inputs ---
const fillTrack = i => i.style.setProperty('--p', ((i.value - i.min) / (i.max - i.min || 1)) * 100 + '%');
const showValue = (i, m) => {
  fillTrack(i);
  const o = i.nextElementSibling;
  if (o && o.tagName === 'OUTPUT') o.textContent = m;
};
const withUnit = i => i.value + (i.dataset.u || '');
$$('[data-val]').forEach(i => {
  i.min = 0;
  i.oninput = () => {
    const k = i.dataset.val,
      v = +i.value;
    if (k === 'bri') return setBri(v, true);
    S.vals[k].v = v;
    showValue(i, v);
    send('v-' + k, () => api('set', { k, v }));
  };
});
$$('[data-curve]').forEach(
  i =>
    (i.oninput = () => {
      S.cfg.curve[i.dataset.curve] = +i.value;
      renderCurve();
      drawScene();
      if (page === 'color') renderColor();
      const c = { ...S.cfg.curve };
      send('curve', () => api('curve', { cfg: c }));
    }),
);
$$('[data-cfg]').forEach(
  i =>
    (i.oninput = () => {
      const k = i.dataset.cfg,
        v = i.type === 'checkbox' ? i.checked : +i.value;
      S.cfg[k] = v;
      renderCfg();
      drawScene();
      send('c-' + k, () => api('cfg', { cfg: { [k]: v } }));
    }),
);
$$('[data-hold]').forEach(b => {
  let z;
  const press = () => {
      b.classList.add('hold');
      z = setTimeout(async () => {
        b.classList.remove('hold');
        const r = await api('factory', { v: +b.dataset.hold });
        if (r && !r.error) toast('Colors are back to factory settings');
      }, 1000);
    },
    release = () => {
      clearTimeout(z);
      if (b.classList.contains('hold')) {
        b.classList.remove('hold');
        toast("This can't be undone. Hold for 1 second to confirm.");
      }
    };
  b.onpointerdown = press;
  b.onpointerup = b.onpointerleave = release;
  b.onkeydown = e => {
    if (e.key === 'Enter' && !e.repeat && !b.classList.contains('hold')) press();
  };
  b.onkeyup = e => {
    if (e.key === 'Enter') release();
  };
});
function renderCurve() {
  $$('[data-curve]').forEach(i => {
    const k = i.dataset.curve,
      v = S.cfg.curve[k];
    if (!busy('curve') || document.activeElement !== i) i.value = v;
    showValue(i, valueText(k, v));
  });
}
function renderCfg() {
  $$('[data-cfg]').forEach(i => {
    const k = i.dataset.cfg,
      v = S.cfg[k];
    if (i.type === 'checkbox') i.checked = v;
    else {
      if (!busy('c-' + k)) i.value = v;
      showValue(i, withUnit(i));
    }
  });
}
function renderValues() {
  $$('[data-val]').forEach(i => {
    const k = i.dataset.val,
      v = S.vals[k];
    i.disabled = !v || v.off;
    if (!v) {
      showValue(i, 'n/a');
      return;
    }
    i.max = v.max;
    if (!busy('v-' + k) || document.activeElement !== i) i.value = v.v;
    showValue(i, v.off ? 'Locked' : v.v);
  });
  $$('[data-need]').forEach(d => {
    const k = d.dataset.need,
      v = S.vals[k];
    d.hidden = !v || v.proof === 'no';
    if (!v) return;
    const h = $('h3', d);
    $('.untried', h)?.remove();
    if (UNPUBLISHED.includes(k) && !v.proof) h.append(el('span', 'untried', 'not tested yet'));
  });
  $$('[data-seg]').forEach(d => {
    const k = d.dataset.seg,
      v = S.vals[k];
    if (!v) return;
    const l = v.opts || Array.from({ length: v.max + 1 }, (_, i) => i);
    d.replaceChildren(
      ...l.map(o => {
        const b = el('button', !v.off && v.v === o ? 'on' : '', nameOf(k, o));
        b.disabled = v.off;
        b.setAttribute('aria-pressed', v.v === o);
        b.onclick = () => {
          v.v = o;
          renderValues();
          send('v-' + k, () => api('set', { k, v: o }));
        };
        return b;
      }),
    );
  });
  $('#factory').hidden = !S.codes.includes('08');
}
async function tryWide() {
  toast('Trying, the screen may flicker');
  const r = await api('wide', { on: true });
  if (r && !r.error) toast('New settings unlocked');
}
document.addEventListener('click', e => {
  if (e.target.closest('[data-wide]')) tryWide();
  const c = e.target.closest('[data-care]');
  if (c) careAction(c.dataset.care);
});
$('#narrow').onclick = async () => {
  const r = await api('wide', { on: false });
  if (r && !r.error) toast('Back to how it was');
};

// --- Breaks ---
const duration = s => {
  s = Math.max(0, s);
  const h = Math.floor(s / 3600),
    m = Math.floor((s % 3600) / 60);
  return h ? `${h} h ${m} min` : `${m} min`;
};
async function careAction(op) {
  const r = await api('care', { op });
  if (r && !r.error) {
    if (op === 'done') toast('Timer reset');
    if (op === 'snooze') toast('Will remind you in 1 hour');
  }
}
function renderBreak() {
  const c = S.cfg,
    use = (L || S).use || 0,
    st = c.careHours * 3600,
    next = (L || S).next || st,
    left = next - use;
  $('#breakDue').hidden = !c.care || left > 0;
  $$('[data-left]').forEach(
    e =>
      (e.textContent = c.care
        ? left > 0
          ? `Next break in ${duration(left)}`
          : 'Time for a break'
        : 'Reminder is off'),
  );
}

// --- Modes ---
let renaming = -1;
// The setting that says the most about a mode, shown under its name.
function modeNote(m) {
  const { black, lift, sat, warm } = m.curve;
  if (m.bri >= 0) return `Brightness ${m.bri}%`;
  if (black) return `Dark +${black}`;
  if (lift) return `Night vision +${lift}`;
  if (sat !== 100) return `Color ${sat}%`;
  if (warm) return warm > 0 ? `Warm ${warm}` : `Cool ${-warm}`;
  return m.pic >= 0 && S.vals.pic ? NAMES.pic[m.pic] : '';
}
function renderModes() {
  const c = S.cfg,
    active = L ? L.active : c.active;
  $('#modes').replaceChildren(
    ...c.modes.map((m, i) => {
      const d = el('div', 'tile' + (active === i ? ' on' : ''));
      d.style.setProperty('--b', m.bri < 0 ? 0.3 : m.bri / 100);
      const g = el('button', 'go');
      g.setAttribute('aria-pressed', active === i);
      g.innerHTML = icon('m' + i);
      g.append(el('b', '', m.name), el('span', '', modeNote(m)));
      g.onclick = () => api('mode', { i });
      const a = el('button', 'edit');
      a.innerHTML = icon('edit');
      a.title = 'Save or rename';
      a.setAttribute('aria-label', `Edit the mode ${m.name}`);
      a.onclick = () => {
        renaming = i;
        $('#modeName').value = m.name;
        $('#modeDlg').showModal();
        $('#modeName').select();
      };
      d.append(g, a);
      return d;
    }),
  );
}
$('#modeDlg').onclose = async () => {
  const d = $('#modeDlg'),
    v = d.returnValue,
    i = renaming,
    name = $('#modeName').value.trim();
  d.returnValue = '';
  if (v !== 'ok' && v !== 'save') return;
  if (name && name !== S.cfg.modes[i].name) await api('rename', { i, name });
  if (v === 'save') {
    const r = await api('savemode', { i });
    if (r && !r.error) toast(`Current settings saved to ${S.cfg.modes[i].name}`);
  }
};

// --- Crosshair ---
$('#crossTabs').onclick = e => {
  if (e.target.dataset.t) {
    crossTab = e.target.dataset.t;
    renderUnder();
    renderCross();
    drawScene();
  }
};
const CROSS_COLORS = ['00ff66', '00ffff', 'ff2d4a', 'ffe600', 'ff4dff', 'ffffff'];
$('#shapes').append(
  ...Object.entries(SHAPES).map(([k, t]) => {
    const b = el('button', '', t);
    b.dataset.v = k;
    b.onclick = () => changeCross({ shape: k });
    return b;
  }),
);
CROSS_COLORS.forEach(r => {
  const b = el('button');
  b.style.setProperty('--c', '#' + r);
  b.dataset.v = r;
  b.setAttribute('aria-label', `Color ${r}`);
  b.onclick = () => changeCross({ color: r });
  $('#crossColors').append(b);
});
const customColor = el('input');
customColor.type = 'color';
customColor.setAttribute('aria-label', 'Another color');
customColor.oninput = () => changeCross({ color: customColor.value.slice(1) });
$('#crossColors').append(customColor);
$$('[data-x]').forEach(i => (i.oninput = () => changeCross({ [i.dataset.x]: +i.value })));
CROSS_PRESETS.forEach(k => {
  const b = el('button'),
    c = makeCanvas(96, 96);
  b.dataset.v = k;
  b.setAttribute('aria-label', `Crosshair preset: ${SHAPES[parseCode(k).shape]}`);
  drawCross(c.getContext('2d'), 48, 48, 2, parseCode(k));
  b.append(c);
  b.onclick = () => {
    cross = parseCode(k);
    sendCross();
  };
  $('#presets').append(b);
});
function changeCross(o) {
  ownPng = null;
  cross = { ...cross, ...o };
  if (cross.shape === 'dot' && !cross.dot) cross.dot = 4;
  if (cross.shape === 'ring' && cross.ring < 3) cross.ring = 12;
  sendCross();
}
function sendCross() {
  ownPng = null;
  const k = formatCode(cross),
    p = crossPNG(cross);
  S.cfg.cross.code = k;
  renderCross();
  drawScene();
  send('cross', () => api('cross', { name: k, png: p }));
}
const setCross = o => {
  Object.assign(S.cfg.cross, o);
  renderCross();
  drawScene();
  const c = { ...o };
  send('cross-' + Object.keys(o)[0], () => api('cfg', { cfg: { cross: c } }));
};
$('#alpha').oninput = e => setCross({ alpha: +e.target.value });
$('#crossOn').onchange = e => setCross({ on: e.target.checked });
$('#nudge').onclick = e => {
  const d = e.target.dataset.d;
  if (!d) return;
  const [x, y] = d.split(',').map(Number),
    c = S.cfg.cross;
  setCross(x || y ? { x: c.x + x, y: c.y + y } : { x: 0, y: 0 });
};
$('#crossTest').onclick = async () => {
  const r = await api('crosstest', {});
  if (r && !r.error) toast('Look at the center of the screen');
};
$('#crossCopy').onclick = () => copyText($('#crossCode').value, 'Code copied');
$('#crossApply').onclick = () => {
  const k = parseCode($('#crossCode').value);
  if (!k) return toast("That isn't a crosshair code. It should start with N1;");
  cross = k;
  sendCross();
  toast('Crosshair applied');
};
$('#png').onchange = e => {
  const f = e.target.files[0];
  e.target.value = '';
  if (!f) return;
  const r = new FileReader();
  r.onload = () => {
    const i = new Image();
    i.onload = async () => {
      if (i.width > 512 || i.height > 512) return toast('The image can be at most 512 x 512');
      const j = await api('cross', { name: 'png', png: r.result.split(',')[1] });
      if (j && !j.error) {
        ownPng = i;
        drawScene();
        toast('Your crosshair is loaded');
      }
    };
    i.onerror = () => toast("That file isn't a PNG");
    i.src = r.result;
  };
  r.readAsDataURL(f);
};
$('#aimPad').onclick = async e => {
  const v = e.target.dataset.v;
  if (v === undefined) return;
  if (v === 'c') {
    const s = S.vals.aim.v || S.cfg.aim.style;
    await api('set', { k: 'aim', v: 7 });
    await api('set', { k: 'aim', v: s });
  } else send('aim', () => api('aim', { op: 'move', v: +v }));
};
$('#aimAuto').onchange = e => {
  S.cfg.aim.auto = e.target.checked;
  api('cfg', { cfg: { aim: { auto: e.target.checked } } });
};
let pngLoaded = false;
function renderCross() {
  const c = S.cfg.cross,
    png = c.code === 'png';
  if (!busy('cross')) cross = parseCode(c.code) || cross || parseCode(CROSS_PRESETS[0]);
  if (png && !ownPng && !pngLoaded) {
    pngLoaded = true;
    api('crosspng').then(j => {
      if (j && j.png) {
        const i = new Image();
        i.onload = () => {
          ownPng = i;
          drawScene();
        };
        i.src = 'data:image/png;base64,' + j.png;
      }
    });
  }
  $$('#crossTabs button').forEach(b => b.setAttribute('aria-selected', b.dataset.t === crossTab));
  const v = S.vals.aim,
    available = v && v.proof !== 'no';
  $$('[data-tab]').forEach(d => (d.hidden = d.dataset.tab !== crossTab));
  if (crossTab === 'monitor') {
    $('#aimVar').hidden = !available;
    $('#aimManual').hidden = !!available;
  }
  $$('#shapes button').forEach(b => b.classList.toggle('on', !png && b.dataset.v === cross.shape));
  $$('#crossColors button').forEach(b => b.classList.toggle('on', !png && b.dataset.v === cross.color));
  customColor.value = '#' + cross.color;
  $$('#presets button').forEach(b => b.classList.toggle('on', b.dataset.v === c.code));
  $('#crosshair [data-c=out] h3').textContent = cross.shape === 'holo' ? 'Glow' : 'Black outline';
  const uses = SHAPE_USES[cross.shape].split(' ');
  $$('[data-c]').forEach(d => (d.hidden = !uses.includes(d.dataset.c)));
  $$('[data-x]').forEach(i => {
    i.value = cross[i.dataset.x];
    showValue(i, cross[i.dataset.x]);
  });
  const alpha = $('#alpha');
  if (!busy('cross-alpha')) alpha.value = c.alpha;
  showValue(alpha, `${alpha.value}%`);
  $('#offset').textContent = c.x || c.y ? `${c.x} px right, ${c.y} px down` : 'Centered';
  if (document.activeElement !== $('#crossCode')) $('#crossCode').value = png ? translate('Your own image') : c.code;
  $('#crossOn').checked = c.on;
  $('#crossNote').textContent =
    `${S.cfg.keys.cross.label} turns it on and off in a game. The game has to run in a borderless window.`;
  if (available) {
    $('#aimSeg').replaceChildren(
      ...NAMES.aim.map((t, i) => {
        const b = el('button', v.v === i ? 'on' : '', t);
        b.onclick = async () => {
          if (i) await api('cfg', { cfg: { aim: { style: i } } });
          send('aim', () => api('set', { k: 'aim', v: i }));
        };
        return b;
      }),
    );
    $('#aimAuto').checked = S.cfg.aim.auto;
  }
}

// --- Games ---
$('#gameSearch').oninput = () => renderGames();
function row(name, sub, ...right) {
  const d = el('div'),
    n = el('div', 'name');
  n.append(el('span', '', name));
  if (sub) n.append(el('small', sub.length > 60 ? 'wrap' : '', sub));
  d.append(n, ...right);
  return d;
}
const toggle = (on, name, f, locked) => {
  const i = el('input', 'switch');
  i.type = 'checkbox';
  i.checked = on;
  i.disabled = !!locked;
  i.setAttribute('aria-label', name);
  i.onchange = () => f(i.checked);
  return i;
};
const smallButton = (t, f) => {
  const b = el('button', 'btn small', t);
  b.onclick = f;
  return b;
};
const gameName = e =>
  (S.games.find(g => g.exe === e) || {}).name ||
  (S.cfg.rules || []).find(r => r.exe === e)?.name ||
  e.replace(/\.exe$/, '');
function renderGames() {
  const l = $('#games'),
    query = $('#gameSearch').value.toLowerCase(),
    groups = new Map();
  for (const g of S.games) {
    if (query && !(g.name + g.exe).toLowerCase().includes(query)) continue;
    const k = g.kind + g.name;
    groups.has(k) ? groups.get(k).exes.push(g.exe) : groups.set(k, { ...g, exes: [g.exe] });
  }
  const order = ['Added by you', 'Riot', 'Easy Anti-Cheat', 'BattlEye', 'Other'],
    out = [];
  for (const k of order) {
    const b = [...groups.values()].filter(g => g.kind === k);
    if (!b.length) continue;
    out.push(el('h3', '', k === 'Riot' ? "Riot, protection can't be turned off" : k));
    for (const g of b) {
      const s = [
        toggle(
          g.on,
          `${g.name} protection`,
          async on => {
            for (const exe of g.exes) await api('guard', { exe, on });
          },
          g.lock,
        ),
      ];
      if (g.user) s.unshift(smallButton('Delete', () => api('guard', { exe: g.exe, op: 'remove' })));
      out.push(row(g.name, g.exe, ...s));
    }
  }
  l.replaceChildren(
    ...(out.length ? out : [el('p', 'empty', 'No game by that name. Start the game and add it above.')]),
  );
  $('#guardNote').textContent = S.guard
    ? `${S.guard} is running. Nitdeck isn't drawing anything on the screen.`
    : 'While one of these runs, Nitdeck draws nothing on the screen and turns its color filter off.';
  const r = S.cfg.rules || [];
  $('#rules').replaceChildren(
    ...(r.length
      ? r.map((x, i) => {
          const s = el('select');
          s.setAttribute('aria-label', `${x.name} mode`);
          S.cfg.modes.forEach((m, k) => s.append(new Option(m.name, k, false, k === x.mode)));
          s.onchange = () => {
            const y = r.slice();
            y[i] = { ...x, mode: +s.value };
            api('cfg', { cfg: { rules: y } });
          };
          const q = el('select');
          q.setAttribute('aria-label', `${x.name} resolution`);
          q.append(new Option('Keep the resolution', ''));
          const modes = ((selected() || {}).modes || [])
            .map(v => v.split(/[x@]/).map(Number))
            .sort((a, b) => b[0] - a[0] || b[1] - a[1] || b[2] - a[2]);
          modes.forEach(([w, h, z]) => q.append(new Option(`${w} x ${h}, ${z} Hz`, `${w}x${h}@${z}`)));
          if (x.res && !modes.some(v => `${v[0]}x${v[1]}@${v[2]}` === x.res)) q.append(new Option(x.res, x.res));
          q.value = x.res || '';
          q.onchange = () => {
            const y = r.slice();
            y[i] = { ...x, res: q.value };
            api('cfg', { cfg: { rules: y } });
          };
          return row(
            x.name || x.exe,
            x.exe,
            s,
            q,
            smallButton('Delete', () => api('cfg', { cfg: { rules: r.filter((_, k) => k !== i) } })),
          );
        })
      : [el('p', 'empty', 'No rules yet.')]),
  );
  const apps = S.cfg.cross.apps || [];
  $('#crossApps').replaceChildren(
    ...(apps.length
      ? apps.map(e =>
          row(
            gameName(e),
            e,
            smallButton('Remove', () => api('app', { exe: e, on: false })),
          ),
        )
      : [el('p', 'empty', 'No games yet.')]),
  );
  $('#crossAppsNote').textContent = `Pressing ${S.cfg.keys.cross.label} in a game adds it here too.`;
}
let pickFor = '';
const PICK_TITLES = {
  guard: 'Pick a game to protect',
  rule: 'Pick a game for the rule',
  app: 'Pick a game for the crosshair',
};
async function openPicker(t) {
  pickFor = t;
  $('#pickerTitle').textContent = PICK_TITLES[t];
  $('#pickerExe').value = '';
  $('#pickerList').replaceChildren(el('p', 'empty', 'Searching'));
  $('#picker').showModal();
  const l = (await api('apps')) || [];
  $('#pickerList').replaceChildren(
    ...(l.length
      ? l.map(a => {
          const d = el('div'),
            b = el('button', 'name');
          b.append(el('span', '', a.title), el('small', '', a.exe));
          b.onclick = () => finishPick(a.exe, a.title);
          d.append(b);
          return d;
        })
      : [el('p', 'empty', 'No open programs found. You can type the name below.')]),
  );
}
async function finishPick(exe, name) {
  exe = exe.trim().toLowerCase();
  if (!exe.endsWith('.exe')) return toast('The name has to end with .exe');
  const fullName =
    gameName(exe) !== exe.replace(/\.exe$/, '') ? gameName(exe) : (name || exe.replace(/\.exe$/, '')).slice(0, 60);
  let r;
  if (pickFor === 'guard') r = await api('guard', { exe, name: fullName, op: 'add' });
  if (pickFor === 'rule')
    r = await api('cfg', {
      cfg: { rules: [...(S.cfg.rules || []).filter(x => x.exe !== exe), { exe, name: fullName, mode: 0 }] },
    });
  if (pickFor === 'app') {
    r = await api('app', { exe, on: true });
    if (r && !r.error) r = await api('cfg', { cfg: { cross: { on: true } } });
  }
  if (r && !r.error) $('#picker').close();
}
$$('[data-pick]').forEach(b => (b.onclick = () => openPicker(b.dataset.pick)));
$('#pickerClose').onclick = () => $('#picker').close();
$('#pickerAdd').onclick = () => finishPick($('#pickerExe').value);
$('#pickerExe').onkeydown = e => {
  if (e.key === 'Enter') {
    e.preventDefault();
    finishPick($('#pickerExe').value);
  }
};

// --- Settings ---
$('#auto').onchange = e => api('autostart', { on: e.target.checked });
$('#dark').onchange = e => api('dark', { on: e.target.checked });
$('#hideBar').onchange = e => api('bar', { on: e.target.checked });
const toMinutes = v => {
    const [h, m] = v.split(':').map(Number);
    return h * 60 + m;
  },
  toClock = d => String(Math.floor(d / 60)).padStart(2, '0') + ':' + String(d % 60).padStart(2, '0');
const sendNight = () => {
  const n = S.cfg.night,
    y = {
      on: $('#schedOn').checked,
      from: $('#schedFrom').value ? toMinutes($('#schedFrom').value) : n.from,
      to: $('#schedTo').value ? toMinutes($('#schedTo').value) : n.to,
      mode: +$('#schedMode').value,
    };
  api('cfg', { cfg: { night: y } });
};
['#schedOn', '#schedFrom', '#schedTo', '#schedMode'].forEach(s => ($(s).onchange = sendNight));
$('#samsung').onclick = e => {
  const v = e.target.dataset.v;
  if (v) api('cfg', { cfg: { samsung: v } });
};
$('#hzKeep').onclick = async () => {
  const r = await api('hz', { on: true });
  if (r && !r.error) toast('Refresh rate kept');
};
const modeCode = () =>
  'N4;' +
  S.cfg.modes
    .map(m =>
      [
        encodeURIComponent(m.name),
        m.bri,
        m.con,
        m.sharp,
        m.pic,
        m.be,
        ...Object.keys(NEUTRAL).map(k => m.curve[k]),
      ].join(','),
    )
    .join('|');
function parseModes(s) {
  s = s.trim();
  if (!s.startsWith('N4;')) return null;
  const keys = Object.keys(NEUTRAL);
  try {
    const l = s
      .slice(3)
      .split('|')
      .map(p => {
        const [name, ...rest] = p.split(','),
          nums = rest.map(Number),
          [bri, con, sharp, pic, be, ...curve] = nums;
        if (curve.length !== keys.length || !nums.every(Number.isInteger)) throw 0;
        return {
          name: decodeURIComponent(name),
          bri,
          con,
          sharp,
          pic,
          be,
          curve: Object.fromEntries(keys.map((k, i) => [k, curve[i]])),
        };
      });
    return l.length === 5 ? l : null;
  } catch {
    return null;
  }
}
$('#modeCopy').onclick = () => copyText(modeCode(), 'Code copied');
$('#modeApply').onclick = async () => {
  const l = parseModes($('#modeCode').value);
  if (!l) return toast("That isn't a mode code. It should start with N4;");
  const r = await api('modes', { modes: l });
  if (r && !r.error) toast('Modes loaded');
};
async function copyText(t, m) {
  try {
    await navigator.clipboard.writeText(t);
  } catch {
    const a = el('textarea');
    a.value = t;
    document.body.append(a);
    a.select();
    document.execCommand('copy');
    a.remove();
  }
  toast(m);
}
$('#diagCopy').onclick = () => copyText($('#diag').textContent, 'Diagnostics copied');
$('#quit').onclick = () => {
  if (confirm(translate('Quit Nitdeck? Dimming and reminders stop. Settings already on the monitor stay.')))
    api('quit', {});
};
let logText = '';
async function loadLog() {
  try {
    logText = await (await fetch('/api/log', { headers: { 'X-N': token } })).text();
  } catch {}
  renderDiag();
}
function renderDiag() {
  const m = selected();
  $('#diag').textContent = [
    `Nitdeck ${S.version}`,
    m
      ? `${m.name} (${m.edid.maker} ${m.edid.product.toString(16)}, ${m.edid.year || '?'}), ${m.w}x${m.h}, ${m.hz}/${m.maxHz} Hz, HDR ${['unknown', 'off', 'on'][m.hdr]}`
      : 'No monitor',
    'Values: ' +
      Object.entries(S.vals)
        .map(([k, v]) => `${k}=${v.v}/${v.max}${v.off ? ' locked' : ''}${v.proof ? ' ' + v.proof : ''}`)
        .join(', '),
    'Codes: ' + S.codes.sort().join(' '),
    S.badKeys && S.badKeys.length ? 'Shortcuts taken by other programs: ' + S.badKeys.join(', ') : '',
    '',
    logText,
  ].join('\n');
}
let listening = null;
const KEY_NAMES = {
  32: 'Space',
  33: 'PgUp',
  34: 'PgDn',
  35: 'End',
  36: 'Home',
  37: 'Left',
  38: 'Up',
  39: 'Right',
  40: 'Down',
  45: 'Insert',
  46: 'Delete',
  106: 'Num *',
  107: 'Num +',
  109: 'Num -',
  111: 'Num /',
};
const keyName = k =>
  (k >= 65 && k <= 90) || (k >= 48 && k <= 57)
    ? String.fromCharCode(k)
    : k >= 112 && k <= 135
      ? 'F' + (k - 111)
      : k >= 96 && k <= 105
        ? 'Num ' + (k - 96)
        : KEY_NAMES[k];
addEventListener(
  'keydown',
  async e => {
    if (!listening) return;
    e.preventDefault();
    e.stopPropagation();
    if ([16, 17, 18, 91, 92, 225].includes(e.keyCode)) return;
    const id = listening;
    if (e.key === 'Escape') {
      listening = null;
      return renderKeys();
    }
    const t = keyName(e.keyCode);
    if (!t) return toast("That key can't be a shortcut");
    const mods = e.altKey * 1 + e.ctrlKey * 2 + e.shiftKey * 4 + e.metaKey * 8;
    listening = null;
    const r = await api('key', {
      k: id,
      mods,
      vk: e.keyCode,
      label: [e.ctrlKey && 'Ctrl', e.altKey && 'Alt', e.shiftKey && 'Shift', e.metaKey && 'Win', t]
        .filter(Boolean)
        .join(' + '),
    });
    if (r && !r.error) toast('Shortcut changed');
  },
  true,
);
function renderKeys() {
  $('#keys').replaceChildren(
    ...Object.entries(SHORTCUTS).map(([id, name]) => {
      const k = S.cfg.keys[id],
        taken = (S.badKeys || []).includes(id),
        b = el(
          'button',
          'btn small keycap' + (listening === id ? ' listening' : ''),
          listening === id ? 'Press keys' : k.label,
        );
      b.title = 'Click to change';
      b.onclick = () => {
        listening = listening === id ? null : id;
        renderKeys();
      };
      return row(name, taken ? 'Taken by another program, change it' : '', b);
    }),
  );
}
function renderSettings() {
  $$('#settingsTabs button').forEach(b => b.setAttribute('aria-selected', b.dataset.a === settingsTab));
  $$('[data-at]').forEach(d => (d.hidden = d.dataset.at !== settingsTab));
  $('#schedTimes').hidden = !S.cfg.night.on;
  renderGames();
  const c = S.cfg,
    m = selected();
  $('#auto').checked = S.autostart;
  $('#schedOn').checked = c.night.on;
  for (const [s, v] of [
    ['#schedFrom', toClock(c.night.from)],
    ['#schedTo', toClock(c.night.to)],
  ])
    if (document.activeElement !== $(s)) $(s).value = v;
  $('#schedMode').replaceChildren(...c.modes.map((x, i) => new Option(x.name, i, false, i === c.night.mode)));
  $$('#samsung button').forEach(b => b.classList.toggle('on', b.dataset.v === c.samsung));
  if (document.activeElement !== $('#modeCode')) $('#modeCode').value = modeCode();
  const waiting = L ? L.hzWait : S.hzWait;
  $('#hzNote').textContent =
    !m || !m.rates
      ? "Couldn't read the refresh rates."
      : m.maxHz > m.hz + 1 && !waiting
        ? `${m.hz} Hz now. Your monitor can do ${m.maxHz} Hz.`
        : `${m.hz} Hz now.`;
  $('#hz').replaceChildren(
    ...((m && m.rates) || []).map(r => {
      const b = el('button', r === m.hz ? 'on' : '', r + ' Hz');
      b.onclick = () => {
        if (r !== m.hz) api('hz', { v: r });
      };
      return b;
    }),
  );
  $('#hzAsk').hidden = !waiting;
  renderKeys();
  renderDiag();
}
$('#tipOk').onclick = async () => {
  if (S.store) await api('open', { op: 'startup' });
  else await api('autostart', { on: true });
  if (!S.store) toast('Nitdeck will start with Windows');
  api('cfg', { cfg: { welcomed: true } });
};
$('#tipNo').onclick = () => api('cfg', { cfg: { welcomed: true } });

// --- Burn-in test ---
const TEST_COLORS = ['#fff', '#808080', '#0d0d0d', '#f00', '#0f0', '#00f', '#000'],
  testEl = $('#test');
let testStep = 0;
function startTest() {
  testStep = 0;
  testEl.style.background = TEST_COLORS[0];
  testEl.hidden = false;
  document.documentElement.requestFullscreen().catch(() => {});
  toast(
    'Click: next color. Esc: exit. A mark that stays in the same place is in the panel. One you still see with the screen off is on the surface.',
  );
}
testEl.onclick = () => {
  if (++testStep >= TEST_COLORS.length) return endTest();
  testEl.style.background = TEST_COLORS[testStep];
  $('#toast').classList.remove('on');
};
const endTest = () => {
  testEl.hidden = true;
  if (document.fullscreenElement) document.exitFullscreen();
};
document.onfullscreenchange = () => {
  if (!document.fullscreenElement) testEl.hidden = true;
};
addEventListener('keydown', e => {
  if (!testEl.hidden) {
    if (e.key === 'Escape') endTest();
    if (e.key === ' ' || e.key === 'ArrowRight') testEl.onclick();
  }
});

// --- Rendering ---
const ACCENTS = [
  ['4db5ff', 'Ice blue'],
  ['5ad6a0', 'Green'],
  ['e8b96a', 'Gold'],
  ['b9a1ff', 'Purple'],
  ['e9ecf1', 'White'],
];
$('#accents').append(
  ...ACCENTS.map(([k, name]) => {
    const b = el('button');
    b.dataset.v = k;
    b.title = name;
    b.setAttribute('aria-label', name);
    b.style.setProperty('--c', '#' + k);
    b.onclick = () => {
      S.cfg.accent = k;
      render();
      api('cfg', { cfg: { accent: k } });
    };
    return b;
  }),
);
function renderAccent() {
  const c = S.cfg.accent;
  if (c !== accent) {
    accent = c;
    document.documentElement.style.setProperty('--acc', '#' + c);
  }
  $$('#accents button').forEach(b => {
    b.classList.toggle('on', b.dataset.v === c);
    b.setAttribute('aria-pressed', b.dataset.v === c);
  });
}
function render() {
  if (!S) return;
  const c = S.cfg,
    s = $('#mon');
  app.classList.toggle('calm', !c.fx);
  renderAccent();
  applyLang();
  if (document.activeElement !== s)
    s.replaceChildren(
      ...(S.monitors.length
        ? S.monitors.map(m => new Option(m.name, m.id, false, m.id === S.selected))
        : [new Option('No monitor', '')]),
    );
  drawRamp();
  renderValues();
  renderCurve();
  renderCfg();
  renderBreak();
  renderStatus();
  const silent = S.scanned && !S.scanning && S.monitors.length && !S.vals.bri;
  $('#silent').hidden = !silent;
  const release = S.repo && c.update && S.newVersion;
  $('#release').hidden = silent || !release;
  $('#releaseText').textContent = release ? `Nitdeck ${S.newVersion} is out. You have ${S.version}.` : '';
  $('#updateRow').hidden = !S.repo;
  $$('#lang button').forEach(b => {
    b.classList.toggle('on', b.dataset.v === c.lang);
    b.setAttribute('aria-pressed', b.dataset.v === c.lang);
  });
  $('#tip').hidden = silent || release || c.welcomed || S.autostart;
  $('#awayRow').hidden = S.monitors.length < 2;
  $('#dark').checked = S.dark;
  $('#auto').hidden = $('#dark').hidden = S.store;
  $('#autoOpen').hidden = $('#darkOpen').hidden = !S.store;
  $('#hideBar').checked = S.barHidden;
  renderCare();
  if (page === 'home') {
    renderModes();
    renderUnder();
  }
  if (page === 'crosshair') renderCross();
  if (page === 'sound') renderMixer();
  if (page === 'color') renderColor();
  if (page === 'settings') renderSettings();
  if (page !== 'home' || !moving()) drawScene();
}
function renderStatus() {
  const d = $('#status'),
    g = L ? L.guard : S.guard,
    v = S.vals.bri;
  d.classList.toggle('blocked', !!g);
  d.textContent = g
    ? `${g} is running, Nitdeck stepped back`
    : S.scanning || !S.scanned
      ? 'Reading the monitor'
      : !S.monitors.length
        ? 'No monitor found'
        : !v
          ? "The monitor isn't answering. Turn on DDC/CI in its menu, then read again."
          : (L ? L.auto : S.auto) === 'night'
            ? 'Night mode is on'
            : (L ? L.auto : S.auto)
              ? 'Game mode is on'
              : 'Monitor connected';
}
$('#mon').onchange = e => {
  e.target.blur();
  api('monitor', { id: e.target.value });
};
$('#silentScan').onclick = () => $('#scan').onclick();
$('#scan').onclick = async () => {
  $('#status').textContent = 'Reading the monitor';
  const r = await api('scan', {});
  if (r && !r.error) toast(S.vals.bri ? 'Monitor settings read' : "The monitor didn't answer");
};

let liveKey = '';
async function poll() {
  if (document.hidden || !S) return;
  const j = await api('live');
  if (!j) return;
  L = j;
  renderBreak();
  renderStatus();
  drawBatteries();
  if (page === 'care' && view.care === 'zones') drawScene();
  const y = [j.guard, j.scanning, j.bri, j.auto, j.active, j.hzWait, j.aim, j.preset, j.cardGen, j.night].join();
  if (y !== liveKey && !Object.values(queues).some(q => q.on)) {
    liveKey = y;
    api('state');
  }
}
setInterval(poll, 600);
setInterval(loadHeat, 10000);
document.addEventListener('visibilitychange', () => {
  if (!document.hidden) api('state');
});

setupMixer();
setupColor();
$('#mark').innerHTML = logo();
$('#closedLogo').innerHTML = logo();
(async () => {
  let r = null;
  for (let i = 0; i < 20 && !r; i++) {
    r = await api('state');
    if (!r) await new Promise(z => setTimeout(z, 300));
  }
  if (!S) return;
  const start = () => {
    goTo(S.page || 'home');
    if (!S.cfg.guided) openGuide();
    if (!S.crossReady && cross) send('cross', () => api('cross', { name: formatCode(cross), png: crossPNG(cross) }));
  };
  cross = parseCode(S.cfg.cross.code) || parseCode(CROSS_PRESETS[0]);
  if (S.first && S.cfg.fx && !calm.matches) playIntro(start);
  else start();
  poll();
})();
