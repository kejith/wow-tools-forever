// Shared helpers, fight controls, excluded-items panel and combat model details for the Upgrades page.
import { $, activeSpec, consumablePrefsKey, currentCharacter, esc, help, hintAttr, itemIcon, money, num, percent, quality, selectOption, setActiveSpec, specSelectControl, state, terms, th } from '../../core.js';
import { mark, t } from '../../i18n.js';
import { bindScenario, scenarioParts, scenarioStrip } from '../scenario.js';

export const slotTerms = (engine, unit) => terms([
  [t('Gain'), engine ? t('Change of your {unit} in the simulated fight when you swap the item in.', { unit })
    : t('Change of the gear value when you swap the item in, in points of the scale.')],
  [t('vs. item'), engine ? t('The gain relative to the {unit} the replaced item contributes.', { unit })
    : t('The gain relative to the points of the item it replaces.')],
  [t('Price'), t('Lowest buyout at the last scan, not a live offer. Gear you already have costs nothing: the row says where it is (your bags, your bank, or unbound on another character).')],
  [engine ? t('{unit}/gold', { unit }) : t('Points/gold'), t('Gain per gold spent.')],
], t('Auctionator cannot tell items with random stats (“of Shadow Wrath”) apart, so they are missing here.'));

export const bisTerms = (engine, unit) => terms([
  [t('#'), t('Rank of this item for the slot among the active source categories.')],
  [t('Gain'), engine ? t('Change of your {unit} when you swap this item in against what you wear now. Negative values mean your currently equipped item is already stronger.', { unit })
    : t('Change of your gear value against what you wear now. Negative values mean your currently equipped item is already stronger.')],
  [t('vs. item'), engine ? t('The gain relative to the {unit} the replaced item contributes.', { unit })
    : t('The gain relative to the points of the item it replaces.')],
  [t('Source'), t('Where the item drops, is rewarded, or is crafted. Quests you already completed are marked when you do not own the item.')],
], t('Items with random suffixes (“of Shadow Wrath”) are not listed. Items with strong unmodeled On-Use or Proc effects appear under “Special effects” below the slot table.'));

export const BIS_SOURCE_DEFS = [
  { key: 'quest', label: mark('Quests'), primary: true },
  { key: 'dungeon', label: mark('Dungeons'), primary: true },
  { key: 'raid', label: mark('Raids'), primary: true },
  { key: 'crafted', label: mark('Professions'), primary: true },
  { key: 'vendor', label: mark('Vendor'), primary: false },
  { key: 'reputation', label: mark('Reputation'), primary: false },
  { key: 'pvp', label: mark('PvP'), primary: false },
  { key: 'world', label: mark('World drops'), primary: false },
];

export const pctOf = (c) => (c.gainPct === null || c.gainPct === undefined ? esc(t('new')) : `${c.gainPct < 0 ? '−' : '+'}${percent(Math.abs(c.gainPct))}`);
export const priceCell = (c) => (c.price ? money(c.price) : `<span class="badge ok">${esc(c.where || t('owned'))}</span>`);
export const perGoldCell = (c) => (c.price ? num(c.perGold, 1) : '–');

export const emptyFilters = () => ({ excludedItemIds: [], excludedItems: [], excludedCategories: [] });
export const filterKeyOf = (f) => `${(f?.excludedCategories || []).join(',')}|${(f?.excludedItemIds || []).join(',')}`;
export const excludeBtn = (c) => `<button type="button" class="exclude-btn" data-exclude-item="${c.id}" aria-label="${esc(t('Exclude item'))}"${hintAttr(t('Exclude “{name}” from upgrade suggestions', { name: c.name }))}>×</button>`;

export function renderExcludedPanel(filters) {
  const items = filters?.excludedItems || [];
  if (!items.length) return '';
  return `<details class="card section excluded-panel"${state.excludedPanelOpen ? ' open' : ''}>
    <summary class="excluded-summary">
      <span class="excluded-title">${esc(t('Excluded ({n})', { n: items.length }))}</span>
      <button type="button" class="ghost excluded-reset" data-reset-excluded>${esc(t('Include all'))}</button>
    </summary>
    <div class="excluded-list">
      ${items.map((it) => `<div class="excluded-row">
        <span class="item">${itemIcon(it.id, it.quality, 'sm')}<span class="${quality(it.quality)}">${esc(it.name)}</span></span>
        <span class="small muted">#${esc(it.id)}</span>
        <span class="spacer"></span>
        <button type="button" class="ghost excluded-include" data-include-item="${it.id}">${esc(t('Include'))}</button>
      </div>`).join('')}
    </div>
  </details>`;
}

