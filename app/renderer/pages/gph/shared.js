// Shared constants, formatters, SVG charts and reusable fragments for the Gold per hour page.
import { esc, hintAttr, itemIcon, money, num, percent, quality, signedMoney, state, th, upTo, when } from '../../core.js';
import { mark, t } from '../../i18n.js';

export const GPH_CATS = [
  ['herb', mark('Herbalism')],
  ['mining', mark('Mining')],
  ['skinning', mark('Skinning')],
  ['fishing', mark('Fishing')],
  ['enchanting', mark('Enchanting')],
  ['engineering', mark('Engineering')],
  ['pickpocket', mark('Pickpocket')],
  ['treasure', mark('Treasure')],
  ['dungeon', mark('Dungeon')],
  ['raid', mark('Raid')],
  ['loot', mark('Overworld')],
];
export const CAT_LABEL = Object.fromEntries(GPH_CATS);
const CAT_ORDER = Object.fromEntries(GPH_CATS.map(([k], i) => [k, i]));
const LEGACY_CAT_LABEL = { gather: mark('Gathering') };
export const CAT_COLOR = {
  herb: '#4ce64c',
  mining: '#d48844',
  skinning: '#c49a5c',
  fishing: '#4ca6e6',
  enchanting: '#b366ff',
  engineering: '#d4ab48',
  pickpocket: '#e6d64c',
  treasure: '#d4a63b',
  dungeon: '#a882e6',
  raid: '#e65c5c',
  loot: '#7fa7e0',
  gather: '#d48844',
};
export const catLabel = (k) => (CAT_LABEL[k] ? t(CAT_LABEL[k]) : LEGACY_CAT_LABEL[k] ? t(LEGACY_CAT_LABEL[k]) : k);
export const catColor = (k) => CAT_COLOR[k] || '#9e9589';

// Returns active categories (gold > 0 or items > 0) sorted by gold descending, deterministic tie-break.
export function activeCategories(categoriesObj) {
  if (!categoriesObj) return [];
  return Object.entries(categoriesObj)
    .filter(([, cat]) => (cat?.gold || 0) > 0 || (cat?.items?.length || 0) > 0)
    .sort(([ka, a], [kb, b]) => {
      const diff = (b?.gold || 0) - (a?.gold || 0);
      if (diff !== 0) return diff;
      const oa = CAT_ORDER[ka] ?? 999;
      const ob = CAT_ORDER[kb] ?? 999;
      return oa !== ob ? oa - ob : ka.localeCompare(kb);
    })
    .map(([k]) => k);
}
export const ACTIONS = {
  start: mark('Start'), stop: mark('Pause'), reset: mark('Finish'), resetglobal: mark('Reset Global'),
  editsession: mark('Edit session'), deletesession: mark('Delete session'),
};

export const SESSION_CATS = [
  ['farming', mark('Farming'), '#ffd100'],
  ['gathering', mark('Gathering'), '#4ce64c'],
  ['questing', mark('Questing'), '#66b8ff'],
  ['grinding', mark('Grinding'), '#d48844'],
  ['dungeon', mark('Dungeon'), '#a882e6'],
  ['raid', mark('Raid'), '#e65c5c'],
  ['pvp', mark('PvP / BG'), '#f05454'],
  ['reputation', mark('Reputation'), '#42d4ba'],
  ['leveling', mark('Leveling'), '#b87aff'],
  ['other', mark('Other'), '#9e9589'],
];
const SESSION_CAT_LABEL = Object.fromEntries(SESSION_CATS.map(([k, lbl]) => [k, lbl]));
const SESSION_CAT_COLOR = Object.fromEntries(SESSION_CATS.map(([k, , col]) => [k, col]));
export const sessionCatLabel = (k) => (!k ? t('Uncategorized') : (SESSION_CAT_LABEL[k] ? t(SESSION_CAT_LABEL[k]) : k));
export const sessionCatColor = (k) => SESSION_CAT_COLOR[k] || '#66b8ff';
export const sessionKey = (h) => String(h?.id || h?.started || h?.archived || '');

export const PERIODS = [
  ['today', mark('Today')],
  ['days7', mark('7 days')],
  ['days30', mark('30 days')],
  ['allTime', mark('All time')],
];

export const WEALTH_RANGES = [
  [1, mark('24h')],
  [7, mark('7 days')],
  [30, mark('30 days')],
  [0, mark('all')],
];

export const INCOME_LABELS = {
  ah: mark('Auction House sales'),
  dungeon: mark('Dungeon gold'),
  loot: mark('Mob loot'),
  quest: mark('Quests'),
  vendor: mark('Vendor sales'),
  trade: mark('Trade'),
  mail: mark('Mail'),
  other: mark('Other'),
};

