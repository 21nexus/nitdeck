// Everything drawn on the small monitor, the crosshair and the intro.
let accent = '4db5ff';
const accentRGB = () => [16, 8, 0].map(k => (parseInt(accent, 16) >> k) & 255),
  accentA = a => `rgba(${accentRGB()},${a})`; // accent color from Settings
const FONT = '"Segoe UI Variable Text","Segoe UI",sans-serif';
const W = 960,
  H = 540,
  SLANT = Math.tan((14 * Math.PI) / 180);
const makeCanvas = (w = W, h = H) => Object.assign(document.createElement('canvas'), { width: w, height: h });
const random = s => () => (s = (s * 16807) % 2147483647) / 2147483647;
const slant = (g, x, y, w, h, c) => {
  g.fillStyle = c;
  g.beginPath();
  g.moveTo(x + h * SLANT, y);
  g.lineTo(x + w + h * SLANT, y);
  g.lineTo(x + w, y + h);
  g.lineTo(x, y + h);
  g.fill();
};
const polygon = (g, c, ...p) => {
  g.fillStyle = c;
  g.beginPath();
  p.forEach((q, i) => g[i ? 'lineTo' : 'moveTo'](q[0], q[1]));
  g.closePath();
  g.fill();
};

// Same formula as ramp() in core.go. f simulates brightness, 0..1.
const NEUTRAL = {
  black: 0,
  gamma: 100,
  warm: 0,
  lift: 0,
  bright: 100,
  cont: 100,
  high: 0,
  shad: 0,
  r: 100,
  g: 100,
  b: 100,
  sat: 100,
  vib: 100,
  hue: 0,
  vision: 0,
  tint: 0,
  shw: 0,
  hiw: 0,
  sr: 100,
  sg: 100,
  sb: 100,
};
function curveLUT(q, f = 1) {
  const c = { ...NEUTRAL, ...q },
    w = c.warm / 100,
    k = Math.pow(f, 1 / 2.2),
    pc = v => v / 100;
  const gain =
    w < 0
      ? [pc(c.r) * (1 + 0.35 * w), pc(c.g) * (1 + 0.12 * w), pc(c.b)]
      : [pc(c.r), pc(c.g) * (1 - 0.2 * w), pc(c.b) * (1 - 0.47 * w)];
  const t = c.tint / 100;
  if (t > 0) gain[1] *= 1 - 0.2 * t;
  else {
    gain[0] *= 1 + 0.2 * t;
    gain[2] *= 1 + 0.2 * t;
  }
  const split = (n, v, a) => ((v > 0 && n === 2) || (v < 0 && n === 0) ? 1 - ((0.3 * Math.abs(v)) / 100) * a : 1);
  return gain.map((z, n) =>
    Uint8ClampedArray.from({ length: 256 }, (_, i) => {
      const x = i / 255;
      let y =
        x +
        pc(c.black) * 0.35 * Math.sqrt(x) * Math.pow(1 - x, 3) +
        pc(c.lift) * 0.55 * Math.sqrt(x) * Math.pow(1 - x, 4);
      y += pc(c.shad) * 0.9 * y * Math.pow(Math.max(0, 1 - y), 3);
      y += pc(c.high) * 0.33 * y * y * y;
      y = Math.min(1, y);
      if (c.cont !== 100) y = y < 0.5 ? 0.5 * Math.pow(2 * y, pc(c.cont)) : 1 - 0.5 * Math.pow(2 * (1 - y), pc(c.cont));
      y = Math.pow(Math.min(1, y * pc(c.bright)), 100 / c.gamma);
      return Math.round(
        Math.max(
          (i * 128) / 65535,
          Math.min(1, (32895 + i * 128) / 65535, y * z * split(n, c.shw, (1 - y) * (1 - y)) * split(n, c.hiw, y * y)),
        ) *
          255 *
          k,
      );
    }),
  );
}
// Same as seen() in night.go: night vision goes on top of the user's curve.
const seenCurve = c => {
  const x = { ...NEUTRAL, ...c.curve },
    n = c.nightPow;
  return c.nightOn
    ? { ...x, lift: Math.max(x.lift, n), black: Math.max(x.black, n >> 1), gamma: Math.max(x.gamma, (100 + n / 5) | 0) }
    : x;
};
// Same as colorMat() in color.go. [input][output]
const LUMA = [0.2126, 0.7152, 0.0722],
  mul = (a, b) => a.map(s => [0, 1, 2].map(j => s[0] * b[0][j] + s[1] * b[1][j] + s[2] * b[2][j]));
