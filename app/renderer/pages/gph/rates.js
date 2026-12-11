// Per Hour tab for GoldPerHour: Gold, XP, Honor & Reputation per hour with individual graphs
// across Global (always-on), Session, and Daily history (7d, 30d, All time).
import { DASH, esc, money, num, selectOption, state, th, upTo, when } from '../../core.js';
import { mark, t } from '../../i18n.js';
import { ACTIONS, duration, fmtGoldAxis, gphChart, gphRequestState, rate, sessionCatLabel, sessionKey, shareBar } from './shared.js';

const RATES_SCOPES = [
  ['global', mark('Global')],
  ['session', mark('Session')],
  ['days7', mark('7 days')],
  ['days30', mark('30 days')],
  ['allTime', mark('All time')],
];

const METRIC_COLORS = {
  gold: '#ffd100',
  xp: '#b87aff',
  honor: '#f05454',
  rep: '#42d4ba',
};

const XP_SOURCE_LABELS = {
  mob: mark('Mobs / Kills'),
  quest: mark('Quests'),
  other: mark('Other'),
};

const HONOR_SOURCE_LABELS = {
  hk: mark('Honorable Kills'),
  bonus: mark('BG / Bonus Honor'),
  other: mark('Other'),
};

export function fmtCompact(n) {
  const v = Number(n) || 0;
  const sign = v < 0 ? '−' : '';
  const a = Math.abs(v);
  if (a >= 1_000_000) return `${sign}${upTo(a / 1_000_000, 2)}M`;
  if (a >= 100_000) return `${sign}${Math.round(a / 1000)}k`;
  if (a >= 1_000) return `${sign}${upTo(a / 1000, 1)}k`;
  return `${sign}${num(Math.round(a))}`;
}

export function fmtMetricRate(val) {
  if (val === null || val === undefined) return `<span class="muted">${DASH}</span>`;
  return `${fmtCompact(val)}/h`;
}

export function fmtEta(sec) {
  if (sec === null || sec === undefined || sec <= 0 || !Number.isFinite(sec)) return DASH;
  if (sec < 60) return '<1m';
  const mins = Math.round(sec / 60);
  const h = Math.floor(mins / 60);
  const m = mins % 60;
  if (h >= 100) return `${h}h`;
  return h ? `${h}h ${String(m).padStart(2, '0')}m` : `${m}m`;
}

// Generic single-metric SVG line + area graph for XP, Honor, Reputation, or daily Gold.
export function metricLineChart(points, {
  color = '#ffd100',
  label = '',
  fmtVal = fmtCompact,
  fmtAxis = fmtCompact,
  emptyMsg = t('At least two data points are needed for a graph.'),
  width = 560,
  height = 150,
} = {}) {
  if (!points || points.length < 2) {
    return `<p class="muted small">${esc(emptyMsg)}</p>`;
  }
  const pad = 4;
  const xMin = points[0].x;
  const xMax = Math.max(xMin + 1, points[points.length - 1].x);
  const vals = points.map((p) => Number(p.v) || 0);
  const hi = Math.max(1, ...vals);
  const mid = hi / 2;
  const x = (xv) => pad + ((xv - xMin) / (xMax - xMin)) * (width - 2 * pad);
  const y = (v) => pad + ((hi - v) / hi) * (height - 2 * pad);
  const pts = points.map((p) => `${x(p.x).toFixed(1)},${y(p.v || 0).toFixed(1)}`).join(' ');
  const area = `${x(points[0].x).toFixed(1)},${(height - pad).toFixed(1)} ${pts} ${x(points[points.length - 1].x).toFixed(1)},${(height - pad).toFixed(1)}`;
  const tip = points.slice(-40).map((p) => {
    const rTxt = p.rate !== null && p.rate !== undefined ? ` (${fmtVal(p.rate)}/h)` : '';
    return `${p.xLabel}: ${fmtVal(p.v || 0)}${rTxt}`;
  }).join('\n');

  return `<div class="chart-axis small muted"><span>${esc(fmtAxis(hi))}</span><span>${esc(fmtAxis(mid))}</span></div>
    <svg class="gph-chart gph-metric-chart" viewBox="0 0 ${width} ${height}" preserveAspectRatio="none" role="img" aria-label="${esc(label)}">
      <title>${esc(tip)}</title>
      <line class="grid" x1="0" x2="${width}" y1="${y(hi).toFixed(1)}" y2="${y(hi).toFixed(1)}"/>
      <line class="grid" x1="0" x2="${width}" y1="${y(mid).toFixed(1)}" y2="${y(mid).toFixed(1)}"/>
      <line class="axis" x1="0" x2="${width}" y1="${y(0).toFixed(1)}" y2="${y(0).toFixed(1)}"/>
      <polygon style="fill:${color};opacity:.14" points="${area}"/>
      <polyline style="stroke:${color};stroke-width:2.2" points="${pts}"/>
    </svg>
    <div class="chart-axis small muted"><span>${esc(points[0].xLabel)}</span><span>0</span><span>${esc(points[points.length - 1].xLabel)}</span></div>`;
}

