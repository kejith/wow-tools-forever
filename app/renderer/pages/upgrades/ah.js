// Tab "AH upgrades": auction house & owned gear upgrades and shopping list optimizer.
import { $, ago, api, cached, content, errorBox, esc, help, hintAttr, isCurrentRender, itemIcon, loading, money, num, percent, quality, resetTips, selectOption, shoppingConfigFor, signed, state, th, tipAttr } from '../../core.js';
import { t } from '../../i18n.js';
import {
  bindExcludedToggle, bindFightControls, buildFightControls, buildFightParams,
  emptyFilters, enchBadge, excludeBtn, filterKeyOf, pctOf, perGoldCell,
  populateDynamicEngineControls, priceCell, renderExcludedPanel, renderModelDetails,
  setBadges, slotTerms,
} from './shared.js';

// Last loaded AH upgrades data per character, used when transitioning from auto to custom shopping list.
const lastAHData = new Map();

export function autoUpgradeShopItems(char) {
  const d = char && lastAHData.get(char);
  const out = {};
  for (const c of (d?.package?.items || [])) {
    if (c.id > 0 && c.price > 0) out[c.id] = 1;
  }
  return out;
}

export function effectiveUpgradeShopItems(char) {
  const cfg = shoppingConfigFor(char, 'upgrades');
  return cfg.mode === 'custom' ? { ...cfg.items } : autoUpgradeShopItems(char);
}

function upgradeShopCheckbox(c, onList) {
  const buyable = !!(c.price > 0);
  if (!buyable && !onList) {
    return `<td class="shop-chk-col"><input type="checkbox" class="shop-toggle" disabled aria-label="${esc(t('Already yours'))}"${hintAttr(t('Already yours – no AH purchase needed.'))}></td>`;
  }
  const tip = onList
    ? t('Remove “{name}” from the shopping list', { name: c.name })
    : t('Add “{name}” to the shopping list', { name: c.name });
  return `<td class="shop-chk-col"><input type="checkbox" class="shop-toggle" data-shop-toggle="upgrades" data-item-id="${c.id}"${onList ? ' checked' : ''} aria-label="${esc(tip)}"${hintAttr(tip)}></td>`;
}

function renderShoppingNotice(char) {
  const notice = state.shoppingNotice?.[`${char}:upgrades`];
  if (!notice) return '';
  return `<div class="notice small shop-status"><span class="badge ${esc(notice.cls)}">${esc(notice.cls === 'ok' ? t('Sent') : t('Notice'))}</span><span>${esc(notice.text)}</span></div>`;
}