const VISION = [
  [
    [0.152, 1.053, -0.205],
    [0.115, 0.786, 0.099],
    [-0.004, -0.048, 1.052],
  ],
  [
    [0.367, 0.861, -0.228],
    [0.28, 0.673, 0.047],
    [-0.012, 0.043, 0.969],
  ],
  [
    [1.256, -0.077, -0.179],
    [-0.078, 0.931, 0.147],
    [0.005, 0.691, 0.304],
  ],
];
function colorMat(q) {
  const c = { ...NEUTRAL, ...q },
    s = (c.sat * c.vib) / 10000,
    h = (c.hue * Math.PI) / 180,
    C = Math.cos(h),
    N = Math.sin(h),
    K = [
      [-0.2126, 0.143, -0.7874],
      [-0.7152, 0.14, 0.7152],
      [0.9278, -0.283, 0.0722],
    ],
    id = (i, j) => (i === j ? 1 : 0),
    t = [0, 1, 2];
  const channel = [c.sr, c.sg, c.sb];
  let m = mul(
    mul(
      t.map(i => t.map(j => (1 - s) * LUMA[i] + s * id(i, j))),
      t.map(i => t.map(j => (1 - channel[j] / 100) * LUMA[i] + (channel[j] / 100) * id(i, j))),
    ),
    t.map(i => t.map(j => LUMA[i] * (1 - C) + N * K[i][j] + C * id(i, j))),
  );
  if (c.vision) {
    const S = VISION[c.vision - 1],
      E =
        c.vision === 3
          ? [
              [1, 0, 0.7],
              [0, 1, 0.7],
              [0, 0, 0],
            ]
          : [
              [0, 0, 0],
              [0.7, 1, 0],
              [0.7, 0, 1],
            ];
    m = mul(
      m,
      t.map(g => t.map(o => id(g, o) + t.reduce((d, k) => d + E[o][k] * (id(k, g) - S[k][g]), 0))),
    );
  }
  return m;
}
function paint(p, lut, m) {
  // p: RGBA pixels
  const [r, g, b] = lut,
    plain = m.every((s, i) => s.every((v, j) => Math.abs(v - (i === j)) < 1e-6)),
    k = v => (v < 0 ? 0 : v > 255 ? 255 : v | 0),
    [[a0, a1, a2], [b0, b1, b2], [c0, c1, c2]] = m;
  for (let i = 0; i < p.length; i += 4) {
    const R = p[i],
      V = p[i + 1],
      B = p[i + 2];
    if (plain) {
      p[i] = r[R];
      p[i + 1] = g[V];
      p[i + 2] = b[B];
    } else {
      p[i] = r[k(R * a0 + V * b0 + B * c0)];
      p[i + 1] = g[k(R * a1 + V * b1 + B * c1)];
      p[i + 2] = b[k(R * a2 + V * b2 + B * c2)];
    }
  }
}
function applyLUT(g, src, lut, x0, x1, q = NEUTRAL) {
  if (x1 <= x0) return;
  const d = src.getContext('2d', { willReadFrequently: true }).getImageData(x0, 0, x1 - x0, H);
  paint(d.data, lut, colorMat(q));
  g.putImageData(d, x0, 0);
}

// --- Home: the big N ---
const cutY = x => H / 2 + 88 - (136 * (x + 40)) / (W + 80); // where the N is cut
let bigNCache = null;
function bigN() {
  if (bigNCache) return bigNCache;
  const c = makeCanvas(),
    g = c.getContext('2d'),
    P = new Path2D(LOGO_PATH),
    S = 3.15;
  for (const [upper, dx, dy] of [
    [1, 14, -4],
    [0, -14, 4],
  ]) {
    g.save();
    g.beginPath();
    g.moveTo(-40, cutY(-40) + (upper ? -7 : 7));
    g.lineTo(W + 40, cutY(W + 40) + (upper ? -7 : 7));
    g.lineTo(W + 40, upper ? -40 : H + 40);
    g.lineTo(-40, upper ? -40 : H + 40);
    g.clip();
    g.setTransform(S, 0, 0, S, W / 2 - 71 * S + dx, H / 2 - 50 * S + dy);
    g.fillStyle = upper ? '#' + accent : '#f2f4f7';
    g.fill(P);
    g.restore();
  }
  return (bigNCache = c);
}
function drawShowcase(g, t, bright, warm, moving) {
  g.globalAlpha = 1;
  g.fillStyle = '#0b0b0c';
  g.fillRect(0, 0, W, H);
  const s = moving ? t / 1000 : 2;
  for (let i = 0; i < 9; i++) {
    const x = ((i * 190 + s * (6 + (i % 3) * 5)) % (W + 420)) - 260,
      w = 14 + ((i * 37) % 70);
    slant(g, x, 0, w, H, i % 4 ? '#121316' : accentA(0.09));
  } // slanted panels drifting by
  g.drawImage(bigN(), 0, 0);
  const p = (s * 0.22) % 1.6,
    segment = (a, b, w, c) => {
      g.strokeStyle = c;
      g.lineWidth = w;
      g.beginPath();
      g.moveTo(a, cutY(a));
      g.lineTo(b, cutY(b));
      g.stroke();
    };
  segment(0, W, 2, '#3a3a3f');
  if (p < 1) {
    const x = p * (W + 260);
    segment(Math.max(0, x - 260), Math.min(W, x), 3, '#fff');
  } // a blade of light running through the cut
  const b = Math.pow(0.1 + 0.9 * bright, 1 / 2.2),
    w = warm / 100;
  g.globalCompositeOperation = 'multiply';
  g.fillStyle = `rgb(${255 * b},${255 * b * (1 - 0.2 * w)},${255 * b * (1 - 0.47 * w)})`;
  g.fillRect(0, 0, W, H);
  g.globalCompositeOperation = 'source-over';
}

