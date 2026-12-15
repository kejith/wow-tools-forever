// Page "Home": what to do next with the selected character. One ranked table over the answers of the engine pages
// (AH upgrades, enchants, consumables), the freshness of the data they rest on, setup problems, and the
// characters of the account. It computes nothing itself: it asks the same bridge commands as the pages.
import { $, ago, api, cached, classColor, content, emptyState, errorBox, esc, help, hintAttr, isCurrentRender, loading, money, nextRenderToken, num, scanHealth, selectChar, signed, snapshotHealth, state, th, when } from '../core.js';
import { t } from '../i18n.js';
import { loadPrep } from './prep.js';

const goldOf = (copper) => (copper || 0) / 10000;

// Problems that keep the app from working at all, as [class, text]. Empty when the setup is fine.
export function setupIssues() {
  const s = state.status;
  if (!s) return [];
  const out = [];
  if (!s.wowFound) out.push(['bad', t('The game folder is not found.')]);
  else {
    if (!state.addon?.installed) out.push(['bad', t('The WoW Tools Forever addon is not installed.')]);
    else if (state.addon.source && !state.addon.upToDate && !state.addon.ahead) out.push(['warn', t('The WoW Tools Forever addon can be updated.')]);
    if (!(s.characters || []).some((c) => !c.error)) out.push(['bad', t('No character exported yet. Log in and type <code>/wtf sync</code>.')]);
    if (!s.auctionator || s.auctionator.error) out.push(['warn', t('No Auctionator data')]);
  }
  return out;
}

// One status entry: a dot, a word, and the age behind a hint.
const entry = (cls, label, value, hint = '', go = '') => `<span class="status-entry"${go ? ` data-go="${esc(go)}"` : ''}${hintAttr(hint)}><span class="dot ${cls}"></span><span class="muted">${esc(label)}</span> <b>${esc(value)}</b></span>`;

function statusLine(char) {
  const s = state.status;
  const au = s.auctionator;
  const g = state.game || {};
  const list = state.ingame && !state.ingame.error ? state.ingame : null;
  const entries = [
    entry(snapshotHealth(char?.updated), t('Snapshot'), char?.updated ? ago(char.updated) : t('never'),
      t('Age of the character data. WoW saves it only on /reload or logout; /wtf sync in the game does both.')),
    entry(scanHealth(au?.scanDate), t('AH scan'), au?.scanDate || t('none'), t('Prices are from the last Auctionator scan.')),
    entry(g.running ? 'ok' : '', t('Game'), g.running ? t('running') : g.otherClient ? t('another WoW client is open') : t('closed')),
  ];
  if (list?.file) entries.push(entry(list.file.hash === list.hash ? 'ok' : 'warn', t('Lists'), list.file.hash === list.hash ? t('sent') : t('changed since sent')));
  return `<div class="status-line">${entries.join('')}</div>`;
}

// The Prep entry of the status line: the share of the readiness checks that are met; a click opens the tab.
async function fillPrepEntry(char, token) {
  const d = await loadPrep(char).catch(() => null);
  const line = $('.status-line');
  if (!d || d.error || !d.checks?.length || !line || !isCurrentRender(token)) return;
  line.insertAdjacentHTML('beforeend', entry(d.status, t('Prep'), t('{n}%', { n: d.percent }),
    t('Readiness for the next dungeon or raid evening: gear, enchants, consumables, talents and more. A click opens the checklist.'), 'character:prep'));
}

// ---------- The actions ----------

// {kind, label, detail, gain, cost (copper or null when nobody knows the price), go: [page, tab?], per: gain per 100 g}
function gearActions(d, altKnown) {
  const out = [];
  for (const c of d?.package?.items || []) {
    // What an alt holds has its own, stricter rows (see altActions) once those are known.
    if (!(c.gain > 0) || (altKnown && c.owner)) continue;
    out.push({ kind: 'gear', label: c.name, detail: c.slotName, id: c.id, quality: c.quality, gain: c.gain, cost: c.price || 0, go: ['upgrades'] });
  }
  return out;
}

// Pieces another character of the account can hand over: the best one per slot, free, soulbound ones left out.
function altActions(d) {
  const out = [];
  for (const c of d?.rows || []) {
    if (!c.transferable || !c.best || !(c.gain > 0)) continue;
    out.push({ kind: 'alt', label: c.name, detail: `${c.slotName} · ${t('from {name}', { name: c.from })}`, id: c.id, quality: c.quality, gain: c.gain, cost: 0, go: ['upgrades'] });
  }
  return out;
}

function enchantActions(d) {
  const out = [];
  for (const s of d?.slots || []) {
    const best = (s.candidates || []).find((c) => c.best) || s.candidates?.[0];
    if (!best || !(best.gain > 0) || best.current) continue;
    out.push({ kind: 'enchant', label: best.effect || best.name, detail: s.slotName, gain: best.gain, cost: best.cost ?? null, go: ['character', 'ench'] });
  }
  return out;
}

