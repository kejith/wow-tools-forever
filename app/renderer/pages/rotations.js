// Page "Rotations": what the selected character casts in the chosen fight, from the combat engine. The first tab
// opens with the best rotation for that fight and has the other fights below it (a healer gets the cheapest
// spells for several levels of incoming damage); the second has the values of every single spell.
import { DASH as dash, $, api, cached, content, emptyState, ensureConsumablePrefs, errorBox, esc, help, hintAttr, isCurrentRender, loadStatus, loading, nextRenderToken, num, percent, saveView, setTabs, state, terms } from '../core.js';
import { t } from '../i18n.js';
import { damageSection } from './damage.js';
import { bindFightBar, fightBar, fightOptions, presetOf } from './fight.js';
import { healingSection } from './healing.js';

// A time in a fight: "45 s" or "2:24 min".
export const clock = (seconds) => (seconds < 60 ? t('{n} s', { n: Math.round(seconds) })
  : t('{m}:{s} min', { m: Math.floor(seconds / 60), s: String(Math.floor(seconds % 60)).padStart(2, '0') }));

const shareCell = (pct) => (pct >= 0.5
  ? `<span class="rot-share"><span>${percent(num(pct, 0))}</span><span class="rot-share-bar"><span style="width:${Math.min(100, Math.round(pct))}%"></span></span></span>`
  : dash);

// The cards repeat, so their columns are explained once, behind the "?" at the guide's heading.
const guideTerms = (g) => (g.metric === 'hps' ? terms([
  [t('Per min'), t('Casts per minute at this level of damage.')],
  [t('Time'), t('Share of the time you spend casting the spell. What is left is a pause, in which mana regenerates.')],
  ['HPS', t('Healing per second the spell supplies at this pace.')],
  [t('Mana/s'), t('Mana per second the spell costs at this pace.')],
  [t('Mana lasts'), t('How long your full mana bar pays for this healing. “Mana lasts” without a time: the regeneration covers it.')],
], [g.about, ...g.notes].join(' ')) : terms([
  [t('Per min'), t('Casts per minute over the fight.')],
  [t('Time'), t('Share of the fight you spend casting the spell.')],
  ['DPS', t('Damage per second of the whole fight that comes from the spell.')],
  [t('Left out'), t('A spell you know that the best rotation does not cast, with the DPS you would lose by casting it anyway.')],
  [t('Cast by cast'), t('The start of the played fight: every action with your mana and health right before it.')],
], g.about));

// The model plays every trainer rank when the export has no spellbook: the numbers can be too high.
export const spellbookNotice = () => `<div class="notice small">${t('Spellbook not exported: every trainer rank is assumed. Update the addon and type <code>/reload</code>.')}</div>`;

export function stepsTable(s, healer) {
  const rows = s.steps.map((st, i) => `<tr>
      <td class="num"><span class="rot-rank">${i + 1}</span></td>
      <td>${esc(st.label)}<div class="small muted">${esc(st.rule)}</div></td>
      <td class="num">${st.perMin >= 0.1 ? num(st.perMin, 1) : dash}</td>
      <td class="num">${shareCell(st.sharePct)}</td>
      <td class="num">${st.value ? `<b>${num(st.value, 1)}</b>` : dash}</td>
      ${healer ? `<td class="num">${st.manaPerSec ? num(st.manaPerSec, 1) : dash}</td>` : ''}</tr>`).join('');
  return `<table class="rot-steps"><thead><tr><th></th><th>${esc(t('Spell'))}</th><th class="num">${esc(t('Per min'))}</th>
      <th class="num">${esc(t('Time'))}</th><th class="num">${esc(s.unit)}</th>${healer ? `<th class="num">${esc(t('Mana/s'))}</th>` : ''}</tr></thead>
    <tbody>${rows}</tbody></table>`;
}

export function skippedChips(skipped, unit) {
  if (!skipped?.length) return '';
  return `<div class="rot-skipped"><div class="rot-skipped-title">${esc(t('Left out'))} (${skipped.length})</div>
    <div class="rot-skipped-list">${skipped.map((k) => `<span class="rot-skip-chip"${hintAttr(k.why || '')}>
      <span class="rot-name">${esc(k.label)}</span> <span class="warn-text">−${num(k.loss, 1)} ${esc(unit)}</span></span>`).join('')}</div></div>`;
}

const meter = (pct, cls) => `<div class="rot-meter ${cls}"><span style="width:${Math.max(0, Math.min(100, pct))}%"></span></div>`;

