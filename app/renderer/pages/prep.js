// Section "Prep" of the Character page: is this character ready for the next dungeon or raid evening? One row per
// check (gear, enchants, flask and food, supplies in the bags, durability, bags, talents, trainer, professions),
// the weighted Prep percent, and the shopping list of the consumables the evening still needs (bridge command
// `prep`, which composes the enchants, consumables and trainer answers with the snapshot).
import { $, api, cached, consumablePrefsKey, emptyState, ensureConsumablePrefs, esc, help, hintAttr, itemIcon, money, quality, state, statRow, terms, th } from '../core.js';
import { mark, t } from '../i18n.js';
import { fightOptions } from './fight.js';
import { putOnList } from './shopping.js';

// Label, and the Character tab (or the page) that holds the details of every check; '' = none.
const CHECKS = {
  gear: { label: mark('Gear slots'), tab: 'gear' },
  enchants: { label: mark('Enchants'), tab: 'ench' },
  weapon: { label: mark('Weapon oil or stone'), page: 'consumables' },
  flask: { label: mark('Flask or elixir'), page: 'consumables' },
  food: { label: mark('Buff food'), page: 'consumables' },
  supplies: { label: mark('Consumables for the evening'), page: 'consumables' },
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
  const fight = fightOptions({ basic: true, char });
  return cached(`prep:${char}:${fight.key}:${byValue}:${budget}:${consumablePrefsKey(prefs, char)}`, () => api.bridge('prep', {
    char, set: byValue ? 'value' : 'best', budget, ...fight.params,
  }));
}

export const checkLabel = (key) => t(CHECKS[key]?.label || key);
// Where the details of a check are, as "page:tab".
export const checkTarget = (key) => CHECKS[key]?.page || `character:${CHECKS[key]?.tab || 'prep'}`;

const costCell = (c) => {
  const unpriced = c.unpriced
    ? `<span class="muted small"${hintAttr(t('Nobody has listed {n} of the parts at the last AH scan, so their price is not in the sum.', { n: c.unpriced }))}> +${esc(t('{n} unpriced', { n: c.unpriced }))}</span>` : '';
  if (c.cost === null || c.cost === undefined) return `<td class="num nowrap">${unpriced || '<span class="muted">–</span>'}</td>`;
  if (c.cost <= 0 && !c.unpriced) return `<td class="num nowrap muted">${esc(t('in bags'))}</td>`;
  return `<td class="num nowrap">${c.cost > 0 ? money(c.cost) : ''}${unpriced}</td>`;
};

function checkRow(c) {
  const { tab, page } = CHECKS[c.key] || {};
  return `<tr${page ? ` data-goto="${page}" class="home-row"` : tab ? ` data-prep-go="${tab}" class="home-row"` : ''}>
    <td class="nowrap"><span class="dot ${esc(c.status)}"></span> ${esc(t(WORD[c.status]))}</td>
    <td>${esc(checkLabel(c.key))}</td><td>${esc(c.detail)}</td>${costCell(c)}</tr>`;
}

const skippedRow = (s) => `<tr class="muted"><td class="nowrap"><span class="dot"></span> ${esc(t('not checked'))}</td>
  <td>${esc(checkLabel(s.key))}</td><td>${esc(s.reason)}</td><td class="num">–</td></tr>`;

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
  return `<div class="row section-foot">
      <span class="muted small">${esc(t('{n} items', { n: count }))} · ${money(d.shopping.cost)}${d.shopping.unpriced ? ` · ${esc(t('{n} unpriced', { n: d.shopping.unpriced }))}` : ''}</span>
      <button type="button" class="ghost" data-prep-list${hintAttr(t('Puts what is missing on the shopping list, in the amounts of this table.'))}>${esc(t('Put it on the list'))}</button></div>`;
}

const prepHelp = (ev) => terms([
  [t('Prep'), t('The weighted share of the checks that are met. Gear, enchants and the consumables of the evening weigh most. A check without data in the snapshot is not counted.')],
  [t('Enchants'), t('Slots without an enchant that the combat model rates as worth it; the cost is the cheapest way to get it.')],
  [t('Consumables for the evening'), t('The recommended set of the page “Consumables” for the chosen fight, counted for an evening of {hours} hours and {fights} fights, minus what the bags and the bank hold.', { hours: ev.hours, fights: ev.fights })],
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
  const add = e.target.closest('[data-prep-list]');
  if (!add) return;
  add.disabled = true;
  const d = await loadPrep(state.char);
  if (d?.shopping) await putOnList('consumables', d.shopping.items, true);
  add.textContent = `✓ ${t('On the list')}`;
});
