// Section "Talents" of the Character page: which talent points are worth the most on this gear and which
// re-spec (moving points) gains the most, rated by the combat engine (bridge command `talents`).
import { api, cached, esc, help, hintAttr, num, percent, signed, terms, th } from '../core.js';
import { mark, t } from '../i18n.js';

export function loadTalents(char) {
  return cached(`talents:${char}`, () => api.bridge('talents', { char }));
}

// Status of a talent in the model: a dot and a word. `none` is a talent the engine models as having no effect
// on the metric (range, threat, a spell the rotation never casts); `unknown` is one it has no number for.
const STATUS = {
  exact: { dot: 'ok', label: mark('modeled') },
  partial: { dot: 'warn', label: mark('partly modeled') },
  unknown: { dot: 'bad', label: mark('not modeled, value unknown') },
  none: { dot: '', label: mark('no effect on {unit}') },
};

// Why the engine has no number (or a zero) for a talent, by the engine's reason code.
const REASONS = {
  utility: mark('Range, threat, resistance or movement: it does nothing for the metric.'),
  nospell: mark('It changes a spell the character does not have.'),
  othermetric: mark('It only matters for another metric (damage for a healer, healing for a damage dealer).'),
  nokills: mark('It only matters when enemies die during the fight.'),
  idle: mark('It improves a spell the rotation does not cast.'),
  regen: mark('It gives mana back; the rating only counts the metric itself.'),
  notcast: mark('It changes a spell the rotation does not cast.'),
  situational: mark('It works in situations the fight does not contain.'),
  active: mark('It is a spell or cooldown the engine does not play.'),
  damage: mark('It adds damage the engine has no formula for.'),
  unknown: mark('The engine has no number for what it does.'),
};

const statusCell = (r, unit) => {
  const s = STATUS[r.kind] || STATUS.unknown;
  const why = REASONS[r.reason] ? t(REASONS[r.reason]) : '';
  const extra = r.unverified ? `${why ? '\n' : ''}${t('The value rests on an assumption of the model.')}` : '';
  const hint = `${why}${extra}`;
  const label = t(s.label, { unit });
  return `<td class="nowrap"${hint ? hintAttr(hint) : ''}><span class="dot ${s.dot}"></span> ${esc(label)}</td>`;
};

const gainCell = (value, pct, cls = '') => (value === undefined || value === null
  ? '<td class="num muted">–</td>'
  : `<td class="num nowrap ${cls}"><b>${signed(value, 1)}</b> <span class="muted small">${esc(percent(num(pct, 2)))}</span></td>`);

const lockHint = (r) => (r.lockedBy ? hintAttr(t('{name} stands in the way: the build would no longer be legal.', { name: r.lockedBy })) : '');

function stepRow(s, i, unit) {
  const from = s.fromName ? esc(s.fromName) : `<span class="muted">${esc(t('unspent points'))}</span>`;
  const note = s.utility
    ? ` <span class="badge warn"${hintAttr(t('This talent does nothing for {unit} in the model (range, threat, regeneration, spells the rotation does not cast). Moving it costs {unit} nothing, but may cost the character something the model cannot weigh.', { unit }))}>${esc(t('no {unit} effect', { unit }))}</span>`
    : '';
  return `<tr><td class="num muted">${i + 1}</td><td>${from}${note}</td><td>${esc(s.toName)}</td>
    <td class="num">${s.points}</td>${gainCell(s.gain, s.gainPct, s.gain > 0 ? 'good' : '')}
    <td class="num">${num(s.value, 1)}</td></tr>`;
}

function planTable(plan, unit) {
  return `<table><thead><tr>${th(['#', 'num'], [t('From')], [t('To')], [t('Points'), 'num'], [t('Gain'), 'num', t('The gain of this move on top of the moves before it, in {unit} and in percent of the {unit} now.', { unit })], [unit, 'num', t('{unit} after this move.', { unit })])}</tr></thead>
    <tbody>${plan.steps.map((s, i) => stepRow(s, i, unit)).join('')}</tbody></table>`;
}

function alternativesTable(alts, unit) {
  const rows = alts.map((p) => {
    const s = p.steps[0];
    const from = s.fromName ? esc(s.fromName) : `<span class="muted">${esc(t('unspent points'))}</span>`;
    return `<tr><td>${from}${s.utility ? ` <span class="badge warn"${hintAttr(t('This talent does nothing for {unit} in the model.', { unit }))}>${esc(t('no {unit} effect', { unit }))}</span>` : ''}</td>
      <td>${esc(s.toName)}</td><td class="num">${s.points}</td>${gainCell(p.gain, p.gainPct, 'good')}</tr>`;
  }).join('');
  return `<table><thead><tr>${th([t('From')], [t('To')], [t('Points'), 'num'], [t('Gain'), 'num'])}</tr></thead><tbody>${rows}</tbody></table>`;
}

