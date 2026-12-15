// Page "Combat log": compares the newest WoWCombatLog*.txt against the combat model's per-spell
// predictions (average hit, periodic tick, crit rate, miss rate, partial resists, buff uptimes).
import { $, DASH as dash, ago, api, cached, content, emptyState, esc, help, isCurrentRender, loadStatus, loading, nextRenderToken, num, percent, selectOption, state, statRow, terms, th } from '../core.js';
import { mark, t } from '../i18n.js';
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

// ---------- Fight coach ----------
// What the player's own log says they could do better, ranked by what it costs (bridge command `combatcoach`):
// per fight or for the whole log. The Go side sends numbers; the sentences are made here.

const DOT = { red: 'bad', yellow: 'warn', green: 'ok' };
const IMPACT = { red: mark('big'), yellow: mark('medium'), green: mark('small') };
const SCHOOL = { melee: mark('Melee'), physical: mark('Physical'), holy: mark('Holy'), fire: mark('Fire'), nature: mark('Nature'), frost: mark('Frost'), shadow: mark('Shadow'), arcane: mark('Arcane') };

// A short time with a decimal; a long one as minutes.
const secs = (sec) => (sec < 60 ? t('{n} s', { n: num(sec, 1) }) : clock(sec));
// The time of a pause or a dry bar, with its fight when the coach looks at the whole log.
const when = (sec, fight, whole) => (whole && fight ? t('{time} in fight {n}', { time: secs(sec), n: fight }) : secs(sec));

const coachLine = (f, whole) => {
  const spell = f.label || '';
  const p = (v) => percent(num(v, 0));
  switch (f.kind) {
    case 'uptime': return t('Keep {spell} up: {pct} uptime on the main target', { spell, pct: p(f.uptimePct) });
    case 'clip': return t('Let {spell} run out before you refresh it: {n} early refreshes lost {ticks} ticks', { spell, n: f.refreshes, ticks: f.lostTicks });
    case 'channel': return t('Finish your {spell} channels: {got} of {full} ticks completed', { spell, got: f.ticks, full: f.fullTicks });
    case 'idle': return t('Keep casting: idle {pct} of the time, longest pause {sec} at {time}', { pct: p(f.idlePct), sec: secs(f.longest), time: when(f.at, f.fight, whole) });
    case 'casts': return t('Cast {spell} more often: {perMin} per minute, the plan has {plan}', { spell, perMin: num(f.perMin, 1), plan: num(f.planPerMin, 1) });
    case 'missing': return t('Cast {spell}: the plan has {plan} per minute, the log has none', { spell, plan: num(f.planPerMin, 1) });
    case 'mana': return t('Pace your mana: it ran dry at {time}', { time: when(f.at, f.fight, whole) });
    case 'overheal': return t('Heal later or smaller: {pct} of your healing was overhealing', { pct: p(f.overhealPct) });
    case 'idleOk': return t('Casting well: busy {pct} of the fight', { pct: p(f.busyPct) });
    case 'uptimeOk': return t('{spell} stays up: {pct} uptime', { spell, pct: p(f.uptimePct) });
    case 'manaOk': return t('Mana lasted: {pct} left at the end', { pct: p(f.endPct) });
    default: return f.kind;
  }
};

const coachFindings = (c, whole) => {
  const unit = c.unit === 'hps' ? 'HPS' : 'DPS';
  const rows = (c.findings || []).map((f) => `<tr>
      <td class="nowrap"><span class="dot ${DOT[f.severity] || ''}"></span> ${esc(t(f.cost ? IMPACT[f.severity] : mark('fine')))}</td>
      <td>${esc(coachLine(f, whole))}</td>
      <td class="num nowrap">${f.cost ? `<b>−${num(f.cost, 0)}</b> <span class="small muted">${esc(unit)}</span>` : ''}</td></tr>`).join('');
  return rows ? `<table class="compact"><tbody>${rows}</tbody></table>` : '';
};