export function bindExcludedToggle(root) {
  root?.querySelector('.excluded-panel')?.addEventListener('toggle', (e) => {
    state.excludedPanelOpen = e.currentTarget.open;
  });
}

export function setBadges(c) {
  return (c.setChanges || []).map((sc) => {
    const label = sc.kind === 'gain' ? t('+{set} ({n})', { set: sc.set, n: sc.threshold }) : t('−{set} ({n})', { set: sc.set, n: sc.threshold });
    const tip = sc.bonus ? (sc.kind === 'gain' ? t('Activates set bonus: {bonus}', { bonus: sc.bonus }) : t('Breaks set bonus: {bonus}', { bonus: sc.bonus })) : '';
    return `<span class="badge ${sc.kind === 'gain' ? 'ok' : 'warn'}"${tip ? hintAttr(tip) : ''}>${esc(label)}</span>`;
  }).join(' ');
}

export function enchBadge(c) {
  return c.replacesEnchants?.length
    ? `<span class="badge warn"${hintAttr(t('Replaces enchanted item ({enchants}). Comparison is base stats vs. base stats — remember to enchant the new item.', { enchants: c.replacesEnchants.map((e) => e.name).join(', ') }))}>${esc(t('re-enchant'))}</span>`
    : '';
}

export function renderModelDetails(d, eng) {
  const scale = `<details class="scale"><summary>${eng
    ? `${esc(d.weights)} — ${esc(t('show which spell contributes what'))}`
    : esc(t('Scale “{name}”: 1 point = 1 shadow spell power. Show the weights and why.', { name: d.profileLabel }))}</summary>
      <table><tbody>${d.scale.map((r) => `<tr><td>${esc(r.label)}</td><td class="num">${num(r.weight)}</td>
        <td class="small muted">${esc(r.note)}</td></tr>`).join('')}</tbody></table></details>`;
  const healRanks = eng?.healOptions?.length ? `<details class="scale"><summary>${esc(t('Heal ranks: what each rank sustains — the model heals with the top row'))}</summary>
      <table><thead><tr>${th([t('Spell')],
    [t('HPS in the fight'), 'num', esc(t('What the whole rotation sustains over the fight when this rank fills it — the number the rank choice uses. Mana, Renew and the fight length are all in here.'))],
    [t('Healing/mana'), 'num', esc(t('Healing one point of mana buys. Downranking trades cast speed for this efficiency.'))],
    [t('Healing/cast'), 'num'], [t('Mana'), 'num'], [t('Cast (s)'), 'num'])}</tr></thead><tbody>
      ${eng.healOptions.map((o) => `<tr><td>${esc(o.spell)}${o.chosen ? ` <span class="badge new">${esc(t('the model heals with this'))}</span>` : ''}${o.bonusLossPct ? ` <span class="badge warn"${hintAttr(t('You have outgrown this rank: the game gives it only part of your healing bonus. The numbers in this row already have that loss.'))}>${esc(t('{pct}% less bonus', { pct: num(o.bonusLossPct) }))}</span>` : ''}</td>
        <td class="num"><b>${num(o.hpsSustained, 1)}</b></td><td class="num">${num(o.healPerMana, 2)}</td>
        <td class="num">${num(o.healPerCast)}</td><td class="num">${num(o.manaPerCast)}</td><td class="num">${num(o.castSec, 1)}</td></tr>`).join('')}</tbody></table></details>` : '';
  const cov = eng?.coverage;
  const covBadge = { used: 'ok', sheet: 'ok', unmodeled: 'warn' };
  const covRows = (rows) => {
    const quiet = rows.filter((e) => e.status === 'none');
    return `<table><tbody>${rows.filter((e) => e.status !== 'none').map((e) => `<tr>
        <td><span class="badge ${covBadge[e.status] || ''}">${esc(e.statusLabel)}</span></td><td>${esc(e.label)}</td>
        <td class="small muted">${esc(e.text)}${e.unverified ? ` <span class="badge warn"${hintAttr(e.note)}>${esc(t('assumption'))}</span>` : ''}</td></tr>`).join('')}
      ${quiet.length ? `<tr><td><span class="badge">${esc(quiet[0].statusLabel)}</span></td>
        <td colspan="2" class="small muted">${esc(quiet.map((e) => e.label).join(', '))}</td></tr>` : ''}</tbody></table>`;
  };
  const check = eng?.tooltipCheck;
  const tipCheck = check ? `<h3>${esc(t('Checked against the game'))} ${help(esc(t('The spell texts in your spellbook hold the numbers of your character: spell power, talents and the loss of an outgrown rank are in them. For every rank of the spells above, the model computes the same numbers; here is how many agree. With WoW Tools Forever 1.12 or newer the mana cost and the cast time of every rank are compared as well. A rank that differs means the model misses something for it.')))}</h3>
      <p class="small ${check.off.length ? '' : 'muted'}">${esc(check.text)}</p>
      ${check.off.length ? `<table><tbody>${check.off.map((o) => `<tr><td><span class="badge warn">${esc(t('differs'))}</span></td>
        <td>${esc(o.label)}</td><td class="small muted">${esc(o.model)}</td><td class="small">${esc(o.text)}</td></tr>`).join('')}</tbody></table>` : ''}` : '';
  const covCount = (status) => (cov ? [...cov.spells, ...cov.talents, ...(cov.setBonuses || [])].filter((e) => e.status === status).length : 0);
  const coverage = cov ? `<details class="scale coverage"><summary>${esc(t('What the model does with your spells and talents: {used} used, {open} not modeled, {n} rotations compared',
    { used: covCount('used'), open: covCount('unmodeled'), n: cov.candidates }))}</summary>
      ${cov.exactTalents ? '' : `<div class="notice" style="margin-top:8px">${esc(t('The talent tables of the game could not be loaded: talent values are estimates.'))}</div>`}
      <h3>${esc(t('Spells'))}</h3>${covRows(cov.spells)}<h3>${esc(t('Talents'))}</h3>${covRows(cov.talents)}${cov.setBonuses?.length ? `<h3>${esc(t('Set bonuses'))}</h3>${covRows(cov.setBonuses)}` : ''}${tipCheck}</details>` : '';
  const mc = eng?.mc;
  const mcHist = (m) => {
    const bs = m?.buckets;
    if (!bs?.length) return '';
    const w = 320, h = 58, pad = 4;
    const maxC = Math.max(1, ...bs.map((b) => b.count || 0));
    const lo = bs[0].from, hi = bs[bs.length - 1].to;
    const span = Math.max(1e-6, hi - lo);
    const bw = (w - pad * 2) / bs.length;
    const bars = bs.map((b, i) => {
      const bh = Math.max(1, ((b.count || 0) / maxC) * (h - 14));
      const x = pad + i * bw + 1;
      const y = h - 12 - bh;
      const mid = (b.from + b.to) / 2;
      const inBand = mid >= m.p10 && mid <= m.p90;
      return `<rect x="${x.toFixed(1)}" y="${y.toFixed(1)}" width="${Math.max(2, bw - 2).toFixed(1)}" height="${bh.toFixed(1)}" rx="1.5" fill="${inBand ? 'var(--accent, #c79c6e)' : 'var(--border, #555)'}" opacity="${inBand ? '0.85' : '0.45'}"><title>${num(b.from, 1)}–${num(b.to, 1)}: ${b.count}</title></rect>`;
    }).join('');
    const mx = pad + ((m.mean - lo) / span) * (w - pad * 2);
    return `<div style="margin-top:6px"><svg viewBox="0 0 ${w} ${h}" width="${w}" height="${h}" style="max-width:100%;display:block" aria-label="${esc(t('Monte-Carlo distribution'))}">
      ${bars}
      <line x1="${mx.toFixed(1)}" y1="2" x2="${mx.toFixed(1)}" y2="${h - 12}" stroke="var(--good, #4caf50)" stroke-width="1.5" stroke-dasharray="3,2"/>
      <text x="${pad}" y="${h - 1}" font-size="9" fill="var(--muted, #999)">${num(lo, 0)}</text>
      <text x="${mx.toFixed(1)}" y="${h - 1}" text-anchor="middle" font-size="9" fill="var(--good, #4caf50)">${num(m.mean, 1)}</text>
      <text x="${w - pad}" y="${h - 1}" text-anchor="end" font-size="9" fill="var(--muted, #999)">${num(hi, 0)}</text>
    </svg></div>`;
  };
  const mcBox = mc ? `<div class="notice small" style="margin-top:8px"><b>${esc(t('Monte-Carlo ({n} fights)', { n: mc.iterations }))}</b>: ${esc(t('Mean {mean} · Spread ±{sd} · P10–P90: {p10} – {p90}', {
    mean: num(mc.mean, 1), sd: num(mc.stdDev, 1), p10: num(mc.p10, 1), p90: num(mc.p90, 1),
  }))}${mcHist(mc)}</div>` : '';
  const tk = eng?.tank;
  const tankBox = tk ? `<div class="notice small" style="margin-top:8px"><b>${esc(t('Tank metrics'))}</b>: ${esc(t('EHP {ehp} · Armor DR {dr}% · Avoidance {av}% · Block {blk}% · Critable {crit}% · Crush {crush}% · Incoming {dtps} DTPS · {tps} TPS', {
    ehp: num(tk.ehp, 0), dr: num(tk.armorMitigationPct, 1), av: num(tk.avoidancePct, 1), blk: num(tk.blockPct, 1),
    crit: num(tk.critablePct, 2), crush: num(tk.crushChancePct, 1), dtps: num(tk.incomingDtps, 1), tps: num(tk.tps, 1),
  }))}</div>` : '';
  const assumptions = [eng?.downrank?.text, eng?.consumables?.text, eng?.buffs?.text].filter(Boolean);
  const assumptionsLine = assumptions.length
    ? `<div class="small muted" style="margin-top:8px">${esc(t('Model assumptions'))} ${help(assumptions.map((text) => `<p>${esc(text)}</p>`).join(''))}</div>` : '';
  return `${scale}${mcBox}${tankBox}${assumptionsLine}${healRanks}${coverage}`;
}