function consumableActions(d) {
  const plan = (d?.plans || [])[0];
  if (!plan || !(plan.gain > 0)) return [];
  const names = (plan.chosen || []).map((c) => c.name).slice(0, 6).join(', ');
  return [{ kind: 'consumable', label: t('Consumables for the fight'), detail: names, gain: plan.gain, cost: plan.cost || 0, perUse: true, go: ['consumables'] }];
}

// Higher ranks the trainer teaches that the spellbook lacks: one row; the price is not in the game data.
function trainerActions(d) {
  const ranks = d?.ranks || [];
  if (!ranks.length) return [];
  const names = ranks.slice(0, 4).map((r) => `${r.name} ${t('rank {n}', { n: r.rank })}`).join(', ');
  return [{ kind: 'trainer', label: t('Learn {n} new spell ranks at the trainer', { n: ranks.length }), detail: names, gain: d.total || 0, cost: null, trainer: true, go: ['character'] }];
}

const KIND = { gear: 'Gear', alt: 'Alt gear', enchant: 'Enchant', consumable: 'Consumables', trainer: 'Trainer' };

function rank(actions) {
  // Free gain first, then the most gain per gold; actions without a known price after those.
  const score = (a) => (a.trainer ? (a.gain > 0 ? Number.MAX_VALUE : -2) : a.cost === null ? -1 : a.cost <= 0 ? Infinity : a.gain / goldOf(a.cost));
  // Among the free ones (all Infinity) the bigger gain goes first.
  const order = (a, b) => (score(a) === score(b) ? b.gain - a.gain : score(b) - score(a));
  return actions.map((a) => ({ ...a, per: a.cost > 0 ? (a.gain / goldOf(a.cost)) * 100 : null })).sort(order);
}

function actionsTable(actions, unit) {
  if (!actions.length) return `<p class="muted small">${esc(t('Nothing to improve with the prices of the last scan.'))}</p>`;
  const rows = actions.slice(0, 12).map((a) => `<tr class="home-row" data-go="${esc(a.go.join(':'))}"${hintAttr(a.detail)}>
      <td><span class="tag">${esc(t(KIND[a.kind]))}</span></td>
      <td>${esc(a.label)}${a.detail && a.kind !== 'consumable' ? ` <span class="muted">${esc(a.detail)}</span>` : ''}</td>
      <td class="num">${esc(signed(a.gain))}</td>
      <td class="num">${a.cost === null ? '<span class="muted">–</span>' : a.cost <= 0 ? esc(t('free')) : money(a.cost)}${a.perUse ? ` <span class="muted">${esc(t('per fight'))}</span>` : ''}</td>
      <td class="num">${a.per === null ? '<span class="muted">–</span>' : esc(num(a.per, 1))}</td>
    </tr>`).join('');
  const head = th([t('Type')], [t('Action')],
    [unit, 'num', esc(t('What the combat model says the action adds to your main metric. Gains of several actions overlap a little; the real total can be smaller.'))],
    [t('Cost'), 'num', esc(t('Price at the last AH scan. “–” means nobody has listed it.'))],
    [t('per 100 g'), 'num', esc(t('Gain for 100 gold: the list is sorted by it.'))]);
  return `<table class="compact"><thead><tr>${head}</tr></thead><tbody>${rows}</tbody></table>`;
}

function potentialLine(parts, base, unit) {
  const cells = parts.filter((p) => p.total > 0).map((p) => `<span class="status-entry"><span class="muted">${esc(p.label)}</span> <b>${esc(signed(p.total))}</b></span>`);
  if (!cells.length) return '';
  return `<div class="status-line">${base ? `<span class="status-entry"><span class="muted">${esc(unit)}</span> <b>${esc(num(base, 0))}</b></span>` : ''}${cells.join('')}
    ${help(esc(t('What each group could add at most. The numbers overlap a little, so do not add them up.')))}</div>`;
}

