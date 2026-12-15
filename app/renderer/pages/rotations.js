// Page "Rotations": what the selected character casts in which situation, from the combat engine through
// scripts/rotations.py. A damage dealer gets the best rotation for several kinds of fights, a healer the
// cheapest spells for several levels of incoming damage.
import { $, DASH as dash, activeSpec, api, cached, consumablePrefsKey, content, currentCharacter, emptyState, ensureConsumablePrefs, errorBox, esc, help, hintAttr, isCurrentRender, loadStatus, loading, nextRenderToken, num, percent, selectOption, setActiveSpec, specSelectControl, state, terms } from '../core.js';
import { t } from '../i18n.js';
import { bindScenario, scenarioParts, scenarioStrip } from './scenario.js';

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
      <div class="rot-head"><h3>${esc(s.title)} ${mana}</h3><div class="big">${num(s.value, 1)} <span class="small muted">${esc(s.unit)}</span></div></div>
      <div class="small muted">${esc(s.about)}</div>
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

export async function renderRotations(token = nextRenderToken()) {
  if (!state.status) await loadStatus();
  if (!isCurrentRender(token)) return;
  if (!state.char) { content.innerHTML = emptyState(t('No character exported.'), 'connection', t('Open setup')); return; }
  const o = state.rotations;
  const isWarlock = currentCharacter()?.classFile === 'WARLOCK';
  const spec = activeSpec();
  const scenario = `<label><span class="label">${esc(t('Buffs & debuffs'))} ${help(esc(t('Applies standard party (Dungeon) or 40-man (Raid) buffs and target armor/school debuffs on top of your snapshot.')))}</span>
        <select id="r-raid">${selectOption('none', t('Solo / own buffs'), o.raidBuffs)}${selectOption('dungeon', t('Dungeon (5-man)'), o.raidBuffs)}${selectOption('raid', t('Raid (40-man)'), o.raidBuffs)}</select></label>
      <label>${esc(t('Movement'))}<select id="r-mov">${selectOption('0', '0%', o.movement || '0')}${selectOption('10', '10%', o.movement || '0')}${selectOption('20', '20%', o.movement || '0')}${selectOption('30', '30%', o.movement || '0')}</select></label>
      <label>${esc(t('Add phase'))}<select id="r-adds">${selectOption('0', t('None'), o.adds || '0')}${selectOption('2', t('+2 adds (30%)'), o.adds || '0')}${selectOption('4', t('+4 adds (30%)'), o.adds || '0')}</select></label>
      ${isWarlock ? `<label>${esc(t('Demon'))}<select id="r-pet">${selectOption('none', t('None'), o.pet || 'none')}${selectOption('imp', t('Imp'), o.pet || 'none')}${selectOption('succubus', t('Succubus'), o.pet || 'none')}${selectOption('felhunter', t('Felhunter'), o.pet || 'none')}${selectOption('sacrifice', t('Demonic Sacrifice (+15%)'), o.pet || 'none')}</select></label>` : ''}
      <label class="check"><input type="checkbox" id="r-wb" ${o.worldBuffs ? 'checked' : ''}> <span class="label">${esc(t('World buffs'))} ${help(esc(t('Adds Classic/Forever world buffs (Onyxia/Nefarian, Zandalar, Songflower, Dire Maul Tribute).')))}</span></label>
      <label class="check"><input type="checkbox" id="r-bl" ${o.bloodlust ? 'checked' : ''}> <span class="label">${esc(t('Bloodlust'))}</span></label>
      <label class="check"><input type="checkbox" id="r-pi" ${o.pi ? 'checked' : ''}> <span class="label">${esc(t('Power Infusion'))}</span></label>
      <label class="check"><input type="checkbox" id="r-healer" ${o.healer ? 'checked' : ''}> <span class="label">${esc(t('Group healer'))} ${help(esc(t('Assumes a healer keeps your health topped during AoE burns (Hellfire) and Life Tap.')))}</span></label>
      <label class="check"><input type="checkbox" id="r-cons" ${o.consumables ? 'checked' : ''}> <span class="label">${esc(t('with consumables'))} ${help(esc(t('Plays every fight with the best set of consumables for the normal fight active (the page “Consumables” shows it). What a potion gives per second is that of the normal fight in every fight.')))}</span></label>`;
  content.innerHTML = `<div class="controls">
      ${specSelectControl('r-spec')}
      <label><span class="label">${esc(t('Normal fight (s)'))} ${help(esc(t('Length of the fight called “Normal fight”: the same fight your gear is rated for on the upgrades page. The other fights have fixed lengths.')))}</span>
        <input type="number" id="r-fight" min="10" max="600" step="10" value="${o.fight}"></label>
      <label>${esc(t('Enemy level'))}<select id="r-target">${selectOption('', t('automatic'), o.target)}${[0, 1, 2, 3].map((n) => selectOption(String(n), `+${n}`, o.target)).join('')}</select></label>
      <span class="spacer"></span><div class="page-meta"><span id="r-meta"></span></div>
    </div>${scenarioStrip('r-scenario', o, scenarioParts(o, { pet: isWarlock }), scenario)}
<div id="r-body">${loading(t('Playing the fights with every rotation you could cast …'))}</div>`;
  bindScenario('r-scenario', o);
  $('#r-spec')?.addEventListener('change', (e) => { setActiveSpec(e.target.value); renderRotations(); });
  $('#r-fight').addEventListener('change', (e) => { o.fight = Math.min(600, Math.max(10, Number(e.target.value) || 60)); renderRotations(); });
  $('#r-target').addEventListener('change', (e) => { o.target = e.target.value; renderRotations(); });
  $('#r-raid').addEventListener('change', (e) => { o.raidBuffs = e.target.value; renderRotations(); });
  $('#r-mov').addEventListener('change', (e) => { o.movement = e.target.value; renderRotations(); });
  $('#r-adds').addEventListener('change', (e) => { o.adds = e.target.value; renderRotations(); });
  $('#r-pet')?.addEventListener('change', (e) => { o.pet = e.target.value; renderRotations(); });
  $('#r-wb').addEventListener('change', (e) => { o.worldBuffs = e.target.checked; renderRotations(); });
  $('#r-bl').addEventListener('change', (e) => { o.bloodlust = e.target.checked; renderRotations(); });
  $('#r-pi').addEventListener('change', (e) => { o.pi = e.target.checked; renderRotations(); });
  $('#r-healer').addEventListener('change', (e) => { o.healer = e.target.checked; renderRotations(); });
  $('#r-cons').addEventListener('change', (e) => { o.consumables = e.target.checked; renderRotations(); });
  const petOpt = isWarlock && o.pet && o.pet !== 'none' ? o.pet : '';
  const addCount = Number(o.adds) || 0;
  const extraBuffs = [o.bloodlust ? 'bloodlust' : '', o.pi ? 'pi' : ''].filter(Boolean).join(',');
  if (o.consumables) {
    await ensureConsumablePrefs();
    if (!isCurrentRender(token)) return;
  }
  const consKey = o.consumables ? consumablePrefsKey(state.consumablePrefs, state.char) : '';
  const d = await cached(`rotations:${state.char}:${spec}:${o.fight}:${o.target}:${o.raidBuffs}:${o.worldBuffs}:${o.movement}:${addCount}:${extraBuffs}:${petOpt}:${o.healer}:${o.consumables}:${consKey}`, () => api.bridge('rotations', {
    char: state.char, spec, fightSeconds: Number(o.fight) || 60, targetDelta: o.target === '' ? -1 : Number(o.target),
    raidBuffs: o.raidBuffs === 'none' ? '' : o.raidBuffs, worldBuffs: o.worldBuffs,
    movement: Number(o.movement) || 0, adds: addCount, addUptime: addCount > 0 ? 30 : 0,
    buffs: extraBuffs, pet: petOpt, healer: o.healer, consumables: o.consumables,
  }));
  if (!isCurrentRender(token)) return;
  const body = $('#r-body');
  if (!body) return;
  if (d.error) { body.innerHTML = errorBox(d.error); return; }
  $('#r-meta').textContent = [t('Level {level}', { level: d.level }), t('combat model {version}', { version: d.engine.version })].join(' · ');
  body.innerHTML = `${d.engine.spellbookSource === 'assumed' ? spellbookNotice() : ''}
    ${d.guides.map((g, i) => `<div class="section rot-guide" id="r-${esc(g.metric)}"${i ? '' : ' style="margin-top:0"'}>
      <h2 class="heading">${esc(g.title)} ${help(guideTerms(g))}</h2>
      ${g.consumables ? `<div class="notice small">${esc(g.consumables.text)}</div>` : ''}
      <div class="rot-summary">${g.situations.map((s) => `<button type="button" class="rot-pill" data-rot-jump="#rot-${esc(g.metric)}-${esc(s.key)}">
        <span>${esc(s.title)}</span><b>${num(s.value, 1)}</b></button>`).join('')}${g.groupRotations?.length ? `<button type="button" class="rot-pill" data-rot-jump="#rot-${esc(g.metric)}-groups">
        <span>${esc(t('Group size 1–9+'))}</span><b>${num(g.groupRotations[g.groupRotations.length - 1].value, 1)}</b></button>` : ''}</div>
      <div class="rot-grid">${g.situations.map((s) => card(s, g.metric === 'hps', g.metric)).join('')}</div>
      ${groupRotationsCard(g.groupRotations, g.unit, `rot-${g.metric}-groups`)}</div>`).join('')}`;
}

content.addEventListener('click', (e) => {
  const pill = e.target.closest('[data-rot-jump]');
  if (!pill || state.page !== 'rotations') return;
  const el = $(pill.dataset.rotJump);
  if (el) {
    el.scrollIntoView({ behavior: 'smooth', block: 'center' });
    el.classList.remove('card-flash');
    void el.offsetWidth;
    el.classList.add('card-flash');
  }
});
