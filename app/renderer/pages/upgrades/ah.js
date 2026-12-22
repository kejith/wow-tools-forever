// Tab "AH upgrades": what the auction house and the own bags hold against the gear the character wears. The
// list on the left has one row per item, the box on the right compares the chosen one with what comes off; in
// a narrow window the comparison opens under its row instead.
import { $, api, content, errorBox, esc, help, hintAttr, hydrateIcons, isCurrentRender, itemIcon, loading, money, num, quality, resetTips, rowMenu, saveView, selectOption, signed, staleNote, state, tipAttr, unitOf } from '../../core.js';
import { t } from '../../i18n.js';
import { bindFightBar, fightBar } from '../fight.js';
import { emptyFilters, listButton, loadUpgrades } from '../shopping.js';
import {
  bindExcludedToggle, bindRatingControls, binder, enchBadge, excludeItem, isTankMetric, modelDetails, pctOf, perGoldCell,
  priceCell, ratingControls, renderExcludedPanel, scanFacts, setBadges, showEngineChoices, slotTerms,
} from './shared.js';
import { renderAltGear } from './alt.js';

const chosen = {}; // the row whose comparison is open, per character
const picked = {}; // true once the user chose it: a narrow window opens only then the comparison under the row
let shown = null; // the rows on the page and the unit of their gain

const rowKey = (c) => `${c.slotName}:${c.id}`;

// The rows of the list: the purchases that fit the budget together, or everything that beats the worn gear.
function rowsOf(d, o) {
  if (!o.all) {
    const items = d.package.items;
    return o.sort === 'price' ? items : [...items].sort((a, b) => b.gain - a.gain);
  }
  const rows = d.slots.flatMap((s) => s.candidates.map((c) => ({ ...c, slotName: s.slotName, compareTip: s.current?.tip })));
  const special = d.review.map((r) => ({ ...r, slotName: r.slot, special: true }));
  const pick = o.slot ? (c) => c.slotName === o.slot : () => true;
  const worth = o.sort === 'price' ? (c) => (c.price ? c.gain / c.price : Infinity) : (c) => c.gain;
  return [...rows.filter(pick).sort((a, b) => (worth(b) > worth(a) ? 1 : worth(b) < worth(a) ? -1 : b.gain - a.gain)), ...special.filter(pick)];
}

const gainText = (c) => (c.special ? `<span class="muted"${hintAttr(t('It has an effect the model cannot rate: read it and judge for yourself.'))}>${esc(t('effect'))}</span>`
  : `<b class="${c.gain < 0 ? 'warn-text' : 'good'}">${signed(c.gain)}</b>`);

function listRow(c) {
  const on = rowKey(c) === chosen[state.char];
  return `<tr class="pick${on ? ' sel' : ''}" data-pick="${esc(rowKey(c))}">
      <td><button type="button" class="pick-name" aria-expanded="${on}">${itemIcon(c.id, c.quality, 'md')}<span><span class="${quality(c.quality)}">${esc(c.name)}</span>
        <small>${esc(c.slotName)}${c.soon ? ` · <span class="warn-text">${esc(t('from level {n}', { n: c.reqLevel }))}</span>` : ''}</small></span></button></td>
      <td class="num">${gainText(c)}</td>
      <td class="num">${priceCell(c)}</td>
      <td class="num list-col">${c.price ? listButton('upgrades', c.id, c.name) : ''}</td></tr>${on ? `
    <tr class="pick-inline${picked[state.char] ? '' : ' auto'}"><td colspan="4">${comparison(c)}</td></tr>` : ''}`;
}

const statNum = (n) => (n ? num(n) : '–');