async function loadActions(char, token) {
  const alts = (state.status.characters || []).filter((c) => !c.error).length > 1;
  const settled = await Promise.allSettled([
    cached(`home:upgrades:${char}`, () => api.bridge('upgrades', { char })),
    cached(`home:enchants:${char}`, () => api.bridge('enchants', { char, top: 3 })),
    cached(`home:consumables:${char}`, () => api.bridge('consumables', { char })),
    cached(`home:trainer:${char}`, () => api.bridge('trainer', { char })),
    alts ? cached(`home:altgear:${char}`, () => api.bridge('altgear', { char })) : Promise.resolve(null),
  ]);
  if (!isCurrentRender(token)) return null;
  const [up, en, co, tr, alt] = settled.map((r) => (r.status === 'fulfilled' && r.value && !r.value.error ? r.value : null));
  const errors = settled.map((r, i) => (r.status === 'rejected' ? r.reason?.message : r.value?.error) && ['upgrades', 'enchants', 'consumables', 'trainer', 'alt gear'][i]).filter(Boolean);
  const unit = (up?.engine?.metric === 'hps' ? 'HPS' : up?.engine?.metric === 'dps' ? 'DPS' : en?.unit || t('Points'));
  const altGear = altActions(alt);
  const gear = gearActions(up, !!alt);
  const ench = enchantActions(en);
  const cons = consumableActions(co);
  return {
    unit, errors, actions: rank([...altGear, ...gear, ...ench, ...cons, ...trainerActions(tr)]), base: up?.engine?.value || en?.baseValue || 0,
    potential: [
      { label: t('Alt gear'), total: altGear.reduce((n, a) => n + a.gain, 0) },
      { label: t('Gear'), total: up?.package?.gain || 0 },
      { label: t('Enchants'), total: en?.totalGain || 0 },
      { label: t('Consumables'), total: cons[0]?.gain || 0 },
      { label: t('Trainer'), total: tr?.total || 0 },
    ],
  };
}

// ---------- The account ----------

function roster() {
  const chars = (state.status.characters || []).filter((c) => !c.error);
  if (chars.length < 2) return '';
  const rows = chars.map((c) => `<tr class="char-row${c.key === state.char ? ' active' : ''}" data-char-select="${esc(c.key)}">
      <td><span class="dot ${snapshotHealth(c.updated)}"></span> <b style="color:${classColor(c.classFile)}">${esc(c.name)}</b></td>
      <td>${esc(c.level)} ${esc(c.class || '')}</td><td class="num">${money(c.money)}</td><td>${esc(c.zone || '')}</td><td>${esc(ago(c.updated))}</td></tr>`).join('');
  const total = chars.reduce((n, c) => n + (c.money || 0), 0);
  return `<div class="section"><h2>${esc(t('Characters'))} <span class="muted small">${esc(t('{n} characters', { n: chars.length }))} · ${money(total)}</span></h2>
    <table class="compact"><thead><tr>${th([t('Character')], [t('Level/class')], [t('Gold'), 'num'], [t('Zone')], [t('Snapshot')])}</tr></thead><tbody>${rows}</tbody></table></div>`;
}

export async function renderHome(token = nextRenderToken()) {
  if (!state.status) return;
  if (state.status.error) { content.innerHTML = errorBox(state.status.error); return; }
  const issues = setupIssues();
  const worst = issues.some(([cls]) => cls === 'bad') ? 'bad' : 'warn';
  const setup = issues.length ? `<div class="notice setup-note"><span class="dot ${worst}"></span>
      <span>${issues.map(([, text]) => text).join(' ')}</span>
      <button type="button" class="${worst === 'bad' ? 'primary' : 'ghost'} small" data-goto="connection">${esc(t('Open setup'))}</button></div>` : '';
  const char = (state.status.characters || []).find((c) => c.key === state.char);
  if (!char || char.error) {
    content.innerHTML = `${setup}${setup ? '' : emptyState(t('No character exported yet. Log in and type <code>/wtf sync</code>.').replace(/<[^>]+>/g, ''), 'connection', t('Open setup'))}${roster()}`;
    return;
  }
  content.innerHTML = `${setup}${statusLine(char)}
    <div class="section"><h2>${esc(t('Next best actions'))} ${help(esc(t('Everything the app can improve for this character, sorted by gain per gold: gear from your other characters (free), gear from the AH, enchants and consumables. A click opens the page with the details. The fight is the default of the pages; change it there.')))}</h2>
      <div id="home-actions">${loading(t('Comparing gear, enchants and consumables …'))}</div></div>
    ${roster()}`;
  fillPrepEntry(state.char, token);
  const result = await loadActions(state.char, token);
  if (!result || !isCurrentRender(token)) return;
  const box = $('#home-actions');
  if (!box) return;
  const failed = result.errors.length ? `<p class="muted small">${esc(t('Not available: {names}', { names: result.errors.join(', ') }))}</p>` : '';
  box.innerHTML = `${potentialLine(result.potential, result.base, result.unit)}${actionsTable(result.actions, result.unit)}${failed}`;
}

content.addEventListener('click', (e) => {
  const row = e.target.closest('[data-go]');
  if (row && state.page === 'home') {
    const [page, tab] = row.dataset.go.split(':');
    if (tab) state.character.tab = tab;
    window.__showPage?.(page);
    return;
  }
  const charRow = e.target.closest('[data-char-select]');
  if (charRow && state.page === 'home') selectChar(charRow.dataset.charSelect);
});