const coachDetails = (c, whole) => {
  const u = c.usage || {};
  const parts = [statRow([
    [t('Casting'), percent(num(u.busyPct || 0, 0)), '', '', '', t('Share of the fight spent in casts, channels and their global cooldown.')],
    [t('Idle'), percent(num(u.idlePct || 0, 0)), esc(secs(u.idleSeconds || 0)), '', '', t('Pauses over 1.5 s between two actions; a pause while the mana bar was empty counts for the mana line.')],
    c.perSec ? [c.unit === 'hps' ? t('Healing per second') : t('Damage per second'), num(c.perSec, 1)] : null,
  ], 'flat')];
  if ((u.gaps || []).length) {
    parts.push(`<table class="compact"><thead><tr>${th([t('Biggest pauses')], [t('From pull'), 'num'], [t('Length'), 'num'])}</tr></thead><tbody>${
      u.gaps.map((g) => `<tr><td class="muted">${whole && g.fight ? esc(t('Fight {n}', { n: g.fight })) : ''}</td><td class="num">${esc(secs(g.at))}</td><td class="num">${esc(secs(g.seconds))}</td></tr>`).join('')}</tbody></table>`);
  }
  if ((c.casts || []).length) {
    parts.push(`<table class="compact"><thead><tr>${th([t('Spell')], [t('Casts'), 'num'], [t('Per minute'), 'num'], [t('Plan per minute'), 'num', t('How often the combat model’s rotation plan casts it; the plan is for one target.')])}</tr></thead><tbody>${
      c.casts.map((r) => `<tr><td>${esc(r.label)}</td><td class="num">${num(r.casts)}</td><td class="num">${num(r.perMin, 1)}</td><td class="num">${r.planPerMin === null || r.planPerMin === undefined ? dash : num(r.planPerMin, 1)}</td></tr>`).join('')}</tbody></table>`);
  }
  if ((c.uptimes || []).length) {
    parts.push(`<table class="compact wide"><thead><tr>${th([t('Debuff on the main target')], [t('Uptime'), 'num'], [t('Applied'), 'num'], [t('Early refreshes'), 'num', t('A refresh while ticks were still to come loses them.')], [t('Ticks lost'), 'num'])}</tr></thead><tbody>${
      c.uptimes.map((r) => `<tr><td>${esc(r.label)}</td><td class="num">${percent(num(r.uptimePct, 0))}</td><td class="num">${num(r.applies)}</td><td class="num">${r.early ? num(r.early) : dash}</td><td class="num">${r.lostTicks ? num(r.lostTicks) : dash}</td></tr>`).join('')}</tbody></table>`);
  }
  if ((c.channels || []).length) {
    parts.push(`<table class="compact wide"><thead><tr>${th([t('Channel')], [t('Casts'), 'num'], [t('Ticks'), 'num'], [t('Cut by a cast'), 'num'], [t('Stopped early'), 'num'], [t('Target died'), 'num'])}</tr></thead><tbody>${
      c.channels.map((r) => `<tr><td>${esc(r.label)}</td><td class="num">${num(r.casts)}</td><td class="num">${num(r.ticks)} / ${num(r.fullTicks)}</td><td class="num">${r.lostCut ? num(r.lostCut) : dash}</td><td class="num">${r.lostShort ? num(r.lostShort) : dash}</td><td class="num">${r.lostDied ? num(r.lostDied) : dash}</td></tr>`).join('')}</tbody></table>`);
  }
  if (c.mana) {
    const m = c.mana;
    parts.push(statRow([
      [t('Mana'), `${percent(num(m.startPct, 0))} → ${percent(num(m.endPct, 0))}`, esc(t('lowest {pct}', { pct: percent(num(m.lowPct, 0)) }))],
      m.spent !== undefined ? [t('Spent'), num(m.spent), esc(t('regained {n}', { n: num(m.regained) }))] : null,
      m.fromSpells ? [t('From spells'), num(m.fromSpells)] : null,
      m.dryFights ? [t('Ran dry'), `<span class="dot bad"></span> ${esc(when(m.dry[0].at, m.dry[0].fight, whole))}`, esc(m.dry.slice(1).map((d) => when(d.at, d.fight, whole)).join(' · '))] : null,
    ], 'flat'));
  }
  if (c.heal) {
    parts.push(statRow([
      [t('Healing'), num(c.heal.healing), esc(t('{n} overhealing', { n: num(c.heal.overheal) }))],
      [t('Overhealing'), percent(num(c.heal.overhealPct, 0))],
    ], 'flat'));
  }
  if (c.taken) {
    parts.push(`<table class="compact"><thead><tr>${th([t('Damage taken from')], [t('Amount'), 'num'], [t('Share'), 'num'])}</tr></thead><tbody>${
      c.taken.sources.map((r) => `<tr><td>${esc(SCHOOL[r.source] ? t(SCHOOL[r.source]) : r.source)}</td><td class="num">${num(r.amount)}</td><td class="num">${percent(num(r.pct, 0))}</td></tr>`).join('')}</tbody></table>`);
  }
  if (c.buffs) {
    parts.push(`<table class="compact"><thead><tr>${th([t('Own buffs')], [t('Uptime'), 'num'])}</tr></thead><tbody>${
      c.buffs.map((r) => `<tr><td>${esc(r.label)}</td><td class="num">${percent(num(r.uptimePct, 0))}</td></tr>`).join('')}</tbody></table>`);
  }
  return parts.join('');
};

