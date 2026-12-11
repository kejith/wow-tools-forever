// Tab renderers for the Gold per hour page: Session, Wealth, History & spots, Auction House, Cashflow.
import { CLASS_COLORS, DASH, ago, esc, help, itemIcon, money, num, percent, quality, selectOption, state, th, when } from '../../core.js';
import { mark, t } from '../../i18n.js';
import {
  ACTIONS, EXPENSE_LABELS, INCOME_LABELS, SESSION_CATS, WEALTH_RANGES,
  activeCategories, cashflowTable, catColor, catLabel, dailyNetChart, duration, gphChart, gphItemsTable,
  gphRequestState, gphSignedMoney, periodButtons, rate, sessionCatColor, sessionCatLabel, sessionKey, shareBar, wealthChart,
} from './shared.js';
import { fmtCompact, fmtMetricRate, metricLineChart } from './rates.js';

function sessionCatOptions(selected) {
  const opts = [selectOption('', t('No category'), selected || '')];
  const seen = new Set(['']);
  for (const [k, lbl] of SESSION_CATS) {
    seen.add(k);
    opts.push(selectOption(k, t(lbl), selected || ''));
  }
  if (selected && !seen.has(selected)) {
    opts.push(selectOption(selected, selected, selected));
  }
  return opts.join('');
}

function sessionMetaEditor(h, isCurrent, disabled) {
  const key = isCurrent ? 'current' : sessionKey(h);
  const sid = isCurrent ? 0 : (h.id || 0);
  const sts = isCurrent ? 0 : (h.started || h.archived || 0);
  return `<div class="row" style="gap:8px;flex-wrap:wrap;align-items:center;margin-bottom:10px">
    <input type="text" maxlength="80" class="gph-sess-name" data-gph-sname="${esc(key)}"
      value="${esc(h.name || '')}" placeholder="${esc(t('Optional session name …'))}" style="min-width:190px">
    <select class="gph-sess-cat" data-gph-scat="${esc(key)}">${sessionCatOptions(h.category || '')}</select>
    <button type="button" class="ghost" data-gph-editsession="${esc(key)}" data-gph-sid="${esc(sid)}" data-gph-sts="${esc(sts)}" ${disabled}>${esc(t('Save'))}</button>
    ${!isCurrent ? `<button type="button" class="ghost" data-gph-inspect="${esc(key)}">${esc(t('All 4 graphs'))}</button>
      <button type="button" class="ghost" data-gph-deletesession="${esc(key)}" data-gph-sid="${esc(sid)}" data-gph-sts="${esc(sts)}" ${disabled}>${esc(t('Delete'))}</button>` : ''}
  </div>`;
}

function sessionMiniCurves(h) {
  const samps = h.samples || [];
  const charts = [`<div><div class="small muted" style="margin-bottom:4px">${esc(t('Gold over time'))}</div>${gphChart(samps)}</div>`];
  const toPts = (field) => samps.map((s) => {
    const tSec = Number(s.t) || 0;
    const val = Number(s[field]) || 0;
    return { x: tSec, xLabel: duration(tSec), v: val, rate: tSec >= 60 ? (val / tSec) * 3600 : null };
  });
  if ((h.xp || 0) > 0) {
    charts.push(`<div><div class="small muted" style="margin-bottom:4px">${esc(t('XP over time'))} (${esc(fmtCompact(h.xp))} · ${fmtMetricRate(h.xpPerHour)})</div>
      ${metricLineChart(toPts('xp'), { color: '#b87aff', label: t('XP over time'), height: 110 })}</div>`);
  }
  if ((h.honor || 0) > 0) {
    charts.push(`<div><div class="small muted" style="margin-bottom:4px">${esc(t('Honor over time'))} (${esc(fmtCompact(h.honor))} · ${fmtMetricRate(h.honorPerHour)})</div>
      ${metricLineChart(toPts('honor'), { color: '#f05454', label: t('Honor over time'), height: 110 })}</div>`);
  }
  if ((h.rep || 0) > 0) {
    charts.push(`<div><div class="small muted" style="margin-bottom:4px">${esc(t('Reputation over time'))} (${esc(fmtCompact(h.rep))} · ${fmtMetricRate(h.repPerHour)})</div>
      ${metricLineChart(toPts('rep'), { color: '#42d4ba', label: t('Reputation over time'), height: 110 })}</div>`);
  }
  return charts.join('<div style="height:10px"></div>');
}