// --- Color page scenes ---
const scenes = {};
function street() {
  const c = makeCanvas(),
    g = c.getContext('2d', { willReadFrequently: true }),
    z = random(4242);
  let fill = g.createLinearGradient(0, 0, 0, 330);
  fill.addColorStop(0, '#04050d');
  fill.addColorStop(0.7, '#150f24');
  fill.addColorStop(1, '#3a1a2c');
  g.fillStyle = fill;
  g.fillRect(0, 0, W, H);
  fill = g.createRadialGradient(560, 90, 8, 560, 90, 130);
  fill.addColorStop(0, '#fff6e2');
  fill.addColorStop(0.12, '#ffeec9');
  fill.addColorStop(0.16, 'rgba(180,170,190,.28)');
  fill.addColorStop(1, 'rgba(0,0,0,0)');
  g.fillStyle = fill;
  g.fillRect(380, 0, 360, 260);
  for (let x = 250, i = 0; x < 720; i++) {
    const w = 26 + z() * 44,
      h = 60 + z() * 130;
    g.fillStyle = '#0b0a13';
    g.fillRect(x, 330 - h, w, h);
    for (let k = 0; k < 9; k++)
      if (z() > 0.55) {
        g.fillStyle = z() > 0.5 ? '#4b3a1c' : '#22304a';
        g.fillRect(x + 4 + z() * (w - 10), 336 - h + z() * (h - 14), 3, 4);
      }
    x += w - 3;
  }
  polygon(g, '#0d0b10', [0, H], [360, 330], [610, 330], [W, H]);
  // reflections on the wet road
  g.save();
  g.filter = 'blur(9px)';
  for (const [x, w, col, a] of [
    [676, 34, '255,30,60', 0.62],
    [470, 26, '255,214,150', 0.5],
    [306, 22, '60,170,255', 0.5],
  ])
    for (let i = 0; i < 13; i++) {
      const y = 338 + i * 13,
        k = 1 - i / 13;
      g.fillStyle = `rgba(${col},${a * k})`;
      g.fillRect(x + (x - 480) * i * 0.035 - w * (0.7 + z() * 0.7), y, w * (1.2 + z() * 1.3), 5);
    }
  g.restore();
  polygon(g, '#070609', [0, 0], [300, 120], [360, 334], [0, H]);
  polygon(g, '#08070b', [W, 0], [690, 100], [612, 334], [W, H]);
  g.strokeStyle = '#100e13';
  g.lineWidth = 3;
  for (let i = 1; i < 6; i++) {
    g.beginPath();
    g.moveTo(0, i * 74);
    g.lineTo(330, 140 + i * 36);
    g.stroke();
  }
  // people hiding in the dark, to show what lifting the dark does
  const figure = (x, y, s, col) => {
    g.fillStyle = col;
    g.beginPath();
    g.arc(x, y - 78 * s, 13 * s, 0, 7);
    g.fill();
    polygon(
      g,
      col,
      [x - 22 * s, y - 60 * s],
      [x + 22 * s, y - 60 * s],
      [x + 17 * s, y - 6 * s],
      [x + 20 * s, y + 46 * s],
      [x + 4 * s, y + 46 * s],
      [x, y + 4 * s],
      [x - 6 * s, y + 46 * s],
      [x - 22 * s, y + 46 * s],
      [x - 17 * s, y - 6 * s],
    );
  };
  g.fillStyle = '#0a090c';
  g.fillRect(70, 366, 96, 86);
  g.fillRect(120, 322, 62, 46);
  g.fillRect(792, 372, 104, 78);
  figure(214, 384, 1.02, '#0f0d12');
  figure(772, 392, 0.98, '#0e0d11');
  figure(40, 420, 1.2, '#0b0a0d');
  g.save();
  g.shadowColor = '#ff1e3c';
  g.shadowBlur = 34;
  g.strokeStyle = '#ff4056';
  g.lineWidth = 7;
  g.translate(700, 170);
  g.scale(0.62, 0.62);
  g.stroke(new Path2D(LOGO_PATH));
  g.shadowBlur = 0;
  g.strokeStyle = '#ffe9e4';
  g.lineWidth = 2.4;
  g.stroke(new Path2D(LOGO_PATH));
  g.restore();
  g.save();
  g.shadowColor = '#3cb4ff';
  g.shadowBlur = 26;
  g.strokeStyle = '#bfe7ff';
  g.lineWidth = 4;
  g.beginPath();
  g.moveTo(276, 176);
  g.lineTo(322, 268);
  g.stroke();
  g.restore();
  g.fillStyle = '#17131a';
  g.fillRect(467, 214, 5, 122);
  g.fillRect(440, 212, 32, 4);
  fill = g.createRadialGradient(444, 218, 1, 444, 218, 92);
  fill.addColorStop(0, '#fff6df');
  fill.addColorStop(0.05, 'rgba(255,226,160,.8)');
  fill.addColorStop(0.3, 'rgba(255,205,130,.16)');
  fill.addColorStop(1, 'rgba(255,200,120,0)');
  g.fillStyle = fill;
  g.fillRect(352, 126, 184, 184);
  fill = g.createLinearGradient(0, 218, 0, 336);
  fill.addColorStop(0, 'rgba(255,220,150,.3)');
  fill.addColorStop(1, 'rgba(255,220,150,0)');
  polygon(g, fill, [440, 218], [449, 218], [492, 336], [398, 336]);
  g.fillStyle = '#050406';
  g.fillRect(0, 496, W, 44);
  [2, 4, 6, 8, 10, 13, 16, 20, 25, 31, 38, 46].forEach((v, i) =>
    slant(g, 18 + i * 78, 503, 62, 30, `rgb(${v},${v},${v})`),
  );
  return c;
}
// Open field in daylight: a purple rifle with a gray holo sight.
function openField() {
  const c = makeCanvas(),
    g = c.getContext('2d', { willReadFrequently: true }),
    z = random(911);
  let fill = g.createLinearGradient(0, 0, 0, 260);
  fill.addColorStop(0, '#8296c4');
  fill.addColorStop(1, '#c3cfe2');
  g.fillStyle = fill;
  g.fillRect(0, 0, W, 270);
  g.save();
  g.filter = 'blur(9px)';
  for (const [x, y, s] of [
    [150, 74, 1.2],
    [470, 50, 0.9],
    [760, 100, 1.5],
    [330, 150, 0.7],
  ])
    for (let i = 0; i < 16; i++) {
      g.fillStyle = `rgba(${i < 5 ? '196,203,218' : '236,239,245'},.6)`;
      g.beginPath();
      g.ellipse(x + (z() - 0.5) * 170 * s, y + (z() - 0.6) * 36 * s, (18 + z() * 30) * s, (9 + z() * 15) * s, 0, 0, 7);
      g.fill();
    }
  g.restore();
  const hills = (y, h, col, s) => {
    const q = random(s),
      p = [[0, 300]];
    for (let x = 0; x <= W; x += 24) p.push([x, y - q() * h - 26 * Math.sin(x / 130 + s)]);
    polygon(g, col, ...p, [W, 300]);
  };
  hills(236, 26, '#8d97a4', 3);
  hills(258, 18, '#7e8576', 8);
  g.fillStyle = '#8ea6bb';
  g.fillRect(0, 262, W, 20);
  fill = g.createLinearGradient(0, 280, 0, H);
  fill.addColorStop(0, '#8b9068');
  fill.addColorStop(1, '#6f7550');
  g.fillStyle = fill;
  g.fillRect(0, 280, W, H);
  for (let i = 0; i < 5200; i++) {
    const y = 282 + z() * z() * 258,
      k = (y - 270) / 270;
    g.fillStyle = ['rgba(120,128,84,.5)', 'rgba(150,152,104,.45)', 'rgba(84,92,60,.5)', 'rgba(162,150,112,.35)'][
      (z() * 4) | 0
    ];
    g.fillRect(z() * W, y, 1 + k * 2, 2 + k * 9);
  }
  for (let i = 0; i < 22; i++) {
    const x = z() * W,
      y = 286 + z() * 40;
    g.fillStyle = ['#5a6344', '#666b4e', '#737257'][i % 3];
    g.beginPath();
    g.ellipse(x, y, 12 + z() * 18, 6 + z() * 8, 0, 0, 7);
    g.fill();
  }
  polygon(g, '#a5a19a', [330, 540], [452, 288], [476, 288], [640, 540]);
  for (let i = 0; i < 700; i++) {
    const y = 292 + z() * 248,
      k = (y - 288) / 252;
    g.fillStyle = z() > 0.5 ? 'rgba(130,126,120,.4)' : 'rgba(190,186,178,.4)';
    g.fillRect(452 - 122 * k + z() * (24 + 286 * k), y, 2, 2);
  }
  g.fillStyle = '#7d7f84';
  g.fillRect(180, 252, 88, 40);
  g.fillStyle = '#6a6c71';
  g.fillRect(180, 252, 88, 8); // building in the distance
  g.fillStyle = '#5b5650';
  g.beginPath();
  g.arc(548, 292, 5, 0, 7);
  g.fill();
  g.fillRect(541, 297, 14, 26);
  // rifle
  polygon(g, '#6d5148', [560, 540], [640, 446], [706, 470], [690, 540]);
  polygon(g, '#8d6a5d', [586, 540], [648, 462], [690, 478], [676, 540]);
  polygon(g, '#a58ab8', [604, 392], [650, 372], [796, 416], [900, 540], [690, 540]);
  polygon(g, '#b9a0c9', [604, 392], [650, 372], [796, 416], [820, 446], [640, 408]);
  polygon(g, '#8c73a3', [640, 430], [700, 440], [760, 540], [700, 540]);
  for (let i = 0; i < 26; i++) {
    const x = 660 + z() * 170,
      y = 410 + z() * 110;
    if (y > 400 + (x - 650) * 0.28 && y > (x - 796) * 1.19 + 420)
      polygon(g, z() > 0.5 ? '#c7afd6' : '#7f6697', [x, y], [x + 22, y + 5], [x + 12, y + 15]);
  }
  g.fillStyle = '#8b7ba0';
  g.fillRect(560, 386, 90, 11);
  g.fillStyle = '#c4c4ca';
  polygon(g, '#c4c4ca', [728, 430], [762, 440], [768, 468], [734, 458]);
  polygon(g, '#4e4c52', [738, 440], [756, 445], [759, 460], [742, 455]);
  // holo sight, its body is a dull gray on purpose
  polygon(g, '#55565b', [636, 392], [738, 406], [738, 372], [636, 362]);
  polygon(g, '#47484d', [644, 366], [644, 286], [734, 290], [734, 376]);
  g.fillStyle = '#a9b8c6';
  g.fillRect(656, 299, 66, 52);
  g.fillStyle = 'rgba(120,160,140,.35)';
  g.fillRect(656, 299, 66, 52);
  g.strokeStyle = '#1cf05a';
  g.lineWidth = 4;
  g.beginPath();
  g.arc(689, 325, 11, 0, 7);
  g.stroke();
  g.fillStyle = '#1cf05a';
  g.fillRect(687, 323, 5, 5);
  g.fillStyle = '#66676c';
  g.fillRect(644, 286, 90, 5);
  g.fillRect(664, 374, 14, 11);
  g.fillRect(692, 378, 14, 11);
  g.fillStyle = '#3f4045';
  g.fillRect(716, 382, 16, 12);
  return c;
}
const getScene = k => (scenes[k] ||= { street, field: openField }[k]());

