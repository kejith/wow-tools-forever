// The fight every combat page is rated for: one shared choice (state.fight) with a bar above the results of
// Upgrades, Rotations and Consumables. A chip picks a typical fight, "Adjust" opens the rest: length, enemy
// level, buffs, demon, movement … Home and the Prep tab have no bar and use the same fight.
import { $, activeSpec, consumablePrefsKey, currentCharacter, esc, help, num, saveView, selectOption, setActiveSpec, specLabel, specSelectControl, state } from '../core.js';
import { mark, t } from '../i18n.js';

// The typical fights. `key` is also the key of the situation the rotation guide plays for it.
export const PRESETS = [
  { key: 'quick', label: mark('Quick kill'), fight: 15, target: '', targets: '1' },
  { key: 'standard', label: mark('Normal fight'), fight: 60, target: '', targets: '1' },
  { key: 'boss', label: mark('Boss'), fight: 180, target: '3', targets: '1' },
  { key: 'endurance', label: mark('Long fight'), fight: 600, target: '', targets: '1' },
  { key: 'pack', label: mark('Several enemies'), fight: 30, target: '', targets: '3' },
];

const BUFFS = { none: mark('Solo / own buffs'), dungeon: mark('Dungeon (5-man)'), raid: mark('Raid (40-man)') };
const ADDS = { 2: mark('+2 adds (30%)'), 4: mark('+4 adds (30%)') };
const PETS = { imp: mark('Imp'), succubus: mark('Succubus'), felhunter: mark('Felhunter'), sacrifice: mark('Demonic Sacrifice (+15%)') };
const BOSSES = { standard: mark('Standard'), heavy: mark('Heavy hits'), fast: mark('Fast swings'), magic: mark('Magic / hybrid') };

const hasDemon = () => currentCharacter()?.classFile === 'WARLOCK';

// The typical fight the current choice is, or '' for one of the user's own.
export function presetOf(f = state.fight) {
  const p = PRESETS.find((x) => x.fight === Number(f.fight) && x.target === String(f.target) && x.targets === String(f.targets || '1'));
  return p && !(Number(f.adds) > 0) ? p.key : '';
}

// True while nothing was changed: then the lists the app computes for the game hold for the same fight.
export function isDefaultFight(f = state.fight) {
  return presetOf(f) === 'standard' && f.raidBuffs === 'none' && !f.worldBuffs && !(Number(f.movement) > 0) && f.pet === 'none'
    && !f.bloodlust && !f.pi && !f.healer && !f.consumables && !activeSpec();
}

// The fight in words: "Boss, 180 s, enemy +3, Raid (40-man)". `basic` leaves out what the page does not rate.
export function fightText(f = state.fight, basic = false) {
  const preset = PRESETS.find((p) => p.key === presetOf(f));
  const parts = [preset ? t(preset.label) : t('Own fight'), t('{n} s', { n: num(f.fight) })];
  if (f.target !== '') parts.push(t('enemy level +{n}', { n: f.target }));
  if (basic) return parts.join(', ');
  if (Number(f.targets) > 1) parts.push(t('{n} enemies', { n: f.targets }));
  if (f.raidBuffs !== 'none' && BUFFS[f.raidBuffs]) parts.push(t(BUFFS[f.raidBuffs]));
  if (Number(f.movement) > 0) parts.push(`${t('Movement')} ${f.movement}%`);
  if (ADDS[f.adds]) parts.push(t(ADDS[f.adds]));
  if (hasDemon() && PETS[f.pet]) parts.push(t(PETS[f.pet]));
  if (f.worldBuffs) parts.push(t('World buffs'));
  if (f.bloodlust) parts.push(t('Bloodlust'));
  if (f.pi) parts.push(t('Power Infusion'));
  if (f.healer) parts.push(t('Group healer'));
  if (f.consumables) parts.push(t('with consumables'));
  return parts.join(', ');
}