function gphHistoryTable(d, disabled) {
  if (!d.history.length) {
    return `<p class="muted small">${esc(t('No finished session yet. Resetting (in the game or here) moves the session into the history, at most 200.'))}</p>`;
  }
  const catFilter = state.gph.historyCat || 'all';
  const query = (state.gph.historyQuery || '').trim().toLowerCase();
  const knownCats = new Set(SESSION_CATS.map(([k]) => k));
  const extraCats = [...new Set(d.history.map((h) => h.category).filter((c) => c && !knownCats.has(c)))].sort();
  const filterOpts = [
    selectOption('all', t('All categories'), catFilter),
    selectOption('none', t('Uncategorized'), catFilter),
    ...SESSION_CATS.map(([k, lbl]) => selectOption(k, t(lbl), catFilter)),
    ...extraCats.map((k) => selectOption(k, k, catFilter)),
  ].join('');
  const filterBar = `<div class="row" style="gap:8px;margin-bottom:10px;flex-wrap:wrap">
    <select id="gph-history-cat">${filterOpts}</select>
    <input type="search" id="gph-history-search" value="${esc(state.gph.historyQuery || '')}" placeholder="${esc(t('Filter sessions by name, zone or character …'))}" style="min-width:240px">
  </div>`;

  const filtered = d.history.filter((h) => {
    if (catFilter === 'none' && h.category) return false;
    if (catFilter !== 'all' && catFilter !== 'none' && h.category !== catFilter) return false;
    if (query) {
      const hay = [
        h.name || '',
        sessionCatLabel(h.category || ''),
        ...(h.chars || []),
        ...(h.zones || []).map((z) => z.zone || ''),
      ].join(' ').toLowerCase();
      if (!hay.includes(query)) return false;
    }
    return true;
  });

  if (!filtered.length) {
    return `${filterBar}<p class="muted small">${esc(t('No sessions match the current filter.'))}</p>`;
  }

  const best = d.summary.best;
  const rows = filtered.map((h) => {
    const key = sessionKey(h);
    const open = String(state.gph.open || '') === key;
    const zones = h.zones.slice(0, 2).map((z) => esc(z.zone)).join(', ') + (h.zones.length > 2 ? ` <span class="muted">+${h.zones.length - 2}</span>` : '');
    const catBadge = h.category
      ? `<span class="badge small" style="border-left:2px solid ${sessionCatColor(h.category)}">${esc(sessionCatLabel(h.category))}</span> `
      : '';
    const titleCell = h.name
      ? `${catBadge}<b>${esc(h.name)}</b>${zones ? `<div class="muted small">${zones}</div>` : ''}`
      : `${catBadge}${zones || DASH}`;
    const activeCats = activeCategories(h.categories);
    const mBadges = [];
    if ((h.xp || 0) > 0) mBadges.push(`<span class="badge small" style="border-left:2px solid #b87aff">${esc(fmtCompact(h.xp))} ${esc(t('XP'))}</span>`);
    if ((h.honor || 0) > 0) mBadges.push(`<span class="badge small" style="border-left:2px solid #f05454">${esc(fmtCompact(h.honor))} ${esc(t('Honor'))}</span>`);
    if ((h.rep || 0) > 0) mBadges.push(`<span class="badge small" style="border-left:2px solid #42d4ba">${esc(fmtCompact(h.rep))} ${esc(t('Reputation'))}</span>`);
    const metricsCell = mBadges.length ? mBadges.join(' ') : DASH;

    const row = `<tr class="clickable${open ? ' open' : ''}" data-gph-open="${esc(key)}">
      <td class="nowrap">${when(h.started || h.archived)}</td>
      <td>${titleCell}</td>
      <td class="nowrap">${duration(h.elapsed)}</td>
      <td>${esc(h.chars.join(', ')) || DASH}</td>
      <td>${metricsCell}</td>
      <td class="num"><b>${money(h.total)}</b></td>
      <td class="num">${rate(h.perHour)}${(h.started || h.archived) === best ? ` <span class="badge new">${esc(t('best'))}</span>` : ''}</td>
      <td>${gphChart(h.samples, { width: 110, height: 26, small: true })}</td></tr>`;
    if (!open) return row;
    const detailItems = activeCats.length
      ? activeCats.map((k) => gphItemsTable(h.categories[k], catLabel(k), 8)).join('<div style="height:10px"></div>')
      : `<p class="muted small">${esc(t('Nothing looted yet.'))}</p>`;
    const repList = (h.repFactions || []).length
      ? `<div style="margin-top:10px"><div class="small muted" style="margin-bottom:4px">${esc(t('Reputation by faction'))}</div>
          <table class="compact"><tbody>${h.repFactions.map((f) => `<tr><td>${esc(f.name)}</td><td class="num">+${esc(fmtCompact(f.gained || 0))}</td><td class="num muted">${fmtMetricRate(f.perHour)}</td></tr>`).join('')}</tbody></table></div>`
      : '';
    return `${row}<tr class="detail"><td colspan="8">
      ${sessionMetaEditor(h, false, disabled)}
      <div class="gph-detail">
        <div>${detailItems}${repList}</div>
        <div>${sessionMiniCurves(h)}</div>
      </div></td></tr>`;
  }).join('');
  return `${filterBar}<table><thead><tr>${th([t('Started')], [t('Session / Zones')], [t('Duration')], [t('Character')], [t('XP · Honor · Rep')],
    [t('Total'), 'num'], [t('per hour'), 'num'], [t('Curve')])}</tr></thead><tbody>${rows}</tbody></table>`;
}

