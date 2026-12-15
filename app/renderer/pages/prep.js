// Section "Prep" of the Character page: is this character ready for the next dungeon or raid evening? One row per
// check (gear, enchants, flask and food, supplies in the bags, durability, bags, talents, trainer, professions),
// the weighted Prep percent, and the shopping list of the consumables the evening still needs (bridge command
// `prep`, which composes the enchants, consumables and trainer answers with the snapshot).
import { $, activeSpec, api, cached, consumablePrefsKey, emptyState, ensureConsumablePrefs, esc, formatShoppingSendNotice, help, hintAttr, itemIcon, money, quality, state, statRow, terms, th } from '../core.js';
import { mark, t } from '../i18n.js';

// Label, and the Character tab or page that holds the details ('' = none) of every check.
const CHECKS = {
  gear: { label: mark('Gear slots'), tab: 'gear' },
  enchants: { label: mark('Enchants'), tab: 'ench' },
  weapon: { label: mark('Weapon oil or stone'), tab: 'cons' },
  flask: { label: mark('Flask or elixir'), tab: 'cons' },
  food: { label: mark('Buff food'), tab: 'cons' },
  supplies: { label: mark('Consumables for the evening'), tab: 'cons' },
  durability: { label: mark('Durability'), tab: 'gear' },
  bags: { label: mark('Free bag slots'), tab: 'gear' },
  talents: { label: mark('Talent points'), tab: 'tal' },
  trainer: { label: mark('Trainer spells'), tab: '' },
  professions: { label: mark('Professions'), tab: 'gear' },
};

const WORD = { ok: mark('ready'), warn: mark('partly'), bad: mark('open') };

export async function loadPrep(char) {
  const prefs = await ensureConsumablePrefs();
  const o = state.consumables;
  const byValue = o.set === 'value';
  const budget = byValue && Number(o.budget) > 0 ? Number(o.budget) : 0;
  const spec = activeSpec(char);
  const pKey = consumablePrefsKey(prefs, char);
  return cached(`prep:${char}:${spec}:${o.fight}:${o.target}:${byValue}:${budget}:${pKey}`, () => api.bridge('prep', {
    char, spec, fightSeconds: Number(o.fight) || 60, targetDelta: o.target === '' ? -1 : Number(o.target),
    set: byValue ? 'value' : 'best', budget,
  }));
}

const labelOf = (key) => t(CHECKS[key]?.label || key);

const costCell = (c) => {
  const unpriced = c.unpriced
    ? `<span class="muted small"${hintAttr(t('Nobody has listed {n} of the parts at the last AH scan, so their price is not in the sum.', { n: c.unpriced }))}> +${esc(t('{n} unpriced', { n: c.unpriced }))}</span>` : '';
  if (c.cost === null || c.cost === undefined) return `<td class="num nowrap">${unpriced || '<span class="muted">–</span>'}</td>`;
  if (c.cost <= 0 && !c.unpriced) return `<td class="num nowrap muted">${esc(t('in bags'))}</td>`;
  return `<td class="num nowrap">${c.cost > 0 ? money(c.cost) : ''}${unpriced}</td>`;
};

function checkRow(c) {
  const go = CHECKS[c.key]?.tab;
  return `<tr${go ? ` data-prep-go="${esc(go)}" class="home-row"` : ''}>
    <td class="nowrap"><span class="dot ${esc(c.status)}"></span> ${esc(t(WORD[c.status]))}</td>
    <td>${esc(labelOf(c.key))}</td><td>${esc(c.detail)}</td>${costCell(c)}</tr>`;
}

const skippedRow = (s) => `<tr class="muted"><td class="nowrap"><span class="dot"></span> ${esc(t('not checked'))}</td>
  <td>${esc(labelOf(s.key))}</td><td>${esc(s.reason)}</td><td class="num">–</td></tr>`;

function suppliesTable(d) {
  const rows = d.supplies.map((s) => `<tr>
    <td class="nowrap">${itemIcon(s.id, s.quality)} <span class="${quality(s.quality)}">${esc(s.name)}</span></td>
    <td class="num">${s.need}</td><td class="num">${s.owned}</td>
    <td class="num ${s.missing > 0 ? '' : 'muted'}">${s.missing > 0 ? `<b>${s.missing}</b>` : '0'}</td>
    <td class="num nowrap">${s.price ? money(s.price) : '<span class="muted">–</span>'}</td>
    <td class="num nowrap">${s.cost ? money(s.cost) : '<span class="muted">–</span>'}</td></tr>`).join('');
  const head = th([t('Item')],
    [t('Need'), 'num', t('What the evening takes: a potion or rune in every fight, a timed buff each time it runs out (at most twice an hour).')],
    [t('Have'), 'num', t('In the bags and the bank (bank as of the last visit).')],
    [t('Missing'), 'num'], [t('Price'), 'num'], [t('Cost'), 'num']);
  return `<table class="compact"><thead><tr>${head}</tr></thead><tbody>${rows}</tbody></table>`;
}