function pointsTables(d, unit) {
  const trees = d.trees || [];
  const treeName = (r) => trees[r.spec]?.name || '';
  const taken = d.talents.filter((r) => r.rank > 0)
    .sort((a, b) => (b.remove ?? -1) - (a.remove ?? -1) || a.spec - b.spec || a.row - b.row);
  const more = d.talents.filter((r) => r.add !== undefined && r.add !== null && r.add > 0 && r.canAdd)
    .sort((a, b) => b.add - a.add).slice(0, 12);
  const takenRows = taken.map((r) => `<tr><td>${esc(r.name)}</td><td class="muted small">${esc(treeName(r))}</td>
      <td class="num">${r.rank}/${r.maxRank}</td>
      ${r.remove === undefined || r.remove === null ? `<td class="num muted"${lockHint(r)}>–</td>` : gainCell(-r.remove, -r.removePct, r.remove > 0 ? '' : 'muted')}
      <td class="num nowrap muted"${lockHint(r)}>${r.canRemove ? '' : esc(t('fixed'))}</td>${statusCell(r, unit)}</tr>`).join('');
  const moreRows = more.map((r) => `<tr><td>${esc(r.name)}</td><td class="muted small">${esc(treeName(r))}</td>
      <td class="num">${r.rank}/${r.maxRank}</td>${gainCell(r.add, r.addPct, 'good')}${statusCell(r, unit)}</tr>`).join('');
  const takenHelp = terms([
    [t('Last point'), t('What {unit} the character loses when the last point of the talent is taken away, on this gear.', { unit })],
    [t('fixed'), t('The point cannot be taken away: another talent needs it, or the rows below would lose the points they need.')],
  ]);
  return `<div class="card section"><h2>${esc(t('Taken talents'))} ${help(takenHelp)}</h2>
      <table><thead><tr>${th([t('Talent')], [t('Tree')], [t('Rank'), 'num'], [t('Last point'), 'num'], [''], [t('Model')])}</tr></thead><tbody>${takenRows}</tbody></table></div>
    ${moreRows ? `<div class="card section"><h2>${esc(t('One more point'))} ${help(t('What {unit} one more point would give. Only talents that may take a point now: the talent rows are open and the points are free or can be moved.', { unit }))}</h2>
      <table><thead><tr>${th([t('Talent')], [t('Tree')], [t('Rank'), 'num'], [t('Gain'), 'num'], [t('Model')])}</tr></thead><tbody>${moreRows}</tbody></table></div>` : ''}`;
}

export function talentsSection(d) {
  if (!d || !d.talents) return '';
  const unit = String(d.unit || 'dps').toUpperCase();
  const best = d.best;
  const methodHelp = terms([
    [t('Rating'), t('Every talent point is rated by playing the fight with the combat engine on the gear of this character, with and without the point.')],
    [t('Moves'), t('Moves of points are searched step by step over the legal builds: a row opens with the points spent above it, and some talents need another one maxed. The character keeps its spec.')],
    [t('Model'), t('A talent the engine has no number for is shown as not modeled; its points are never moved, and nothing is moved into it.')],
    [t('Cost'), t('What a re-spec costs in gold is not part of the game data and is not shown.')],
  ]);
  const stat = (label, value, extra = '') => `<div><h2>${esc(label)}</h2><div class="big">${value}</div>${extra}</div>`;
  const summary = `<div class="card"><div class="row" style="gap:36px;align-items:flex-start">
      ${stat(t('{unit} now', { unit }), num(d.baseline, 1), d.specName ? `<div class="small muted">${esc(d.specName)}</div>` : '')}
      ${stat(t('With the best moves'), best ? `<span class="good">${num(best.value, 1)}</span> <span class="small">(${signed(best.gain, 1)} ${esc(unit)}, ${esc(percent(num(best.gainPct, 1)))})</span>` : num(d.baseline, 1),
    best ? `<div class="small muted">${esc(t('{n} points move', { n: best.points }))}</div>` : '')}
      ${d.unspent ? stat(t('Unspent points'), String(d.unspent)) : ''}
      <span class="spacer"></span>${help(methodHelp)}</div>
    ${d.unmodeled?.length ? `<div class="small" style="margin-top:10px"><span class="dot bad"></span> ${esc(t('Not modeled, value unknown:'))} ${esc(d.unmodeled.join(', '))}</div>` : ''}
    ${d.truncated ? `<div class="small muted" style="margin-top:6px"><span class="dot warn"></span> ${esc(t('The search ran out of time; a better plan may exist.'))}</div>` : ''}</div>`;
  const plan = best?.steps?.length
    ? `<div class="card section"><h2>${esc(t('Best re-spec'))} ${help(t('The moves are played one after the other; every row is legal on its own. The unit of the gain is {unit}; the percent are of the {unit} now.', { unit }))}</h2>${planTable(best, unit)}</div>`
    : `<div class="notice section">${esc(t('The points are already well placed for {unit}: no legal move gains more than a twentieth of a percent.', { unit }))}</div>`;
  const alts = d.alternatives?.length > 1
    ? `<div class="card section"><h2>${esc(t('Other first moves'))} ${help(t('The best single moves from the current build, each on its own.'))}</h2>${alternativesTable(d.alternatives, unit)}</div>` : '';
  return `${summary}${plan}${alts}${pointsTables(d, unit)}`;
}