export function renderSessionTab(d, a) {
  const c = d.current;
  const runBadge = c.runningAtSave ? `<span class="badge ok">${esc(t('was running when saved'))}</span>`
    : c.elapsed ? `<span class="badge">${esc(t('paused'))}</span>` : `<span class="badge">${esc(t('not started'))}</span>`;
  const disabled = a.installed ? '' : 'disabled';
  const activeCats = activeCategories(c.categories);

  const w = d.wealth || {};
  const today = d.periods?.today || {};
  const ah7 = d.auctionHouse?.summary?.days7 || {};
  const kpiStrip = `<div class="gph-kpi-strip">
    <div class="card gph-kpi"><span class="muted small">${esc(t('Account wealth'))}</span><div class="big">${money(w.total || 0)}</div>
      <div class="small muted">${esc(t('24h'))}: ${gphSignedMoney(w.deltas?.day)}</div></div>
    <div class="card gph-kpi"><span class="muted small">${esc(t('Today (loot / net)'))}</span><div class="big">${money(today.lootTotal || 0)}</div>
      <div class="small muted">${esc(t('Net cashflow'))}: ${gphSignedMoney(today.net || 0)}</div></div>
    <div class="card gph-kpi"><span class="muted small">${esc(t('Auction House (7 days)'))}</span><div class="big">${money(ah7.net || 0)}</div>
      <div class="small muted">${esc(t('{n} sales', { n: num(ah7.sales || 0) }))}</div></div>
  </div>`;

  const catCard = (key) => {
    const cat = c.categories[key] || { gold: 0, coin: 0, items: [], itemCount: 0 };
    return `<div class="card" style="border-top:2px solid ${catColor(key)}"><h2>${esc(catLabel(key))}</h2><div class="big">${money(cat.gold)}</div>
      <dl class="kv small"><dt>${esc(t('per hour'))}</dt><dd>${rate(cat.perHour)}</dd>
        <dt>${esc(t('Items'))}</dt><dd>${esc(t('{n} ({kinds} kinds)', { n: num(cat.itemCount), kinds: cat.items.length }))}</dd>
        ${cat.coin ? `<dt>${esc(t('Coins'))}</dt><dd>${money(cat.coin)}</dd>` : ''}</dl></div>`;
  };
  const sum = d.summary;
  const zoneRows = c.zones.map((z) => `<tr><td>${esc(z.zone)}</td><td class="num">${money(z.value)}</td>
    <td class="num muted">${percent(c.total ? Math.round((z.value / c.total) * 100) : 0)}</td></tr>`).join('');
  const sessionHelp = help(t('Takes effect at the next <code>/reload</code>. In the game it is immediate: <code>/gph start</code>, <code>/gph stop</code>, the reset button in the window.'));
  const sessionBtns = `<div class="row" style="flex-wrap:nowrap">
      <button class="primary" data-action="gph-start" ${disabled}>${esc(t(ACTIONS.start))}</button>
      <button class="ghost" data-action="gph-stop" ${disabled}>${esc(t(ACTIONS.stop))}</button>
      <button class="ghost" data-action="gph-reset" ${disabled}>${esc(t(ACTIONS.reset))}</button>
    </div>`;
  const emptySession = !c.elapsed && !c.total && !activeCats.length && !(c.xp > 0) && !(c.honor > 0) && !(c.hk > 0) && !(c.rep > 0);
  const sessionItemsHtml = activeCats.length
    ? activeCats.map((k) => gphItemsTable(c.categories[k], catLabel(k), 10, k)).join('<div style="height:12px"></div>')
    : `<p class="muted small">${esc(t('Nothing looted yet.'))}</p>`;
  const extraMetrics = [];
  if (c.xp > 0) {
    extraMetrics.push(`<div class="card" style="border-top:2px solid #b87aff"><h2>${esc(t('XP'))}</h2>
      <div class="big" style="color:#b87aff">${esc(fmtCompact(c.xp))}</div>
      <dl class="kv small"><dt>${esc(t('per hour'))}</dt><dd>${fmtMetricRate(c.xpPerHour)}</dd></dl></div>`);
  }
  if (c.honor > 0 || c.hk > 0) {
    extraMetrics.push(`<div class="card" style="border-top:2px solid #f05454"><h2>${esc(t('Honor'))}</h2>
      <div class="big" style="color:#f05454">${esc(fmtCompact(c.honor || 0))}</div>
      <dl class="kv small"><dt>${esc(t('per hour'))}</dt><dd>${fmtMetricRate(c.honorPerHour)}</dd>
        ${c.hk ? `<dt>${esc(t('Honorable Kills'))}</dt><dd>${num(c.hk)}</dd>` : ''}</dl></div>`);
  }
  if (c.rep > 0) {
    extraMetrics.push(`<div class="card" style="border-top:2px solid #42d4ba"><h2>${esc(t('Reputation'))}</h2>
      <div class="big" style="color:#42d4ba">${esc(fmtCompact(c.rep))}</div>
      <dl class="kv small"><dt>${esc(t('per hour'))}</dt><dd>${fmtMetricRate(c.repPerHour)}</dd>
        ${c.repFactions?.length ? `<dt>${esc(t('Faction'))}</dt><dd>${esc(c.repFactions[0].name)}</dd>` : ''}</dl></div>`);
  }
  const sessionBody = emptySession
    ? `<div class="card"><h2>${esc(t('Current session'))} ${sessionHelp}</h2>
        <div class="gph-empty-bar">
          <div><div class="row">${runBadge}<span class="muted small">${esc(t('No active session yet. Start one here or in the game with /gph start.'))}</span></div></div>
          <span class="spacer"></span>${sessionBtns}
        </div>${gphRequestState(d)}</div>`
    : `<div class="grid">
      <div class="card"><h2>${esc(t('Current session'))} ${sessionHelp}</h2><div class="big">${money(c.total)}</div>
        <h3 style="margin-top:4px">${rate(c.perHour)} <span class="muted small">${esc(t('per hour'))}</span></h3>
        <dl class="kv small"><dt>${esc(t('Duration'))}</dt><dd>${duration(c.elapsed)} ${runBadge}</dd>
          ${c.vendorTotal ? `<dt>${esc(t('Vendor value'))}</dt><dd>${money(c.vendorTotal)}</dd>` : ''}
          ${c.started ? `<dt>${esc(t('Started at'))}</dt><dd>${when(c.started)}</dd>` : ''}
          ${c.chars.length ? `<dt>${esc(t('Character'))}</dt><dd>${esc(c.chars.join(', '))}</dd>` : ''}</dl>
        <div style="margin-top:12px">${sessionBtns}</div>
        <div style="margin-top:10px">${sessionMetaEditor(c, true, disabled)}</div>
        ${gphRequestState(d)}</div>
      ${extraMetrics.join('')}
      ${activeCats.map(catCard).join('')}
    </div>
    <div class="section"><h2>${esc(t('Gold over the session'))}</h2><div class="card">${gphChart(c.samples)}</div></div>
    <div class="section gph-two">
      <div class="card"><h2>${esc(t('Items of the session'))}</h2>${sessionItemsHtml}</div>
      <div class="card"><h2>${esc(t('Zones'))}</h2>${c.zones.length ? `<table class="compact"><thead><tr>${th([t('Zone')], [t('Gold'), 'num'], [t('Share'), 'num'])}</tr></thead><tbody>
        ${zoneRows}</tbody></table>`
        : `<p class="muted small">${esc(d.legacy ? t('The addon records zones from version 0.3 on.') : t('Nothing looted yet.'))}</p>`}</div>
    </div>`;

  return `${kpiStrip}${sessionBody}
    <div class="section"><h2>${esc(t('History'))}</h2>
      ${sum.sessions ? `<p class="small muted" style="margin-top:0">${t(sum.sessions === 1 ? mark('1 session, {duration} and {money} in total, {rate} per hour on average.')
        : mark('{n} sessions, {duration} and {money} in total, {rate} per hour on average.'),
      { n: sum.sessions, duration: duration(sum.elapsed), money: money(sum.total), rate: rate(sum.perHour) })}</p>` : ''}
      <div class="card">${gphHistoryTable(d, disabled)}</div></div>`;
}

