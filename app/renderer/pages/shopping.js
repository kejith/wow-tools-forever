// The shopping list of a character and the answers it is made of. The app keeps two lists (upgrades and
// consumables, the ones the addon shows in the game); the user sees them as one, in the drawer of cart.js.
// A list is "auto" (what the app recommends) until something is added or removed; then it is "custom".
import {
  activeSpec, api, cached, consumablePrefsKey, emptyShoppingLists, ensureConsumablePrefs, ensureShoppingLists, esc,
  formatShoppingSendNotice, hintAttr, isCurrentRender, shoppingConfigFor, state,
} from '../core.js';
import { t } from '../i18n.js';
import { fightOptions, isDefaultFight, presetOf } from './fight.js';

export const LISTS = ['upgrades', 'consumables'];

// ---------- The answers ----------
// Home, the pages and the drawer ask for the same thing, so they share the call and its cache entry.

const last = { upgrades: new Map(), consumables: new Map() };

export const emptyFilters = () => ({ excludedItemIds: [], excludedItems: [], excludedCategories: [] });
export const filterKeyOf = (f) => `${(f?.excludedCategories || []).join(',')}|${(f?.excludedItemIds || []).join(',')}`;

export async function ensureItemFilters() {
  if (!state.itemFilters) {
    try {
      state.itemFilters = (await api.getItemFilters()) || emptyFilters();
    } catch {
      state.itemFilters = emptyFilters();
    }
  }
  return state.itemFilters;
}

// The fight together with how gear is rated: the options upgrades, bis and altgear share.
export function ratingOptions(o = state.upgrades) {
  const fight = fightOptions();
  const scale = o.engine === 'off';
  return {
    key: `${o.profile}:${o.engine}:${o.metric}:${o.kills}:${fight.key}`,
    params: {
      ...fight.params,
      profile: o.profile,
      engine: o.engine === 'mc' ? 'auto' : o.engine,
      method: o.engine === 'mc' ? 'montecarlo' : '',
      metric: o.metric,
      killsPerMinute: o.kills === '' ? -1 : Number(o.kills),
      consumables: fight.params.consumables && !scale,
    },
  };
}

export async function loadUpgrades(char) {
  const [filters] = await Promise.all([ensureItemFilters(), ensureConsumablePrefs(), ensureShoppingLists()]);
  const o = state.upgrades;
  const rating = ratingOptions(o);
  const d = await cached(`upgrades:${char}:${o.maxPrice}:${o.preview}:${o.top}:${o.sort}:${rating.key}:${filterKeyOf(filters)}`, () => api.bridge('upgrades', {
    char, maxPrice: o.maxPrice ? Number(o.maxPrice) : 0, preview: o.preview, top: o.top, sort: o.sort, ...rating.params,
  }));
  if (d && !d.error) last.upgrades.set(char, d);
  return d;
}

// Gear the account's other characters hold that beats what this one wears.
export async function loadAltGear(char) {
  const [filters] = await Promise.all([ensureItemFilters(), ensureConsumablePrefs()]);
  const rating = ratingOptions();
  return cached(`altgear:${char}:${rating.key}:${filterKeyOf(filters)}`, () => api.bridge('altgear', { char, ...rating.params }));
}

export async function loadConsumables(char) {
  const [prefs] = await Promise.all([ensureConsumablePrefs(), ensureShoppingLists()]);
  const o = state.consumables;
  const byValue = o.set === 'value';
  const budget = byValue && Number(o.budget) > 0 ? Number(o.budget) : 0;
  const fight = fightOptions({ basic: true, char });
  const d = await cached(`consumables:${char}:${o.top}:${fight.key}:${byValue}:${budget}:${consumablePrefsKey(prefs, char)}`, () => api.bridge('consumables', {
    char, top: o.top, set: byValue ? 'value' : 'best', budget, ...fight.params,
  }));
  if (d && !d.error) last.consumables.set(char, d);
  return d;
}

export const lastAnswer = (list, char) => last[list].get(char);

// ---------- What is on the lists ----------

function autoUpgrades(d) {
  const out = {};
  for (const c of (d?.package?.items || [])) if (c.id > 0 && c.price > 0) out[c.id] = 1;
  return out;
}

function autoConsumables(d) {
  const out = {};
  if (!d) return out;
  const put = (r) => { if (r.id > 0 && !out[r.id]) out[r.id] = 1; };
  const buyable = (r) => r.best && r.source === 'ah' && !r.owned;
  for (const p of (d.plans || [])) for (const r of (p.chosen || [])) if (!r.active && (r.source === 'ah' || r.price > 0)) put(r);
  for (const g of (d.categories || [])) for (const r of (g.items || [])) if (buyable(r)) put(r);
  if (!d.plans?.length) for (const g of (d.buffs || [])) if (g.relevant) for (const r of (g.items || [])) if (buyable(r)) put(r);
  return out;
}

// Item ID -> quantity of a list as it stands, automatic or the user's own.
export function listItems(list, char = state.char) {
  const cfg = shoppingConfigFor(char, list);
  if (cfg.mode === 'custom') return { ...cfg.items };
  const d = lastAnswer(list, char);
  return list === 'upgrades' ? autoUpgrades(d) : autoConsumables(d);
}

