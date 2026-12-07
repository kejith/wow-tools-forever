// Page "Price history": every item in Auctionator's price database (sim/tools/pricehistory) with its
// prices per day. Account-wide like Auctionator's data, so the character selection does not matter here.
// One bridge call; searching, filtering and drawing happen in the window.
//
// Categories follow the auction house: the item class, then its subclass (named by the game's table
// ItemSubClass in the client's language), then the slot where the items of the choice have several. Items can
// be picked into a comparison (the box in front of a row, or Ctrl/Shift-click): one chart with a line per item,
// in prices or as the change since each item's first day, and a table that is also the legend.
import { $, DASH, api, cached, content, errorBox, esc, help, helpAttr, hintAttr, isCurrentRender, itemIcon, loading, money, nextRenderToken, num, percent, quality, saveView, selectOption, shortDay, state, terms, th } from '../core.js';
import { locale, mark, t } from '../i18n.js';

const MAX_ROWS = 100;
const MAX_PICKS = 8; // one per colour of the categorical palette (--ph-s0 … --ph-s7 in style.css)
const CLASSES = {
  0: mark('Consumables'), 1: mark('Containers'), 2: mark('Weapons'), 3: mark('Gems'), 4: mark('Armor'),
  5: mark('Reagents'), 6: mark('Projectiles'), 7: mark('Trade goods'), 8: mark('Item enhancements'),
  9: mark('Recipes'), 11: mark('Quivers'), 12: mark('Quest items'), 13: mark('Keys'), 15: mark('Miscellaneous'),
  16: mark('Glyphs'),
};
// Slots by the table Item's InventoryType, in the auction house's order. A robe is a chest piece and a wand
// or gun a ranged weapon there too.
const SLOTS = [[1, mark('Head')], [2, mark('Neck')], [3, mark('Shoulders')], [16, mark('Back')], [5, mark('Chest')],
  [4, mark('Shirt')], [19, mark('Tabard')], [9, mark('Wrists')], [10, mark('Hands')], [6, mark('Waist')],
  [7, mark('Legs')], [8, mark('Feet')], [11, mark('Finger')], [12, mark('Trinket')], [13, mark('One-hand')],
  [17, mark('Two-hand')], [21, mark('Main Hand')], [22, mark('Off Hand')], [23, mark('Held in off hand')],
  [14, mark('Shield')], [15, mark('Ranged')], [25, mark('Thrown')], [24, mark('Ammo')], [27, mark('Quiver')],
  [18, mark('Bag')], [28, mark('Relic')]];
const SLOT_NAME = new Map(SLOTS);
const SLOT_ORDER = new Map(SLOTS.map(([v], i) => [v, i]));
const SLOT_SAME = { 20: 5, 26: 15 };
const OTHER = -2; // items without a known class or subclass
const SORTS = [['name', mark('name')], ['price', mark('price, highest first')], ['offers', mark('offers, most first')],
  ['rising', mark('change, rising first')], ['falling', mark('change, falling first')]];
const RANGES = [[0, mark('all')], [30, mark('30 days')], [90, mark('90 days')], [365, mark('1 year')]];

const DAY_MS = 86400000;
const isoOf = (d, day) => new Date(Date.parse(d.day0) + day * DAY_MS).toISOString().slice(0, 10);
const dateText = (iso) => new Date(`${iso}T12:00:00Z`).toLocaleDateString(locale(), { dateStyle: 'medium', timeZone: 'UTC' });
const nameOf = (it) => it.name || t('Item #{id}', { id: it.id });
const classOf = (it) => (it.cls !== null && it.cls !== undefined && CLASSES[it.cls] ? it.cls : OTHER);
const subOf = (it) => (Number.isInteger(it.sub) && it.sub >= 0 ? it.sub : OTHER);
const slotOf = (it) => { const v = SLOT_SAME[it.inv] ?? it.inv; return SLOT_NAME.has(v) ? v : null; };
const subName = (d, cls, sub) => (sub === OTHER ? t('other') : d.subclasses?.[cls]?.[sub] || t('Subclass {n}', { n: sub }));
const colour = (c) => `var(--ph-s${c})`;
const signedPct = (v) => (Math.round(v) === 0 ? `±${percent(0)}` : `${v > 0 ? '+' : '−'}${percent(Math.abs(Math.round(v)))}`);