// --- Crosshair ---
const SHAPES = {
  plus: 'Plus',
  tee: 'T',
  corner: 'Corners',
  cross: 'Cross',
  ring: 'Ring',
  dot: 'Dot',
  holo: 'Dark ring',
};
const SHAPE_USES = {
  plus: 'len gap thick out dot',
  tee: 'len gap thick out dot',
  corner: 'len gap thick out dot',
  cross: 'len gap thick out dot',
  ring: 'ring thick out dot',
  dot: 'dot out',
  holo: 'ring thick dot len gap out',
};
function parseCode(s) {
  const m = /^N1;([a-z]{2,8});(\d{1,3});(\d{1,3});(\d{1,3});(\d{1,3});(\d{1,3});(\d{1,3});([0-9a-f]{6})$/i.exec(
    s.trim(),
  );
  if (!m || !SHAPES[m[1]]) return null;
  const k = (i, a, b) => Math.max(a, Math.min(b, +m[i]));
  return {
    shape: m[1],
    len: k(2, 1, 40),
    gap: k(3, 0, 30),
    thick: k(4, 1, 12),
    out: k(5, 0, 4),
    dot: k(6, 0, 14),
    ring: k(7, 0, 60),
    color: m[8].toLowerCase(),
  };
}
const formatCode = x => ['N1', x.shape, x.len, x.gap, x.thick, x.out, x.dot, x.ring, x.color].join(';');
// Dark ring: a black line with a thin glow around it. Without the glow you'd lose it in dark places.
function drawHalo(g, x) {
  const trace = e => {
    const R = Math.max(4, x.ring),
      t = x.thick + 2 * e;
    g.lineWidth = t;
    g.beginPath();
    g.arc(0, 0, R, 0, 7);
    g.stroke();
    if (x.len > 1)
      for (let k = 0; k < 4; k++) {
        g.save();
        g.rotate((k * Math.PI) / 2);
        const a = R + x.thick / 2 + x.gap;
        g.fillRect(a - e, -t / 2, x.len + 2 * e, t);
        g.restore();
      }
    if (x.dot) {
      g.beginPath();
      g.arc(0, 0, x.dot / 2 + e, 0, 7);
      g.fill();
    }
  };
  if (x.out) {
    g.fillStyle = g.strokeStyle = g.shadowColor = '#' + x.color;
    g.shadowBlur = 2 + x.out * 2;
    const a = g.globalAlpha;
    g.globalAlpha = a * 0.8;
    trace(x.out * 0.5);
    g.shadowBlur = 0;
    g.globalAlpha = a;
  }
  g.fillStyle = g.strokeStyle = '#000';
  trace(0);
}
function drawCross(g, cx, cy, z, x, alpha = 1) {
  if (x.shape === 'holo') {
    g.save();
    g.globalAlpha = alpha;
    g.translate(cx, cy);
    g.scale(z, z);
    drawHalo(g, x);
    g.restore();
    return;
  }
  const t = x.thick,
    h = Math.floor(t / 2),
    // e: how many pixels to grow, used for the outline
    stamp = (color, e) => {
      const R = (a, b, w, k) => g.fillRect(a - e, b - e, w + 2 * e, k + 2 * e);
      g.fillStyle = g.strokeStyle = color;
      const arms = () => {
        R(x.gap, -h, x.len, t);
        R(-x.gap - x.len, -h, x.len, t);
        R(-h, x.gap, t, x.len);
        if (x.shape !== 'tee') R(-h, -x.gap - x.len, t, x.len);
      };
      if (x.shape === 'plus' || x.shape === 'tee') arms();
      if (x.shape === 'cross') {
        g.save();
        g.rotate(Math.PI / 4);
        arms();
        g.restore();
      }
      if (x.shape === 'corner')
        for (const [a, b] of [
          [1, 1],
          [-1, 1],
          [1, -1],
          [-1, -1],
        ]) {
          const d = x.gap + x.len;
          g.save();
          g.scale(a, b);
          R(d - x.len, d - t, x.len, t);
          R(d - t, d - x.len, t, x.len);
          g.restore();
        }
      if (x.shape === 'ring') {
        g.lineWidth = t + 2 * e;
        g.beginPath();
        g.arc(0, 0, Math.max(3, x.ring), 0, 7);
        g.stroke();
      }
      const d = x.shape === 'dot' ? Math.max(1, x.dot) : x.dot,
        q = Math.floor(d / 2);
      if (d)
        if (d > 4) {
          g.beginPath();
          g.arc(0, 0, d / 2 + e, 0, 7);
          g.fill();
        } else R(-q, -q, d, d);
    };
  g.save();
  g.globalAlpha = alpha;
  g.translate(cx, cy);
  g.scale(z, z);
  if (x.out) stamp('#000', x.out);
  stamp('#' + x.color, 0);
  g.restore();
}
function crossPNG(x) {
  // actual size, the center falls between two pixels
  const r =
      x.shape === 'holo'
        ? Math.max(4, x.ring) + x.thick + x.gap + x.len + x.out * 3 + 6
        : Math.max(
            x.shape === 'ring' ? Math.max(3, x.ring) + x.thick : 0,
            x.shape === 'dot' ? 0 : x.len + x.gap + x.thick,
            x.dot,
          ) +
          x.out +
          3,
    s = Math.min(512, r * 2),
    c = makeCanvas(s, s);
  drawCross(c.getContext('2d'), s / 2, s / 2, 1, x);
  return c.toDataURL('image/png').split(',')[1];
}
const CROSS_PRESETS = [
  'N1;plus;7;4;2;1;0;0;00ff66',
  'N1;dot;1;0;1;1;4;0;ff2d4a',
  'N1;plus;5;2;1;0;0;0;00ffff',
  'N1;tee;9;5;2;1;2;0;ffffff',
  'N1;ring;1;0;2;1;3;12;ff2d4a',
  'N1;corner;6;5;2;1;2;0;ffe600',
];
// A dim shooting range behind the crosshair.
function drawRange(g, x, alpha, z, png, dx, dy) {
  const line = '#22252e',
    target = '#33363f',
    cx = W / 2,
    cy = 252;
  g.fillStyle = '#0c0d12';
  g.fillRect(0, 0, W, H);
  polygon(g, line, [0, 0], [330, 150], [630, 150], [W, 0]);
  polygon(g, '#16181f', [0, H], [330, 356], [630, 356], [W, H]);
  g.strokeStyle = line;
  g.lineWidth = 2;
  for (let i = -6; i <= 6; i++) {
    g.beginPath();
    g.moveTo(cx + i * 25, 356);
    g.lineTo(cx + i * 130, H);
    g.stroke();
  }
  for (let i = 0; i < 6; i++) {
    const y = 356 + i * i * 7.4;
    g.beginPath();
    g.moveTo(330 - (y - 356) * 1.8, y);
    g.lineTo(630 + (y - 356) * 1.8, y);
    g.stroke();
  }
  g.strokeRect(330, 150, 300, 206);
  const figure = (a, b, s) => {
    g.fillStyle = target;
    g.beginPath();
    g.arc(a, b - 92 * s, 19 * s, 0, 7);
    g.fill();
    polygon(
      g,
      target,
      [a - 38 * s, b - 66 * s],
      [a + 38 * s, b - 66 * s],
      [a + 26 * s, b + 24 * s],
      [a + 24 * s, b + 100 * s],
      [a - 24 * s, b + 100 * s],
      [a - 26 * s, b + 24 * s],
    );
  };
  figure(392, 316, 0.4);
  figure(566, 312, 0.36);
  figure(196, 372, 0.92);
  figure(776, 366, 0.86);
  g.imageSmoothingEnabled = false;
  if (png) {
    const w = png.width * z,
      h = png.height * z;
    g.globalAlpha = alpha;
    g.drawImage(png, cx - w / 2 + dx * z, H / 2 - h / 2 + dy * z, w, h);
    g.globalAlpha = 1;
  } else drawCross(g, cx + dx * z, H / 2 + dy * z, z, x, alpha);
  g.imageSmoothingEnabled = true;
}

