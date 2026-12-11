// Addon settings tab and form serialization for the Gold per hour page.
import { $, esc, help, selectOption, state } from '../../core.js';
import { t } from '../../i18n.js';
import { QUALITY_OPTIONS, gphRequestState } from './shared.js';

export function gphSettingsCard(d) {
  const s = d.settings;
  const disabled = state.gphAddon?.installed ? '' : 'disabled';
  const check = (id, on, label) => `<label class="check"><input type="checkbox" id="${id}" ${on ? 'checked' : ''}> ${esc(label)}</label>`;
  const dropQualOpts = QUALITY_OPTIONS.map(([q, lbl]) => selectOption(q, t(lbl), s.minDropQuality ?? 3)).join('');
  const lang = s.language === 'en' || s.language === 'de' ? s.language : 'auto';
  return `<div class="card" id="gph-settings"><h2>${esc(t('Settings in the addon'))}</h2>
    <div class="gph-form-checks">
      ${check('gph-shown', s.shown, t('Show the window'))}
      ${check('gph-resume', s.resumeAfterReload, t('keeps running after /reload'))}
      ${check('gph-auto', s.autoStart, t('starts with the first loot'))}
      ${check('gph-always', s.trackAlways !== false, t('always record loot, AH, cashflow, XP, honor & rep in background'))}
      ${check('gph-hudxp', s.showHudXp !== false, t('show XP / hour bar on HUD'))}
      ${check('gph-hudhonor', s.showHudHonor !== false, t('show Honor / hour bar on HUD'))}
      ${check('gph-hudrep', s.showHudRep !== false, t('show Reputation / hour bar on HUD'))}
      ${check('gph-ahcut', s.deductAhCut !== false, t('deduct 5% AH fee from loot values'))}
      ${check('gph-vfloor', s.vendorFloor !== false, t('use vendor price whenever higher than AH'))}
    </div>
    <div class="gph-form-fields">
      <label>${esc(t('Window scale'))}<input type="number" id="gph-scale" min="0.5" max="2" step="0.05" value="${esc(s.scale)}"></label>
      <label>${esc(t('Items in the tooltip'))}<input type="number" id="gph-tooltip" min="1" max="30" value="${esc(s.tooltipItems)}"></label>
      <label><span class="label">${esc(t('Prices'))} ${help(esc(t('Applies to newly looted items; what was looted before keeps its value.')))}</span><select id="gph-price">
        ${selectOption('auctionator', t('Auctionator, otherwise vendor'), s.priceSource === 'vendor' ? 'vendor' : 'auctionator')}
        ${selectOption('vendor', t('vendor price only'), s.priceSource === 'vendor' ? 'vendor' : 'auctionator')}</select></label>
      <label><span class="label">${esc(t('Addon language'))}</span><select id="gph-lang">
        ${selectOption('auto', t('Automatic (game client)'), lang)}
        ${selectOption('en', 'English', lang)}
        ${selectOption('de', 'Deutsch', lang)}</select></label>
      <label><span class="label">${esc(t('HUD headline metric'))}</span><select id="gph-hudmetric">
        ${selectOption('gold', t('Gold'), s.hudMetric || 'gold')}
        ${selectOption('xp', t('XP'), s.hudMetric || 'gold')}
        ${selectOption('honor', t('Honor'), s.hudMetric || 'gold')}
        ${selectOption('rep', t('Reputation'), s.hudMetric || 'gold')}</select></label>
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
    showHudXp: v('gph-hudxp').checked,
    showHudHonor: v('gph-hudhonor').checked,
    showHudRep: v('gph-hudrep').checked,
    hudMetric: v('gph-hudmetric').value,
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
