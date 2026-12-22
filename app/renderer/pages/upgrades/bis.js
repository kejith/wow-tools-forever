// Tab "BiS list": top N best-in-slot items per equipment slot & optimal BiS package.
import { $, api, cached, content, errorBox, esc, help, hintAttr, isCurrentRender, itemIcon, loading, money, num, percent, quality, resetTips, rowMenu, selectOption, signed, state, th, tipAttr, unitOf } from '../../core.js';
import { t } from '../../i18n.js';
import { bindFightBar, fightBar } from '../fight.js';
import { emptyFilters, filterKeyOf, ratingOptions } from '../shopping.js';
import {
  BIS_SOURCE_DEFS, bindExcludedToggle, bindRatingControls, binder, bisTerms, enchBadge, excludeItem, isTankMetric, modelDetails,
  pctOf, ratingControls, renderExcludedPanel, setBadges, showEngineChoices,
} from './shared.js';

const excludeMenu = (c) => rowMenu(excludeItem(c));

export async function renderBiSTab(o, token, rerender) {
  const lvlMode = o.bisLevel === '60' ? '60' : 'current';
  const topN = Math.min(25, Math.max(1, Number(o.bisTop) || 10));
  const sourcesStr = o.bisSources || 'quest,dungeon,raid,crafted';
  const previewCtrl = lvlMode === 'current'
    ? `<label><span class="label">${esc(t('Preview (levels)'))} ${help(esc(t('Also lists items you can equip within this many levels. They are marked “from level …”.')))}</span>
        <input type="number" id="b-pre" min="0" max="10" value="${o.preview}"></label>`
    : '';
  const levelCtrl = `<label><span class="label">${esc(t('Level'))} ${help(esc(t('Switch between items usable around your character’s current level or full Level 60 endgame BiS.')))}</span>
        <select id="b-lvl">${selectOption('current', t('Current level'), lvlMode)}${selectOption('60', t('Level 60'), lvlMode)}</select></label>
      <label>${esc(t('Items per slot'))}<input type="number" id="b-top" min="1" max="25" value="${topN}"></label>`;
  content.innerHTML = `${fightBar({ extra: `${ratingControls(o)}${levelCtrl}${previewCtrl}`, tank: isTankMetric(o) })}
    <div id="b-body">${loading(t('Ranking BiS items for your character …'))}</div>`;
  bindFightBar(rerender);
  bindRatingControls(o, rerender);
  const bind = binder(o, rerender);
  bind('#b-lvl', 'bisLevel');
  bind('#b-pre', 'preview', (v) => Math.min(10, Math.max(0, Number(v) || 0)));
  bind('#b-top', 'bisTop', (v) => Math.min(25, Math.max(1, Number(v) || 10)));

  const filters = state.itemFilters || emptyFilters();
  const rating = ratingOptions(o);
  const key = `bis:${state.char}:${lvlMode}:${o.preview}:${topN}:${sourcesStr}:${rating.key}:${filterKeyOf(filters)}`;
  const d = await cached(key, () => api.bridge('bis', {
    char: state.char,
    levelMode: lvlMode,
    preview: o.preview,
    top: topN,
    sources: sourcesStr,
    ...rating.params,
  }));
  if (!isCurrentRender(token)) return;
  const body = $('#b-body');
  if (!body) return;
  resetTips();
  if (d.error) {
    body.innerHTML = errorBox(d.error);
    return;
  }

  const eng = d.engine;
  const unit = unitOf(eng?.metric);
  showEngineChoices(eng, o, rerender);

  const activeSet = new Set(d.sources || []);
  const srcCounts = d.sourceCounts || {};
  const sourcePills = `<div class="bis-filters">
      <div class="bis-filter-group">
        <span class="small muted">${esc(t('Sources:'))}</span>
        ${BIS_SOURCE_DEFS.map((def) => {
          const on = activeSet.has(def.key);
          const cnt = srcCounts[def.key] ?? 0;
          return `<button type="button" class="pill-btn src-pill src-${def.key}${on ? ' active' : ''}" data-bis-src="${def.key}">${esc(t(def.label))} <span class="count">${cnt}</span></button>`;
        }).join('')}
      </div>
      <div class="bis-presets">
        <button type="button" class="pill-btn preset-btn" data-bis-preset="quest,dungeon,raid,crafted">${esc(t('Core'))}</button>
        <button type="button" class="pill-btn preset-btn" data-bis-preset="quest,dungeon,crafted">${esc(t('Pre-Raid'))}</button>
        <button type="button" class="pill-btn preset-btn" data-bis-preset="${BIS_SOURCE_DEFS.map((x) => x.key).join(',')}">${esc(t('All'))}</button>
      </div>
    </div>`;

  const maxGain = Math.max(1, ...d.slots.flatMap((s) => s.candidates.map((c) => Math.abs(c.gain))));

  const sourceCell = (c) => {
    const lines = (c.sources || []).slice(0, 3).map((s) => {
      const done = s.questDone
        ? ` <span class="badge warn"${hintAttr(t('You have already completed this quest on this character.'))}>${esc(t('quest done'))}</span>` : '';
      const craft = s.canCraft
        ? ` <span class="badge ok">${esc(t('you can craft it'))}</span>` : '';
      return `<div class="bis-src-line"><span class="badge src-badge src-${esc(s.kind)}">${esc(s.kindLabel)}</span> <span class="small">${esc(s.label)}</span>${done}${craft}</div>`;
    }).join('');
    const more = (c.sources || []).length > 3
      ? `<div class="small muted">${esc(t('+{n} more sources', { n: c.sources.length - 3 }))}</div>` : '';
    return lines + more;
  };

  const bisItemCell = (c, compare) => `<div class="item-cell">${itemIcon(c.id, c.quality)}<div class="item-body">
      <div class="item-head"><span class="${quality(c.quality)}"${tipAttr(c.tip, compare)}>${esc(c.name)}</span>
        ${c.equipped ? `<span class="badge ok">${esc(t('equipped'))}</span>` : (c.owned ? `<span class="badge ok">${esc(c.where || t('owned'))}</span>` : '')}
        ${c.isNew ? `<span class="badge forever">${esc(t('NEW in Forever'))}</span>` : ''}
        ${c.soon ? `<span class="badge warn">${esc(t('from level {n}', { n: c.reqLevel }))}</span>` : ''}
        ${c.unique ? `<span class="badge">${esc(t('Unique'))}</span>` : ''}
        ${c.bind === 'bop' ? `<span class="badge">${esc(t('BoP'))}</span>` : ''}
        ${c.price ? `<span class="badge"${hintAttr(t('Lowest buyout in the last AH scan.'))}>${t('AH')} ${money(c.price)}</span>` : ''}
        ${setBadges(c)}${enchBadge(c)}</div>
      <div class="small muted">${esc(c.stats)}${c.ilvl ? ` · iLvl ${esc(c.ilvl)}` : ''}</div>
      ${(c.effects || []).map((text) => `<div class="effects">${esc(text)}</div>`).join('')}</div></div>`;

  const gainCell = (c) => {
    const neg = c.gain < -0.05;
    const zero = Math.abs(c.gain) <= 0.05;
    const width = Math.min(100, Math.round((Math.max(0, c.gain) / maxGain) * 100));
    const cls = neg ? 'neg' : (zero ? 'zero' : '');
    const txt = zero ? num(0, 1) : signed(c.gain);
    return `<div class="gain"><b class="${cls}">${txt}</b><div class="bar"><span style="width:${width}%"></span></div></div>`;
  };

  const activeSlot = d.slots.some((s) => s.slotName === o.bisSlot) ? o.bisSlot : '';
  const visibleSlots = activeSlot ? d.slots.filter((s) => s.slotName === activeSlot) : d.slots;
  const slotPills = d.slots.length > 1 ? `<div class="slot-pills">
      <button type="button" class="pill-btn${activeSlot === '' ? ' active' : ''}" data-bis-slot="">${esc(t('All slots'))} <span class="count">${d.slots.length}</span></button>
      ${d.slots.map((s) => `<button type="button" class="pill-btn${activeSlot === s.slotName ? ' active' : ''}" data-bis-slot="${esc(s.slotName)}">${esc(s.slotName)} <span class="count">${s.candidates.length}</span></button>`).join('')}
    </div>` : '';

  const renderEquippedBox = (cur, label) => {
    if (!cur) return '';
    return `<div class="slot-current">
        <div class="small muted">${esc(label)}</div>
        <div class="small" style="margin-top:3px"><span class="item">${itemIcon(cur.id, cur.quality)}<span class="${quality(cur.quality)}"${tipAttr(cur.tip)}>${esc(cur.name || '–')}</span></span></div>
        <div class="small muted" style="margin-top:2px">${esc(cur.stats || '')}</div>
        ${cur.enchant ? `<div class="small good" style="margin-top:2px">${esc(cur.enchant.name)}</div>` : ''}
      </div>`;
  };

  const slotsHtml = visibleSlots.map((s) => {
    const cur = s.current;
    const cur2 = s.currentSecond;
    const rows = s.candidates.map((c) => `<tr${c.equipped ? ' class="bis-row-eq"' : ''}>
        <td class="num rank-num${c.rank === 1 ? ' rank-1' : ''}">#${c.rank}</td>
        <td>${gainCell(c)}</td>
        <td class="num muted">${pctOf(c)}</td>
        <td>${bisItemCell(c, cur?.tip)}</td>
        <td>${sourceCell(c)}</td>
        <td class="act-col">${c.equipped ? '' : excludeMenu(c)}</td></tr>`).join('');
    const specialsHtml = s.specials?.length ? `<details class="scale bis-specials"><summary>${esc(t('Special effects / procs not in Top {n} ({count})', { n: d.top, count: s.specials.length }))}</summary>
        <table><thead><tr>${th([t('Gain')], [t('Item')], [t('Source')], ['', 'act-col'])}</tr></thead><tbody>
        ${s.specials.map((sp) => `<tr>
          <td class="num muted">${signed(sp.gain)}</td>
          <td>${bisItemCell(sp, cur?.tip)}</td>
          <td>${sourceCell(sp)}</td>
          <td class="act-col">${sp.equipped ? '' : excludeMenu(sp)}</td></tr>`).join('')}</tbody></table></details>` : '';
    return `<div class="card section slot-card">
      <div><div class="slot-name">${esc(s.slotName)}</div>
        ${cur ? renderEquippedBox(cur, cur2 ? t('Equipped (1)') : t('Equipped')) : `<div class="slot-current"><div class="small muted">${esc(t('Equipped'))}</div><div class="small muted" style="margin-top:3px">–</div></div>`}
        ${cur2 ? renderEquippedBox(cur2, t('Equipped (2)')) : ''}
        <div class="small muted" style="margin-top:6px">${esc(t('{shown} of {total} items', { shown: s.candidates.length, total: s.totalCandidates }))}</div>
      </div>
      <div>
        <table><thead><tr>${th([t('#'), 'num'], [t('Gain')], [t('vs. item'), 'num'], [t('Item')], [t('Source')], ['', 'act-col'])}</tr></thead><tbody>${rows}</tbody></table>
        ${specialsHtml}
      </div></div>`;
  }).join('');

  const levelSummary = d.levelMode === '60'
    ? t('Level 60')
    : (d.targetLevel > d.level ? t('Level {lvl} (up to {max})', { lvl: d.level, max: d.targetLevel }) : t('Level {lvl}', { lvl: d.level }));
  const dataSrcText = (d.dataSources || []).join(' · ');

  const pk = d.package;
  const bisPackageHtml = pk?.items?.length ? `<div class="section"><h2 class="heading">${esc(t('Optimal BiS set for your gear'))}
      ${help(esc(t('Best combination across all slots within the active source filters and level range (rings and trinkets as pairs, main hand + off hand against two-hand, set bonuses and hit cap scored together). Already completed quests are excluded unless you own the item. Sorted by biggest gain, gear you already own comes first.')))}</h2><div class="card">
      <p class="lead"><span class="good">${signed(pk.gain)} ${esc(unit)}</span>${pk.gainPct === null || pk.gainPct === undefined ? ''
          : ` <span class="small muted">(+${percent(pk.gainPct)})</span>`}
        <span class="small muted">${esc(t('{n} upgrades', { n: pk.items.length }))}${pk.ownedCount ? `, ${esc(t('{n} of them already yours', { n: pk.ownedCount }))}` : ''}</span></p>
      <table><thead><tr>${th([t('Slot')], [t('Gain'), 'num'], [t('Item')], [t('Source')], [t('replaces'), 'wide-only'],
        [t('up to here'), 'num wide-only', esc(t('Total gain if you equip from the top down to this row.'))], ['', 'act-col'])}</tr></thead><tbody>
      ${pk.items.map((c) => `<tr><td class="muted">${esc(c.slotName)}</td>
        <td class="num"><b class="${c.gain < 0 ? 'warn-text' : 'good'}">${signed(c.gain)}</b>${c.gain < 0 ? `<div class="small muted"${hintAttr(t('Lowers the value on its own: it pays together with the off hand in the row below (the two replace a two-hander).'))}>${esc(t('paired swap'))}</div>` : ''}</td>
        <td>${bisItemCell(c, c.compareTip)}</td>
        <td>${sourceCell(c)}</td>
        <td class="small muted wide-only">${esc((c.replaces || []).join(' + ') || '–')}</td>
        <td class="num small wide-only"><span class="good">${signed(c.cumGain)}</span></td>
        <td class="act-col">${excludeMenu(c)}</td></tr>`).join('')}</tbody></table>
      </div></div>` : (d.slots.length ? `<div class="notice section">${esc(t('Your equipped gear is already optimal for the selected source filters and level range.'))}</div>` : '');

  const facts = [
    [t('Level range'), esc(levelSummary), esc(t('Top {n} per slot', { n: d.top }))],
    [t('Catalog'), num(d.catalogItems), esc(dataSrcText), '', '', esc(t('Combines the built-in Forever source catalog with DB2 tables and locally installed ForeverMyBis / AtlasLoot addons when present.'))],
  ];
  body.innerHTML = `${sourcePills}
    ${bisPackageHtml}
    <h2 class="section heading">${esc(t('BiS list per slot'))} ${help(bisTerms(eng, unit))}</h2>
    ${slotPills}
    ${slotsHtml || `<div class="notice section">${esc(t('No items match the selected source filters and level range.'))}</div>`}
    ${renderExcludedPanel(filters)}${modelDetails(d, facts)}`;
  bindExcludedToggle(body);
}