// --- Screen care ---
function heatColor(t) {
  // 0 black, 1 brightest
  const v = accentRGB(),
    d = [
      [0, 0, 0, 0],
      [0.22, ...v.map(x => x * 0.2)],
      [0.55, ...v.map(x => x * 0.85)],
      [0.8, ...v.map(x => x + (255 - x) * 0.45)],
      [1, 255, 255, 255],
    ];
  for (let i = 1; i < d.length; i++)
    if (t <= d[i][0]) {
      const a = d[i - 1],
        b = d[i],
        k = (t - a[0]) / (b[0] - a[0]);
      return [1, 2, 3].map(j => a[j] + (b[j] - a[j]) * k);
    }
  return [255, 255, 255];
}
function drawZones(g, L, c) {
  const m = L && L.mon && L.mon.R > L.mon.L ? L.mon : { L: 0, T: 0, R: 2560, B: 1440 },
    kx = W / (m.R - m.L),
    ky = H / (m.B - m.T),
    q = r =>
      r && r.R > r.L && r.B > r.T ? [(r.L - m.L) * kx, (r.T - m.T) * ky, (r.R - r.L) * kx, (r.B - r.T) * ky] : null;
  const bar = q(L && L.bar) || [0, H - 18, W, 18],
    win = q(L && L.win) || [150, 70, 560, 370];
  let f = g.createLinearGradient(0, 0, W, H);
  f.addColorStop(0, '#1d2c52');
  f.addColorStop(1, '#4a2a5e');
  g.fillStyle = f;
  g.fillRect(0, 0, W, H);
  for (let i = 0; i < 6; i++) {
    g.fillStyle = 'rgba(255,255,255,.75)';
    g.fillRect(26, 26 + i * 62, 30, 30);
    g.fillStyle = 'rgba(255,255,255,.4)';
    g.fillRect(20, 62 + i * 62, 42, 5);
  }
  const [x, y, w, h] = win;
  g.fillStyle = '#eceaf0';
  g.fillRect(x, y, w, h);
  g.fillStyle = '#c9c5d2';
  g.fillRect(x, y, w, Math.min(20, h * 0.08));
  g.fillStyle = '#b3afbd';
  for (let i = 0; i < 9 && 44 + i * 30 < h - 20; i++)
    g.fillRect(x + 22, y + 42 + i * 30, (w - 60) * (0.55 + 0.4 * Math.abs(Math.sin(i * 2.1))), 9);
  g.fillStyle = '#e4e6ee';
  g.fillRect(...bar);
  g.fillStyle = '#7b86a8';
  for (let i = 0; i < 7; i++) g.fillRect(bar[0] + bar[2] / 2 - 76 + i * 22, bar[1] + bar[3] * 0.2, 13, bar[3] * 0.6);
  if (c.focus) {
    g.fillStyle = `rgba(0,0,0,${c.focusLevel / 100})`;
    g.beginPath();
    g.rect(0, 0, W, H);
    g.rect(x, y, w, h);
    g.fill('evenodd');
  }
  if (c.taskbar) {
    g.fillStyle = `rgba(0,0,0,${c.taskbarLevel / 100})`;
    g.fillRect(...bar);
  }
  const tag = (s, a, b, on) => {
    s = translate(s);
    g.font = '600 16px ' + FONT;
    const n = g.measureText(s).width;
    g.fillStyle = on ? '#' + accent : 'rgba(0,0,0,.78)';
    g.beginPath();
    g.roundRect(a, b, n + 22, 28, 6);
    g.fill();
    g.fillStyle = on ? '#05121c' : '#fff';
    g.fillText(s, a + 11, b + 20);
  };
  tag(
    c.taskbar ? `Taskbar ${c.taskbarLevel}% dimmed` : 'Taskbar not dimmed',
    W / 2 - 110,
    bar[1] - 38 < 0 ? 6 : bar[1] - 38,
    c.taskbar,
  );
  if (c.focus) tag(`Outside ${c.focusLevel}% dimmed`, Math.min(W - 230, x + 12), Math.max(4, y - 34), true);
}
let heatCanvas;
function drawHeat(g, V) {
  heatCanvas ||= makeCanvas(64, 36);
  const q = heatCanvas.getContext('2d'),
    d = q.createImageData(64, 36);
  V.cells.forEach((v, i) => {
    const c = heatColor(Math.pow(v / 255, 0.8));
    d.data.set([c[0], c[1], c[2], 255], i * 4);
  });
  q.putImageData(d, 0, 0);
  g.fillStyle = '#000';
  g.fillRect(0, 0, W, H);
  g.imageSmoothingQuality = 'high';
  g.drawImage(heatCanvas, 0, 0, W, H);
}