// Per data set once: lowered names, the numbers the sorting needs and the items by ID.
const prepared = new WeakMap();
function prepare(d) {
  if (prepared.has(d)) return prepared.get(d);
  for (const it of d.items) {
    const first = it.days[0];
    const last = it.days[it.days.length - 1];
    it.lower = (it.name || '').toLocaleLowerCase(locale());
    it.lastDay = last[0];
    it.offers = last[3];
    it.change = first[1] > 0 && it.days.length > 1 ? (last[1] - first[1]) / first[1] : null;
  }
  const counts = new Map();
  for (const it of d.items) counts.set(classOf(it), (counts.get(classOf(it)) || 0) + 1);
  const p = { counts, byId: new Map(d.items.map((it) => [it.id, it])) };
  prepared.set(d, p);
  return p;
}

const changeText = (change) => {
  if (change === null || change === undefined) return DASH;
  const n = Math.round(change * 100);
  if (n === 0) return `<span class="muted">±${percent(0)}</span>`;
  return `<span class="${n > 0 ? 'good' : 'loss'}">${n > 0 ? '+' : '−'}${percent(Math.abs(n))}</span>`;
};

// The category filters as the auction house has them: class, subclass, slot.
const inClass = (it, o) => o.cls === -1 || classOf(it) === o.cls;
const inSub = (it, o) => o.sub === -1 || subOf(it) === o.sub;
const inSlot = (it, o) => o.inv === -1 || slotOf(it) === o.inv;

function countBy(items, key) {
  const out = new Map();
  for (const it of items) {
    const k = key(it);
    if (k !== null) out.set(k, (out.get(k) || 0) + 1);
  }
  return out;
}

// What the subclass and slot selects offer for the class (and subclass) chosen.
function categories(d) {
  const o = state.prices;
  const ofClass = o.cls === -1 ? [] : d.items.filter((it) => inClass(it, o));
  const subs = countBy(ofClass, subOf);
  if (o.sub !== -1 && !subs.has(o.sub)) o.sub = -1;
  const slots = countBy(ofClass.filter((it) => inSub(it, o)), slotOf);
  if (o.inv !== -1 && !slots.has(o.inv)) o.inv = -1;
  return { subs, slots };
}

function categoriesHtml(d, p) {
  const o = state.prices;
  const { subs, slots } = categories(d);
  const classes = [...p.counts.keys()].sort((a, b) => (a === OTHER) - (b === OTHER) || t(CLASSES[a] || '').localeCompare(t(CLASSES[b] || ''), locale()));
  const subKeys = [...subs.keys()].sort((a, b) => (a === OTHER) - (b === OTHER) || subName(d, o.cls, a).localeCompare(subName(d, o.cls, b), locale()));
  const slotKeys = [...slots.keys()].sort((a, b) => SLOT_ORDER.get(a) - SLOT_ORDER.get(b));
  const total = (m) => [...m.values()].reduce((s, n) => s + n, 0);
  let html = `<label>${esc(t('Category'))}<select id="ph-cls">${selectOption(-1, t('all ({n})', { n: num(d.count) }), o.cls)}${classes.map((c) => selectOption(c,
    `${c === OTHER ? t('other') : t(CLASSES[c])} (${num(p.counts.get(c))})`, o.cls)).join('')}</select></label>`;
  if (subKeys.length > 1) {
    html += `<label>${esc(t('Subcategory'))}<select id="ph-sub">${selectOption(-1, t('all ({n})', { n: num(total(subs)) }), o.sub)}${subKeys.map((s) => selectOption(s,
      `${subName(d, o.cls, s)} (${num(subs.get(s))})`, o.sub)).join('')}</select></label>`;
  }
  if (slotKeys.length > 1) {
    html += `<label>${esc(t('Slot'))}<select id="ph-inv">${selectOption(-1, t('all ({n})', { n: num(total(slots)) }), o.inv)}${slotKeys.map((s) => selectOption(s,
      `${t(SLOT_NAME.get(s))} (${num(slots.get(s))})`, o.inv)).join('')}</select></label>`;
  }
  return html;
}