const select = (id, options, current) => `<select id="${id}">${options.map(([value, label]) => selectOption(value, label, current)).join('')}</select>`;
const check = (id, on, label, info = '') => `<label class="check"><input type="checkbox" id="${id}" ${on ? 'checked' : ''}> <span class="label">${esc(label)}${info ? ` ${help(esc(info))}` : ''}</span></label>`;

// The bar: chips, what else was chosen, and the panel with everything. `extra` is HTML of the page's own
// controls at the end of the panel; `basic` is for pages whose rating knows only the length and the enemy level;
// `tank` adds the boss profile (survival and threat metrics).
export function fightBar({ extra = '', basic = false, tank = false } = {}) {
  const f = state.fight;
  const on = presetOf(f);
  const chips = PRESETS.map((p) => `<button type="button" class="pill-btn${p.key === on ? ' active' : ''}" data-fight-preset="${p.key}">${esc(t(p.label))}</button>`).join('');
  const own = on ? '' : `<span class="pill-btn active own">${esc(t('Own fight'))}</span>`;
  const length = `<label><span class="label">${esc(t('Fight length (s)'))} ${help(esc(t('A longer fight makes mana, regeneration and Life Tap matter more, a short one everything that hits at once.')))}</span>
      <input type="number" id="f-fight" min="10" max="600" step="10" value="${esc(f.fight)}"></label>
    <label>${esc(t('Enemy level'))}${select('f-target', [['', t('automatic (+2/+3)')], ...[0, 1, 2, 3].map((n) => [String(n), `+${n}`])], f.target)}</label>`;
  const rest = basic ? '' : `<label>${esc(t('Targets'))}${select('f-targets', ['1', '3', '5', '8'].map((n) => [n, n]), String(f.targets || '1'))}</label>
    <label><span class="label">${esc(t('Buffs & debuffs'))} ${help(esc(t('Applies standard party (Dungeon) or 40-man (Raid) buffs and target armor/school debuffs on top of your snapshot.')))}</span>
      ${select('f-raid', Object.entries(BUFFS).map(([k, v]) => [k, t(v)]), f.raidBuffs)}</label>
    <label>${esc(t('Movement'))}${select('f-mov', ['0', '10', '20', '30'].map((n) => [n, `${n}%`]), f.movement)}</label>
    <label>${esc(t('Add phase'))}${select('f-adds', [['0', t('None')], ...Object.entries(ADDS).map(([k, v]) => [k, t(v)])], f.adds)}</label>
    ${tank ? `<label>${esc(t('Boss profile'))}${select('f-boss', Object.entries(BOSSES).map(([k, v]) => [k, t(v)]), f.bossProfile)}</label>` : ''}
    ${hasDemon() ? `<label>${esc(t('Demon'))}${select('f-pet', [['none', t('None')], ...Object.entries(PETS).map(([k, v]) => [k, t(v)])], f.pet)}</label>` : ''}
    ${check('f-wb', f.worldBuffs, t('World buffs'), t('Adds Classic/Forever world buffs (Onyxia/Nefarian, Zandalar, Songflower, Dire Maul Tribute).'))}
    ${check('f-bl', f.bloodlust, t('Bloodlust'))}
    ${check('f-pi', f.pi, t('Power Infusion'))}
    ${check('f-healer', f.healer, t('Group healer'), t('Assumes a healer keeps your health topped during AoE burns (Hellfire) and Life Tap.'))}
    ${check('f-cons', f.consumables, t('with consumables'), t('Counts the best set of consumables as active (the page “Consumables” shows it). A flask’s spell power makes hit and crit worth more, a potion’s mana makes intellect worth less.'))}`;
  const spec = activeSpec() ? `${specLabel(currentCharacter()?.classFile, activeSpec())}, ` : '';
  return `<div class="fight-bar">
      <div class="fight-chips">${chips}${own}
        <span class="fight-now">${esc(spec + fightText(f, basic))} ${help(esc(basic
    ? t('Home, Upgrades, Rotations and Consumables are all rated for this fight. Consumables are rated for its length and the enemy level only.')
    : t('Home, Upgrades, Rotations and Consumables are all rated for this fight.')))}</span>
        <button type="button" class="ghost fight-more" id="f-more" aria-expanded="${f.open ? 'true' : 'false'}">${esc(f.open ? t('Less') : t('Adjust'))}</button></div>
      <div class="controls fight-panel"${f.open ? '' : ' hidden'}>${specSelectControl('f-spec')}${length}${rest}${extra}</div></div>`;
}