// Every item the last answers know, for the names and prices in the drawer.
function known(list, char) {
  const d = lastAnswer(list, char);
  const byId = new Map();
  const add = (r, sub = '') => { if (r?.id > 0 && !byId.has(r.id)) byId.set(r.id, { id: r.id, name: r.name, quality: r.quality, price: r.price || 0, sub }); };
  if (list === 'upgrades') {
    for (const c of (d?.package?.items || [])) add(c, c.slotName);
    for (const s of (d?.slots || [])) for (const c of (s.candidates || [])) add(c, s.slotName);
    for (const r of (d?.review || [])) add(r, r.slot);
    return byId;
  }
  for (const p of (d?.plans || [])) {
    for (const r of (p.chosen || [])) add(r);
    for (const k of (p.kinds || [])) for (const r of (k.items || [])) add(r);
  }
  for (const g of [...(d?.categories || []), ...(d?.buffs || [])]) for (const r of (g.items || [])) add(r);
  return byId;
}

export function listEntries(list, char = state.char) {
  const byId = known(list, char);
  const resolved = state.shoppingLists?.resolvedItems || {};
  return Object.entries(listItems(list, char)).map(([key, qty]) => {
    const id = Number(key);
    const meta = resolved[id] || resolved[key];
    return { list, qty, ...(byId.get(id) || { id, name: meta?.name || t('Item #{id}', { id }), quality: meta?.quality ?? 1, price: 0, sub: '' }) };
  });
}

// ---------- Changing them ----------

const listeners = new Set();
// fn runs after every change of a list (the drawer redraws itself).
export const onListChange = (fn) => listeners.add(fn);

function changed(char) {
  delete state.shoppingNotice[char];
  markButtons();
  for (const fn of listeners) fn();
}

export async function setList(list, items, char = state.char) {
  if (!char) return;
  state.shoppingLists = (await api.setShoppingList(char, list, items)) || emptyShoppingLists();
  changed(char);
}

export async function resetList(list, char = state.char) {
  if (!char) return;
  state.shoppingLists = (await api.resetShoppingList(char, list)) || emptyShoppingLists();
  changed(char);
}

// Puts items ({id: quantity}) on a list or takes them off, and leaves the rest of it as it is.
export async function putOnList(list, ids, on) {
  const items = listItems(list);
  for (const [id, qty] of Object.entries(ids)) {
    if (on) items[id] = Math.max(Number(items[id]) || 0, Number(qty) || 1);
    else delete items[id];
  }
  await setList(list, items);
}

// Both lists go into the game with one write. What the game would compute by itself is sent as "auto"; a list
// for another budget, set or fight than its default has to be sent item by item.
export async function sendLists(char = state.char) {
  if (!char) return;
  const f = state.fight;
  const basicDefault = presetOf(f) === 'standard' && !activeSpec(char);
  const own = {
    upgrades: Boolean(state.upgrades.maxPrice) || state.upgrades.engine !== 'auto' || Boolean(state.upgrades.metric) || !isDefaultFight(f),
    consumables: state.consumables.set === 'value' || !basicDefault,
  };
  const lists = {};
  for (const list of LISTS) {
    const custom = shoppingConfigFor(char, list).mode === 'custom' || (own[list] && lastAnswer(list, char));
    lists[list] = custom ? { mode: 'custom', items: listItems(list, char) } : { mode: 'auto', items: {} };
  }
  const res = await api.sendShoppingLists(char, lists);
  if (res?.gameData) state.ingame = res.gameData;
  if (res?.shoppingLists) state.shoppingLists = res.shoppingLists;
  changed(char);
  state.shoppingNotice[char] = formatShoppingSendNotice(res?.gameData);
  for (const fn of listeners) fn();
}

// ---------- The button of a row ----------

const label = (on) => (on ? `✓ ${t('On the list')}` : `+ ${t('List')}`);
const onAll = (list, ids) => { const items = listItems(list); return ids.length > 0 && ids.every((id) => items[id]); };

// "+ List" / "On the list" for one item or (a set) several. The click is handled below, on every page.
export function listButton(list, ids, name = '') {
  const all = [].concat(ids).map(Number).filter((id) => id > 0);
  if (!all.length) return '';
  const on = onAll(list, all);
  return `<button type="button" class="ghost add-btn${on ? ' on' : ''}" data-list="${list}" data-list-ids="${all.join(',')}" aria-pressed="${on}"${
    name ? hintAttr(t('Puts “{name}” on the shopping list or takes it off again.', { name })) : ''}>${esc(label(on))}</button>`;
}

function markButtons() {
  for (const el of document.querySelectorAll('[data-list-ids]')) {
    const on = onAll(el.dataset.list, el.dataset.listIds.split(',').map(Number));
    el.classList.toggle('on', on);
    el.setAttribute('aria-pressed', String(on));
    el.textContent = label(on);
  }
}

document.addEventListener('click', async (e) => {
  const btn = e.target.closest?.('[data-list-ids]');
  if (!btn || btn.disabled) return;
  e.preventDefault();
  e.stopPropagation();
  const ids = Object.fromEntries(btn.dataset.listIds.split(',').map((id) => [id, 1]));
  await putOnList(btn.dataset.list, ids, btn.getAttribute('aria-pressed') !== 'true');
}, true);

// Loads what the lists are made of; false when the page has moved on meanwhile.
export async function loadLists(char, token) {
  await Promise.all([loadUpgrades(char).catch(() => null), loadConsumables(char).catch(() => null)]);
  markButtons();
  return isCurrentRender(token);
}