export function renderWealthTab(d) {
  const w = d.wealth || { total: 0, charsTotal: 0, accountBank: 0, transitTotal: 0, chars: [], transit: [], accountHistory: [], deltas: {} };
  const chars = w.chars || [];
  const selectedChar = chars.find((c) => c.key === state.gph.wealthChar);
  const isAccount = !selectedChar;
  const rawSeries = isAccount ? (w.accountHistory || []) : (selectedChar.history || []);
  const valKey = isAccount ? 'total' : 'money';

  let series = rawSeries;
  const rangeDays = state.gph.wealthRange;
  if (rangeDays > 0 && rawSeries.length > 0) {
    const refTs = rawSeries[rawSeries.length - 1].t;
    const cutoff = refTs - rangeDays * 86400;
    const filtered = rawSeries.filter((p) => p.t >= cutoff);
    if (filtered.length >= 2) series = filtered;
  }

  const deltas = isAccount ? (w.deltas || {}) : (selectedChar.deltas || {});
  const headingVal = isAccount ? w.total : selectedChar.money;

  const charOptions = `<option value="account"${isAccount ? ' selected' : ''}>${esc(t('Whole account'))}</option>`
    + chars.map((c) => selectOption(c.key, `${c.name}${c.realm ? ` - ${c.realm}` : ''}`, state.gph.wealthChar)).join('');
  const rangeBtns = WEALTH_RANGES.map(([days, lbl]) => `<button type="button" class="pill${days === rangeDays ? ' active' : ''}" data-gph-wrange="${days}">${esc(t(lbl))}</button>`).join('');

  const charRows = chars.map((c) => {
    const col = CLASS_COLORS[c.class] || 'inherit';
    return `<tr class="clickable" data-gph-wchar="${esc(c.key)}">
      <td><b style="color:${col}">${esc(c.name)}</b>${c.realm ? ` <span class="muted small">${esc(c.realm)}</span>` : ''}</td>
      <td class="num">${money(c.money)}</td>
      <td>${shareBar(c.share)}</td>
      <td class="num">${gphSignedMoney(c.deltas?.day)}</td>
      <td class="num">${gphSignedMoney(c.deltas?.week)}</td>
      <td class="muted small nowrap">${c.updated ? ago(c.updated) : DASH}</td>
    </tr>`;
  }).join('');

  const transitRows = (w.transit || []).map((tr) => `<tr>
    <td>${esc(tr.from)}</td><td>${esc(tr.to)}</td><td class="num">${money(tr.amount)}</td>
    <td class="muted small nowrap">${tr.sentAt ? when(tr.sentAt) : DASH}</td></tr>`).join('');

  return `<div class="gph-kpi-strip">
      <div class="card gph-kpi"><span class="muted small">${esc(isAccount ? t('Account wealth') : selectedChar.name)}</span>
        <div class="big">${money(headingVal || 0)}</div>
        <div class="small muted">${w.accountBank ? `${esc(t('Account bank'))}: ${money(w.accountBank)}` : esc(t('{n} characters', { n: chars.length }))}
          ${w.transitTotal ? ` · ${esc(t('In transit'))}: ${money(w.transitTotal)}` : ''}</div></div>
      <div class="card gph-kpi"><span class="muted small">${esc(t('Change (24h)'))}</span><div class="big">${gphSignedMoney(deltas.day)}</div></div>
      <div class="card gph-kpi"><span class="muted small">${esc(t('Change (7 days)'))}</span><div class="big">${gphSignedMoney(deltas.week)}</div></div>
      <div class="card gph-kpi"><span class="muted small">${esc(t('Change (30 days)'))}</span><div class="big">${gphSignedMoney(deltas.month)}</div></div>
    </div>
    <div class="card">
      <div class="gph-bar-head">
        <h2>${esc(t('Wealth history'))}</h2>
        <div class="gph-controls">
          <select id="gph-wealth-char">${charOptions}</select>
          <div class="gph-pills">${rangeBtns}</div>
        </div>
      </div>
      ${wealthChart(series, valKey)}
    </div>
    <div class="section"><h2>${esc(t('Characters on this account'))}</h2>
      <div class="card">${chars.length ? `<table><thead><tr>${th([t('Character')], [t('Gold'), 'num'], [t('Share')], [t('24h'), 'num'], [t('7 days'), 'num'], [t('Updated')])}</tr></thead>
        <tbody>${charRows}</tbody></table>`
        : `<p class="muted small">${esc(t('No character wealth recorded yet. Log in on your characters with GoldPerHour 0.5 or newer.'))}</p>`}</div></div>
    ${(w.transit || []).length ? `<div class="section"><h2>${esc(t('Gold in transit (alt mail)'))}</h2>
      <div class="card"><table class="compact"><thead><tr>${th([t('From')], [t('To')], [t('Amount'), 'num'], [t('Sent')])}</tr></thead>
        <tbody>${transitRows}</tbody></table></div></div>` : ''}`;
}