// The controls of a fight, in two parts: `main` (specialisation, fight length, enemy level; with the weight
// scale the specialisation and the scale) stays on the bar, `strip` is the collapsed scenario strip with
// everything else. `extra` is the page's own controls for the strip, `lead` the texts its summary starts with.
// The rating select of the upgrade tabs and the text it adds to the scenario line.
export const ratingControl = (prefix, o) => `<label><span class="label">${esc(t('Rating'))} ${help(esc(t('The combat model simulates your rotation over the fight; when it cannot run, the weight scale answers instead. Monte-Carlo plays the rotation with real rolls: slower, adds the spread and replays the biggest gains. The weight scale rates stats with fixed weights.')))}</span>
        <select id="${prefix}-engine">${selectOption('auto', t('Combat model'), o.engine)}${selectOption('mc', t('Combat model (Monte-Carlo)'), o.engine)}${selectOption('off', t('Weight scale'), o.engine)}</select></label>`;
export const ratingLead = (o) => (o.engine === 'mc' ? [t('Combat model (Monte-Carlo)')] : o.engine === 'off' ? [t('Weight scale')] : []);

export function buildFightControls(o, prefix, { extra = '', lead = [] } = {}) {
  const specCtrl = specSelectControl(`${prefix}-spec`);
  if (o.engine === 'off') {
    return {
      main: `${specCtrl}<label>${esc(t('Scale'))}<select id="${prefix}-profile">${selectOption('', t('automatic'), o.profile)}${selectOption('leveling', t('Leveling'), o.profile)}${selectOption('dungeon', t('Dungeon/raid'), o.profile)}</select></label>`,
      strip: scenarioStrip(`${prefix}-scenario`, o, lead.length ? lead : [t('Weight scale')], extra),
    };
  }
  const main = `${specCtrl}<label><span class="label">${esc(t('Fight length (s)'))} ${help(esc(t('The combat model computes DPS over a fight of this length. A longer fight makes mana, regeneration and Life Tap matter more.')))}</span>
        <input type="number" id="${prefix}-fight" min="10" max="600" step="10" value="${o.fight}"></label>
      <label>${esc(t('Enemy level'))}<select id="${prefix}-target">${selectOption('', t('automatic (+2/+3)'), o.target)}${[0, 1, 2, 3].map((n) => selectOption(String(n), `+${n}`, o.target)).join('')}</select></label>`;
  const scenario = `${extra}<label>${esc(t('Targets'))}<select id="${prefix}-targets">${[1, 3, 5, 8].map((n) => selectOption(String(n), String(n), String(o.targets || '1'))).join('')}</select></label>
      <label>${esc(t('Buffs & debuffs'))}<select id="${prefix}-raid">${selectOption('none', t('Solo / own buffs'), o.raidBuffs || 'none')}${selectOption('dungeon', t('Dungeon (5-man)'), o.raidBuffs || 'none')}${selectOption('raid', t('Raid (40-man)'), o.raidBuffs || 'none')}</select></label>
      <label>${esc(t('Movement'))}<select id="${prefix}-mov">${selectOption('0', '0%', o.movement || '0')}${selectOption('10', '10%', o.movement || '0')}${selectOption('20', '20%', o.movement || '0')}${selectOption('30', '30%', o.movement || '0')}</select></label>
      <label>${esc(t('Add phase'))}<select id="${prefix}-adds">${selectOption('0', t('None'), o.adds || '0')}${selectOption('2', t('+2 adds (30%)'), o.adds || '0')}${selectOption('4', t('+4 adds (30%)'), o.adds || '0')}</select></label>
      ${(o.metric === 'ehp' || o.metric === 'tps') ? `<label>${esc(t('Boss profile'))}<select id="${prefix}-boss">${selectOption('standard', t('Standard'), o.bossProfile || 'standard')}${selectOption('heavy', t('Heavy hits'), o.bossProfile || 'standard')}${selectOption('fast', t('Fast swings'), o.bossProfile || 'standard')}${selectOption('magic', t('Magic / hybrid'), o.bossProfile || 'standard')}</select></label>` : ''}
      ${currentCharacter()?.classFile === 'WARLOCK' ? `<label>${esc(t('Demon'))}<select id="${prefix}-pet">${selectOption('none', t('None'), o.pet || 'none')}${selectOption('imp', t('Imp'), o.pet || 'none')}${selectOption('succubus', t('Succubus'), o.pet || 'none')}${selectOption('felhunter', t('Felhunter'), o.pet || 'none')}${selectOption('sacrifice', t('Demonic Sacrifice (+15%)'), o.pet || 'none')}</select></label>` : ''}
      <label class="check"><input type="checkbox" id="${prefix}-wb" ${o.worldBuffs ? 'checked' : ''}> <span class="label">${esc(t('World buffs'))}</span></label>
      <label class="check"><input type="checkbox" id="${prefix}-bl" ${o.bloodlust ? 'checked' : ''}> <span class="label">${esc(t('Bloodlust'))}</span></label>
      <label class="check"><input type="checkbox" id="${prefix}-pi" ${o.pi ? 'checked' : ''}> <span class="label">${esc(t('Power Infusion'))}</span></label>
      <label id="${prefix}-metric" style="display:none"></label>
      <label id="${prefix}-kills" style="display:none"></label>
      <label class="check"><input type="checkbox" id="${prefix}-cons" ${o.consumables ? 'checked' : ''}> <span class="label">${esc(t('with consumables'))} ${help(esc(t('Rates the gear with the best set of consumables active (the page “Consumables” shows it). A flask’s spell power makes hit and crit worth more, a potion’s mana makes intellect worth less.')))}</span></label>`;
  return { main, strip: scenarioStrip(`${prefix}-scenario`, o, scenarioParts(o, { pet: currentCharacter()?.classFile === 'WARLOCK', lead }), scenario) };
}

