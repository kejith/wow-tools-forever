// Addon settings tab and form serialization for the Gold per hour page.
import { $, esc, help, selectOption, state } from '../../core.js';
import { t } from '../../i18n.js';
import { QUALITY_OPTIONS, gphRequestState } from './shared.js';

function priceSourceOptions() {
  return [
    ['auto', t('Auto (freshest AH source)')],
    ['auctionator', 'Auctionator'],
    ['tsm', 'TradeSkillMaster'],
    ['recrystallize', 'RECrystallize'],
    ['aux', 'Aux'],
    ['ahdb', 'AuctionDB'],
    ['auctioneer', 'Auctioneer'],
    ['wtf', 'WoWToolsForever'],
    ['oe', 'Oribos Exchange'],
    ['tuj', 'Undermine Journal'],
    ['auctionlite', 'AuctionLite'],
    ['buyout', 'GetAuctionBuyout'],
    ['vendor', t('vendor price only')],
  ];
}

const VALID_PRICE_SOURCES = new Set([
  'auto', 'auctionator', 'tsm', 'recrystallize', 'aux', 'ahdb',
  'auctioneer', 'wtf', 'oe', 'tuj', 'auctionlite', 'buyout', 'vendor',
]);

// The languages GoldPerHour ships, each under its own name; app/addon.go accepts the same ids.
const ADDON_LANGUAGES = [['en', 'English'], ['de', 'Deutsch'], ['es', 'Español'], ['fr', 'Français'],
  ['ru', 'Русский'], ['pt', 'Português']];

export function gphSettingsCard(d) {
  const s = d.settings;
  const disabled = state.gphAddon?.installed ? '' : 'disabled';
  const check = (id, on, label) => `<label class="check"><input type="checkbox" id="${id}" ${on ? 'checked' : ''}> ${esc(label)}</label>`;
  const dropQualOpts = QUALITY_OPTIONS.map(([q, lbl]) => selectOption(q, t(lbl), s.minDropQuality ?? 3)).join('');
  const lang = ADDON_LANGUAGES.some(([id]) => id === s.language) ? s.language : 'auto';
  const priceSource = VALID_PRICE_SOURCES.has(s.priceSource) ? s.priceSource : 'auto';
  const priceOpts = priceSourceOptions().map(([id, lbl]) => selectOption(id, lbl, priceSource)).join('');
  return `<div class="card" id="gph-settings"><h2>${esc(t('Settings in the addon'))}</h2>
    <div class="gph-form-checks">
      ${check('gph-shown', s.shown, t('Show the window'))}
      ${check('gph-resume', s.resumeAfterReload, t('keeps running after /reload'))}
      ${check('gph-auto', s.autoStart, t('starts with the first loot'))}
      ${check('gph-always', s.trackAlways !== false, t('always record loot, AH, cashflow, XP, honor & rep in background'))}
      ${check('gph-afk', s.afkAutoPause !== false, t('auto-pause session while AFK'))}
      ${check('gph-annreset', Boolean(s.announceReset), t('announce instance resets in party/raid chat'))}
      ${check('gph-dropsnd', s.dropAlertSound !== false, t('play sound on notable drops'))}
      ${check('gph-droptoast', s.dropAlertToast !== false, t('show toast banner on notable drops'))}
      ${check('gph-hudgold', s.showHudGold !== false, t('show Gold loot bars on HUD'))}
      ${check('gph-hudxp', s.showHudXp !== false, t('show XP / hour bar on HUD'))}
      ${check('gph-hudhonor', s.showHudHonor !== false, t('show Honor / hour bar on HUD'))}
      ${check('gph-hudrep', s.showHudRep !== false, t('show Reputation / hour bar on HUD'))}
      ${check('gph-hudlock', Boolean(s.hudLocked), t('lock HUD window position'))}
      ${check('gph-hudhover', Boolean(s.hudAutoHideBar), t('auto-hide HUD title buttons until hovered'))}
      ${check('gph-hudcompact', Boolean(s.hudCompact), t('compact 1-line HUD'))}
      ${check('gph-huddark', Boolean(s.hudDarkTheme), t('use Dark Stone HUD theme'))}
      ${check('gph-minimap', Boolean(s.minimapButton), t('show minimap button'))}
      ${check('gph-ahcut', s.deductAhCut !== false, t('deduct 5% AH fee from loot values'))}
      ${check('gph-vfloor', s.vendorFloor !== false, t('use vendor price whenever higher than AH'))}
    </div>
    <div class="gph-form-fields">
      <label>${esc(t('Window scale'))}<input type="number" id="gph-scale" min="0.5" max="2" step="0.05" value="${esc(s.scale)}"></label>
      <label>${esc(t('Items in the tooltip'))}<input type="number" id="gph-tooltip" min="1" max="30" value="${esc(s.tooltipItems)}"></label>
      <label><span class="label">${esc(t('Prices'))} ${help(esc(t('Applies to newly looted items; what was looted before keeps its value.')))}</span><select id="gph-price">
        ${priceOpts}</select></label>
      <label><span class="label">${esc(t('Addon language'))}</span><select id="gph-lang">
        ${selectOption('auto', t('Automatic (game client)'), lang)}
        ${ADDON_LANGUAGES.map(([id, name]) => selectOption(id, name, lang)).join('')}</select></label>
      <label><span class="label">${esc(t('HUD headline metric'))}</span><select id="gph-hudmetric">
        ${selectOption('gold', t('Gold'), s.hudMetric || 'gold')}
        ${selectOption('xp', t('XP'), s.hudMetric || 'gold')}
        ${selectOption('honor', t('Honor'), s.hudMetric || 'gold')}
        ${selectOption('rep', t('Reputation'), s.hudMetric || 'gold')}</select></label>
      <label><span class="label">${esc(t('Idle auto-pause (min)'))} ${help(esc(t('Pause the active session after this many minutes without loot or combat. 0 pauses only on AFK.')))}</span>
        <input type="number" id="gph-idle" min="0" max="60" step="1" value="${esc(s.idlePauseMinutes ?? 0)}"></label>
      <label><span class="label">${esc(t('BoE min AH value (gold)'))} ${help(esc(t('Weapons and armor whose AH price is below this value count at vendor price instead. 0 disables this filter.')))}</span>
        <input type="number" id="gph-ahmin" min="0" step="0.5" value="${esc((s.ahMinValue || 0) / 10000)}"></label>
      <label><span class="label">${esc(t('Wealth snapshot interval (min)'))}</span>
        <input type="number" id="gph-wint" min="1" max="60" value="${esc(Math.round((s.wealthInterval || 300) / 60))}"></label>
      <label><span class="label">${esc(t('Top drop min quality'))}</span>
        <select id="gph-dropq">${dropQualOpts}</select></label>
      <label><span class="label">${esc(t('Top drop min value (gold)'))}</span>
        <input type="number" id="gph-dropv" min="0" step="1" value="${esc((s.minDropValue ?? 50000) / 10000)}"></label>
      <label><span class="label">${esc(t('More herb spells (IDs)'))} ${help(esc(t('Herb Gathering ({id}) and spells with the same name always count as herbs. Add the spell IDs of other ways to gather here.', { id: d.herbGathering })))}</span>
        <input type="text" id="gph-herbs" value="${esc((s.herbSpells || []).join(', '))}" placeholder="${esc(t('e.g. 2368, 3570'))}"></label>
      <label><span class="label">${esc(t('More mining spells (IDs)'))}</span>
        <input type="text" id="gph-mining" value="${esc((s.miningSpells || []).join(', '))}" placeholder="${esc(t('e.g. 32606'))}"></label>
    </div>
    <div class="row"><button class="primary" data-action="gph-save" ${disabled}>${esc(t('Send to the addon'))}</button>
      ${d.legacy && d.found ? `<span class="small muted">${esc(t('Version 0.2 does not know these settings yet: update first.'))}</span>` : ''}</div>
    ${gphRequestState(d)}</div>`;
}

