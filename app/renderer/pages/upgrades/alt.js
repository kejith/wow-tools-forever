// Section "Gear from your other characters" of the Upgrades page: what the account's other characters hold or
// wear that beats the selected character's gear. It costs nothing, so it sits above the shopping list.
import { api, cached, esc, help, hintAttr, hydrateIcons, isCurrentRender, itemIcon, quality, signed, tipAttr, th } from '../../core.js';
import { t } from '../../i18n.js';
import { pctOf } from './shared.js';

const row = (c) => `<tr${c.transferable ? '' : ' class="muted"'}>
    <td class="num"><b class="${c.transferable ? 'good' : ''}">${signed(c.gain)}</b></td>
    <td class="num muted">${pctOf(c)}</td>
    <td class="muted">${esc(c.slotName)}</td>
    <td><span class="item">${itemIcon(c.id, c.quality)}<span class="${quality(c.quality)}"${tipAttr(c.tip, c.compareTip)}>${esc(c.name)}</span></span>
      ${c.soon ? `<span class="badge warn">${esc(t('from level {n}', { n: c.reqLevel }))}</span>` : ''}
      ${(c.effects || []).length ? `<span class="muted small"${hintAttr(c.effects.join(' / '))}>${esc(t('effect'))}</span>` : ''}</td>
    <td>${esc(c.from)} <span class="muted">${esc(c.source === 'equipped' ? t('worn') : c.source === 'bank' ? t('bank') : t('bags'))}</span></td>
    <td class="small muted">${esc((c.replaces || []).join(' + ') || '–')}</td></tr>`;

const head = () => `<thead><tr>${th([t('Gain'), 'num'], [t('vs. item'), 'num'], [t('Slot')], [t('Item')], [t('From')], [t('replaces')])}</tr></thead>`;

// Fills box with the section, or leaves it empty when no other character has anything better.
export async function renderAltGear(box, char, fightCache, fightParams, token) {
  let d;
  try {
    d = await cached(`altgear:${char}:${fightCache}`, () => api.bridge('altgear', { char, ...fightParams }));
  } catch {
    return;
  }
  if (!isCurrentRender(token) || !d || d.error || !d.count) return;
  const free = d.rows.filter((c) => c.transferable);
  const bound = d.rows.filter((c) => !c.transferable);
  const note = help(esc(t('Gear that other characters of this account hold in their bags and bank, or wear, rated against what you wear now with the same combat model as the auction house upgrades. Send it by mail. Pieces a character already bound to itself (soulbound, or worn and binding on equip) cannot be sent and are listed below for reference. Each gain is against what you wear now; gains in the same slot do not add up.')));
  box.innerHTML = `<div class="section"><h2 class="heading">${esc(t('Gear from your other characters'))} ${note}
      <span class="muted small">${esc(t('{n} free', { n: free.length }))}${bound.length ? ` · ${esc(t('{n} bound', { n: bound.length }))}` : ''}</span></h2>
    <div class="card">${free.length ? `<table class="compact">${head()}<tbody>${free.map(row).join('')}</tbody></table>` : `<p class="muted small">${esc(t('Nothing you could be sent.'))}</p>`}
      ${bound.length ? `<details style="margin-top:8px"><summary class="small muted">${esc(t('Bound, cannot be sent ({n})', { n: bound.length }))}</summary>
        <table class="compact">${head()}<tbody>${bound.map(row).join('')}</tbody></table></details>` : ''}</div></div>`;
  hydrateIcons();
}