function shoppingBar(d) {
  const count = Object.keys(d.shopping.items).length;
  if (!count) return '';
  const addonReady = state.ingame?.addon?.ready !== false;
  const notice = state.shoppingNotice?.[`${state.char}:prep`];
  return `<div class="row" style="gap:12px;margin-top:10px;align-items:center">
      <button type="button" class="primary" data-prep-send ${addonReady ? '' : 'disabled'}${hintAttr(t('Writes these items as the consumables shopping list into the WoW Tools Forever addon and replaces the list there. Type /reload in the game afterwards.'))}>${esc(t('Send shopping list to addon'))}</button>
      <span class="muted small">${esc(t('{n} items', { n: count }))} · ${money(d.shopping.cost)}${d.shopping.unpriced ? ` · ${esc(t('{n} unpriced', { n: d.shopping.unpriced }))}` : ''}</span>
      <span id="prep-notice" class="small">${notice ? `<span class="dot ${esc(notice.cls)}"></span> ${esc(notice.text)}` : ''}</span></div>`;
}

const prepHelp = (ev) => terms([
  [t('Prep'), t('The weighted share of the checks that are met. Gear, enchants and the consumables of the evening weigh most. A check without data in the snapshot is not counted.')],
  [t('Enchants'), t('Slots without an enchant that the combat model rates as worth it; the cost is the cheapest way to get it.')],
  [t('Consumables for the evening'), t('The recommended set of the Consumables tab for the fight chosen there, counted for an evening of {hours} hours and {fights} fights, minus what the bags and the bank hold.', { hours: ev.hours, fights: ev.fights })],
  [t('Flask, food, oil'), t('Whether the buff is on the character in the last snapshot. The snapshot is from the last /reload, so type /wtf sync after you have buffed.')],
  [t('Not exported'), t('The repair bill and the price of trainer spells are not in the game data and are not shown.')],
]);

export function prepSection(d) {
  if (!d || !Array.isArray(d.checks)) return '';
  if (!d.checks.length) {
    return emptyState(t('Nothing to check yet: the snapshot has no gear, bags or talents. Type /wtf sync in the game.'), 'connection', t('Open setup'));
  }
  const open = d.checks.filter((c) => c.status !== 'ok').length;
  const stats = statRow([
    [t('Prep'), `<span class="dot ${esc(d.status)}"></span> ${esc(t('{n}%', { n: d.percent }))}`, '', '', '', prepHelp(d.evening)],
    [t('Open checks'), String(open), `<span class="muted">${esc(t('of {n}', { n: d.checks.length }))}</span>`],
    [t('To buy'), d.cost > 0 ? money(d.cost) : '–', d.unpriced ? `<span class="muted">${esc(t('{n} unpriced', { n: d.unpriced }))}</span>` : '', '', '',
      t('Enchants and consumables that are still missing, at the prices of the last AH scan.')],
  ]);
  const rows = d.checks.map(checkRow).join('') + (d.skipped || []).map(skippedRow).join('');
  const head = th([t('Status')], [t('Check')], [t('Detail')], [t('Cost'), 'num', t('Price at the last AH scan of fixing the check. “in bags” means the item is there already.')]);
  const supplies = d.supplies.length
    ? `<div class="section"><h2>${esc(t('Consumables for the evening'))} ${help(t('The recommended set, counted for the whole evening.'))}</h2>${suppliesTable(d)}${shoppingBar(d)}</div>` : '';
  return `${stats}<table class="compact"><thead><tr>${head}</tr></thead><tbody>${rows}</tbody></table>${supplies}`;
}

// A click on a row opens the tab that holds the details of the check.
document.addEventListener('click', async (e) => {
  if (state.page !== 'character') return;
  const row = e.target.closest('tr[data-prep-go]');
  if (row) { $(`#page-tabs [data-tab="${row.dataset.prepGo}"]`)?.click(); return; }
  const send = e.target.closest('[data-prep-send]');
  if (!send) return;
  e.preventDefault();
  const char = state.char;
  const d = await loadPrep(char);
  if (!char || !d?.shopping) return;
  send.disabled = true;
  const res = await api.sendShoppingList(char, 'consumables', 'custom', d.shopping.items);
  if (res?.shoppingLists) state.shoppingLists = res.shoppingLists;
  if (res?.gameData) state.ingame = res.gameData;
  state.shoppingNotice[`${char}:prep`] = formatShoppingSendNotice(res?.gameData);
  const notice = state.shoppingNotice[`${char}:prep`];
  const box = $('#prep-notice');
  if (box) box.innerHTML = `<span class="dot ${esc(notice.cls)}"></span> ${esc(notice.text)}`;
  send.disabled = false;
});