export const EXPENSE_LABELS = {
  repair: mark('Repairs'),
  ahBuy: mark('AH purchases'),
  ahDeposit: mark('AH deposits'),
  vendor: mark('Vendor purchases'),
  taxi: mark('Flight paths'),
  trainer: mark('Trainer'),
  mail: mark('Mail / postage'),
  trade: mark('Trade'),
  other: mark('Other'),
};

export const QUALITY_OPTIONS = [
  [0, mark('Poor')],
  [1, mark('Common')],
  [2, mark('Uncommon')],
  [3, mark('Rare')],
  [4, mark('Epic')],
  [5, mark('Legendary')],
];

export function duration(sec) {
  const s = Math.max(0, Math.round(sec || 0));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  return h ? `${h} h ${String(m).padStart(2, '0')} min` : `${m} min`;
}

export function rate(copper) {
  if (copper === null || copper === undefined) return `<span class="muted"${hintAttr(t('Only from one minute of session time on'))}>–</span>`;
  const c = Math.round(copper);
  return money(c >= 10000 ? c - (c % 100) : c);
}

export const gphSignedMoney = (copper) => signedMoney(copper, true);

export function fmtGoldAxis(c) {
  return `${upTo(c / 10000, Math.abs(c) >= 100000 ? 0 : 1)} g`;
}

export function shareBar(pct, cls = '') {
  const w = Math.max(0, Math.min(100, pct || 0));
  return `<span class="gph-share"><span class="gph-share-bar ${cls}"><span style="width:${w.toFixed(1)}%"></span></span><span class="muted small">${percent(Math.round(w))}</span></span>`;
}

export function periodButtons(group, active) {
  return `<div class="gph-pills">${PERIODS.map(([k, lbl]) => `<button type="button" class="pill${k === active ? ' active' : ''}" data-gph-period="${group}:${k}">${esc(t(lbl))}</button>`).join('')}</div>`;
}

function sampleCats(s) {
  if (s && s.cats && typeof s.cats === 'object') return s.cats;
  const out = {};
  for (const k of ['herb', 'loot', 'gather', 'dungeon']) {
    if ((s?.[k] || 0) > 0) out[k] = s[k];
  }
  return out;
}

function sampleTotal(s) {
  if (typeof s?.total === 'number') return s.total;
  return Object.values(sampleCats(s)).reduce((sum, v) => sum + (v || 0), 0);
}

export function gphChart(samples, { width = 640, height = 170, small = false } = {}) {
  if (!samples || samples.length < 2) {
    return `<p class="muted small">${esc(t('A curve needs at least two samples (every 5 minutes of session time, plus at start and stop).'))}</p>`;
  }
  const pad = small ? 3 : 2;
  const T = samples[samples.length - 1].t || 1;
  const hi = Math.max(1, ...samples.map(sampleTotal));
  const x = (time) => pad + (time / T) * (width - 2 * pad);
  const y = (v) => pad + ((hi - v) / hi) * (height - 2 * pad);
  const line = (f) => samples.map((s) => `${x(s.t).toFixed(1)},${y(f(s)).toFixed(1)}`).join(' ');
  const axis = small ? '' : `<line class="axis" x1="0" x2="${width}" y1="${y(0)}" y2="${y(0)}"/>
    <line class="grid" x1="0" x2="${width}" y1="${y(hi)}" y2="${y(hi)}"/>`;

  const lastCats = sampleCats(samples[samples.length - 1]);
  const catSet = new Set();
  for (const s of samples) {
    for (const [k, v] of Object.entries(sampleCats(s))) {
      if ((v || 0) > 0) catSet.add(k);
    }
  }
  const activeKeys = [...catSet].sort((a, b) => {
    const diff = (lastCats[b] || 0) - (lastCats[a] || 0);
    if (diff !== 0) return diff;
    const oa = CAT_ORDER[a] ?? 999;
    const ob = CAT_ORDER[b] ?? 999;
    return oa !== ob ? oa - ob : a.localeCompare(b);
  });

  const tip = samples.map((s) => {
    const sc = sampleCats(s);
    const parts = activeKeys
      .filter((k) => (sc[k] || 0) > 0)
      .map((k) => `${catLabel(k)} ${fmtGoldAxis(sc[k])}`);
    return parts.length
      ? `${duration(s.t)}: ${fmtGoldAxis(sampleTotal(s))} (${parts.join(', ')})`
      : `${duration(s.t)}: ${fmtGoldAxis(sampleTotal(s))}`;
  }).join('\n');

  const lines = activeKeys.map((k) => `<polyline style="stroke:${catColor(k)}" points="${line((s) => sampleCats(s)[k] || 0)}"/>`).join('\n      ');
  const svg = `<svg class="gph-chart${small ? ' small' : ''}" viewBox="0 0 ${width} ${height}" preserveAspectRatio="none" role="img" aria-label="${esc(t('Gold over the session time'))}">
      <title>${esc(tip)}</title>${axis}
      ${lines}
      <polyline class="total" points="${line(sampleTotal)}"/>
    </svg>`;
  if (small) return svg;
  const legendItems = activeKeys.map((k) => `<span class="key" style="background:${catColor(k)}"></span>${esc(catLabel(k))}`).join('\n      ');
  return `<div class="chart-axis small muted"><span>${fmtGoldAxis(hi)}</span></div>${svg}
    <div class="chart-axis small muted"><span>0</span><span>${duration(T)}</span></div>
    <div class="legend small"><span class="key total"></span>${esc(t('Total'))}
      ${legendItems}</div>`;
}