// Wires the bar; onChange draws the page again.
export function bindFightBar(onChange) {
  const f = state.fight;
  const changed = () => { saveView(); onChange(); };
  const on = (id, field, parse = (v) => v) => $(id)?.addEventListener('change', (e) => { f[field] = parse(e.target.value); changed(); });
  const flag = (id, field) => $(id)?.addEventListener('change', (e) => { f[field] = e.target.checked; changed(); });
  for (const chip of document.querySelectorAll('[data-fight-preset]')) {
    chip.addEventListener('click', () => {
      const p = PRESETS.find((x) => x.key === chip.dataset.fightPreset);
      Object.assign(f, { fight: p.fight, target: p.target, targets: p.targets, adds: '0' });
      changed();
    });
  }
  $('#f-more')?.addEventListener('click', (e) => {
    f.open = !f.open;
    e.currentTarget.textContent = f.open ? t('Less') : t('Adjust');
    e.currentTarget.setAttribute('aria-expanded', String(f.open));
    const panel = $('.fight-panel');
    if (panel) panel.hidden = !f.open;
    saveView();
  });
  $('#f-spec')?.addEventListener('change', (e) => { setActiveSpec(e.target.value); changed(); });
  on('#f-fight', 'fight', (v) => Math.min(600, Math.max(10, Number(v) || 60)));
  on('#f-target', 'target');
  on('#f-targets', 'targets');
  on('#f-raid', 'raidBuffs');
  on('#f-mov', 'movement');
  on('#f-adds', 'adds');
  on('#f-boss', 'bossProfile');
  on('#f-pet', 'pet');
  flag('#f-wb', 'worldBuffs');
  flag('#f-bl', 'bloodlust');
  flag('#f-pi', 'pi');
  flag('#f-healer', 'healer');
  flag('#f-cons', 'consumables');
}

// The fight as options of a bridge command, and the part of a cache key that stands for it. `basic` holds only
// what consumables, enchants and the prep check know: the length and the enemy level.
export function fightOptions({ basic = false, char = state.char, f = state.fight } = {}) {
  const spec = activeSpec(char);
  const base = { spec, fightSeconds: Number(f.fight) || 60, targetDelta: f.target === '' ? -1 : Number(f.target) };
  if (basic) return { key: `${spec}:${f.fight}:${f.target}`, params: base };
  const adds = Number(f.adds) || 0;
  const targets = Number(f.targets) || 1;
  const params = {
    ...base,
    targets: targets > 1 ? targets : 0,
    raidBuffs: f.raidBuffs === 'none' ? '' : f.raidBuffs,
    worldBuffs: !!f.worldBuffs,
    movement: Number(f.movement) || 0,
    adds,
    addUptime: adds > 0 ? 30 : 0,
    bossProfile: f.bossProfile === 'standard' ? '' : f.bossProfile,
    buffs: [f.bloodlust ? 'bloodlust' : '', f.pi ? 'pi' : ''].filter(Boolean).join(','),
    pet: hasDemon() && f.pet !== 'none' ? f.pet : '',
    healer: !!f.healer,
    consumables: !!f.consumables,
  };
  const cons = f.consumables ? consumablePrefsKey(state.consumablePrefs, char) : '';
  return { key: `${Object.values(params).join(':')}:${cons}`, params };
}