function comparison(c) {
  const { unit, eng } = shown;
  const old = c.old || [];
  const badges = [
    c.isNew ? `<span class="badge forever">${esc(t('NEW in Forever'))}</span>` : '',
    c.soon ? `<span class="badge warn">${esc(t('from level {n}', { n: c.reqLevel }))}</span>` : '',
    c.twoHand ? `<span class="badge">${esc(t('Two-hand, also replaces the off hand'))}</span>` : '',
    c.gain < 0 ? `<span class="badge warn"${hintAttr(t('Lowers the value on its own: it pays together with the off hand of this list (the two replace a two-hander).'))}>${esc(t('paired swap'))}</span>` : '',
    setBadges(c), enchBadge(c),
  ].filter(Boolean).join(' ');
  const rows = (c.compare || []).map((r) => {
    const diff = Math.round((r.new - r.old) * 10) / 10;
    return `<tr><td>${esc(r.stat)}</td><td class="num muted">${statNum(r.old)}</td><td class="num">${statNum(r.new)}</td>
      <td class="num ${diff > 0 ? 'good' : diff < 0 ? 'loss' : 'muted'}">${diff ? signed(diff, Number.isInteger(diff) ? 0 : 1) : '0'}</td></tr>`;
  }).join('');
  const more = !state.upgrades.all && shown.perSlot[c.slotName] > 1
    ? `<button type="button" data-u-slot="${esc(c.slotName)}">${esc(t('Show everything for this slot'))}</button>` : '';
  const pct = c.gainPct === null || c.gainPct === undefined ? '' : ` <span class="small muted"${hintAttr(eng
    ? t('The gain relative to the {unit} the replaced item contributes.', { unit }) : t('The gain relative to the points of the item it replaces.'))}>(${pctOf(c)})</span>`;
  return `<div class="cmp-head">${old.length ? old.map((x) => itemIcon(x.id, x.quality, 'lg')).join('') : itemIcon(0, 0, 'lg')}
      <span class="muted">→</span>${itemIcon(c.id, c.quality, 'lg')}
      <span class="cmp-name"><b class="${quality(c.quality)}"${tipAttr(c.tip, c.compareTip)}>${esc(c.name)}</b>
        <small>${old.length ? esc(t('instead of {items}', { items: old.map((x) => x.name).join(' + ') })) : esc(t('The slot is empty now.'))}</small></span></div>
    ${badges ? `<div class="cmp-badges">${badges}</div>` : ''}
    ${rows ? `<table class="compact cmp-table"><thead><tr><th>${esc(t('Value'))}</th><th class="num">${esc(t('Worn'))}</th><th class="num">${esc(t('New'))}</th><th class="num">${esc(t('Difference'))}</th></tr></thead><tbody>${rows}</tbody></table>` : ''}
    ${(c.effects || []).map((text) => `<div class="effects">${esc(text)}</div>`).join('')}
    <div class="cmp-foot"><span>${gainText(c)}${c.special ? '' : ` ${esc(unit)}${pct}`}</span>
      <span>${priceCell(c)}${c.price && !c.special ? ` <span class="small muted">${perGoldCell(c)} ${esc(eng ? t('{unit}/gold', { unit }) : t('Points/gold'))}</span>` : ''}</span>
      <span class="spacer"></span>${c.price ? listButton('upgrades', c.id, c.name) : ''}${rowMenu(more + excludeItem(c))}</div>`;
}

function drawRows() {
  const box = $('#u-rows');
  if (!box || !shown) return;
  const { rows } = shown;
  if (!rows.some((c) => rowKey(c) === chosen[state.char])) {
    chosen[state.char] = rows[0] && rowKey(rows[0]);
    picked[state.char] = false;
  }
  const c = rows.find((x) => rowKey(x) === chosen[state.char]);
  const gainHead = `${esc(unitOf(shown.eng?.metric))} ${help(slotTerms(shown.eng, shown.unit))}`;
  box.innerHTML = `<table class="pick-list"><thead><tr><th>${esc(t('Item'))}</th><th class="num">${gainHead}</th><th class="num">${esc(t('Price'))}</th><th></th></tr></thead>
      <tbody>${rows.map(listRow).join('')}</tbody></table>
    <aside class="card pick-detail">${c ? comparison(c) : ''}</aside>`;
}

content.addEventListener('click', (e) => {
  if (state.page !== 'upgrades' || !shown) return;
  const row = e.target.closest('tr[data-pick]');
  if (!row || e.target.closest('[data-list-ids]')) return;
  picked[state.char] = row.dataset.pick !== chosen[state.char] || !picked[state.char];
  chosen[state.char] = row.dataset.pick;
  drawRows();
  hydrateIcons();
});

function headline(d, o) {
  const pk = d.package;
  const eng = d.engine;
  const unit = unitOf(eng?.metric);
  const buys = pk.items.filter((c) => c.price).length;
  const own = pk.items.length - buys;
  const parts = [
    buys ? (buys === 1 ? t('1 purchase') : t('{n} purchases', { n: buys })) : '',
    own ? (own === 1 ? t('1 item is already yours') : t('{n} items are already yours', { n: own })) : '',
  ].filter(Boolean).join(', ');
  const gain = `<span class="good">${signed(pk.gain)} ${esc(unit)}</span>`;
  const text = !pk.items.length ? esc(t('Nothing within this budget is better than your gear.'))
    : pk.cost ? t('{gain} for {money}', { gain, money: money(pk.cost) }) : t('{gain} without spending anything', { gain });
  return `<div class="headline"><div><p class="lead">${text}
      ${help(esc(t('Best combination across all slots that fits the budget (rings as a pair, main hand + off hand against two-hand, no items above your level). Gear you already have costs nothing. Sorted by value for money, the list is in buying order: buy from top to bottom and stop where it gets too expensive for you.')))}</p>
      ${parts ? `<div class="small muted">${esc(parts)}</div>` : ''}</div><span class="spacer"></span>
    <label class="field">${esc(t('Budget (gold)'))}<input type="number" id="u-max" min="0" step="0.5" value="${esc(o.maxPrice)}" placeholder="${esc(num(Math.floor(d.budget / 10000)))}"></label>
    <label class="field">${esc(t('Sorting'))}<select id="u-sort">${selectOption('gain', t('biggest gain'), o.sort)}${selectOption('price', t('value for money'), o.sort)}</select></label></div>`;
}