export function bindFightControls(o, prefix, onChange) {
  const bind = (id, field, parse) => { const el = $(id); if (el) el.addEventListener('change', (e) => { o[field] = parse(e.target.value); onChange(); }); };
  bindScenario(`${prefix}-scenario`, o);
  $(`#${prefix}-spec`)?.addEventListener('change', (e) => { setActiveSpec(e.target.value); onChange(); });
  bind(`#${prefix}-engine`, 'engine', (v) => v);
  bind(`#${prefix}-profile`, 'profile', (v) => v);
  bind(`#${prefix}-fight`, 'fight', (v) => Math.min(600, Math.max(10, Number(v) || 60)));
  bind(`#${prefix}-target`, 'target', (v) => v);
  bind(`#${prefix}-targets`, 'targets', (v) => v);
  bind(`#${prefix}-raid`, 'raidBuffs', (v) => v);
  bind(`#${prefix}-mov`, 'movement', (v) => v);
  bind(`#${prefix}-adds`, 'adds', (v) => v);
  bind(`#${prefix}-boss`, 'bossProfile', (v) => v);
  bind(`#${prefix}-pet`, 'pet', (v) => v);
  $(`#${prefix}-wb`)?.addEventListener('change', (e) => { o.worldBuffs = e.target.checked; onChange(); });
  $(`#${prefix}-bl`)?.addEventListener('change', (e) => { o.bloodlust = e.target.checked; onChange(); });
  $(`#${prefix}-pi`)?.addEventListener('change', (e) => { o.pi = e.target.checked; onChange(); });
  $(`#${prefix}-cons`)?.addEventListener('change', (e) => { o.consumables = e.target.checked; onChange(); });
  return bind;
}