export function wealthChart(points, valKey, { width = 760, height = 210 } = {}) {
  if (!points || points.length < 2) {
    return `<p class="muted small">${esc(t('At least two wealth snapshots are needed to draw a curve. Play or reload to record more points.'))}</p>`;
  }
  const pad = 4;
  const tMin = points[0].t;
  const tMax = Math.max(tMin + 1, points[points.length - 1].t);
  const vals = points.map((p) => p[valKey] || 0);
  let lo = Math.min(...vals);
  let hi = Math.max(...vals);
  const spread = hi - lo;
  const margin = spread > 0 ? spread * 0.1 : Math.max(10000, hi * 0.05);
  lo = Math.max(0, lo - margin);
  hi += margin;
  const x = (ts) => pad + ((ts - tMin) / (tMax - tMin)) * (width - 2 * pad);
  const y = (v) => pad + ((hi - v) / (hi - lo)) * (height - 2 * pad);
  const pts = points.map((p) => `${x(p.t).toFixed(1)},${y(p[valKey] || 0).toFixed(1)}`).join(' ');
  const area = `${x(points[0].t).toFixed(1)},${(height - pad).toFixed(1)} ${pts} ${x(points[points.length - 1].t).toFixed(1)},${(height - pad).toFixed(1)}`;
  const mid = (lo + hi) / 2;
  const tip = points.slice(-40).map((p) => `${when(p.t)}: ${fmtGoldAxis(p[valKey] || 0)}`).join('\n');
  return `<div class="chart-axis small muted"><span>${fmtGoldAxis(hi)}</span><span>${fmtGoldAxis(mid)}</span></div>
    <svg class="gph-chart gph-wealth-chart" viewBox="0 0 ${width} ${height}" preserveAspectRatio="none" role="img" aria-label="${esc(t('Wealth over time'))}">
      <title>${esc(tip)}</title>
      <line class="grid" x1="0" x2="${width}" y1="${y(hi).toFixed(1)}" y2="${y(hi).toFixed(1)}"/>
      <line class="grid" x1="0" x2="${width}" y1="${y(mid).toFixed(1)}" y2="${y(mid).toFixed(1)}"/>
      <line class="axis" x1="0" x2="${width}" y1="${y(lo).toFixed(1)}" y2="${y(lo).toFixed(1)}"/>
      <polygon class="wealth-area" points="${area}"/>
      <polyline class="total" points="${pts}"/>
    </svg>
    <div class="chart-axis small muted"><span>${when(tMin)}</span><span>${fmtGoldAxis(lo)}</span><span>${when(tMax)}</span></div>`;
}

export function dailyNetChart(daily) {
  const recent = (daily || []).slice(0, 30).reverse();
  if (!recent.length) return `<p class="muted small">${esc(t('No daily cashflow data recorded yet.'))}</p>`;
  const W = 720, H = 140;
  const maxAbs = Math.max(10000, ...recent.map((d) => Math.max(Math.abs(d.net || 0), d.income || 0, d.expense || 0)));
  const mid = H / 2;
  const slot = W / recent.length;
  const bw = Math.max(6, Math.min(24, slot * 0.65));
  const bars = recent.map((d, i) => {
    const net = d.net || 0;
    const h = Math.max(2, (Math.abs(net) / maxAbs) * (mid - 8));
    const x = i * slot + (slot - bw) / 2;
    const y = net >= 0 ? mid - h : mid;
    const cls = net >= 0 ? 'cf-pos' : 'cf-neg';
    return `<rect class="${cls}" x="${x.toFixed(1)}" y="${y.toFixed(1)}" width="${bw.toFixed(1)}" height="${h.toFixed(1)}"><title>${esc(d.day)}: ${net >= 0 ? '+' : '-'}${fmtGoldAxis(Math.abs(net))}</title></rect>`;
  }).join('');
  return `<div class="chart-axis small muted"><span>+${fmtGoldAxis(maxAbs)}</span><span>${esc(t('Daily net balance'))}</span></div>
    <svg class="gph-chart gph-cf-chart" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" role="img" aria-label="${esc(t('Daily net cashflow'))}">
      <line class="axis" x1="0" x2="${W}" y1="${mid}" y2="${mid}"/>
      ${bars}
    </svg>
    <div class="chart-axis small muted"><span>${esc(recent[0].day)}</span><span>−${fmtGoldAxis(maxAbs)}</span><span>${esc(recent[recent.length - 1].day)}</span></div>`;
}