export async function renderAHTab(o, token, rerender) {
  const filters = state.itemFilters || emptyFilters();
  const pvpExcluded = (filters.excludedCategories || []).includes('pvp');
  const extra = `${ratingControls(o)}
      <label><span class="label">${esc(t('Preview (levels)'))} ${help(esc(t('Also lists items you can only equip within this many levels. They are marked “from level …” and never part of the shopping list.')))}</span>
        <input type="number" id="u-pre" min="0" max="10" value="${o.preview}"></label>
      <label>${esc(t('Suggestions per slot'))}<input type="number" id="u-top" min="1" max="10" value="${o.top}"></label>
      <label class="check"><input type="checkbox" id="u-no-pvp" ${pvpExcluded ? 'checked' : ''}> <span class="label">${esc(t('Exclude PvP / Honor'))} ${help(esc(t('Hides PvP rank, honor, and battleground reputation items from upgrade suggestions and in-game lists.')))}</span></label>`;
  content.innerHTML = `${fightBar({ extra, tank: isTankMetric(o) })}<div id="u-body">${loading(t('Comparing AH items with your gear …'))}</div>`;
  bindFightBar(rerender);
  bindRatingControls(o, rerender);
  const bind = binder(o, rerender);
  bind('#u-pre', 'preview', (v) => Math.min(10, Math.max(0, Number(v) || 0)));
  bind('#u-top', 'top', (v) => Math.min(10, Math.max(1, Number(v) || 3)));
  $('#u-no-pvp')?.addEventListener('change', async (e) => {
    state.itemFilters = (await api.setCategoryExcluded('pvp', e.target.checked)) || emptyFilters();
    rerender();
  });

  shown = null;
  const char = state.char;
  const d = await loadUpgrades(char);
  if (!isCurrentRender(token)) return;
  const body = $('#u-body');
  if (!body) return;
  resetTips();
  if (d.error) {
    body.innerHTML = `${errorBox(d.error)}<div class="notice">${esc(t('Scan the auction house with Auctionator and close it: the addon then reads new items by itself. Or request an item export on the page “Setup”.'))}</div>`;
    return;
  }
  const eng = d.engine;
  showEngineChoices(eng, o, rerender);
  const slotNames = [...new Set([...d.slots.map((s) => s.slotName), ...d.review.map((r) => r.slot)])];
  if (o.slot && !slotNames.includes(o.slot)) o.slot = '';
  const perSlot = Object.fromEntries(slotNames.map((name) => [name,
    (d.slots.find((s) => s.slotName === name)?.candidates.length || 0) + d.review.filter((r) => r.slot === name).length]));
  shown = { rows: rowsOf(d, o), unit: unitOf(eng?.metric), eng, perSlot };
  const total = Object.values(perSlot).reduce((n, x) => n + x, 0);
  const pill = (attr, on, label, count) => `<button type="button" class="pill-btn${on ? ' active' : ''}" ${attr}>${esc(label)} <span class="count">${count}</span></button>`;
  const pills = `<div class="slot-pills">${pill('data-u-all="0"', !o.all, t('What to buy'), d.package.items.length)}${pill('data-u-all="1"', o.all && !o.slot, t('Everything better'), total)}
      ${o.all ? slotNames.map((name) => pill(`data-u-slot="${esc(name)}"`, o.slot === name, name, perSlot[name])).join('') : ''}</div>`;
  const unknown = d.owned?.unknown || [];
  const unknownNote = unknown.length ? `<div class="notice section"${hintAttr(unknown.map((u) => `${u.name} (${u.where})`).join(', '))}>${esc(t('{n} items you own are only known by name and cannot be rated: open the bank once with WoW Tools Forever 1.12 or newer, then /reload.', { n: unknown.length }))}</div>` : '';
  body.innerHTML = `${staleNote()}${headline(d, o)}${pills}
    ${shown.rows.length ? '<div id="u-rows" class="pick-grid"></div>' : `<div class="notice">${esc(t('No upgrades within this budget.'))}</div>`}
    ${unknownNote}<div id="u-alt"></div>${renderExcludedPanel(filters)}${modelDetails(d, scanFacts(d))}`;
  drawRows();
  bind('#u-max', 'maxPrice');
  bind('#u-sort', 'sort');
  bindExcludedToggle(body);
  renderAltGear($('#u-alt'), char, token);
}

// Opens the page with the comparison of one row ("slot:item"); Home links its steps like that.
export function openUpgrade(key) {
  Object.assign(state.upgrades, { tab: 'ah', all: false, slot: '' });
  if (key) {
    chosen[state.char] = key;
    picked[state.char] = true;
  }
}

export function showSlots(all, slot = '') {
  Object.assign(state.upgrades, { all, slot });
  saveView();
}
