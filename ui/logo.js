// The logo: an N in two equal pieces. Turn one half around and you get the other.
const LOGO_HALVES = [
  'M0 100L21.3 0H54.3L75.7 43.2L45.7 48.9L40.2 38L27 100Z',
  'M125.3 0L104 100H71L49.6 56.8L79.6 51.1L85.1 62L98.3 0Z',
];
const LOGO_PATH = LOGO_HALVES.join('');
const logo = () =>
  `<svg class="logo" viewBox="0 0 125.3 100" aria-hidden="true"><path d="${LOGO_PATH}" fill="var(--acc)"/></svg>`;
// Icons with one stroke width, 24 x 24.
const ICONS = {
  home: '<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M12 16v4M8 20h8"/>',
  color:
    '<path d="M12 3.5s6 6.2 6 10.5a6 6 0 0 1-12 0c0-4.3 6-10.5 6-10.5z"/><path d="M12 17a3 3 0 0 1-3-3"/>',
  sound:
    '<path d="M4 15v-3a8 8 0 0 1 16 0v3"/><rect x="3" y="14" width="4" height="6" rx="1.5"/><rect x="17" y="14" width="4" height="6" rx="1.5"/>',
  crosshair: '<circle cx="12" cy="12" r="7"/><path d="M12 2.5v5M12 16.5v5M2.5 12h5M16.5 12h5"/>',
  care: '<path d="M12 3l7 2.7v5.3c0 4.5-2.9 7.9-7 10-4.1-2.1-7-5.5-7-10V5.7z"/><path d="M9 12l2.2 2.2L15.2 10"/>',
  settings:
    '<path d="M4 7h9M18 7h2M4 17h2M11 17h9"/><circle cx="15.5" cy="7" r="2.5"/><circle cx="8.5" cy="17" r="2.5"/>',
  scan: '<path d="M20 11a8 8 0 0 0-14.5-3.8L4 9M4 4v5h5M4 13a8 8 0 0 0 14.5 3.8L20 15M20 20v-5h-5"/>',
  edit: '<path d="M4 20l1-4.5L16 4.5l3.5 3.5L8.5 19z"/>',
  m0: '<circle cx="12" cy="12" r="7"/><path d="M12 2.5v5M12 16.5v5M2.5 12h5M16.5 12h5"/>',
  m1: '<path d="M2.5 19.5l6.5-12 4.5 7.5 2.5-3.5 5.5 8z"/><circle cx="17.5" cy="6" r="1.8"/>',
  m2: '<rect x="3" y="5" width="18" height="14" rx="2"/><path d="M10 9.2v5.6l4.8-2.8z"/>',
  m3: '<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M12 16v4M8 20h8M3 12.5h18"/>',
  m4: '<path d="M20 14.3A8.3 8.3 0 1 1 9.7 4a6.7 6.7 0 0 0 10.3 10.3z"/>',
};
const icon = k => `<svg class="icon" viewBox="0 0 24 24" aria-hidden="true">${ICONS[k]}</svg>`;