export function buildFightParams(o) {
  const withConsumables = o.consumables && o.engine !== 'off';
  const tgtCount = Number(o.targets) || 1;
  const raidPreset = o.raidBuffs === 'none' ? '' : (o.raidBuffs || '');
  const movPct = Number(o.movement) || 0;
  const addCount = Number(o.adds) || 0;
  const bossProf = o.bossProfile && o.bossProfile !== 'standard' ? o.bossProfile : '';
  const extraBuffs = [o.bloodlust ? 'bloodlust' : '', o.pi ? 'pi' : ''].filter(Boolean).join(',');
  const isWarlock = currentCharacter()?.classFile === 'WARLOCK';
  const petOpt = isWarlock && o.pet && o.pet !== 'none' ? o.pet : '';
  const spec = activeSpec();
  const consKey = withConsumables ? consumablePrefsKey(state.consumablePrefs, state.char) : '';
  return {
    cachePart: `${spec}:${o.profile}:${o.engine}:${o.fight}:${o.target}:${tgtCount}:${raidPreset}:${o.worldBuffs}:${movPct}:${addCount}:${bossProf}:${extraBuffs}:${petOpt}:${o.metric}:${o.kills}:${withConsumables}:${consKey}`,
    params: {
      spec,
      profile: o.profile,
      engine: o.engine === 'mc' ? 'auto' : o.engine,
      method: o.engine === 'mc' ? 'montecarlo' : '',
      fightSeconds: Number(o.fight) || 60,
      targetDelta: o.target === '' ? -1 : Number(o.target),
      targets: tgtCount > 1 ? tgtCount : 0,
      raidBuffs: raidPreset,
      worldBuffs: !!o.worldBuffs,
      movement: movPct,
      adds: addCount,
      addUptime: addCount > 0 ? 30 : 0,
      bossProfile: bossProf,
      buffs: extraBuffs,
      pet: petOpt,
      metric: o.metric,
      killsPerMinute: o.kills === '' ? -1 : Number(o.kills),
      consumables: withConsumables,
    },
  };
}