export function renderHistoryTab(d) {
  const periodKey = state.gph.range || 'days30';
  const p = d.periods?.[periodKey] || { lootTotal: 0, vendorTotal: 0, items: [], zones: [], lootByCat: {} };
  const runs = d.runs || [];
  const runStats = d.runStats || [];
  const drops = d.drops || [];

  const zoneRows = (p.zones || []).slice(0, 20).map((z) => `<tr>
    <td>${esc(z.zone)}</td>
    <td class="num">${money(z.value)}</td>
    <td class="num muted">${z.coin ? money(z.coin) : DASH}</td>
    <td class="num muted">${z.time ? duration(z.time) : DASH}</td>
    <td class="num">${rate(z.perHour)}</td>
    <td class="num muted">${p.lootTotal ? percent(Math.round((z.value / p.lootTotal) * 100)) : ''}</td></tr>`).join('');

  const itemRows = (p.items || []).slice(0, 30).map((it) => `<tr>
    <td><span class="item">${itemIcon(it.id, it.quality, 'sm')}<span class="${quality(it.quality)}">${esc(it.name)}</span></span></td>
    <td class="muted small">${esc(it.cat ? catLabel(it.cat) : '')}</td>
    <td class="num">${num(it.count)}</td>
    <td class="num">${money(it.value)}</td>
    <td class="num muted">${money(it.vendorValue || 0)}</td></tr>`).join('');

  const runStatRows = runStats.map((r) => `<tr>
    <td><b>${esc(r.instance)}</b></td>
    <td class="num">${num(r.runs)}</td>
    <td class="num">${duration(r.avgElapsed)}</td>
    <td class="num">${money(r.avgTotal)}</td>
    <td class="num">${rate(r.avgPerHour)}</td>
    <td class="num">${money(r.total)}</td></tr>`).join('');

  const recentRunRows = runs.slice(0, 20).map((r) => `<tr>
    <td class="nowrap">${when(r.started)}</td>
    <td><b>${esc(r.instance)}</b>${r.difficulty ? ` <span class="muted small">${esc(r.difficulty)}</span>` : ''}</td>
    <td class="muted small">${esc(r.char)}</td>
    <td class="num nowrap">${duration(r.elapsed)}</td>
    <td class="num">${money(r.dungeonCoin)}</td>
    <td class="num">${money(r.lootValue)}</td>
    <td class="num"><b>${money(r.total)}</b></td>
    <td class="num">${rate(r.perHour)}</td></tr>`).join('');

  const dropRows = drops.slice(0, 30).map((dr) => `<tr>
    <td class="nowrap muted small">${when(dr.t)}</td>
    <td><span class="item">${itemIcon(dr.id, dr.quality, 'sm')}<span class="${quality(dr.quality)}">${esc(dr.name)}</span></span>${dr.count > 1 ? ` <span class="muted">×${num(dr.count)}</span>` : ''}</td>
    <td class="muted small">${esc(dr.zone)}</td>
    <td class="muted small">${esc(dr.char)}</td>
    <td class="num"><b>${money(dr.value)}</b></td></tr>`).join('');

  const mobs = (p.mobs || []).filter((m) => (m.kind || 'mob') === 'mob');
  const mobRows = mobs.slice(0, 30).map((m) => {
    const kills = m.kills || 0;
    const dropRows = (m.items || []).slice(0, 15).map((it) => {
      const rateStr = kills > 0 ? (it.count / kills >= 10 ? (it.count / kills).toFixed(1) : (it.count / kills).toFixed(2)) : '0';
      return `<tr>
        <td><span class="item">${itemIcon(it.id, it.quality, 'sm')}<span class="${quality(it.quality)}">${esc(it.name)}</span></span></td>
        <td class="num">${num(it.count)}</td>
        <td class="num muted">${rateStr}</td>
        <td class="num">${money(it.value)}</td></tr>`;
    }).join('');
    const dropsHtml = dropRows
      ? `<details class="gph-mob-drops"><summary class="muted small">${esc(t('{n} items', { n: (m.items || []).length }))}</summary>
          <table class="compact" style="margin-top:6px"><thead><tr>${th([t('Item')], [t('Count'), 'num'], [t('Per kill'), 'num'], [t('Value'), 'num'])}</tr></thead><tbody>${dropRows}</tbody></table></details>`
      : `<span class="muted small">${DASH}</span>`;
    return `<tr>
      <td><b>${esc(m.name)}</b>${m.zone ? ` <span class="muted small">· ${esc(m.zone)}</span>` : ''}${dropsHtml ? `<div style="margin-top:3px">${dropsHtml}</div>` : ''}</td>
      <td class="num">${num(kills)}</td>
      <td class="num muted">${m.coin ? money(m.coin) : DASH}</td>
      <td class="num">${m.itemValue ? money(m.itemValue) : DASH}</td>
      <td class="num"><b>${money(m.value)}</b></td>
      <td class="num muted">${money(m.avgPerKill || 0)}</td></tr>`;
  }).join('');

  const catSummary = Object.entries(p.lootByCat || {})
    .filter(([, v]) => (v || 0) > 0)
    .sort(([, a], [, b]) => b - a)
    .map(([k, v]) => `<span class="badge" style="border-left:2px solid ${catColor(k)}">${esc(catLabel(k))}: ${money(v)}</span>`).join(' ');

  return `<div class="gph-bar-head" style="margin-bottom:14px">
      <div><h2 style="margin:0">${esc(t('Always-on loot & farm spots'))}</h2>
        ${catSummary ? `<div style="margin-top:6px">${catSummary}</div>` : ''}</div>
      ${periodButtons('range', periodKey)}
    </div>
    <div class="gph-kpi-strip">
      <div class="card gph-kpi"><span class="muted small">${esc(t('Total loot value'))}</span><div class="big">${money(p.lootTotal || 0)}</div></div>
      <div class="card gph-kpi"><span class="muted small">${esc(t('Guaranteed vendor value'))}</span><div class="big">${money(p.vendorTotal || 0)}</div></div>
      <div class="card gph-kpi"><span class="muted small">${esc(t('Dungeon runs'))}</span><div class="big">${num(runs.length)}</div></div>
      <div class="card gph-kpi"><span class="muted small">${esc(t('Top drops'))}</span><div class="big">${num(drops.length)}</div></div>
    </div>
    <div class="section gph-two">
      <div class="card"><h2>${esc(t('Top looted items'))}</h2>
        ${itemRows ? `<table class="compact"><thead><tr>${th([t('Item')], [t('Category')], [t('Count'), 'num'], [t('Value'), 'num'], [t('Vendor'), 'num'])}</tr></thead><tbody>${itemRows}</tbody></table>`
          : `<p class="muted small">${esc(t('No items recorded in this period yet.'))}</p>`}</div>
      <div class="card"><h2>${esc(t('Best farm zones'))}</h2>
        ${zoneRows ? `<table class="compact"><thead><tr>${th([t('Zone')], [t('Gold'), 'num'], [t('Coins'), 'num'], [t('Time'), 'num'], [t('per hour'), 'num'], [t('Share'), 'num'])}</tr></thead><tbody>${zoneRows}</tbody></table>`
          : `<p class="muted small">${esc(t('No zone data recorded in this period yet.'))}</p>`}</div>
    </div>
    <div class="section"><h2>${esc(t('Mob loot tracker'))}</h2>
      <div class="card">${mobRows ? `<table class="compact"><thead><tr>${th([t('Mob')], [t('Kills'), 'num'], [t('Coins'), 'num'], [t('Items'), 'num'], [t('Total'), 'num'], [t('Avg / kill'), 'num'])}</tr></thead><tbody>${mobRows}</tbody></table>`
        : `<p class="muted small">${esc(t('No mob loot recorded in this period yet. Kill and loot mobs in-game with GoldPerHour to build mob drop history.'))}</p>`}</div></div>
    <div class="section"><h2>${esc(t('Dungeon runs'))}</h2>
      <div class="card">${runStatRows ? `<h3>${esc(t('By instance'))}</h3>
        <table class="compact" style="margin-bottom:14px"><thead><tr>${th([t('Instance')], [t('Runs'), 'num'], [t('Avg. duration'), 'num'], [t('Avg. gold'), 'num'], [t('per hour'), 'num'], [t('Total'), 'num'])}</tr></thead><tbody>${runStatRows}</tbody></table>
        <h3>${esc(t('Recent runs'))}</h3>
        <table class="compact"><thead><tr>${th([t('Started')], [t('Instance')], [t('Character')], [t('Duration'), 'num'], [t('Shared gold'), 'num'], [t('Loot'), 'num'], [t('Total'), 'num'], [t('per hour'), 'num'])}</tr></thead><tbody>${recentRunRows}</tbody></table>`
        : `<p class="muted small">${esc(t('No dungeon runs recorded yet. Entering and leaving a dungeon or raid automatically tracks the run.'))}</p>`}</div></div>
    <div class="section"><h2>${esc(t('Top drops'))}</h2>
      <div class="card">${dropRows ? `<table class="compact"><thead><tr>${th([t('When')], [t('Item')], [t('Zone')], [t('Character')], [t('Value'), 'num'])}</tr></thead><tbody>${dropRows}</tbody></table>`
        : `<p class="muted small">${esc(t('No notable drops recorded yet.'))}</p>`}</div></div>`;
}

