// The scenario strip of the pages with a fight: the secondary options (buffs, movement, adds, pet,
// consumables …) sit in a collapsed <details> whose summary says the current scenario in one line.
// The open state lives in the page's options (scenarioOpen) and survives a re-render and a restart.
import { $, esc, saveView } from '../core.js';
import { mark, t } from '../i18n.js';

const BUFFS = { none: mark('Solo / own buffs'), dungeon: mark('Dungeon (5-man)'), raid: mark('Raid (40-man)') };
const ADDS = { 2: mark('+2 adds (30%)'), 4: mark('+4 adds (30%)') };
const PETS = { imp: mark('Imp'), succubus: mark('Succubus'), felhunter: mark('Felhunter'), sacrifice: mark('Demonic Sacrifice (+15%)') };
const BOSSES = { heavy: mark('Heavy hits'), fast: mark('Fast swings'), magic: mark('Magic / hybrid') };

// The options of a scenario that differ from the plain fight, as short texts. `pet` is false for classes
// without a demon, `lead` are texts the page puts first (the rating, for one).
export function scenarioParts(o, { pet = false, lead = [] } = {}) {
  const parts = [...lead, t(BUFFS[o.raidBuffs] || BUFFS.none)];
  if (Number(o.targets) > 1) parts.push(`${t('Targets')} ${o.targets}`);
  if (Number(o.movement) > 0) parts.push(`${t('Movement')} ${o.movement}%`);
  if (ADDS[o.adds]) parts.push(t(ADDS[o.adds]));
  if (BOSSES[o.bossProfile] && (o.metric === 'ehp' || o.metric === 'tps')) parts.push(t(BOSSES[o.bossProfile]));
  if (pet && PETS[o.pet]) parts.push(t(PETS[o.pet]));
  if (o.worldBuffs) parts.push(t('World buffs'));
  if (o.bloodlust) parts.push(t('Bloodlust'));
  if (o.pi) parts.push(t('Power Infusion'));
  if (o.healer) parts.push(t('Group healer'));
  if (o.consumables) parts.push(t('with consumables'));
  return parts;
}

export const scenarioStrip = (id, o, parts, controlsHtml) => `<details class="scenario" id="${esc(id)}"${o.scenarioOpen ? ' open' : ''}>
    <summary><b>${esc(t('Scenario'))}</b> ${esc(parts.join(' · '))}</summary>
    <div class="controls">${controlsHtml}</div></details>`;

export function bindScenario(id, o) {
  $(`#${id}`)?.addEventListener('toggle', (e) => {
    if (o.scenarioOpen === e.currentTarget.open) return;
    o.scenarioOpen = e.currentTarget.open;
    saveView();
  });
}