export function gphItemsTable(cat, label, limit = 0, key = '') {
  const all = !!key && !!state.gph.more[key];
  const items = limit && !all ? cat.items.slice(0, limit) : cat.items;
  if (!items.length && !cat.coin) return `<p class="muted small">${esc(t('{label}: nothing yet.', { label }))}</p>`;
  const share = (v) => (cat.gold ? percent(Math.round((v / cat.gold) * 100)) : '');
  const rows = items.map((e) => {
    const srcTag = e.source === 'vendor' ? ` <span class="badge small">${esc(t('vendor'))}</span>` : '';
    return `<tr>
      <td><span class="item">${itemIcon(e.id, e.quality, 'sm')}<span class="${quality(e.quality)}">${esc(e.name)}</span>${srcTag}</span></td>
      <td class="num">${num(e.count)}</td><td class="num">${money(e.value)}</td><td class="num muted">${share(e.value)}</td></tr>`;
  }).join('');
  const rest = cat.items.slice(items.length);
  const toggle = (text) => (key ? `<button type="button" class="link" data-gph-more="${key}">${esc(text)}</button>` : esc(text));
  const more = rest.length ? `<tr><td class="muted small">${toggle(t('+{n} more', { n: rest.length }))}</td><td></td>
      <td class="num muted">${money(rest.reduce((sum, e) => sum + e.value, 0))}</td><td class="num muted">${share(rest.reduce((sum, e) => sum + e.value, 0))}</td></tr>`
    : all && limit && cat.items.length > limit ? `<tr><td colspan="4" class="small">${toggle(t('Show fewer'))}</td></tr>` : '';
  const coin = cat.coin ? `<tr><td class="muted">${esc(t('Coins'))}</td><td></td><td class="num">${money(cat.coin)}</td><td class="num muted">${share(cat.coin)}</td></tr>` : '';
  return `<table class="compact"><thead><tr>${th([label], [t('Count'), 'num'], [t('Value'), 'num'], [t('Share'), 'num'])}</tr></thead>
    <tbody>${rows}${more}${coin}</tbody></table>`;
}

export function gphRequestState(d) {
  const pending = state.gphAddon?.pendingRequest;
  const done = d.lastRequest;
  const what = (r) => [ACTIONS[r.action] && t(ACTIONS[r.action]), r.settings && t('Settings')].filter(Boolean).join(' + ') || t('Request');
  if (pending && (!done || done.id !== pending.id)) {
    return `<div class="notice small" style="margin:10px 0 0">${t('<b>{what} is waiting</b> (request #{id}). Type <code>/reload</code> in the game; the addon runs it once. The app shows the result after the next save (<code>/reload</code> again or logout).',
      { what: esc(what(pending)), id: esc(pending.id) })}
      <div class="row" style="margin-top:8px"><button class="ghost" data-action="gph-clear">${esc(t('Withdraw request'))}</button></div></div>`;
  }
  if (done) {
    const err = done.error ? ` <span class="badge bad"${hintAttr(done.error)}>${esc(t('error'))}</span>` : '';
    return `<p class="small" style="margin:10px 0 0"><span class="badge ok">${esc(t('done'))}</span> ${esc(what(done))} ${when(done.done)}${err}</p>`;
  }
  return '';
}

export function cashflowTable(mapObj, labels, total, cls) {
  const entries = Object.entries(mapObj || {}).filter(([, v]) => v > 0).sort((a, b) => b[1] - a[1]);
  if (!entries.length) return `<p class="muted small">${esc(t('Nothing recorded in this period.'))}</p>`;
  const rows = entries.map(([k, v]) => `<tr>
    <td>${esc(labels[k] ? t(labels[k]) : k)}</td>
    <td class="num">${money(v)}</td>
    <td>${shareBar(total ? (v / total) * 100 : 0, cls)}</td></tr>`).join('');
  return `<table class="compact"><thead><tr>${th([t('Source')], [t('Amount'), 'num'], [t('Share')])}</tr></thead><tbody>${rows}</tbody></table>`;
}