export async function renderAHTab(o, token, rerender, opts = {}) {
  const filters = state.itemFilters || emptyFilters();
  const pvpExcluded = (filters.excludedCategories || []).includes('pvp');
  const fightControls = buildFightControls(o, 'u');
  const savedScroll = opts.preserveScroll ? content.scrollTop : null;
  content.innerHTML = `<div class="controls">
      <label>${esc(t('Budget (gold)'))}<input type="number" id="u-max" class="wide" min="0" step="0.5" value="${esc(o.maxPrice)}" placeholder="${esc(t('your own gold'))}"></label>
      <label><span class="label">${esc(t('Rating'))} ${help(esc(t('The combat model simulates your rotation over the fight; when it cannot run, the weight scale answers instead. Monte-Carlo plays the rotation with real rolls: slower, adds the spread and replays the biggest gains. The weight scale rates stats with fixed weights.')))}</span>
        <select id="u-engine">${selectOption('auto', t('Combat model'), o.engine)}${selectOption('mc', t('Combat model (Monte-Carlo)'), o.engine)}${selectOption('off', t('Weight scale'), o.engine)}</select></label>${fightControls}
      <label>${esc(t('Sorting'))}<select id="u-sort">${selectOption('gain', t('biggest gain'), o.sort)}${selectOption('price', t('points per gold'), o.sort)}</select></label>
      <label><span class="label">${esc(t('Preview (levels)'))} ${help(esc(t('Also lists items you can only equip within this many levels. They are marked “from level …” and never part of the shopping list.')))}</span>
        <input type="number" id="u-pre" min="0" max="10" value="${o.preview}"></label>
      <label>${esc(t('Suggestions per slot'))}<input type="number" id="u-top" min="1" max="10" value="${o.top}"></label>
      <label class="check"><input type="checkbox" id="u-no-pvp" ${pvpExcluded ? 'checked' : ''}> <span class="label">${esc(t('Exclude PvP / Honor'))} ${help(esc(t('Hides PvP rank, honor, and battleground reputation items from upgrade suggestions and in-game lists.')))}</span></label>
    </div><div id="u-body">${loading(t('Comparing AH items with your gear …'))}</div>`;

  const bind = bindFightControls(o, 'u', rerender);
  bind('#u-max', 'maxPrice', (v) => v);
  bind('#u-sort', 'sort', (v) => v);
  bind('#u-pre', 'preview', (v) => Number(v) || 0);
  bind('#u-top', 'top', (v) => Number(v) || 3);
  $('#u-no-pvp')?.addEventListener('change', async (e) => {
    state.itemFilters = (await api.setCategoryExcluded('pvp', e.target.checked)) || emptyFilters();
    rerender();
  });

  const fKey = filterKeyOf(filters);
  const fight = buildFightParams(o);
  const char = state.char;
  const key = `upgrades:${char}:${o.maxPrice}:${o.preview}:${o.top}:${o.sort}:${fight.cachePart}:${fKey}`;
  const d = await cached(key, () => api.bridge('upgrades', {
    char,
    maxPrice: o.maxPrice ? Number(o.maxPrice) : 0,
    preview: o.preview,
    top: o.top,
    sort: o.sort,
    ...fight.params,
  }));
  if (!isCurrentRender(token)) return;
  const body = $('#u-body');
  if (!body || state.upgrades.tab === 'bis') return;
  resetTips();
  if (d.error) {
    body.innerHTML = `${errorBox(d.error)}<div class="notice">${esc(t('Scan the auction house with Auctionator and close it: the addon then reads new items by itself. Or request an item export on the “Connection” page.'))}</div>`;
    return;
  }
  lastAHData.set(char, d);
  const eng = d.engine;
  const unit = eng ? ({ dps: 'DPS', hps: 'HPS', ttoom: 's', ehp: 'EHP', tps: 'TPS' })[eng.metric] || 'DPS' : '';
  const perGoldLabel = eng ? t('{unit}/gold', { unit }) : t('Points/gold');
  populateDynamicEngineControls(eng, o, 'u', rerender);

  const shopCfg = shoppingConfigFor(char, 'upgrades');
  const isCustomShop = shopCfg.mode === 'custom';
  const shopMap = isCustomShop ? shopCfg.items : autoUpgradeShopItems(char);
  const onShop = (id) => Boolean(shopMap[id]);
  const addonReady = state.ingame?.addon?.ready !== false;

  const maxGain = Math.max(1, ...d.slots.flatMap((s) => s.candidates.map((c) => c.gain)));
  const itemCell = (c, compare) => `<div class="item-cell">${itemIcon(c.id, c.quality)}<div class="item-body">
          <div class="item-head"><span class="${quality(c.quality)}"${tipAttr(c.tip, compare)}>${esc(c.name)}</span>
            ${c.isNew ? `<span class="badge forever">${esc(t('NEW in Forever'))}</span>` : ''}
            ${c.soon ? `<span class="badge warn">${esc(t('from level {n}', { n: c.reqLevel }))}</span>` : ''}
            ${c.twoHand ? `<span class="badge">${esc(t('Two-hand, also replaces the off hand'))}</span>` : ''}
            ${setBadges(c)}${enchBadge(c)}</div>
          <div class="small muted">${esc(c.stats || '')}</div>
          ${(c.effects || []).map((text) => `<div class="effects">${esc(text)}</div>`).join('')}</div></div>`;
  const activeSlot = d.slots.some((s) => s.slotName === o.slot) ? o.slot : '';
  const visibleSlots = activeSlot ? d.slots.filter((s) => s.slotName === activeSlot) : d.slots;
  const slotPills = d.slots.length > 1 ? `<div class="slot-pills">
      <button type="button" class="pill-btn${activeSlot === '' ? ' active' : ''}" data-u-slot="">${esc(t('All slots'))} <span class="count">${d.slots.length}</span></button>
      ${d.slots.map((s) => `<button type="button" class="pill-btn${activeSlot === s.slotName ? ' active' : ''}" data-u-slot="${esc(s.slotName)}">${esc(s.slotName)} <span class="count">${s.candidates.length}</span></button>`).join('')}
    </div>` : '';
  const slots = visibleSlots.map((s) => {
    const cur = s.current;
    const rows = s.candidates.map((c) => `<tr${onShop(c.id) ? ' class="shop-item-row"' : ''}>
        ${upgradeShopCheckbox(c, onShop(c.id))}
        <td><div class="gain"><b>${signed(c.gain)}</b><div class="bar"><span style="width:${Math.round((c.gain / maxGain) * 100)}%"></span></div></div></td>
        <td class="num muted">${pctOf(c)}</td>
        <td class="num">${priceCell(c)}</td>
        <td class="num muted">${perGoldCell(c)}</td>
        <td>${itemCell(c, cur?.tip)}</td>
        <td class="act-col">${excludeBtn(c)}</td></tr>`).join('');
    return `<div class="card section slot-card">
      <div><div class="slot-name">${esc(s.slotName)}</div>
        <div class="slot-current">
          <div class="small muted">${esc(t('Equipped'))}</div>
          <div class="small" style="margin-top:3px"><span class="item">${itemIcon(cur?.id, cur?.quality)}<span class="${quality(cur?.quality)}"${tipAttr(cur?.tip)}>${esc(cur?.name || '–')}</span></span></div>
          <div class="small muted" style="margin-top:2px">${esc(cur?.stats || '')}</div>
          ${cur?.enchant ? `<div class="small good" style="margin-top:2px">${esc(cur.enchant.name)}</div>` : ''}
        </div></div>
      <table><thead><tr>${th(['', 'shop-chk-col', esc(t('Check items to put them on your AH upgrades shopping list for the addon and Auctionator.'))], [t('Gain')], [t('vs. item'), 'num'], [t('Price'), 'num'], [perGoldLabel, 'num'], [t('Item')], ['', 'act-col'])}</tr></thead><tbody>${rows}</tbody></table></div>`;
  }).join('');

  // Index known upgrade items by ID so custom shopping lists show full slot, gain, price and tooltip details.
  const knownById = new Map();
  for (const c of (d.package?.items || [])) {
    if (!knownById.has(c.id)) knownById.set(c.id, { ...c, slotName: c.slotName, compareTip: c.compareTip });
  }
  for (const s of (d.slots || [])) {
    for (const c of (s.candidates || [])) {
      if (!knownById.has(c.id)) knownById.set(c.id, { ...c, slotName: s.slotName, compareTip: s.current?.tip });
    }
  }
  for (const r of (d.review || [])) {
    if (!knownById.has(r.id)) {
      knownById.set(r.id, {
        id: r.id, name: r.name, quality: r.quality, price: r.price, tip: r.tip, isNew: r.isNew,
        slotName: r.slot, stats: '', effects: r.effects || [], gain: null,
      });
    }
  }

  const pk = d.package;
  const shopActionBar = (itemCount) => `<div class="shop-bar">
      <h3>${esc(isCustomShop ? t('Custom shopping list') : t('Recommended package'))}</h3>
      ${isCustomShop ? `<span class="badge new">${esc(t('custom'))}</span>` : ''}
      <span class="spacer"></span>
      ${isCustomShop ? `<button type="button" class="ghost shop-action" data-reset-shopping="upgrades">${esc(t('Use recommended package'))}</button>` : ''}
      ${isCustomShop && itemCount > 0 ? `<button type="button" class="ghost shop-action" data-clear-shopping="upgrades">${esc(t('Clear list'))}</button>` : ''}
      <button type="button" class="primary shop-action" data-send-shopping="upgrades" ${addonReady ? '' : 'disabled'}${hintAttr(t('Writes this shopping list into the WoW Tools Forever addon (AppData.lua). Type /reload in the game afterwards.'))}>${esc(t('Send shopping list to addon'))}</button>
    </div>${renderShoppingNotice(char)}`;

  let packageHtml = '';
  if (isCustomShop) {
    const resolved = state.shoppingLists?.resolvedItems || {};
    const customIds = Object.keys(shopMap).map(Number).filter((id) => id > 0);
    const customEntries = customIds.map((id) => {
      const k = knownById.get(id);
      if (k) return k;
      const meta = resolved[id] || resolved[String(id)];
      return {
        id,
        name: meta?.name || `Item #${id}`,
        quality: meta?.quality ?? 1,
        price: 0,
        slotName: '–',
        stats: '',
        effects: [],
        gain: null,
        missingFromScan: true,
      };
    });
    const totalCost = customEntries.reduce((sum, c) => sum + (c.price || 0), 0);
    const bodyHtml = customEntries.length
      ? `<table><thead><tr>${th(['', 'shop-chk-col'], [t('Slot')], [t('Gain'), 'num'], [t('Price'), 'num'], [t('Item')], ['', 'act-col'])}</tr></thead><tbody>
        ${customEntries.map((c) => `<tr class="shop-item-row">
          ${upgradeShopCheckbox(c, true)}
          <td class="muted">${esc(c.slotName || '–')}</td>
          <td class="num">${c.gain === null || c.gain === undefined ? '<span class="muted">–</span>' : `<b class="${c.gain < 0 ? 'warn-text' : 'good'}">${signed(c.gain)}</b>`}</td>
          <td class="num">${c.price ? priceCell(c) : `<span class="small muted">${esc(c.missingFromScan ? t('not in AH scan') : '–')}</span>`}</td>
          <td>${itemCell(c, c.compareTip)}</td>
          <td class="act-col">${excludeBtn(c)}</td></tr>`).join('')}</tbody></table>`
      : `<p class="muted">${esc(t('No items on the shopping list. Check items in “All slots” below or switch back to the recommended package.'))}</p>`;
    packageHtml = `<div class="section"><h2 class="heading">${esc(t('Shopping list'))}
      ${help(esc(t('Your custom AH upgrades shopping list. Changes sync automatically with the WoW Tools Forever addon and Auctionator (and edits made in-game sync back after /reload).')))}</h2>
      <div class="card">
        <div class="row" style="gap:36px;align-items:flex-start;margin-bottom:10px">
          <div><h2>${esc(t('Items'))}</h2><div class="big">${num(customEntries.length)}</div></div>
          <div><h2>${esc(t('Cost'))}</h2><div class="big">${totalCost ? money(totalCost) : '<span class="muted">–</span>'}</div></div>
          <span class="spacer"></span></div>
        ${shopActionBar(customEntries.length)}
        ${bodyHtml}
      </div></div>`;
  } else if (pk.items.length || d.slots.length || d.review.length) {
    const tableHtml = pk.items.length
      ? `<table><thead><tr>${th(['', 'shop-chk-col'], [t('Slot')], [t('Gain'), 'num'], [t('Price'), 'num'], [perGoldLabel, 'num'], [t('Item')], [t('replaces')],
          [t('up to here'), 'num', esc(t('Cost and gain in total if you buy from the top down to this row.'))], ['', 'act-col'])}</tr></thead><tbody>
        ${pk.items.map((c) => `<tr${onShop(c.id) ? ' class="shop-item-row"' : ''}>
          ${upgradeShopCheckbox(c, onShop(c.id))}
          <td class="muted">${esc(c.slotName)}</td>
          <td class="num"><b class="${c.gain < 0 ? 'warn-text' : 'good'}">${signed(c.gain)}</b>${c.gain < 0 ? `<div class="small muted"${hintAttr(t('Lowers the value on its own: it pays together with the off hand in the row below (the two replace a two-hander).'))}>${esc(t('paired swap'))}</div>` : ''}</td>
          <td class="num">${priceCell(c)}</td><td class="num muted">${perGoldCell(c)}</td>
          <td>${itemCell(c, c.compareTip)}</td><td class="small muted">${esc(c.replaces.join(' + ') || '–')}</td>
          <td class="num small">${money(c.cumCost)}<div class="muted">${signed(c.cumGain)}</div></td>
          <td class="act-col">${excludeBtn(c)}</td></tr>`).join('')}</tbody></table>`
      : `<p class="muted">${esc(t('No automatic package within this budget. Check individual items below to build a custom shopping list.'))}</p>`;
    packageHtml = `<div class="section"><h2 class="heading">${t('Shopping list: best package for {money}', { money: money(d.budget) })}
      ${help(esc(t('Best combination across all slots that fits the budget (rings as a pair, main hand + off hand against two-hand, no items above your level). In buying order: each row is the purchase that adds the most per gold on top of the rows above it, so buy from top to bottom and stop where it gets too expensive for you. Gear you already have comes first and costs nothing.')))}</h2><div class="card">
      ${pk.items.length ? `<div class="row" style="gap:36px;align-items:flex-start;margin-bottom:10px">
        <div><h2>${esc(t('Gain'))}</h2><div class="big good">${signed(pk.gain)}${pk.gainPct === null ? ''
          : ` <span class="small muted">(${esc(eng ? t('+{pct} {unit}', { pct: percent(pk.gainPct), unit }) : t('+{pct} gear value', { pct: percent(pk.gainPct) }))})</span>`}</div></div>
        <div><h2>${esc(t('Cost'))}</h2><div class="big">${money(pk.cost)}</div></div>
        <div><h2>${esc(t('Purchases'))}</h2><div class="big">${pk.items.filter((c) => c.price).length}</div></div>
        ${pk.items.some((c) => !c.price) ? `<div><h2>${esc(t('Already yours'))}</h2><div class="big">${pk.items.filter((c) => !c.price).length}</div></div>` : ''}<span class="spacer"></span></div>` : ''}
      ${shopActionBar(pk.items.filter((c) => c.price).length)}
      ${tableHtml}
      </div></div>`;
  }

  const review = d.review.length ? `<div class="section"><h2>${esc(t('With a special effect – judge for yourself'))}</h2><div class="card"><table>
      <thead><tr>${th(['', 'shop-chk-col'], [t('Slot')], [t('Price'), 'num'], [t('Item')], [t('Effect')], ['', 'act-col'])}</tr></thead><tbody>
      ${d.review.map((r) => `<tr${onShop(r.id) ? ' class="shop-item-row"' : ''}>
        ${upgradeShopCheckbox(r, onShop(r.id))}
        <td class="muted">${esc(r.slot)}</td><td class="num">${priceCell(r)}</td>
        <td><span class="item">${itemIcon(r.id, r.quality)}<span class="${quality(r.quality)}"${tipAttr(r.tip)}>${esc(r.name)}</span></span> ${r.isNew ? `<span class="badge new">${esc(t('NEW'))}</span>` : ''}</td>
        <td class="small">${esc(r.effects.join(' / '))}</td>
        <td class="act-col">${excludeBtn(r)}</td></tr>`).join('')}</tbody></table></div></div>` : '';
  const unknown = d.owned?.unknown || [];
  const unknownNote = unknown.length ? `<div class="notice" style="margin-top:10px"${hintAttr(unknown.map((u) => `${u.name} (${u.where})`).join(', '))}>${esc(t('{n} items you own are only known by name and cannot be rated: open the bank once with WoW Tools Forever 1.12 or newer, then /reload.', { n: unknown.length }))}</div>` : '';
  body.innerHTML = `<div class="card"><div class="row" style="gap:36px;align-items:flex-start">
      <div><h2>${esc(t('Budget'))}</h2><div class="big">${money(d.budget)}</div></div>
      <div><h2>${esc(eng ? (eng.metric === 'ttoom' ? t('Mana lasts (s)') : t('{unit} now', { unit })) : t('Gear value'))} ${help(esc(eng
    ? t('The metric of the simulated fight with the gear you wear now. Every gain below is the change of this number.')
    : t('Everything you wear, rated as one set in points of the scale. Hit counts only up to the cap, so the value of an item depends on the rest of the gear.')))}</h2>
        <div class="big">${num(d.setValue)}</div>${eng?.mc
    ? `<div class="small muted">${esc(t('spread ±{sd}, worst tenth {p10}', { sd: num(eng.mc.stdDev, 1), p10: num(eng.mc.p10, 1) }))}</div>` : ''}</div>
      <div><h2>${esc(t('AH scan'))}</h2><div class="big">${esc(d.scanDate)}</div></div>
      <div><h2>${esc(t('Item export'))} ${help(esc(t('Items of the last AH scans whose stats the WoW Tools Forever addon has read in the game. Only these can be compared.')))}</h2>
        <div class="big">${num(d.exportCount)}</div><div class="small muted">${esc(ago(d.exportUpdated))}</div></div>
      <span class="spacer"></span></div>
      ${unknownNote}${renderModelDetails(d, eng)}</div>
    ${renderExcludedPanel(filters)}
    ${packageHtml}
    ${slots ? `<h2 class="section heading">${esc(t('All slots'))} ${help(slotTerms(eng, unit))}</h2>${slotPills}${slots}` : `<div class="notice section">${esc(t('No upgrades within this budget.'))}</div>`}${review}`;
  bindExcludedToggle(body);
  if (savedScroll !== null) content.scrollTop = savedScroll;
}
