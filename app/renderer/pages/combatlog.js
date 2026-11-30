// Page "Combat log": compares the newest WoWCombatLog*.txt against the combat model's per-spell
// predictions (average hit, periodic tick, crit rate, miss rate, partial resists, buff uptimes).
import { $, DASH as dash, ago, api, cached, content, esc, help, isCurrentRender, loadStatus, loading, nextRenderToken, num, percent, state, terms, th } from '../core.js';
import { t } from '../i18n.js';
import { clock } from './rotations.js';

const diffBadge = (pct) => {
  if (pct === null || pct === undefined) return '';
  const abs = Math.abs(pct);
  const cls = abs <= 5 ? 'ok' : (abs <= 12 ? '' : 'warn');
  const sign = pct > 0 ? '+' : '−';
  return ` <span class="badge ${cls}">${sign}${num(abs, 1)}%</span>`;
};

const modelCompareCell = (measured, modelVal, diffPct) => {
  if (measured === null || measured === undefined) return dash;
  if (modelVal === null || modelVal === undefined) return num(measured, 1);
  return `<b>${num(measured, 1)}</b><div class="small muted">${esc(t('Model {val}', { val: num(modelVal, 1) }))}${diffBadge(diffPct)}</div>`;
};

export async function renderCombatlog(token = nextRenderToken()) {
  if (!state.status) await loadStatus();
  if (!isCurrentRender(token)) return;
  content.innerHTML = `<div class="controls">
      <div class="small muted">${esc(t('Reads the newest WoWCombatLog*.txt from the game’s Logs folder and compares measured casts against the combat model.'))}</div>
      <span class="spacer"></span><div class="page-meta"><span id="cl-meta"></span></div>
    </div><div id="cl-body">${loading(t('Analyzing combat log …'))}</div>`;

  const d = await cached(`combatlog:${state.char || ''}`, () => api.bridge('combatlog', {
    char: state.char || '',
  }));
  if (!isCurrentRender(token)) return;
  const body = $('#cl-body');
  if (!body) return;
  if (d.error) {
    // Missing combat log is a normal empty state, not an application crash.
    body.innerHTML = `<div class="notice">${esc(d.error)}</div>`;
    return;
  }

  const metaParts = [d.file];
  if (d.modified) metaParts.push(ago(d.modified));
  if (d.total?.fights) metaParts.push(t('{n} fights', { n: d.total.fights }));
  $('#cl-meta').textContent = metaParts.filter(Boolean).join(' · ');

  const tot = d.total || {};
  const summaryHtml = `<div class="card"><div class="row" style="gap:32px;flex-wrap:wrap">
      <div><h2>${esc(t('Fights'))}</h2><div class="big">${num(tot.fights || 0)}</div>
        <div class="small muted">${esc(clock(tot.seconds || 0))}</div></div>
      <div><h2>${esc(t('Measured DPS'))}</h2><div class="big">${num(tot.dps || 0, 1)}</div>
        <div class="small muted">${esc(t('{dmg} damage', { dmg: num(tot.damage || 0) }))}</div></div>
      ${tot.healing ? `<div><h2>${esc(t('Healing'))}</h2><div class="big">${num(tot.healing)}</div></div>` : ''}
      <div><h2>${esc(t('Kills'))}</h2><div class="big">${num(tot.kills || 0)}</div></div>
      ${d.modelSpellPower ? `<div><h2>${esc(t('Model spell power'))}</h2><div class="big">${num(d.modelSpellPower)}</div>
        <div class="small muted">${esc(d.spellPower ? t('Log range {lo}–{hi}', { lo: num(d.spellPower.low), hi: num(d.spellPower.high) }) : '')}</div></div>` : ''}
    </div></div>`;

  const spellHelp = terms([
    [t('Avg hit'), t('Measured average non-crit direct hit compared to the combat model’s predicted hit.')],
    [t('Avg tick'), t('Measured average non-crit periodic tick compared to the combat model’s predicted tick.')],
    [t('Crit'), t('Measured crit rate vs. your character sheet crit chance.')],
    [t('Miss / Resist'), t('Full misses and average partial resist loss recorded in the log.')],
  ], t('Differences within ±5% indicate close calibration; larger gaps usually reflect raid debuffs, temporary buffs, or unmodeled talents.'));

  const spellRows = (d.spells || []).map((s) => {
    const critCell = s.critPct !== null && s.critPct !== undefined
      ? `${percent(num(s.critPct, 1))}${s.sheetCritPct !== undefined ? `<div class="small muted">${esc(t('Sheet {pct}', { pct: percent(num(s.sheetCritPct, 1)) }))}</div>` : ''}`
      : (s.tickCritPct !== null && s.tickCritPct !== undefined ? percent(num(s.tickCritPct, 1)) : dash);
    const missResist = [
      s.missPct ? t('{pct} miss', { pct: percent(num(s.missPct, 1)) }) : '',
      s.resistedPct ? t('{pct} res', { pct: percent(num(s.resistedPct, 1)) }) : '',
    ].filter(Boolean).join(' · ') || dash;
    return `<tr>
      <td><b>${esc(s.label || s.name)}</b>${s.pet ? ` <span class="badge">${esc(s.pet)}</span>` : ''}</td>
      <td class="num">${num(s.casts || 0)}<div class="small muted">${s.castsPerMin ? `${num(s.castsPerMin, 1)}/m` : ''}</div></td>
      <td class="num"><b>${s.dps ? num(s.dps, 1) : dash}</b>${s.sharePct ? `<div class="small muted">${percent(num(s.sharePct, 1))}</div>` : ''}</td>
      <td class="num">${modelCompareCell(s.avgHit, s.model?.hit, s.model?.hitDiffPct)}</td>
      <td class="num">${modelCompareCell(s.avgTick, s.model?.tick, s.model?.tickDiffPct)}</td>
      <td class="num">${critCell}</td>
      <td class="num small muted">${esc(missResist)}</td>
      <td class="num">${s.uptimePct !== null && s.uptimePct !== undefined ? percent(num(s.uptimePct, 1)) : dash}</td>
    </tr>`;
  }).join('');

  const spellsHtml = `<div class="card section">
      <h2 class="heading">${esc(t('Spells: measured vs. combat model'))} ${help(spellHelp)}</h2>
      ${d.modelError ? `<div class="notice small">${esc(d.modelError)}</div>` : ''}
      <table><thead><tr>${th([t('Spell')], [t('Casts'), 'num'], ['DPS', 'num'], [t('Avg hit'), 'num'],
        [t('Avg tick'), 'num'], [t('Crit'), 'num'], [t('Miss / Resist'), 'num'], [t('Uptime'), 'num'])}</tr></thead>
        <tbody>${spellRows || `<tr><td colspan="8" class="muted">${esc(t('No spell events recorded.'))}</td></tr>`}</tbody></table></div>`;

  const hitRows = (d.hit || []).map((h) => `<tr>
      <td>${h.delta >= 0 ? `+${h.delta}` : String(h.delta)}</td>
      <td class="num">${num(h.casts || 0)}</td>
      <td class="num">${num(h.misses || 0)}</td>
      <td class="num"><b>${percent(num(h.missPct || 0, 1))}</b></td>
    </tr>`).join('');
  const hitHtml = hitRows ? `<div class="card section">
      <h2 class="heading">${esc(t('Measured miss rate by target level'))}</h2>
      <table class="compact"><thead><tr>${th([t('Level diff')], [t('Casts'), 'num'], [t('Misses'), 'num'], [t('Miss %'), 'num'])}</tr></thead>
        <tbody>${hitRows}</tbody></table></div>` : '';

  const buffRows = (d.buffs || []).slice(0, 30).map((b) => `<tr>
      <td>${esc(b.name)}${b.own ? ` <span class="badge">${esc(t('own'))}</span>` : ''}</td>
      <td class="num">${percent(num(b.uptimePct || 0, 1))}</td></tr>`).join('');
  const buffsHtml = buffRows ? `<details class="card section"><summary>${esc(t('Buff uptimes ({n})', { n: d.buffs.length }))}</summary>
      <table class="compact" style="margin-top:8px"><thead><tr>${th([t('Buff')], [t('Uptime'), 'num'])}</tr></thead>
        <tbody>${buffRows}</tbody></table></details>` : '';

  const fightRows = (d.fights || []).slice(0, 40).map((f, i) => `<tr>
      <td class="num muted">${i + 1}</td>
      <td class="muted">${esc(f.started || '')}</td>
      <td class="num">${esc(clock(f.seconds || 0))}</td>
      <td>${esc((f.enemies || []).slice(0, 3).join(', ')) || dash}</td>
      <td class="num"><b>${num(f.dps || 0, 1)}</b></td>
      <td class="num">${num(f.damage || 0)}</td>
      <td class="num">${f.kills ? num(f.kills) : dash}</td></tr>`).join('');
  const fightsHtml = fightRows ? `<details class="card section"><summary>${esc(t('Recorded fights ({n})', { n: d.fights.length }))}</summary>
      <table class="compact" style="margin-top:8px"><thead><tr>${th(['#', 'num'], [t('Start')], [t('Length'), 'num'],
        [t('Enemies')], ['DPS', 'num'], [t('Damage'), 'num'], [t('Kills'), 'num'])}</tr></thead>
        <tbody>${fightRows}</tbody></table></details>` : '';

  const diagnostics = [];
  for (const s of (d.spells || [])) {
    const hd = s.model?.hitDiffPct;
    const td = s.model?.tickDiffPct;
    const maxDiff = Math.max(Math.abs(hd || 0), Math.abs(td || 0));
    if (maxDiff > 5 && (s.casts || 0) >= 3) {
      let hint = t('Check temporary buffs, raid debuffs, or unmodeled Forever talent multipliers.');
      if ((s.resistedPct || 0) >= 8) {
        hint = t('High partial resist loss ({pct}) explains lower measured hits.', { pct: percent(num(s.resistedPct, 1)) });
      } else if (Math.abs(s.takenPct || 0) >= 5) {
        hint = t('Target damage-taken debuffs ({pct}) shifted measured hits.', { pct: `${s.takenPct > 0 ? '+' : ''}${num(s.takenPct, 1)}%` });
      }
      diagnostics.push({ label: s.label || s.name, diff: Math.abs(hd || 0) >= Math.abs(td || 0) ? hd : td, hint });
    }
  }
  const diagHtml = diagnostics.length ? `<div class="card section">
      <h2 class="heading">${esc(t('Calibration findings'))}</h2>
      <table class="compact"><thead><tr>${th([t('Spell')], [t('Deviation'), 'num'], [t('Likely cause')])}</tr></thead>
        <tbody>${diagnostics.map((g) => `<tr><td><b>${esc(g.label)}</b></td>
          <td class="num">${diffBadge(g.diff)}</td><td class="small muted">${esc(g.hint)}</td></tr>`).join('')}</tbody></table></div>` : '';

  body.innerHTML = `${summaryHtml}${diagHtml}${spellsHtml}${hitHtml}${buffsHtml}${fightsHtml}`;
}