// --- Intro: subpixels light up, the N forms and a blade of light cuts it ---
function playIntro(done) {
  const c = document.getElementById('acilis'),
    r = Math.min(2, devicePixelRatio || 1),
    w = (c.width = innerWidth * r),
    h = (c.height = innerHeight * r),
    g = c.getContext('2d'),
    P = new Path2D(LOGO_PATH),
    S = Math.min(h * 0.0042, w * 0.0036),
    ox = w / 2 - 71 * S,
    oy = h / 2 - 50 * S,
    a = 3.1 * S,
    z = random(99),
    dots = [];
  c.hidden = false;
  g.setTransform(1, 0, 0, 1, 0, 0);
  for (let y = 0; y < 100; y += 3.1)
    for (let x = -18; x < 162; x += 3.1)
      if (g.isPointInPath(P, x + 1.5, y + 1.6))
        dots.push({
          x: ox + x * S,
          y: oy + y * S,
          t: 60 + (x + 18) * 2.1 + (100 - y) * 1.3 + z() * 330,
          c: ['255,40,40', '40,255,90', '70,90,255'][Math.floor(z() * 3)],
          v: y / 100,
        });
  let t0 = 0,
    over = false;
  const finish = () => {
    if (!over) {
      over = true;
      c.hidden = true;
      removeEventListener('keydown', finish);
      removeEventListener('pointerdown', finish);
      done();
    }
  };
  addEventListener('keydown', finish);
  addEventListener('pointerdown', finish);
  setTimeout(finish, 2600);
  const frame = t => {
    if (over) return;
    t0 ||= t;
    const s = t - t0;
    g.globalCompositeOperation = 'source-over';
    g.fillStyle = '#000';
    g.fillRect(0, 0, w, h);
    g.globalCompositeOperation = 'lighter';
    const cut = Math.max(0, Math.min(1, (s - 980) / 240)),
      open = Math.max(0, (s - 1150) / 520),
      shift = open * open * 90 * r;
    for (const u of dots) {
      const k = Math.min(1, Math.max(0, (s - u.t) / 260));
      if (!k) continue;
      const upper = u.y + (u.x - w / 2) * 0.2 < h / 2 + 18 * r,
        dx = (upper ? 1 : -1) * shift,
        fade = Math.max(0, 1 - open),
        l = heatColor(1 - u.v * 0.55).map(Math.round);
      polygon(
        g,
        k < 1 ? `rgba(${u.c},${k})` : `rgba(${l},${fade})`,
        [u.x + dx, u.y + a],
        [u.x + a * 0.94 + dx, u.y + a],
        [u.x + a * 0.47 + dx, u.y],
      );
    }
    const glow = Math.min(1, Math.max(0, (s - 560) / 420)) * Math.max(0, 1 - open * 1.6);
    if (glow) {
      g.save();
      g.setTransform(S, 0, 0, S, ox, oy);
      g.fillStyle = accentA(glow);
      g.fill(P);
      g.restore();
    }
    if (cut) {
      const x = w * (-0.1 + cut * 1.2),
        f = g.createLinearGradient(x - w * 0.7, 0, x, 0);
      f.addColorStop(0, accentA(0));
      f.addColorStop(1, `rgba(255,255,255,${1 - open})`);
      const yy = q => h / 2 + 18 * r - (q - w / 2) * 0.2;
      g.strokeStyle = f;
      for (const [b, al] of [
        [14, 0.25],
        [3, 1],
      ]) {
        g.globalAlpha = al * Math.max(0, 1 - open);
        g.lineWidth = b * r;
        g.beginPath();
        g.moveTo(x - w * 0.7, yy(x - w * 0.7));
        g.lineTo(x, yy(x));
        g.stroke();
      }
      g.globalAlpha = 1;
    }
    if (s > 1700) return finish();
    requestAnimationFrame(frame);
  };
  requestAnimationFrame(frame);
}