export function renderAhTab(d) {
  const periodKey = state.gph.ahRange || 'days30';
  const ah = d.auctionHouse || { summary: {}, pending: {}, topItems: [], sales: [] };
  const s = ah.summary?.[periodKey] || { sales: 0, gross: 0, cut: 0, deposit: 0, net: 0, buys: 0, buyTotal: 0 };
  const pending = ah.pending || { pendingMailCopper: 0, listedCopper: 0, listedCount: 0 };
  const q = (state.gph.ahQuery || '').trim().toLowerCase();

  const sales = (ah.sales || []).filter((e) => !q || (e.item || '').toLowerCase().includes(q) || (e.counterparty || '').toLowerCase().includes(q));
  const topRows = (ah.topItems || []).slice(0, 25).map((it) => `<tr>
    <td><span class="item">${it.itemID ? itemIcon(it.itemID, 1, 'sm') : ''}<span>${esc(it.item)}</span></span></td>
    <td class="num">${num(it.sales)}</td>
    <td class="num">${num(it.count)}</td>
    <td class="num">${money(it.avgUnit)}</td>
    <td class="num muted">${money(it.cut)}</td>
    <td class="num"><b>${money(it.net)}</b></td></tr>`).join('');

  const saleRows = sales.slice(0, 60).map((e) => `<tr>
    <td class="nowrap muted small">${when(e.t)}</td>
    <td><span class="item">${e.itemID ? itemIcon(e.itemID, 1, 'sm') : ''}<span>${esc(e.item || t('Auction House'))}</span></span>${e.count > 1 ? ` <span class="muted">×${num(e.count)}</span>` : ''}</td>
    <td class="muted small">${esc(e.counterparty || '') || DASH}</td>
    <td class="muted small">${esc(e.char)}</td>
    <td class="num muted">${money(e.gross || e.amount)}</td>
    <td class="num loss">${e.cut ? `−${money(e.cut)}` : DASH}</td>
    <td class="num good"><b>${money(e.amount)}</b></td></tr>`).join('');

  return `<div class="gph-bar-head" style="margin-bottom:14px">
      <h2 style="margin:0">${esc(t('Auction House earnings'))}</h2>
      ${periodButtons('ahRange', periodKey)}
    </div>
    <div class="gph-kpi-strip">
      <div class="card gph-kpi"><span class="muted small">${esc(t('Net sales'))}</span><div class="big good">${money(s.net || 0)}</div>
        <div class="small muted">${esc(t('{n} sales', { n: num(s.sales || 0) }))} · ${esc(t('Gross'))}: ${money(s.gross || 0)}</div></div>
      <div class="card gph-kpi"><span class="muted small">${esc(t('AH fees (5%)'))}</span><div class="big loss">${money(s.cut || 0)}</div></div>
      <div class="card gph-kpi"><span class="muted small">${esc(t('AH purchases'))}</span><div class="big">${money(s.buyTotal || 0)}</div>
        <div class="small muted">${esc(t('{n} purchases', { n: num(s.buys || 0) }))}</div></div>
      <div class="card gph-kpi"><span class="muted small">${esc(t('Pending / listed'))}</span><div class="big">${money(pending.pendingMailCopper || 0)}</div>
        <div class="small muted">${esc(t('Listed ({n}):', { n: num(pending.listedCount || 0) }))} ${money(pending.listedCopper || 0)}</div></div>
    </div>
    <div class="section"><h2>${esc(t('Top sold items'))}</h2>
      <div class="card">${topRows ? `<table class="compact"><thead><tr>${th([t('Item')], [t('Sales'), 'num'], [t('Count'), 'num'], [t('Avg. unit'), 'num'], [t('AH cut'), 'num'], [t('Net'), 'num'])}</tr></thead><tbody>${topRows}</tbody></table>`
        : `<p class="muted small">${esc(t('No auction house sales recorded yet. Sales are recorded when you collect the gold from your mailbox.'))}</p>`}</div></div>
    <div class="section">
      <div class="gph-bar-head" style="margin-bottom:8px">
        <h2 style="margin:0">${esc(t('Sales history'))}</h2>
        <input type="search" id="gph-ah-search" value="${esc(state.gph.ahQuery || '')}" placeholder="${esc(t('Filter item or buyer …'))}">
      </div>
      <div class="card">${saleRows ? `<table class="compact"><thead><tr>${th([t('When')], [t('Item')], [t('Buyer')], [t('Character')], [t('Gross'), 'num'], [t('AH cut'), 'num'], [t('Net'), 'num'])}</tr></thead><tbody>${saleRows}</tbody></table>`
        : `<p class="muted small">${esc(t('No matching sales found.'))}</p>`}</div></div>`;
}