function timeline(s) {
  if (!s.timeline.length) return '';
  const rows = s.timeline.map((e) => `<tr><td class="num muted">${esc(clock(e.t))}</td>
      <td>${esc(e.label)}${e.n > 1 ? ` <span class="muted">×${e.n}</span>` : ''}</td>
      <td class="num">${esc(percent(e.manaPct))}</td><td>${meter(e.manaPct, 'mana')}</td>
      <td class="num">${esc(percent(e.hpPct))}</td><td>${meter(e.hpPct, 'health')}</td></tr>`).join('');
  return `<details class="scale rot-timeline"><summary>${esc(t('Cast by cast: how the fight starts'))}</summary>
      <table><thead><tr><th class="num">${esc(t('At'))}</th><th>${esc(t('Action'))}</th><th colspan="2">${esc(t('Mana'))}</th>
        <th colspan="2">${esc(t('Health'))}</th></tr></thead><tbody>${rows}</tbody></table>
      ${s.more ? `<p class="small muted">${esc(t('… and {n} more actions', { n: s.more }))}</p>` : ''}</details>`;
}

function card(s, healer, guideMetric) {
  // For a healer the answer is how long the mana pays for it; so it is for the fight played as if the mana
  // never ran out.
  const mana = !healer && !s.freeMana ? ''
    : s.oomSeconds == null ? `<span class="badge ok">${esc(t('Mana lasts'))}</span>`
      : `<span class="badge warn">${esc(t('Mana lasts {time}', { time: clock(s.oomSeconds) }))}</span>`;
  return `<div class="card rot-card" id="rot-${esc(guideMetric)}-${esc(s.key)}" data-key="${esc(s.key)}">
      <div class="rot-head"><h3>${esc(s.title)} ${mana} ${s.about ? help(esc(s.about)) : ''}</h3><div class="big">${num(s.value, 1)} <span class="small muted">${esc(s.unit)}</span></div></div>
      <p class="rot-verdict">${esc(s.verdict)}</p>
      ${stepsTable(s, healer)}
      ${skippedChips(s.skipped, s.unit)}${timeline(s)}</div>`;
}

// Compact listing of optimal rotations by group size (1–8 and 9+ enemies), with expandable details per row.
export function groupRotationsCard(groups, unit, id = '') {
  if (!groups?.length) return '';
  const sig = (g) => g.steps.map((st) => `${st.kind}:${st.label}`).join('|');
  const groupHelp = terms([
    [t('Group size'), t('1 to 8 enemies and 9+ enemies (calculated for 9), each played over 30 seconds at the same enemy level so rotations compare directly.')],
    [unit, t('Damage per second across all enemies together; below it the average per enemy.')],
    [t('Changed'), t('Marks a group size where the optimal spell list changes compared to the previous size.')],
  ], t('Open “Details” in any row for cast frequency, time share, DPS per spell and skipped spells.'));
  let prevSig = null;
  const rows = groups.map((g) => {
    const curSig = sig(g);
    const changed = prevSig !== null && curSig !== prevSig;
    prevSig = curSig;
    const seq = g.steps.map((st, i) => {
      const tip = [st.rule, st.value ? `${num(st.value, 1)} ${unit}` : ''].filter(Boolean).join(' · ');
      const cls = st.area || st.kind === 'burn' ? 'rot-group-step area' : 'rot-group-step';
      return `<span class="${cls}"${tip ? hintAttr(tip) : ''}><span class="rot-rank">${i + 1}</span><span>${esc(st.label)}</span></span>`;
    }).join('');
    const detailsBody = `<p class="rot-verdict">${esc(g.verdict)}</p>
      ${stepsTable({ ...g, unit }, false)}
      ${skippedChips(g.skipped, unit)}
      ${g.timeline?.length ? timeline(g) : ''}`;
    return `<tr${changed ? ' class="rot-group-changed"' : ''} data-targets="${esc(g.targets)}">
      <td class="nowrap"><b>${esc(g.title)}</b>${changed ? ` <span class="badge ok">${esc(t('Changed'))}</span>` : ''}</td>
      <td class="num nowrap"><b>${num(g.value, 1)}</b><div class="small muted">${esc(t('{n} / enemy', { n: num(g.perTarget, 1) }))}</div></td>
      <td><div class="rot-group-seq">${seq}</div>
        <details class="scale rot-group-details"><summary>${esc(t('Details'))}</summary>${detailsBody}</details></td></tr>`;
  }).join('');
  return `<div class="card rot-groups"${id ? ` id="${esc(id)}"` : ''}>
      <h2 class="heading">${esc(t('Rotations by group size'))} ${help(groupHelp)}</h2>
      <table class="compact rot-group-table"><thead><tr><th>${esc(t('Group size'))}</th><th class="num">${esc(unit)}</th><th>${esc(t('Rotation'))}</th></tr></thead>
        <tbody>${rows}</tbody></table></div>`;
}