const coachHelp = () => terms([
  [t('Uptime'), t('Share of the fight a debuff was on the main target (the enemy you hurt most), priced with its damage per second while it was up.')],
  [t('Idle'), t('Pauses over 1.5 s between two casts, priced with the model’s filler damage per second of casting, else with your own average.')],
  [t('Channels'), t('Ticks that did not land because the next cast came first, or the channel stopped; a cut channel is priced less the damage of the cast that took its time.')],
  [t('Refresh'), t('A DoT cast again before it ran out loses the ticks it had left.')],
  [t('Plan'), t('Cooldowns and debuffs the combat model casts that the log shows less often; single target only.')],
  [t('Cost'), t('What fixing the line would add per second, an estimate: some pauses are movement or mechanics, and lines can overlap.')],
], t('Ranked by that cost: red from 5% of your output, yellow from 1.5%.'));

export const renderCoachBody = (d, scope) => {
  const whole = scope === 'all';
  const f = whole ? null : (d.fights || []).find((x) => String(x.n) === String(scope));
  const c = whole ? d.all : f?.coach;
  if (!c) return emptyState(t('No fight to coach.'));
  const lines = coachFindings(c, whole);
  const details = coachDetails(c, whole);
  return `${lines || emptyState(t('Nothing to coach in this fight: too short, or no casts recorded.'))}${
    details ? `<details class="coach-more"><summary>${esc(t('Details'))}</summary><div class="coach-details">${details}</div></details>` : ''}`;
};

const renderCoach = (el, d) => {
  if (d.error) {
    el.innerHTML = '';
    return;
  }
  const options = [selectOption('all', t('Whole log'), 'all')].concat((d.fights || []).map((f) => selectOption(String(f.n),
    `${f.n}. ${f.start} · ${clock(f.seconds || 0)}${f.encounter ? ` · ${f.encounter}` : ''}`, 'all')));
  el.innerHTML = `<div class="card section" id="cl-coach-card">
      <h2 class="heading">${esc(t('Fight coach'))} ${help(coachHelp())}
        <select id="cl-scope" class="coach-scope">${options.join('')}</select></h2>
      ${d.modelError ? `<div class="notice small">${esc(d.modelError)}</div>` : ''}
      <div id="cl-coach-body">${renderCoachBody(d, 'all')}</div></div>`;
  $('#cl-scope')?.addEventListener('change', (e) => {
    const body = $('#cl-coach-body');
    if (body) body.innerHTML = renderCoachBody(d, e.target.value);
  });
};

async function loadCoach(token) {
  const el = $('#cl-coach');
  if (!el) return;
  const d = await cached(`combatcoach:${state.char || ''}`, () => api.bridge('combatcoach', { char: state.char || '' }));
  if (!isCurrentRender(token)) return;
  const slot = $('#cl-coach');
  if (slot) renderCoach(slot, d || {});
}

