// Turkish is optional. When it is on, every text with an entry in tr.json is swapped as it lands on the page.
// {0} stands for the part that changes.
let dict = null,
  patterns = [],
  turkish = false;
const srcText = new WeakMap(),
  srcAttr = new WeakMap(),
  ATTRS = ['title', 'aria-label', 'placeholder'];
function translate(s) {
  const t = s && s.trim();
  if (!turkish || !dict || !t) return s;
  let o = dict.get(t);
  if (o === undefined)
    for (const [re, to] of patterns) {
      const m = re.exec(t);
      if (m) {
        o = to.replace(/\{(\d)\}/g, (_, i) => translate(m[+i + 1]));
        break;
      }
    }
  return o === undefined ? s : s.replace(t, () => o);
}
// The English text is kept, so it can come back when the language changes.
function translateNode(n) {
  if (n.parentElement?.closest('pre')) return;
  const kept = srcText.get(n),
    s = kept && kept[1] === n.data ? kept[0] : n.data,
    o = translate(s);
  if (kept || o !== s) srcText.set(n, [s, o]);
  if (o !== n.data) n.data = o;
}
function translateAttr(e, k) {
  const v = e.getAttribute(k);
  if (v === null) return;
  const all = srcAttr.get(e) || {},
    kept = all[k],
    s = kept && kept[1] === v ? kept[0] : v,
    o = translate(s);
  if (kept || o !== s) {
    all[k] = [s, o];
    srcAttr.set(e, all);
  }
  if (o !== v) e.setAttribute(k, o);
}
function translateTree(root) {
  if (root.nodeType === Node.TEXT_NODE) return translateNode(root);
  if (root.nodeType !== Node.ELEMENT_NODE) return;
  const w = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT);
  for (let n = root; n; n = w.nextNode())
    n.nodeType === Node.TEXT_NODE ? translateNode(n) : ATTRS.forEach(k => translateAttr(n, k));
}
const observer = new MutationObserver(l =>
  l.forEach(m => {
    if (m.type === 'childList') m.addedNodes.forEach(translateTree);
    else if (m.type === 'attributes') translateAttr(m.target, m.attributeName);
    else translateNode(m.target);
  }),
);
// Turns a dictionary key into a pattern. With no real word around it, {0} has to be a number: "{0} s", "{0}%".
function toPattern(key) {
  const part = /[a-z]{3}/i.test(key) ? '(.+?)' : '([\\d.,]+)';
  return new RegExp('^' + key.replace(/[.*+?^$()|[\]\\]/g, '\\$&').replace(/\{\d\}/g, part) + '$');
}
async function applyLang() {
  const on = S.cfg.lang === 'tr';
  if (on === turkish) return;
  turkish = on;
  document.documentElement.lang = on ? 'tr' : 'en';
  if (on && !dict) {
    const entries = Object.entries(await (await fetch('tr.json')).json()),
      size = k => k.replace(/\{\d\}/g, '').length;
    // the longest pattern is the most exact one, so it is tried first
    patterns = entries
      .filter(([k]) => k.includes('{0}'))
      .sort((a, b) => size(b[0]) - size(a[0]))
      .map(([k, v]) => [toPattern(k), v]);
    dict = new Map(entries);
  }
  translateTree(document.body);
  if (on)
    observer.observe(document.body, {
      subtree: true,
      childList: true,
      characterData: true,
      attributes: true,
      attributeFilter: ATTRS,
    });
  else observer.disconnect();
  $('#pageTitle').textContent = $(`#nav>button[data-p=${page}]`).textContent;
  render();
}
const setLang = v => {
  S.cfg.lang = v;
  render();
  return api('cfg', { cfg: { lang: v } });
};