// The guide of a damage dealer: the chosen fight large, the others behind one line.
function damageGuide(g) {
  const preset = presetOf();
  const lead = g.situations.find((s) => s.key === (preset || 'standard')) || g.situations[0];
  const others = g.situations.filter((s) => s !== lead);
  const own = preset ? lead : { ...lead, title: t('Own fight') };
  return `${card(own, false, g.metric)}
    ${others.length ? `<details class="section card rot-others"><summary>${esc(t('The other fights'))}
      <span class="small muted">${others.map((s) => `${esc(s.title)} ${num(s.value, 0)}`).join(' · ')}</span></summary>
      <div class="rot-grid">${others.map((s) => card(s, false, g.metric)).join('')}</div></details>` : ''}
    ${groupRotationsCard(g.groupRotations, g.unit, `rot-${g.metric}-groups`)}`;
}

const healGuide = (g) => `<div class="rot-grid">${g.situations.map((s) => card(s, true, g.metric)).join('')}</div>`;

async function showFights(body, token) {
  // A typical fight is one of the guide's situations, so all of them come from the same answer; only a fight
  // of the user's own has to be played for itself.
  const typical = presetOf() ? { ...state.fight, fight: 60, target: '', targets: '1' } : state.fight;
  const fight = fightOptions({ f: typical });
  const d = await cached(`rotations:${state.char}:${fight.key}`, () => api.bridge('rotations', { char: state.char, ...fight.params }));
  if (!isCurrentRender(token)) return;
  if (d.error) { body.innerHTML = errorBox(d.error); return; }
  body.innerHTML = `${d.engine.spellbookSource === 'assumed' ? spellbookNotice() : ''}
    ${d.guides.map((g, i) => `<div class="${i ? 'section ' : ''}rot-guide" id="r-${esc(g.metric)}">
      <h2 class="heading">${esc(g.title)} ${help(guideTerms(g))}</h2>
      ${g.consumables ? `<div class="notice small">${esc(g.consumables.text)}</div>` : ''}
      ${g.metric === 'hps' ? healGuide(g) : damageGuide(g)}</div>`).join('')}
    <p class="small muted">${esc([t('Level {level}', { level: d.level }), t('combat model {version}', { version: d.engine.version })].join(' · '))}</p>`;
}

async function showValues(body, token) {
  const char = state.char;
  const c = await cached(`character:${char}`, () => api.bridge('character', { char }));
  if (!isCurrentRender(token)) return;
  if (c.error) { body.innerHTML = errorBox(c.error); return; }
  const fight = fightOptions();
  const parts = [c.deals && ['damage', damageSection], c.heals && ['healing', healingSection]].filter(Boolean);
  if (c.metric === 'hps') parts.reverse();
  if (!parts.length) { body.innerHTML = `<div class="notice">${esc(t('The combat model has no spells of this class to rate.'))}</div>`; return; }
  const answers = await Promise.all(parts.map(([command]) => cached(`${command}:${char}:${fight.key}`, () => api.bridge(command, { char, ...fight.params }))));
  if (!isCurrentRender(token)) return;
  body.innerHTML = parts.map(([command, html], i) => `<div class="${i ? 'section' : ''}" id="r-${command}">${answers[i].error ? errorBox(answers[i].error) : html(answers[i])}</div>`).join('');
}

export async function renderRotations(token = nextRenderToken()) {
  if (!state.status) await loadStatus();
  if (!isCurrentRender(token)) return;
  if (!state.char) { content.innerHTML = emptyState(t('No character exported.'), 'connection', t('Open setup')); return; }
  await ensureConsumablePrefs();
  if (!isCurrentRender(token)) return;
  const tab = state.rotations.tab === 'values' ? 'values' : 'fights';
  setTabs([{ key: 'fights', label: t('Rotation') }, { key: 'values', label: t('Spell values') }], tab, (key) => {
    state.rotations.tab = key;
    saveView();
    renderRotations();
  });
  content.innerHTML = `${fightBar()}<div id="r-body">${loading(tab === 'values' ? t('Computing every spell …') : t('Playing the fights with every rotation you could cast …'))}</div>`;
  bindFightBar(() => renderRotations());
  await (tab === 'values' ? showValues : showFights)($('#r-body'), token);
}