export function renderCashflowTab(d) {
  const periodKey = state.gph.cashflowRange || 'days30';
  const p = d.periods?.[periodKey] || { income: 0, expense: 0, net: 0, incomeByKind: {}, expenseByKind: {} };
  const ledger = d.ledger || [];

  const kindLabel = (e) => {
    const map = e.dir === 'in' ? INCOME_LABELS : EXPENSE_LABELS;
    return map[e.kind] ? t(map[e.kind]) : e.kind;
  };
  const ledgerRows = ledger.slice(0, 60).map((e) => {
    const detail = [e.item && (e.count > 1 ? `${e.item} ×${e.count}` : e.item), e.counterparty, e.note].filter(Boolean).join(' · ');
    const amt = e.dir === 'in' ? gphSignedMoney(e.amount) : gphSignedMoney(-e.amount);
    return `<tr>
      <td class="nowrap muted small">${when(e.t)}</td>
      <td>${esc(kindLabel(e))}</td>
      <td class="muted small">${esc(detail) || DASH}</td>
      <td class="muted small">${esc(e.char)}</td>
      <td class="num">${amt}</td></tr>`;
  }).join('');

  return `<div class="gph-bar-head" style="margin-bottom:14px">
      <h2 style="margin:0">${esc(t('Income & expenses'))}</h2>
      ${periodButtons('cashflowRange', periodKey)}
    </div>
    <div class="gph-kpi-strip">
      <div class="card gph-kpi"><span class="muted small">${esc(t('Total income'))}</span><div class="big good">${money(p.income || 0)}</div></div>
      <div class="card gph-kpi"><span class="muted small">${esc(t('Total expenses'))}</span><div class="big loss">${money(p.expense || 0)}</div></div>
      <div class="card gph-kpi"><span class="muted small">${esc(t('Net balance'))}</span><div class="big">${gphSignedMoney(p.net || 0)}</div></div>
    </div>
    <div class="section gph-two-even">
      <div class="card"><h2>${esc(t('Income by source'))}</h2>${cashflowTable(p.incomeByKind, INCOME_LABELS, p.income, 'pos')}</div>
      <div class="card"><h2>${esc(t('Expenses by category'))}</h2>${cashflowTable(p.expenseByKind, EXPENSE_LABELS, p.expense, 'neg')}</div>
    </div>
    <div class="section"><div class="card">${dailyNetChart(d.daily)}</div></div>
    <div class="section"><h2>${esc(t('Recent transactions'))}</h2>
      <div class="card">${ledgerRows ? `<table class="compact"><thead><tr>${th([t('When')], [t('Category')], [t('Details')], [t('Character')], [t('Amount'), 'num'])}</tr></thead><tbody>${ledgerRows}</tbody></table>`
        : `<p class="muted small">${esc(t('No transactions recorded yet.'))}</p>`}</div></div>`;
}