export function populateDynamicEngineControls(eng, o, prefix, rerenderFn) {
  const bind = (id, field, parse) => { const el = $(id); if (el) el.addEventListener('change', (e) => { o[field] = parse(e.target.value); rerenderFn(); }); };
  if (eng?.metrics?.length > 1) {
    const slot = $(`#${prefix}-metric`);
    if (slot) {
      const names = { dps: t('DPS (damage)'), hps: t('HPS (healing)'), ttoom: t('Mana lasts (s)'), ehp: t('EHP (tank survival)'), tps: t('TPS (tank threat)') };
      slot.innerHTML = `${esc(t('Metric'))}<select id="${prefix}-metric-sel">${selectOption('', t('automatic'), o.metric)}${eng.metrics.map((m) => selectOption(m, names[m] || m, o.metric)).join('')}</select>`;
      slot.style.display = '';
      bind(`#${prefix}-metric-sel`, 'metric', (v) => v);
    }
  }
  if (eng?.killBuff) {
    const slot = $(`#${prefix}-kills`);
    if (slot) {
      slot.innerHTML = `<span class="label">${esc(t('Kills per minute'))} ${help(esc(t('Your killing blows per minute, for talents that work after a kill (Spirit Tap). Automatic: one per fight for a damage rotation against normal enemies, none for a healer or against a boss.')))}</span>
        <select id="${prefix}-kills-sel">${selectOption('', t('automatic'), o.kills)}${[0, 1, 2, 3, 4, 6].map((n) => selectOption(String(n), String(n), o.kills)).join('')}</select>`;
      slot.style.display = '';
      bind(`#${prefix}-kills-sel`, 'kills', (v) => v);
    }
  }
}