function sourceBreakdownTable(srcObj, labels, total, elapsed, color) {
  const entries = Object.entries(srcObj || {}).filter(([, v]) => (v || 0) > 0).sort((a, b) => b[1] - a[1]);
  if (!entries.length) return `<p class="muted small">${esc(t('Nothing recorded yet.'))}</p>`;
  const rows = entries.map(([k, v]) => {
    const r = elapsed >= 60 ? (v / elapsed) * 3600 : null;
    const pct = total > 0 ? (v / total) * 100 : 0;
    return `<tr>
      <td>${esc(labels[k] ? t(labels[k]) : k)}</td>
      <td class="num">${esc(fmtCompact(v))}</td>
      <td class="num">${fmtMetricRate(r)}</td>
      <td>${shareBar(pct, '')}</td></tr>`;
  }).join('');
  return `<table class="compact" style="--share-col:${color}"><thead><tr>${th([t('Source')], [t('Total'), 'num'], [t('per hour'), 'num'], [t('Share')])}</tr></thead><tbody>${rows}</tbody></table>`;
}

function repFactionsTable(factions) {
  const list = factions || [];
  if (!list.length) return `<p class="muted small">${esc(t('No reputation gains recorded yet.'))}</p>`;
  const rows = list.map((f) => `<tr>
    <td><b>${esc(f.name)}</b></td>
    <td class="muted small">${esc(f.standing || DASH)}</td>
    <td class="num">+${esc(fmtCompact(f.gained || 0))}</td>
    <td class="num">${fmtMetricRate(f.perHour)}</td>
    <td class="num muted">${esc(fmtEta(f.etaSeconds))}</td>
  </tr>`).join('');
  return `<table class="compact"><thead><tr>${th([t('Faction')], [t('Standing')], [t('Gained'), 'num'], [t('per hour'), 'num'], [t('ETA'), 'num'])}</tr></thead><tbody>${rows}</tbody></table>`;
}

function samplePoints(samples, key) {
  return (samples || []).map((s) => {
    const tSec = Number(s.t) || 0;
    const val = key === 'gold' ? (Number(s.total) || 0) : (Number(s[key]) || 0);
    return {
      x: tSec,
      xLabel: duration(tSec),
      v: val,
      rate: tSec >= 60 ? (val / tSec) * 3600 : null,
    };
  });
}

function filterDailyForScope(daily, scope) {
  const list = (daily || []).slice();
  if (scope === 'days7') return list.slice(0, 7).reverse();
  if (scope === 'days30') return list.slice(0, 30).reverse();
  return list.reverse();
}