export async function renderCombatlog(token = nextRenderToken()) {
  if (!state.status) await loadStatus();
  if (!isCurrentRender(token)) return;
  content.innerHTML = `<div class="controls">
      <span class="label">${esc(t('Combat log'))} ${help(esc(t('Reads the newest WoWCombatLog*.txt from the game’s Logs folder and compares measured casts against the combat model.')))}</span>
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
    body.innerHTML = `<div class="notice">${t('No combat log to read yet. Type <code>/combatlog</code> in the game before a fight.')} ${help(esc(d.error))}</div>`;
    return;
  }

  const metaParts = [d.file];
  if (d.modified) metaParts.push(ago(d.modified));
  if (d.total?.fights) metaParts.push(t('{n} fights', { n: d.total.fights }));
  $('#cl-meta').textContent = metaParts.filter(Boolean).join(' · ');

  const tot = d.total || {};
  // One or two level differences fit the summary row as stats; more come as the table below.
  const fewHits = (d.hit || []).length > 0 && (d.hit || []).length <= 2;
  const missItems = fewHits ? d.hit.map((h) => [t('Miss rate at level {delta}', { delta: h.levelDelta >= 0 ? `+${h.levelDelta}` : String(h.levelDelta) }),
    percent(num(h.missPct || 0, 1)),
    h.modelMissPct === null || h.modelMissPct === undefined ? '' : esc(t('Model {val}', { val: percent(num(h.modelMissPct, 1)) })),
    '', '', t('Share of your casts that missed a target of this level compared with the miss chance the combat model expects.')]) : [];
  const summaryHtml = statRow([
    [t('Fights'), num(tot.fights || 0), esc(clock(tot.seconds || 0))],
    [t('Measured DPS'), num(tot.dps || 0, 1), esc(t('{dmg} damage', { dmg: num(tot.damage || 0) }))],
    tot.healing ? [t('Healing'), num(tot.healing)] : null,
    [t('Kills'), num(tot.kills || 0)],
    d.modelSpellPower ? [t('Model spell power'), num(d.modelSpellPower),
      d.spellPower && d.spellPower.low !== d.spellPower.high ? esc(t('Log range {lo}–{hi}', { lo: num(d.spellPower.low), hi: num(d.spellPower.high) })) : ''] : null,
    ...missItems,
  ]);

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
    ].filter(Boolean).join(' · ');
    return `<tr>
      <td><b>${esc(s.label || s.name)}</b>${s.pet ? ` <span class="badge">${esc(s.pet)}</span>` : ''}</td>
      <td class="num">${num(s.casts || 0)}<div class="small muted">${s.castsPerMin ? `${num(s.castsPerMin, 1)}/m` : ''}</div></td>
      <td class="num"><b>${s.dps ? num(s.dps, 1) : dash}</b>${s.sharePct ? `<div class="small muted">${percent(num(s.sharePct, 1))}</div>` : ''}</td>
      <td class="num">${modelCompareCell(s.avgHit, s.model?.hit, s.model?.hitDiffPct)}</td>
      <td class="num">${modelCompareCell(s.avgTick, s.model?.tick, s.model?.tickDiffPct)}</td>
      <td class="num">${critCell}</td>
      <td class="num small muted">${missResist ? esc(missResist) : dash}</td>
      <td class="num">${s.uptimePct !== null && s.uptimePct !== undefined ? percent(num(s.uptimePct, 1)) : dash}</td>
    </tr>`;
  }).join('');

  const spellsHtml = `<div class="card section" id="cl-spells">
      <h2 class="heading">${esc(t('Spells: measured vs. combat model'))} ${help(spellHelp)}</h2>
      ${d.modelError ? `<div class="notice small">${esc(d.modelError)}</div>` : ''}
      <table><thead><tr>${th([t('Spell')], [t('Casts'), 'num'], ['DPS', 'num'], [t('Avg hit'), 'num'],
        [t('Avg tick'), 'num'], [t('Crit'), 'num'], [t('Miss / Resist'), 'num'], [t('Uptime'), 'num'])}</tr></thead>
        <tbody>${spellRows || `<tr><td colspan="8" class="muted">${esc(t('No spell events recorded.'))}</td></tr>`}</tbody></table></div>`;

  const hitRows = (d.hit || []).map((h) => `<tr>
      <td>${h.levelDelta >= 0 ? `+${h.levelDelta}` : String(h.levelDelta)}</td>
      <td class="num">${num(h.casts || 0)}</td>
      <td class="num">${num(h.misses || 0)}</td>
      <td class="num"><b>${percent(num(h.missPct || 0, 1))}</b></td>
      <td class="num">${h.modelMissPct === null || h.modelMissPct === undefined ? dash : percent(num(h.modelMissPct, 1))}</td>
    </tr>`).join('');
  const hitHtml = hitRows && !fewHits ? `<div class="card section">
      <h2 class="heading">${esc(t('Measured miss rate by target level'))}</h2>
      <table class="compact"><thead><tr>${th([t('Level diff')], [t('Casts'), 'num'], [t('Misses'), 'num'], [t('Miss %'), 'num'], [t('Model'), 'num', t('The miss chance the combat model expects at that level difference.')])}</tr></thead>
        <tbody>${hitRows}</tbody></table></div>` : '';

  const buffRows = (d.buffs || []).slice(0, 30).map((b) => `<tr>
      <td>${esc(b.name)}${b.own ? ` <span class="badge">${esc(t('own'))}</span>` : ''}</td>
      <td class="num">${percent(num(b.uptimePct || 0, 1))}</td></tr>`).join('');
  const buffsHtml = buffRows ? `<details class="card section"><summary>${esc(t('Buff uptimes ({n})', { n: d.buffs.length }))}</summary>
      <table class="compact" style="margin-top:8px"><thead><tr>${th([t('Buff')], [t('Uptime'), 'num'])}</tr></thead>
        <tbody>${buffRows}</tbody></table></details>` : '';

  const fightRows = (d.fights || []).slice(0, 40).map((f, i) => `<tr>
      <td class="num muted">${i + 1}</td>
      <td class="muted">${esc(f.start || '')}</td>
      <td class="num">${esc(clock(f.seconds || 0))}</td>
      <td>${esc((f.targets || []).slice(0, 3).join(', ')) || dash}</td>
      <td class="num"><b>${num(f.dps || 0, 1)}</b></td>
      <td class="num">${num(f.damage || 0)}</td>
      <td class="num">${f.kills ? num(f.kills) : dash}</td></tr>`).join('');
  const fightsHtml = fightRows ? `<details class="card section" id="cl-fights"><summary>${esc(t('Recorded fights ({n})', { n: d.fights.length }))}</summary>
      <table class="compact" style="margin-top:8px"><thead><tr>${th(['#', 'num'], [t('Start')], [t('Length'), 'num'],
        [t('Enemies')], ['DPS', 'num'], [t('Damage'), 'num'], [t('Kills'), 'num'])}</tr></thead>
        <tbody>${fightRows}</tbody></table></details>` : '';

  const diagnostics = [];
  for (const s of (d.spells || [])) {
    const hd = s.model?.hitDiffPct;
    const td = s.model?.tickDiffPct;
    const maxDiff = Math.max(Math.abs(hd || 0), Math.abs(td || 0));
    if (maxDiff > 5 && (s.casts || 0) >= 3) {
      // A cause only where the log names one; the general reasons are behind the heading's "?".
      let hint = '';
      if ((s.resistedPct || 0) >= 8) {
        hint = t('High partial resist loss ({pct}) explains lower measured hits.', { pct: percent(num(s.resistedPct, 1)) });
      } else if (Math.abs(s.takenPct || 0) >= 5) {
        hint = t('Target damage-taken debuffs ({pct}) shifted measured hits.', { pct: `${s.takenPct > 0 ? '+' : ''}${num(s.takenPct, 1)}%` });
      }
      diagnostics.push({ label: s.label || s.name, diff: Math.abs(hd || 0) >= Math.abs(td || 0) ? hd : td, hint });
    }
  }
  const causes = diagnostics.some((g) => g.hint);
  // Without a named cause the deviations are a short row of numbers, not a table with an empty column.
  const diagBody = causes
    ? `<table class="compact"><thead><tr>${th([t('Spell')], [t('Deviation'), 'num'], [t('Likely cause')])}</tr></thead>
        <tbody>${diagnostics.map((g) => `<tr><td><b>${esc(g.label)}</b></td>
          <td class="num">${diffBadge(g.diff)}</td><td class="small muted">${esc(g.hint)}</td></tr>`).join('')}</tbody></table>`
    : statRow(diagnostics.map((g) => [g.label, diffBadge(g.diff).trim()]), 'flat');
  const diagHtml = diagnostics.length ? `<div class="card section">
      <h2 class="heading">${esc(t('Calibration findings'))} ${help(esc(t('Check temporary buffs, raid debuffs, or unmodeled Forever talent multipliers.')))}</h2>
      ${diagBody}</div>` : '';

  body.innerHTML = `${summaryHtml}<div id="cl-coach">${loading(t('Coaching the fights …'))}</div>${diagHtml}${spellsHtml}${hitHtml}${buffsHtml}${fightsHtml}`;
  await loadCoach(token); // the page counts as loaded (screenshots) once the coach is in
}
