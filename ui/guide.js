// Headphone search and the first-run guide. Uses the helpers in app.js.
const phoneName = () => S.cfg.mix.out.phone || 'No headphones chosen';
function phoneSearch(host, pick) {
  const i = el('input'),
    l = el('div', 'list');
  let last = 0;
  i.type = 'search';
  i.placeholder = 'Brand and model';
  i.setAttribute('aria-label', 'Search headphones');
  const item = (name, sub, v) => {
    const d = el('div'),
      b = el('button', 'name');
    b.append(el('span', '', name), el('small', '', sub));
    b.onclick = () => pick(v);
    d.append(b);
    return d;
  };
  const find = async () => {
    const n = ++last,
      q = i.value.trim(),
      r = q.length > 1 ? await api('phones?q=' + encodeURIComponent(q)) : null;
    if (n !== last) return; // a newer search has started
    l.replaceChildren(
      ...(r || []).map(p => item(p.name, `Measured by ${p.by}`, p.name)),
      ...(r && !r.length ? [el('p', 'empty', 'No headphones found by that name.')] : []),
      item("My headphones aren't listed", 'No correction, the sound profiles still work.', ''),
    );
  };
  i.oninput = find;
  find();
  host.replaceChildren(i, l);
}
async function pickPhone(name) {
  const r = await api('phone', { name });
  if (r && !r.error) toast(name ? 'Headphone correction loaded' : 'Headphone correction removed');
  return r && !r.error;
}
$('#phoneChange').onclick = () => {
  phoneSearch($('#phoneFind'), async v => {
    if (await pickPhone(v)) $('#phoneDlg').close();
  });
  $('#phoneDlg').showModal();
  $('#phoneFind input').focus();
};
$('#phoneClose').onclick = () => $('#phoneDlg').close();
$('#lang').onclick = e => {
  if (e.target.dataset.v) setLang(e.target.dataset.v);
};

// --- First-run guide ---
const GUIDE_STEPS = ['Language', 'Monitor', 'Headphones'];
let guideStep = 0;
async function openGuide() {
  guideStep = 0;
  if (!S.cfg.guided && navigator.language.startsWith('tr')) await setLang('tr');
  renderGuide();
  $('#guide').showModal();
}
function renderGuide() {
  const k = $('#guideBody');
  $('#guideTitle').textContent = GUIDE_STEPS[guideStep];
  $('#guideStep').textContent = `Step ${guideStep + 1} of ${GUIDE_STEPS.length}`;
  $('#guideBack').hidden = !guideStep;
  $('#guideNext').textContent = guideStep < GUIDE_STEPS.length - 1 ? 'Next' : 'Finish';
  if (guideStep === 0)
    k.replaceChildren(
      el('p', 'note', 'Your screen and sound settings in one place.'),
      segment(
        [
          ['en', 'English'],
          ['tr', 'Türkçe'],
        ],
        S.cfg.lang,
        async v => {
          await setLang(v);
          renderGuide();
        },
      ),
    );
  if (guideStep === 1)
    k.replaceChildren(
      el('p', 'note', 'Which monitor do you want to adjust? You can switch later at the top left.'),
      S.monitors.length
        ? segment(
            S.monitors.map(m => [m.id, m.name]),
            S.selected,
            async id => {
              await api('monitor', { id });
              renderGuide();
            },
          )
        : el('p', 'empty', 'No monitor found'),
    );
  if (guideStep === 2) {
    const output = el('select'),
      search = el('div'),
      chosen = el('p', 'chosen', S.cfg.mix.out.phone);
    output.setAttribute('aria-label', 'Output your headphones use');
    fillDevices(output, 'out');
    output.onchange = () => api('mixdev', { side: 'out', id: output.value });
    phoneSearch(search, async v => {
      if (!(await pickPhone(v))) return;
      await api('mixon', { side: 'out', on: true });
      chosen.textContent = phoneName();
    });
    k.replaceChildren(
      el('h3', '', 'Output your headphones use'),
      output,
      el('h3', '', 'Your headphones'),
      chosen,
      search,
      ...(S.apo
        ? []
        : [
            el(
              'p',
              'note',
              'To change the sound you also need Equalizer APO, which is free. The steps are on the Sound page.',
            ),
          ]),
    );
  }
}
$('#guideBack').onclick = () => {
  guideStep--;
  renderGuide();
};
$('#guideNext').onclick = () => {
  if (++guideStep < GUIDE_STEPS.length) renderGuide();
  else $('#guide').close();
};
$('#guide').onclose = () => {
  if (!S.cfg.guided) api('cfg', { cfg: { guided: true } });
};
$('#guideOpen').onclick = openGuide;
