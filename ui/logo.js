// The N logo: a slanted N cut through the middle.
const LOGO_PATH =
  [
    [0, 100],
    [0, 17],
    [-15, 0],
    [35, 0],
    [79, 60],
    [79, 0],
    [110, 0],
    [110, 83],
    [125, 100],
    [75, 100],
    [31, 40],
    [31, 100],
  ]
    .map(([x, y], i) => `${i ? 'L' : 'M'}${(x + (100 - y) * 0.2126).toFixed(2)} ${y}`)
    .join('') + 'Z';
let logoCount = 0; // every copy needs its own clip path ids
function logo() {
  const id = 'logo' + ++logoCount;
  return `<svg class="logo" viewBox="-20 -6 172 112" aria-hidden="true">
    <clipPath id="${id}a"><path d="M-60-40H260V25L-60 89Z"/></clipPath>
    <clipPath id="${id}b"><path d="M-60 95 260 31V200H-60Z"/></clipPath>
    <g clip-path="url(#${id}a)"><path d="${LOGO_PATH}" fill="var(--acc)" transform="translate(4 -1)"/></g>
    <g clip-path="url(#${id}b)"><path d="${LOGO_PATH}" fill="#f2f2f3" transform="translate(-4 1)"/></g>
  </svg>`;
}
// Icons with one stroke width, 24 x 24.
const ICONS = {
  home: '<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M12 16v4M8 20h8"/>',
  color:
    '<path d="M12 3.500s6 6.200 6 10.500a6 6 0 0 1-12 0c0-4.300 6-10.500 6-10.500z"/><path d="M12 17a3 3 0 0 1-3-3"/>',
  sound:
    '<path d="M4 15v-3a8 8 0 0 1 16 0v3"/><rect x="3" y="14" width="4" height="6" rx="1.500"/><rect x="17" y="14" width="4" height="6" rx="1.500"/>',
  crosshair: '<circle cx="12" cy="12" r="7"/><path d="M12 2.500v5M12 16.500v5M2.500 12h5M16.500 12h5"/>',
  care: '<path d="M12 3l7 2.700v5.300c0 4.500-2.900 7.900-7 10-4.100-2.100-7-5.500-7-10V5.700z"/><path d="M9 12l2.200 2.200L15.200 10"/>',
  settings:
    '<path d="M4 7h9M18 7h2M4 17h2M11 17h9"/><circle cx="15.500" cy="7" r="2.500"/><circle cx="8.500" cy="17" r="2.500"/>',
  scan: '<path d="M20 11a8 8 0 0 0-14.500-3.800L4 9M4 4v5h5M4 13a8 8 0 0 0 14.500 3.800L20 15M20 20v-5h-5"/>',
  edit: '<path d="M4 20l1-4.500L16 4.500l3.500 3.500L8.500 19z"/>',
  m0: '<circle cx="12" cy="12" r="7"/><path d="M12 2.500v5M12 16.500v5M2.500 12h5M16.500 12h5"/>',
  m1: '<path d="M2.500 19.500l6.500-12 4.500 7.500 2.500-3.500 5.500 8z"/><circle cx="17.500" cy="6" r="1.800"/>',
  m2: '<rect x="3" y="5" width="18" height="14" rx="2"/><path d="M10 9.200v5.600l4.800-2.800z"/>',
  m3: '<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M12 16v4M8 20h8M3 12.500h18"/>',
  m4: '<path d="M20 14.300A8.300 8.300 0 1 1 9.700 4a6.700 6.700 0 0 0 10.300 10.300z"/>',
};
const icon = k => `<svg class="icon" viewBox="0 0 24 24" aria-hidden="true">${ICONS[k]}</svg>`;