export function renderRatesTab(d, a) {
  const scope = RATES_SCOPES.some(([k]) => k === state.gph.ratesScope) ? state.gph.ratesScope : 'global';
  state.gph.ratesScope = scope;

  const globalData = d.global || { activeChar: '', chars: [], total: {} };
  const gChars = globalData.chars || [];
  const selectedChar = gChars.find((c) => c.key === state.gph.ratesChar)
    || gChars.find((c) => c.key === globalData.activeChar)
    || gChars[0]
    || null;

  const scopePills = `<div class="gph-pills">${RATES_SCOPES.map(([k, lbl]) =>
    `<button type="button" class="pill${k === scope ? ' active' : ''}" data-gph-rscope="${k}">${esc(t(lbl))}</button>`).join('')}</div>`;

  const charSelect = scope === 'global' && gChars.length > 1
    ? `<select id="gph-rates-char">${gChars.map((c) => selectOption(c.key, c.key, selectedChar?.key || '')).join('')}</select>`
    : '';
  const historyList = d.history || [];
  const pickedSessKey = state.gph.ratesSession || 'current';
  const pickedHist = pickedSessKey !== 'current'
    ? historyList.find((h) => sessionKey(h) === String(pickedSessKey)) || null
    : null;
  const sessionSelect = scope === 'session' && historyList.length > 0
    ? `<select id="gph-rates-session">${[
        selectOption('current', t('Current session'), pickedHist ? sessionKey(pickedHist) : 'current'),
        ...historyList.map((h) => {
          const k = sessionKey(h);
          const lbl = `${h.name || when(h.started || h.archived)}${h.category ? ` [${sessionCatLabel(h.category)}]` : ''} (${duration(h.elapsed)})`;
          return selectOption(k, lbl, pickedHist ? sessionKey(pickedHist) : 'current');
        }),
      ].join('')}</select>`
    : '';
  const disabled = a?.installed ? '' : 'disabled';
  const resetGlobalBtn = scope === 'global'
    ? `<button type="button" class="ghost" data-action="gph-resetglobal" ${disabled}>${esc(t(ACTIONS.resetglobal))}</button>`
    : '';

  let kpiHtml = '';
  let graphsHtml = '';
  let detailsHtml = '';

  if (scope === 'global' || scope === 'session') {
    const src = scope === 'global'
      ? (selectedChar || {
        elapsed: 0, total: 0, perHour: null, samples: [],
        xp: 0, xpPerHour: null, xpSources: {}, level: 0, xpCurrent: 0, xpMax: 0, xpRested: 0, maxLevel: 60, ttlSeconds: null,
        honor: 0, honorPerHour: null, honorSources: {}, hk: 0, pvpRank: 0, pvpRankPoints: 0, pvpRankThreshold: 0,
        rep: 0, repPerHour: null, repFactions: [],
      })
      : (pickedHist || d.current || {});

    const elapsed = src.elapsed || 0;
    const isMaxLvl = (src.level || 0) >= (src.maxLevel || 60) && !(src.xpMax > 0);
    const xpSub = src.level
      ? `${esc(t('Level {n}', { n: src.level }))}${src.ttlSeconds ? ` · ${esc(t('TTL'))}: ${esc(fmtEta(src.ttlSeconds))}` : isMaxLvl ? ` · ${esc(t('Max level'))}` : ''}`
      : `${esc(t('Total'))}: ${esc(fmtCompact(src.xp || 0))}`;
    const honorSub = `${esc(t('{n} HK', { n: num(src.hk || 0) }))}${src.pvpRank ? ` · ${esc(t('Rank {n}', { n: src.pvpRank }))}` : ''}`;
    const topFac = (src.repFactions || [])[0];
    const repSub = topFac
      ? `${esc(topFac.name)}${topFac.etaSeconds ? ` · ${esc(fmtEta(topFac.etaSeconds))}` : ''}`
      : esc(t('{n} factions', { n: (src.repFactions || []).length }));

    kpiHtml = `<div class="gph-kpi-strip">
      <div class="card gph-kpi" style="border-top:2px solid ${METRIC_COLORS.gold}">
        <span class="muted small">${esc(t('Gold / hour'))}</span>
        <div class="big">${rate(src.perHour)}</div>
        <div class="small muted">${money(src.total || 0)} · ${esc(duration(elapsed))}</div>
      </div>
      <div class="card gph-kpi" style="border-top:2px solid ${METRIC_COLORS.xp}">
        <span class="muted small">${esc(t('XP / hour'))}</span>
        <div class="big" style="color:${METRIC_COLORS.xp}">${fmtMetricRate(src.xpPerHour)}</div>
        <div class="small muted">${esc(fmtCompact(src.xp || 0))} · ${xpSub}</div>
      </div>
      <div class="card gph-kpi" style="border-top:2px solid ${METRIC_COLORS.honor}">
        <span class="muted small">${esc(t('Honor / hour'))}</span>
        <div class="big" style="color:${METRIC_COLORS.honor}">${fmtMetricRate(src.honorPerHour)}</div>
        <div class="small muted">${esc(fmtCompact(src.honor || 0))} · ${honorSub}</div>
      </div>
      <div class="card gph-kpi" style="border-top:2px solid ${METRIC_COLORS.rep}">
        <span class="muted small">${esc(t('Reputation / hour'))}</span>
        <div class="big" style="color:${METRIC_COLORS.rep}">${fmtMetricRate(src.repPerHour)}</div>
        <div class="small muted">${esc(fmtCompact(src.rep || 0))} · ${repSub}</div>
      </div>
    </div>`;

    const samps = src.samples || [];
    graphsHtml = `<div class="section gph-two-even">
      <div class="card"><h2>${esc(t('Gold over time'))}</h2>${gphChart(samps, { width: 560, height: 150 })}</div>
      <div class="card"><h2>${esc(t('XP over time'))}</h2>${metricLineChart(samplePoints(samps, 'xp'), {
        color: METRIC_COLORS.xp, label: t('XP over time'),
      })}</div>
      <div class="card"><h2>${esc(t('Honor over time'))}</h2>${metricLineChart(samplePoints(samps, 'honor'), {
        color: METRIC_COLORS.honor, label: t('Honor over time'),
      })}</div>
      <div class="card"><h2>${esc(t('Reputation over time'))}</h2>${metricLineChart(samplePoints(samps, 'rep'), {
        color: METRIC_COLORS.rep, label: t('Reputation over time'),
      })}</div>
    </div>`;

    detailsHtml = `<div class="section gph-two-even">
      <div class="card"><h2>${esc(t('XP sources'))}</h2>
        ${sourceBreakdownTable(src.xpSources, XP_SOURCE_LABELS, src.xp || 0, elapsed, METRIC_COLORS.xp)}
        ${(src.xpRested || 0) > 0 ? `<p class="small muted" style="margin-bottom:0">${esc(t('Rested XP'))}: <b>${esc(fmtCompact(src.xpRested))}</b></p>` : ''}
      </div>
      <div class="card"><h2>${esc(t('Honor sources'))}</h2>
        ${sourceBreakdownTable(src.honorSources, HONOR_SOURCE_LABELS, src.honor || 0, elapsed, METRIC_COLORS.honor)}
        ${(src.pvpRankThreshold || 0) > 0 ? `<p class="small muted" style="margin-bottom:0">${esc(t('Rank {n}', { n: src.pvpRank || 0 }))}: <b>${esc(fmtCompact(src.pvpRankPoints || 0))} / ${esc(fmtCompact(src.pvpRankThreshold))}</b></p>` : ''}
      </div>
    </div>
    <div class="section"><div class="card"><h2>${esc(t('Reputation by faction'))}</h2>
      ${repFactionsTable(src.repFactions)}</div></div>`;
  } else {
    const period = d.periods?.[scope] || {};
    const days = filterDailyForScope(d.daily, scope);
    const activeTime = period.activeTime || 0;

    kpiHtml = `<div class="gph-kpi-strip">
      <div class="card gph-kpi" style="border-top:2px solid ${METRIC_COLORS.gold}">
        <span class="muted small">${esc(t('Gold / hour'))}</span>
        <div class="big">${rate(period.lootPerHour)}</div>
        <div class="small muted">${money(period.lootTotal || 0)} · ${esc(duration(activeTime))}</div>
      </div>
      <div class="card gph-kpi" style="border-top:2px solid ${METRIC_COLORS.xp}">
        <span class="muted small">${esc(t('XP / hour'))}</span>
        <div class="big" style="color:${METRIC_COLORS.xp}">${fmtMetricRate(period.xpPerHour)}</div>
        <div class="small muted">${esc(fmtCompact(period.xp || 0))}</div>
      </div>
      <div class="card gph-kpi" style="border-top:2px solid ${METRIC_COLORS.honor}">
        <span class="muted small">${esc(t('Honor / hour'))}</span>
        <div class="big" style="color:${METRIC_COLORS.honor}">${fmtMetricRate(period.honorPerHour)}</div>
        <div class="small muted">${esc(fmtCompact(period.honor || 0))} · ${esc(t('{n} HK', { n: num(period.hk || 0) }))}</div>
      </div>
      <div class="card gph-kpi" style="border-top:2px solid ${METRIC_COLORS.rep}">
        <span class="muted small">${esc(t('Reputation / hour'))}</span>
        <div class="big" style="color:${METRIC_COLORS.rep}">${fmtMetricRate(period.repPerHour)}</div>
        <div class="small muted">${esc(fmtCompact(period.rep || 0))} · ${esc(t('{n} factions', { n: (period.repFactions || []).length }))}</div>
      </div>
    </div>`;

    const daySeries = (field, rateField) => days.map((row, idx) => ({
      x: idx,
      xLabel: row.day,
      v: Number(row[field]) || 0,
      rate: row[rateField],
    }));

    graphsHtml = `<div class="section gph-two-even">
      <div class="card"><h2>${esc(t('Daily loot gold'))}</h2>${metricLineChart(daySeries('lootTotal', 'lootPerHour'), {
        color: METRIC_COLORS.gold, label: t('Daily loot gold'), fmtVal: fmtGoldAxis, fmtAxis: fmtGoldAxis,
      })}</div>
      <div class="card"><h2>${esc(t('Daily XP'))}</h2>${metricLineChart(daySeries('xp', 'xpPerHour'), {
        color: METRIC_COLORS.xp, label: t('Daily XP'),
      })}</div>
      <div class="card"><h2>${esc(t('Daily Honor'))}</h2>${metricLineChart(daySeries('honor', 'honorPerHour'), {
        color: METRIC_COLORS.honor, label: t('Daily Honor'),
      })}</div>
      <div class="card"><h2>${esc(t('Daily Reputation'))}</h2>${metricLineChart(daySeries('rep', 'repPerHour'), {
        color: METRIC_COLORS.rep, label: t('Daily Reputation'),
      })}</div>
    </div>`;

    const dayRows = days.slice().reverse().map((row) => `<tr>
      <td class="nowrap">${esc(row.day)}</td>
      <td class="num muted">${row.activeTime ? esc(duration(row.activeTime)) : DASH}</td>
      <td class="num">${money(row.lootTotal || 0)}</td>
      <td class="num">${esc(fmtCompact(row.xp || 0))}</td>
      <td class="num">${esc(fmtCompact(row.honor || 0))}</td>
      <td class="num">${esc(fmtCompact(row.rep || 0))}</td>
    </tr>`).join('');

    detailsHtml = `<div class="section gph-two-even">
      <div class="card"><h2>${esc(t('Reputation by faction'))}</h2>${repFactionsTable(period.repFactions)}</div>
      <div class="card"><h2>${esc(t('Daily breakdown'))}</h2>
        ${dayRows ? `<table class="compact"><thead><tr>${th([t('Day')], [t('Active time'), 'num'], [t('Gold'), 'num'], [t('XP'), 'num'], [t('Honor'), 'num'], [t('Reputation'), 'num'])}</tr></thead><tbody>${dayRows}</tbody></table>`
          : `<p class="muted small">${esc(t('Nothing recorded yet.'))}</p>`}</div>
    </div>`;
  }

  return `<div class="gph-bar-head" style="margin-bottom:14px">
      <div><h2 style="margin:0">${esc(t('Per hour metrics (Gold · XP · Honor · Reputation)'))}</h2>
        <div class="small muted" style="margin-top:4px">${esc(t('Global tracking runs continuously in the background even while a session is active.'))}</div></div>
      <div class="gph-controls">${charSelect}${sessionSelect}${scopePills}${resetGlobalBtn}</div>
    </div>
    ${scope === 'global' ? gphRequestState(d) : ''}
    ${kpiHtml}${graphsHtml}${detailsHtml}`;
}