function parseSpellList(text) {
  return text.split(/[\s,;]+/).filter(Boolean).map(Number).filter((n) => Number.isInteger(n) && n > 0);
}

export function gphFormSettings() {
  const v = (id) => $(`#${id}`);
  return {
    shown: v('gph-shown').checked,
    resumeAfterReload: v('gph-resume').checked,
    autoStart: v('gph-auto').checked,
    trackAlways: v('gph-always').checked,
    afkAutoPause: v('gph-afk').checked,
    idlePauseMinutes: Math.min(60, Math.max(0, Math.round(Number(v('gph-idle').value) || 0))),
    announceReset: v('gph-annreset').checked,
    dropAlertSound: v('gph-dropsnd').checked,
    dropAlertToast: v('gph-droptoast').checked,
    showHudGold: v('gph-hudgold').checked,
    showHudXp: v('gph-hudxp').checked,
    showHudHonor: v('gph-hudhonor').checked,
    showHudRep: v('gph-hudrep').checked,
    hudMetric: v('gph-hudmetric').value,
    hudLocked: v('gph-hudlock').checked,
    hudAutoHideBar: v('gph-hudhover').checked,
    hudCompact: v('gph-hudcompact').checked,
    hudDarkTheme: v('gph-huddark').checked,
    minimapButton: v('gph-minimap').checked,
    deductAhCut: v('gph-ahcut').checked,
    vendorFloor: v('gph-vfloor').checked,
    scale: Number(v('gph-scale').value),
    tooltipItems: Number(v('gph-tooltip').value),
    priceSource: v('gph-price').value,
    language: v('gph-lang').value,
    ahMinValue: Math.round(Math.max(0, Number(v('gph-ahmin').value) || 0) * 10000),
    wealthInterval: Math.round(Math.max(1, Number(v('gph-wint').value) || 5) * 60),
    minDropQuality: Number(v('gph-dropq').value),
    minDropValue: Math.round(Math.max(0, Number(v('gph-dropv').value) || 0) * 10000),
    herbSpells: parseSpellList(v('gph-herbs').value),
    miningSpells: parseSpellList(v('gph-mining').value),
  };
}