// What the search box asks for: an item ID (also "#123" or a pasted item link), or words that must all be
// in the name. Ranked like the addon: exact name, then names starting with the text, then shorter names.
function search(d, o) {
  const text = o.query.trim();
  const id = Number((text.match(/item:(\d+)/) || text.match(/^#?(\d+)$/) || [])[1]);
  let hits = d.items;
  if (o.cls !== -1) hits = hits.filter((it) => inClass(it, o) && inSub(it, o) && inSlot(it, o));
  if (o.recent) hits = hits.filter((it) => it.lastDay >= d.lastScanDay);
  if (id) return hits.filter((it) => it.id === id);
  const query = text.toLocaleLowerCase(locale());
  const words = query.split(/\s+/).filter(Boolean);
  if (words.length) hits = hits.filter((it) => words.every((w) => it.lower.includes(w)));
  const rank = (it) => (it.lower === query ? 0 : it.lower.startsWith(query) ? 1 : 2);
  const by = {
    name: (a, b) => (words.length ? rank(a) - rank(b) || a.lower.length - b.lower.length : 0) || (!a.name - !b.name)
      || a.lower.localeCompare(b.lower, locale()) || a.id - b.id,
    price: (a, b) => b.m - a.m,
    offers: (a, b) => (b.offers ?? -1) - (a.offers ?? -1),
    rising: (a, b) => (b.change ?? -Infinity) - (a.change ?? -Infinity),
    falling: (a, b) => (a.change ?? Infinity) - (b.change ?? Infinity),
  }[o.sort] || (() => 0);
  return [...hits].sort(by);
}

const pickOf = (id) => state.prices.picks.find((p) => p.id === id);

// The box that puts an item into the comparison or takes it out; it wears the item's colour there.
function pickButton(id) {
  const p = pickOf(id);
  const full = !p && state.prices.picks.length >= MAX_PICKS;
  const hint = p ? t('Remove from the comparison') : full ? t('At most {n} items can be compared.', { n: MAX_PICKS }) : t('Add to the comparison (or Ctrl-click the row)');
  return `<button type="button" class="ph-pick${p ? ' on' : ''}${full ? ' full' : ''}" data-ph-pick="${id}" aria-pressed="${p ? 'true' : 'false'}"
    aria-label="${esc(hint)}"${p ? ` style="--c:${colour(p.c)}"` : ''}${hintAttr(hint)}></button>`;
}

function resultsHtml(d, hits, selected) {
  if (!hits.length) return `<p class="muted small ph-none">${esc(t('No item matches.'))}</p>`;
  const rows = hits.slice(0, MAX_ROWS).map((it) => `<div class="ph-row${it.id === selected ? ' active' : ''}">${pickButton(it.id)}
      <button type="button" class="ph-open" data-ph-item="${it.id}">${itemIcon(it.id, it.q, 'sm')}<span class="ph-name ${quality(it.q)}${it.name ? '' : ' muted'}">${esc(nameOf(it))}</span>
      <span class="ph-price">${money(it.m)}</span></button></div>`).join('');
  const more = hits.length > MAX_ROWS ? `<p class="muted small ph-none">${esc(t('{n} more: narrow the search.', { n: num(hits.length - MAX_ROWS) }))}</p>` : '';
  return rows + more;
}

function visibleDays(d, it) {
  const range = state.prices.range || 0;
  if (!range) return it.days;
  const cutoff = d.lastDay - range + 1;
  const sub = it.days.filter((p) => p[0] >= cutoff);
  return sub.length ? sub : it.days;
}

// The labels of both axes, shared by the single chart and the comparison.
function axes(d, W, H, x, y, grid, first, lastDay, label) {
  const yLabels = grid.map((v) => `<span style="top:${((y(v) / H) * 100).toFixed(1)}%">${label(v)}</span>`).join('');
  const middle = Math.floor((first + lastDay) / 2);
  const xDays = [first, ...(lastDay - first >= 4 ? [middle] : []), ...(lastDay > first ? [lastDay] : [])];
  const xLabels = xDays.map((day) => `<span style="left:${((x(day) / W) * 100).toFixed(1)}%">${esc(shortDay(isoOf(d, day)))}</span>`).join('');
  return { yLabels, xLabels };
}

// Price of the item per day: a line through the lowest price, a band up to the highest minimum price of
// the day, bars for the offers along the bottom. The time axis runs to the newest day of the whole
// database, so an item that left the auction house ends early. Hover a day for its numbers.
function chart(d, it, days) {
  const W = 760, H = 240, BARS = 0.22;
  const first = days[0][0];
  const span = Math.max(d.lastDay, it.lastDay) - first + 1;
  const slot = W / span;
  const x = (day) => (day - first + 0.5) * slot;
  let lo = Math.min(...days.map((p) => p[1]));
  let hi = Math.max(...days.map((p) => p[2]));
  const pad = (hi - lo) * 0.12 || Math.max(1, hi * 0.1);
  lo = Math.max(0, lo - pad);
  hi += pad;
  const y = (v) => H - ((v - lo) / (hi - lo)) * H;
  const most = Math.max(0, ...days.map((p) => p[3] || 0));
  const width = Math.max(2, Math.min(18, slot * 0.6));
  const grid = [0, 1, 2, 3].map((i) => lo + ((hi - lo) * i) / 3);
  const parts = [];
  for (const v of grid) parts.push(`<line class="grid" x1="0" x2="${W}" y1="${y(v).toFixed(1)}" y2="${y(v).toFixed(1)}"/>`);
  for (const [day, low, high, offers] of days) {
    const cx = x(day);
    if (most && offers) {
      const h = (offers / most) * H * BARS;
      parts.push(`<rect class="offers" x="${(cx - width / 2).toFixed(1)}" y="${(H - h).toFixed(1)}" width="${width.toFixed(1)}" height="${h.toFixed(1)}"/>`);
    }
    if (high > low) {
      parts.push(`<rect class="band" x="${(cx - width / 4).toFixed(1)}" y="${y(high).toFixed(1)}" width="${(width / 2).toFixed(1)}" height="${(y(low) - y(high)).toFixed(1)}"/>`);
    }
  }
  const line = days.map((p) => `${x(p[0]).toFixed(1)},${y(p[1]).toFixed(1)}`).join(' ');
  parts.push(`<polyline class="low" points="${line}"/>`);
  // Zero-length paths with round caps: dots that stay round although the drawing stretches.
  for (const p of days) parts.push(`<path class="dot" d="M${x(p[0]).toFixed(1)} ${y(p[1]).toFixed(1)}h0.01"/>`);
  for (const [day, low, high, offers] of days) {
    const tip = `<b>${esc(dateText(isoOf(d, day)))}</b><dl class="terms"><dt>${esc(t('Lowest price'))}</dt><dd>${money(low)}</dd>
      ${high > low ? `<dt>${esc(t('Highest minimum price'))}</dt><dd>${money(high)}</dd>` : ''}
      ${offers !== null ? `<dt>${esc(t('Offers'))}</dt><dd>${num(offers)}</dd>` : ''}</dl>`;
    parts.push(`<rect class="hit" x="${(x(day) - slot / 2).toFixed(1)}" y="0" width="${slot.toFixed(1)}" height="${H}"${helpAttr(tip)}/>`);
  }
  const { yLabels, xLabels } = axes(d, W, H, x, y, grid, first, first + span - 1, (v) => money(Math.round(v)));
  return `<div class="ph-chart"><div class="ph-y small">${yLabels}</div>
      <svg viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" role="img" aria-label="${esc(t('Price history of {name}', { name: nameOf(it) }))}">${parts.join('')}</svg>
      <div class="ph-x small muted">${xLabels}</div></div>
    <div class="legend small"><span class="key ph-low"></span>${esc(t('lowest price of the day'))}
      <span class="key ph-band"></span>${esc(t('up to the highest minimum price'))} <span class="key ph-offers"></span>${esc(t('offers'))}</div>`;
}

// Lowest, highest, average and change over the days shown.
function summary(days) {
  const lows = days.map((p) => p[1]);
  const first = days[0];
  const last = days[days.length - 1];
  return {
    low: Math.min(...lows),
    high: Math.max(...lows),
    average: Math.round(lows.reduce((sum, v) => sum + v, 0) / lows.length),
    change: first[1] > 0 && days.length > 1 ? (last[1] - first[1]) / first[1] : null,
    offers: last[3],
  };
}

function itemHtml(d, it) {
  if (!it) return `<div class="card"><p class="muted">${esc(t('Pick an item on the left.'))}</p></div>`;
  const days = visibleDays(d, it);
  const s = summary(days);
  const gone = it.lastDay < d.lastScanDay;
  const picked = pickOf(it.id);
  const full = !picked && state.prices.picks.length >= MAX_PICKS;
  const stat = (label, value, sub = '') => `<div><h2>${esc(label)}</h2><div class="big">${value}</div>${sub ? `<div class="small muted">${sub}</div>` : ''}</div>`;
  const rows = [...days].reverse().map(([day, low, high, offers]) => `<tr><td>${esc(dateText(isoOf(d, day)))}</td>
      <td class="num">${money(low)}</td><td class="num">${high > low ? money(high) : DASH}</td><td class="num">${offers !== null ? num(offers) : DASH}</td></tr>`).join('');
  return `<div class="card">
      <div class="ph-head">${itemIcon(it.id, it.q)}<div><h3 class="${quality(it.q)}">${esc(nameOf(it))}</h3>
        <div class="small muted">${esc(t('Item ID {id}', { id: it.id }))}${gone ? ` · <span class="warn-text">${esc(t('not in the last scan'))}</span>` : ''}</div></div>
        <span class="spacer"></span><button type="button" class="ghost" data-ph-pick="${it.id}"${full ? ' disabled' : ''}>${esc(picked ? t('Remove from the comparison') : t('Add to the comparison'))}</button></div>
      <div class="ph-stats">
        ${stat(t('Last price'), money(it.m), esc(t('seen on {date}', { date: dateText(isoOf(d, it.lastDay)) })))}
        ${stat(t('Lowest'), money(s.low))}
        ${stat(t('Highest'), money(s.high))}
        ${stat(t('Average'), money(s.average))}
        ${stat(t('Change'), changeText(s.change), esc(t('{n} days with prices', { n: days.length })))}
        ${stat(t('Offers'), s.offers !== null ? num(s.offers) : DASH, esc(t('on the last day')))}
      </div>
      ${chart(d, it, days)}</div>
    <div class="section"><h2>${esc(t('Days'))}</h2><div class="card"><table class="compact"><thead><tr>${th([t('Day')], [t('Lowest price'), 'num'],
      [t('Highest minimum price'), 'num', esc(t('Auctionator notes the lowest and the highest minimum price of a day when it sees the item more than once that day.'))],
      [t('Offers'), 'num', esc(t('The most offers Auctionator saw that day.'))])}</tr></thead><tbody>${rows}</tbody></table></div></div>`;
}

// The items of the comparison with their days in the range shown.
function compared(d, p) {
  return state.prices.picks.map((pick) => ({ pick, it: p.byId.get(pick.id) })).filter((s) => s.it)
    .map((s) => ({ ...s, days: visibleDays(d, s.it) }));
}

// One line per item through its lowest price per day, in prices or as the change since its first day shown
// (so that a cheap herb and an expensive weapon share one axis). Hover a day for every item's number.
function compareChart(d, series, pct) {
  const W = 760, H = 240;
  const first = Math.min(...series.map((s) => s.days[0][0]));
  const lastDay = Math.max(d.lastDay, ...series.map((s) => s.it.lastDay));
  const span = lastDay - first + 1;
  const slot = W / span;
  const x = (day) => (day - first + 0.5) * slot;
  const value = (s, low) => (pct ? (s.days[0][1] > 0 ? (low / s.days[0][1] - 1) * 100 : null) : low);
  const values = series.flatMap((s) => s.days.map((p) => value(s, p[1]))).filter((v) => v !== null);
  let lo = Math.min(...values, ...(pct ? [0] : []));
  let hi = Math.max(...values, ...(pct ? [0] : []));
  const pad = (hi - lo) * 0.1 || Math.max(1, Math.abs(hi) * 0.1);
  lo = pct ? lo - pad : Math.max(0, lo - pad);
  hi += pad;
  const y = (v) => H - ((v - lo) / (hi - lo)) * H;
  // Percentages on round steps (1, 2 or 5 times a power of ten), prices on thirds as in the single chart.
  let grid = [0, 1, 2, 3].map((i) => lo + ((hi - lo) * i) / 3);
  if (pct) {
    const raw = (hi - lo) / 4;
    const power = 10 ** Math.floor(Math.log10(raw));
    const step = [1, 2, 5, 10].map((m) => m * power).find((s) => s >= raw);
    grid = [];
    for (let v = Math.ceil(lo / step) * step; v <= hi; v += step) grid.push(v);
  }
  const parts = grid.map((v) => `<line class="grid" x1="0" x2="${W}" y1="${y(v).toFixed(1)}" y2="${y(v).toFixed(1)}"/>`);
  if (pct) parts.push(`<line class="zero" x1="0" x2="${W}" y1="${y(0).toFixed(1)}" y2="${y(0).toFixed(1)}"/>`);
  const byDay = series.map((s) => new Map(s.days.map((p) => [p[0], p])));
  for (const s of series) {
    const pts = s.days.map((p) => [x(p[0]), value(s, p[1])]).filter((q) => q[1] !== null);
    const style = `style="--c:${colour(s.pick.c)}"`;
    parts.push(`<polyline class="ser" ${style} points="${pts.map(([px, v]) => `${px.toFixed(1)},${y(v).toFixed(1)}`).join(' ')}"/>`);
    for (const [px, v] of pts) parts.push(`<path class="sdot" ${style} d="M${px.toFixed(1)} ${y(v).toFixed(1)}h0.01"/>`);
  }
  const days = [...new Set(series.flatMap((s) => s.days.map((p) => p[0])))].sort((a, b) => a - b);
  for (const day of days) {
    const lines = series.map((s, i) => {
      const p = byDay[i].get(day);
      if (!p) return '';
      const v = value(s, p[1]);
      return `<dt><span class="key" style="background:${colour(s.pick.c)}"></span>${esc(nameOf(s.it))}</dt><dd>${money(p[1])}${pct && v !== null ? ` · ${signedPct(v)}` : ''}</dd>`;
    }).join('');
    const tip = `<b>${esc(dateText(isoOf(d, day)))}</b><dl class="terms ph-tip">${lines}</dl>`;
    parts.push(`<rect class="hit" x="${(x(day) - slot / 2).toFixed(1)}" y="0" width="${slot.toFixed(1)}" height="${H}"${helpAttr(tip)}/>`);
  }
  const { yLabels, xLabels } = axes(d, W, H, x, y, grid, first, lastDay, (v) => (pct ? signedPct(v) : money(Math.round(v))));
  const names = series.map((s) => nameOf(s.it)).join(', ');
  return `<div class="ph-chart"><div class="ph-y small">${yLabels}</div>
      <svg viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" role="img" aria-label="${esc(t('Price history of {name}', { name: names }))}">${parts.join('')}</svg>
      <div class="ph-x small muted">${xLabels}</div></div>`;
}

function compareHtml(d, p) {
  const o = state.prices;
  const series = compared(d, p);
  if (!series.length) return `<div class="card"><p class="muted">${esc(t('Pick items with the box in front of a row to compare them.'))}</p></div>`;
  const pct = o.scale === 'change';
  const stats = series.map((s) => summary(s.days));
  const averages = stats.map((s) => s.average).filter((v) => v > 0);
  const spread = averages.length > 1 ? Math.max(...averages) / Math.min(...averages) : 1;
  const scales = [['price', t('Price')], ['change', t('Change since the first day')]];
  const pills = scales.map(([v, label]) => `<button type="button" class="pill${o.scale === v ? ' active' : ''}" data-ph-scale="${v}">${esc(label)}</button>`).join('');
  const rows = series.map((s, i) => {
    const st = stats[i];
    return `<tr><td><span class="ph-legend"><span class="key" style="background:${colour(s.pick.c)}"></span>${itemIcon(s.it.id, s.it.q, 'sm')}
        <button type="button" class="link ${quality(s.it.q)}" data-ph-item="${s.it.id}"${hintAttr(nameOf(s.it))}>${esc(nameOf(s.it))}</button></span></td>
      <td class="num">${money(s.it.m)}</td><td class="num">${money(st.average)}</td>
      <td class="num">${changeText(st.change)}</td><td class="num">${st.offers !== null ? num(st.offers) : DASH}</td>
      <td class="act-col"><button type="button" class="exclude-btn" data-ph-pick="${s.it.id}" aria-label="${esc(t('Remove from the comparison'))}"${hintAttr(t('Remove from the comparison'))}>×</button></td></tr>`;
  }).join('');
  return `<div class="card">
      <div class="ph-compare-head"><h3>${esc(t('Comparison'))}</h3><span class="gph-pills">${pills}</span>
        <span class="spacer"></span><button type="button" class="ghost" data-ph-clear>${esc(t('Clear the comparison'))}</button></div>
      ${!pct && spread >= 10 ? `<p class="small muted">${esc(t('The prices are far apart: “Change since the first day” shows how each one moved.'))}</p>` : ''}
      ${compareChart(d, series, pct)}
      <div class="ph-compare-wrap"><table class="compact ph-compare"><thead><tr>${th([t('Item')], [t('Last price'), 'num'],
        [t('Average'), 'num', esc(t('Over the lowest price of each day shown.'))],
        [t('Change'), 'num', esc(t('From the first to the last day with a price.'))], [t('Offers'), 'num', esc(t('On the last day.'))], [''])}</tr></thead><tbody>${rows}</tbody></table></div></div>`;
}

// The right side: the comparison or one item, with tabs between them while there is a comparison.
function panelHtml(d, p) {
  const o = state.prices;
  const item = p.byId.get(o.item);
  const compare = o.view === 'compare' && o.picks.length > 0;
  const tabs = o.picks.length ? `<div class="gph-pills ph-tabs"><button type="button" class="pill${compare ? '' : ' active'}" data-ph-view="item">${esc(item ? nameOf(item) : t('Item'))}</button>
      <button type="button" class="pill${compare ? ' active' : ''}" data-ph-view="compare">${esc(t('Comparison ({n})', { n: o.picks.length }))}</button></div>` : '';
  return tabs + (compare ? compareHtml(d, p) : itemHtml(d, item));
}

function about(d) {
  return terms([
    [t('Price'), t('The lowest buyout Auctionator saw, per day. Lowest, highest and average are over the lowest price of each day.')],
    [t('Change'), t('From the first to the last day with a price.')],
    [t('Category'), t('As in the auction house: the kind of item, then its subcategory and, where the items differ in it, the slot.')],
    [t('Comparison'), t('The box in front of a row (or Ctrl-click) puts the item into the comparison: up to {n} items in one chart, in prices or as the change since each one’s first day.', { n: MAX_PICKS })],
    [t('Last scan'), t('The last day on which Auctionator saw at least 30% as many items as on its biggest day. Days with fewer come from single searches.')],
    [t('Days'), t('Auctionator keeps a number of days (21 unless set otherwise in its options) and also notes prices from single searches.')],
    [t('Without a name'), t('Items the game data and the addon do not name yet. Search them by item ID; the next item export (closing the auction house) usually brings their names.')],
  ], d.unnamed ? t('{n} items have no name yet.', { n: num(d.unnamed) }) : '');
}

let data = null; // the data set the open page shows; the search redraws only the list

function renderPanel(d) {
  $('#ph-item').innerHTML = panelHtml(d, prepare(d));
}

function selectItem(d, id) {
  state.prices.item = id;
  state.prices.view = 'item';
  saveView();
  for (const el of content.querySelectorAll('[data-ph-item]')) el.closest('.ph-row')?.classList.toggle('active', Number(el.dataset.phItem) === id);
  renderPanel(d);
}

function refreshResults(d, pickFirst) {
  const o = state.prices;
  const hits = search(d, o);
  if (pickFirst && hits.length && !hits.some((it) => it.id === o.item)) o.item = hits[0].id;
  $('#ph-count').textContent = t(hits.length === 1 ? mark('1 item') : mark('{n} items'), { n: num(hits.length) });
  $('#ph-results').innerHTML = resultsHtml(d, hits, o.item);
  return hits;
}

// Puts an item into the comparison or takes it out. A colour stays with its item while it is compared.
function togglePick(d, id) {
  const o = state.prices;
  const i = o.picks.findIndex((p) => p.id === id);
  if (i >= 0) o.picks.splice(i, 1);
  else {
    if (o.picks.length >= MAX_PICKS) return;
    const used = new Set(o.picks.map((p) => p.c));
    let c = 0;
    while (used.has(c)) c++;
    o.picks.push({ id, c });
    if (o.picks.length >= 2) o.view = 'compare';
  }
  if (!o.picks.length) o.view = 'item';
  saveView();
  updatePickButtons();
  renderPanel(d);
}

// The boxes of the list follow the comparison in place, so the list keeps its scroll position and focus.
function updatePickButtons() {
  const tmp = document.createElement('div');
  for (const b of content.querySelectorAll('#ph-results [data-ph-pick]')) {
    tmp.innerHTML = pickButton(Number(b.dataset.phPick));
    const fresh = tmp.firstElementChild;
    for (const a of [...b.attributes]) if (!fresh.hasAttribute(a.name)) b.removeAttribute(a.name);
    for (const a of fresh.attributes) b.setAttribute(a.name, a.value);
  }
}

// A saved comparison holds only items the database still has, each once, with a colour of its own.
function cleanPicks(p) {
  const o = state.prices;
  const seen = new Set();
  o.picks = (Array.isArray(o.picks) ? o.picks : []).filter((pick) => pick && Number.isFinite(pick.id) && Number.isInteger(pick.c)
    && pick.c >= 0 && pick.c < MAX_PICKS && p.byId.has(pick.id) && !seen.has(pick.id) && !seen.has(`c${pick.c}`)
    && seen.add(pick.id).add(`c${pick.c}`)).slice(0, MAX_PICKS);
  if (!['item', 'compare'].includes(o.view)) o.view = 'item';
  if (!['price', 'change'].includes(o.scale)) o.scale = 'price';
}

export async function renderPriceHistory(token = nextRenderToken()) {
  if (!state.cache.has('pricehistory')) content.innerHTML = loading(t('Reading Auctionator’s price database …'));
  const d = await cached('pricehistory', () => api.bridge('pricehistory'));
  if (!isCurrentRender(token)) return;
  if (d.error) { content.innerHTML = errorBox(d.error); return; }
  data = d;
  const p = prepare(d);
  const o = state.prices;
  if (o.cls !== -1 && !p.counts.has(o.cls)) o.cls = -1;
  if (o.cls === -1) { o.sub = -1; o.inv = -1; }
  cleanPicks(p);
  content.innerHTML = `<div class="controls">
      <label><span class="label">${esc(t('Search'))} ${help(esc(t('Words that must all be in the name, or an item ID.')))}</span>
        <input type="search" id="ph-query" value="${esc(o.query)}" placeholder="${esc(t('Name or item ID'))}" autocomplete="off"></label>
      <span class="ph-cats" id="ph-cats">${categoriesHtml(d, p)}</span>
      <label>${esc(t('Sort by'))}<select id="ph-sort">${SORTS.map(([v, label]) => selectOption(v, t(label), o.sort)).join('')}</select></label>
      <label>${esc(t('Range'))}<select id="ph-range">${RANGES.map(([v, label]) => selectOption(v, t(label), o.range)).join('')}</select></label>
      <label class="check"><input type="checkbox" id="ph-recent" ${o.recent ? 'checked' : ''}> ${esc(t('only items of the last scan'))}</label>
      <span class="spacer"></span>
      <div class="page-meta">${d.synced && d.market ? `${esc(d.market)} · <span class="badge ok">${esc(t('synced'))}</span> · ` : ''}${esc(t('Last scan {date}', { date: dateText(d.lastScanDate) }))}${d.unnamed ? ` · ${esc(t('{n} without a name', { n: num(d.unnamed) }))}` : ''} ${help(about(d))}</div>
    </div>
    <div class="ph-layout">
      <div class="card ph-list"><div class="small muted" id="ph-count"></div><div id="ph-results"></div></div>
      <div id="ph-item"></div>
    </div>`;
  refreshResults(d, true);
  renderPanel(d);
  let timer;
  $('#ph-query').addEventListener('input', (e) => {
    clearTimeout(timer);
    timer = setTimeout(() => {
      o.query = e.target.value;
      saveView();
      const before = o.item;
      refreshResults(d, true);
      if (o.item !== before && o.view === 'item') selectItem(d, o.item);
    }, 120);
  });
  const redraw = () => {
    saveView();
    const before = o.item;
    refreshResults(d, true);
    if (o.item !== before && o.view === 'item') selectItem(d, o.item);
  };
  // A change of class or subclass offers other subcategories and slots.
  $('#ph-cats').addEventListener('change', (e) => {
    const v = Number(e.target.value);
    if (e.target.id === 'ph-cls') { o.cls = v; o.sub = -1; o.inv = -1; }
    if (e.target.id === 'ph-sub') { o.sub = v; o.inv = -1; }
    if (e.target.id === 'ph-inv') o.inv = v;
    $('#ph-cats').innerHTML = categoriesHtml(d, p);
    redraw();
  });
  $('#ph-sort').addEventListener('change', (e) => { o.sort = e.target.value; redraw(); });
  $('#ph-range').addEventListener('change', (e) => {
    o.range = Number(e.target.value);
    saveView();
    renderPanel(d);
  });
  $('#ph-recent').addEventListener('change', (e) => { o.recent = e.target.checked; redraw(); });
}

content.addEventListener('click', (e) => {
  if (!data || state.page !== 'pricehistory') return;
  const o = state.prices;
  const pick = e.target.closest('[data-ph-pick]');
  if (pick) { if (!pick.disabled) togglePick(data, Number(pick.dataset.phPick)); return; }
  const row = e.target.closest('[data-ph-item]');
  if (row) {
    const id = Number(row.dataset.phItem);
    if ((e.ctrlKey || e.shiftKey || e.metaKey) && row.classList.contains('ph-open')) togglePick(data, id);
    else selectItem(data, id);
    return;
  }
  const view = e.target.closest('[data-ph-view]');
  if (view) { o.view = view.dataset.phView; saveView(); renderPanel(data); return; }
  const scale = e.target.closest('[data-ph-scale]');
  if (scale) { o.scale = scale.dataset.phScale; saveView(); renderPanel(data); return; }
  if (e.target.closest('[data-ph-clear]')) {
    o.picks = [];
    o.view = 'item';
    saveView();
    updatePickButtons();
    renderPanel(data);
  }
});
