// Page "Consumables": the strongest potions, food, drinks, bandages and buffs the selected character can use
// at its level, with AH or vendor price, bags and own recipes; and, rated by the combat engine, the
// consumables for a fight by kind with the best set of them: the strongest one, the one by value (the most
// gain per gold, as a buying order, up to a budget), or a custom selection where consumables can be toggled
// individually on and off. Consumables can also be excluded from the optimal setup. Calculated by wowtools
// consumables. The Character page shows the same data as its section "Consumables" (consumablesSection).
import {
  $, activeSpec, api, cached, consumablePrefsKey, content, emptyConsumablePrefs, ensureConsumablePrefs,
  errorBox, esc, help, hintAttr, isCurrentRender, itemIcon, loadStatus, loading, money,
  nextRenderToken, num, percent, quality, saveView, selectOption, setActiveSpec, setTabs, signed, specSelectControl, state, terms,
} from '../core.js';
import { t } from '../i18n.js';

// Last loaded fight plans per "char:metric", plus items recently toggled off so unchecking an item in
// "Fight set" keeps it visible right underneath for quick one-click re-enabling.
const lastPlans = new Map();
const recentlyOff = new Map();

function planKey(char, metric) { return `${char}:${metric}`; }

function rememberPlans(char, d) {
  if (!d?.plans?.length) return;
  for (const p of d.plans) {
    lastPlans.set(planKey(char, p.metric), p);
  }
}

function planItemMap(plan) {
  const byId = new Map();
  if (!plan) return byId;
  for (const k of (plan.kinds || [])) {
    for (const r of (k.items || [])) byId.set(r.id, r);
  }
  for (const r of (plan.chosen || [])) {
    if (!byId.has(r.id)) byId.set(r.id, r);
  }
  return byId;
}

function hasCustomForChar(prefs, char) {
  const perMetric = char && prefs?.selections?.[char];
  return !!(perMetric && Object.keys(perMetric).length > 0);
}

// The bridge call both pages share: one answer per character, number per category, fight, set and prefs.
export async function loadConsumables(char) {
  const prefs = await ensureConsumablePrefs();
  const o = state.consumables;
  const byValue = o.set === 'value';
  const budget = byValue && Number(o.budget) > 0 ? Number(o.budget) : 0;
  const spec = activeSpec(char);
  const pKey = consumablePrefsKey(prefs, char);
  const d = await cached(`consumables:${char}:${spec}:${o.top}:${o.fight}:${o.target}:${byValue}:${budget}:${pKey}`, () => api.bridge('consumables', {
    char, spec, top: o.top, fightSeconds: Number(o.fight) || 60, targetDelta: o.target === '' ? -1 : Number(o.target),
    set: byValue ? 'value' : 'best', budget,
  }));
  rememberPlans(char, d);
  return d;
}

function priceCell(r) {
  if (!r.price) return `<td class="num muted">–</td>`;
  const source = r.source === 'vendor'
    ? (r.vendorNpc ? t('vendor {npc}', { npc: r.vendorNpc }) : t('vendor'))
    : t('AH, {n} listed', { n: r.listed });
  // Both prices when the vendor is cheaper than the AH or the other way round.
  const other = r.source === 'vendor' && r.ahPrice ? `AH ${money(r.ahPrice)}`
    : r.source === 'ah' && r.vendorPrice ? `${esc(t('vendor'))} ${money(r.vendorPrice)}` : '';
  return `<td class="num nowrap">${money(r.price)}<div class="small muted">${esc(source)}</div>${other ? `<div class="small muted">${other}</div>` : ''}</td>`;
}

function itemCell(r) {
  const badges = [
    r.best ? `<span class="badge new">${esc(t('best now'))}</span>` : '',
    r.isNew ? `<span class="badge forever">${esc(t('NEW in Forever'))}</span>` : '',
    r.craft?.learned ? `<span class="badge ok">${esc(t('you can craft it'))}</span>` : '',
  ].join(' ');
  const details = [r.effect, r.duration, r.type].filter(Boolean).join(' · ');
  const from = [
    r.craft && !r.craft.learned ? t('made with {profession}', { profession: r.craft.profession }) : '',
    r.reqSkill ? t('needs {skill} {rank}', { skill: r.reqSkill.name, rank: r.reqSkill.rank }) : '',
    r.reqLevel > 1 ? t('from level {n}', { n: r.reqLevel }) : '',
  ].filter(Boolean).join(' · ');
  // Up to two names; a longer list is behind the hover.
  const names = r.alternatives.map((a) => a.name);
  const shown = names.length > 3 ? `${names.slice(0, 2).join(', ')} ${t('+{n} more', { n: names.length - 2 })}` : names.join(', ');
  const alternatives = names.length
    ? `<div class="small muted"><span${names.length > 3 ? hintAttr(names.join(', ')) : ''}>${esc(t('same effect: {items}', { items: shown }))}</span></div>` : '';
  return `<td><span class="item">${itemIcon(r.id, r.quality)}<span class="${quality(r.quality)}">${esc(r.name)}</span></span> ${badges}
      <div class="small">${esc(details)}</div>
      ${from ? `<div class="small muted">${esc(from)}</div>` : ''}
      ${r.available ? '' : `<div class="small warn-text">${esc(t('not in the AH right now'))}</div>`}${alternatives}</td>`;
}

// What the marks on the cards mean; every card has the same ones, so the explanation sits at the top once.
const pageTerms = () => terms([
  [t('best now'), t('The strongest item you can use at your level and get right now: in your bags, in the AH, at a vendor or with one of your recipes.')],
  [t('Price'), t('Lowest buyout at the last scan or the vendor price, whichever is cheaper.')],
  [t('same effect: {items}', { items: '…' }), t('Items that do the same are merged into one row.')],
  [t('Next:'), t('The next stronger item, which needs a higher level or skill.')],
], t('Strongest first. What works together in a fight is in the section above.'));

function nextLine(n) {
  if (!n) return '';
  const when = n.reqSkill && !n.reqSkill.ok
    ? t('with {skill} {rank}', { skill: n.reqSkill.name, rank: n.reqSkill.rank })
    : t('from level {n}', { n: n.reqLevel });
  return `<div class="small muted cons-next">${esc(t('Next:'))} <span class="item">${itemIcon(n.id, n.quality, 'sm')}<span class="${quality(n.quality)}">${esc(n.name)}</span></span>
    ${esc(when)} <span class="muted">(${esc(n.effect)})</span></div>`;
}

function groupCard(g, o) {
  const rows = g.items.filter((r) => !o.onlyAvailable || r.available);
  const body = rows.length
    ? `<table><thead><tr><th>${esc(t('Item'))}</th><th class="num">${esc(t('Price'))}</th><th class="num">${esc(t('in bags'))}</th></tr></thead>
      <tbody>${rows.map((r) => `<tr class="${r.best ? 'best' : ''}">${itemCell(r)}${priceCell(r)}<td class="num">${r.owned || '<span class="muted">–</span>'}</td></tr>`).join('')}</tbody></table>`
    : `<p class="muted">${esc(t('Nothing for your level that you can get right now.'))}</p>`;
  return `<div class="card cons-card"><h3>${esc(g.label)}</h3>${body}${nextLine(g.next)}</div>`;
}

// ---------- consumables for a fight ----------

const itemName = (r, size) => `<span class="item">${itemIcon(r.id, r.quality, size)}<span class="${quality(r.quality)}">${esc(r.name)}</span></span>`;
const bags = (r) => `<td class="num">${r.owned || '<span class="muted">–</span>'}</td>`;

function toggleCell(r, metric, checkedOverride) {
  const checked = checkedOverride !== undefined ? checkedOverride : !!(r.chosen || r.active);
  const locked = !!(r.active || r.onYou);
  const tip = r.active ? t('Already on you at the snapshot')
    : r.onYou ? t('{name} is on you already', { name: r.onYou })
      : checked ? t('Turn off “{name}”', { name: r.name }) : t('Turn on “{name}”', { name: r.name });
  return `<td class="cons-chk-col"><input type="checkbox" class="cons-toggle" data-cons-toggle data-metric="${esc(metric)}" data-item-id="${r.id}"${checked ? ' checked' : ''}${locked ? ' disabled' : ''} aria-label="${esc(tip)}"${hintAttr(tip)}></td>`;
}

function excludeActionCell(r) {
  if (r.active) return `<td class="act-col"></td>`;
  if (r.excluded) {
    const tip = t('Include “{name}” in the optimal setup again', { name: r.name });
    return `<td class="act-col"><button type="button" class="exclude-btn cons-include-btn" data-include-consumable="${r.id}" aria-label="${esc(t('Include consumable'))}"${hintAttr(tip)}>↺</button></td>`;
  }
  const tip = t('Exclude “{name}” from the optimal setup', { name: r.name });
  return `<td class="act-col"><button type="button" class="exclude-btn" data-exclude-consumable="${r.id}" aria-label="${esc(t('Exclude consumable'))}"${hintAttr(tip)}>×</button></td>`;
}

function renderExcludedConsumablesPanel(prefs) {
  const items = prefs?.excludedItems || [];
  if (!items.length) return '';
  return `<details class="card section excluded-panel" data-excluded-consumables-panel${state.excludedConsumablesPanelOpen ? ' open' : ''}>
    <summary class="excluded-summary">
      <span class="excluded-title">${esc(t('Excluded from optimal setup ({n})', { n: items.length }))}</span>
      <button type="button" class="ghost excluded-reset" data-reset-excluded-consumables>${esc(t('Include all'))}</button>
    </summary>
    <div class="excluded-list">
      ${items.map((it) => `<div class="excluded-row">
        <span class="item">${itemIcon(it.id, it.quality, 'sm')}<span class="${quality(it.quality)}">${esc(it.name)}</span></span>
        <span class="small muted">#${esc(it.id)}</span>
        <span class="spacer"></span>
        <button type="button" class="ghost excluded-include" data-include-consumable="${it.id}">${esc(t('Include'))}</button>
      </div>`).join('')}
    </div>
  </details>`;
}

const fightTerms = (p) => terms([
  [t('Best set'), t('Built one item at a time: always the one that adds the most on top of those already in it, among what you can get now and what does not exclude an item of the set.')],
  [t('Adds'), t('What the item adds on top of the ones above it. Gains do not add up: once the mana lasts, more mana adds nothing.')],
  [t('Alone'), t('What the item adds to your {unit} when it is the only one you use. The combat model picks the best rotation again with it.', { unit: p.unit })],
  [t('To buy'), t('One of each item of the set you do not have, at the price of the last scan. A flask lasts two hours, a potion one fight.')],
  [t('instead: {name}', { name: '…' }), t('Shares its place with that item of the set, which adds more: use one or the other.')],
  [t('on you'), t('Its buff was on you when the snapshot was taken: your numbers have it already.')],
  [t('assumption'), t('A rule nobody has confirmed for Forever. The “?” of the card says which.')],
], t('What a potion gives is spread over the fight; a buff counts for the part of the fight it lasts.'));

function turnedOffRows(p, char) {
  if (p.mode !== 'custom') return [];
  const offMap = recentlyOff.get(planKey(char, p.metric));
  if (!offMap?.size) return [];
  const chosenIds = new Set(p.chosen.map((r) => r.id));
  const byId = planItemMap(p);
  const out = [];
  for (const [id, saved] of offMap) {
    if (chosenIds.has(id)) continue;
    const r = byId.get(id) || saved;
    if (r && !r.active && !r.excluded) out.push(r);
  }
  return out;
}

function setTable(p, char) {
  const offRows = turnedOffRows(p, char);
  if (!p.chosen.length && !offRows.length) {
    return `<p class="muted">${esc(p.mode === 'custom'
      ? t('No consumables active. Turn items on in “By kind” or switch back to the optimal set.')
      : t('No consumable you can get now adds anything.'))}</p>`;
  }
  const most = Math.max(1, ...p.chosen.map((r) => Math.max(0, r.adds)));
  const labels = Object.fromEntries(p.kinds.map((k) => [k.key, k.label]));
  const activeHtml = p.chosen.map((r) => `<tr>${toggleCell(r, p.metric, true)}<td><div class="gain"><b>${signed(r.adds)}</b><div class="bar"><span style="width:${Math.round((Math.max(0, r.adds) / most) * 100)}%"></span></div></div></td>
      <td>${itemName(r)}${r.excluded ? ` <span class="badge warn">${esc(t('excluded'))}</span>` : ''}<div class="small muted">${esc([r.effect, r.duration].filter(Boolean).join(' · '))}</div></td>
      <td class="muted">${esc(labels[r.kind] || '')}</td>${priceCell(r)}${bags(r)}${excludeActionCell(r)}</tr>`).join('');
  const offHtml = offRows.map((r) => `<tr class="cons-off">${toggleCell(r, p.metric, false)}<td class="muted"><div>${esc(t('off'))}</div><div class="small">${esc(t('Alone'))}: ${signed(r.gain)}</div></td>
      <td>${itemName(r)}<div class="small muted">${esc([r.effect, r.duration].filter(Boolean).join(' · '))}</div></td>
      <td class="muted">${esc(labels[r.kind] || '')}</td>${priceCell(r)}${bags(r)}${excludeActionCell(r)}</tr>`).join('');
  return `<table class="compact cons-set"><thead><tr><th class="cons-chk-col"></th><th>${esc(t('Adds'))}</th><th>${esc(t('Item'))}</th><th>${esc(t('Kind'))}</th>
      <th class="num">${esc(t('Price'))}</th><th class="num">${esc(t('in bags'))}</th><th class="act-col"></th></tr></thead><tbody>
    ${activeHtml}${offHtml}</tbody></table>`;
}

// ---------- the set by value ----------

const perHour = (copper) => t('{cost} an hour', { cost: money(copper) });
const perGoldText = (n) => (n === null || n === undefined ? '<span class="muted">–</span>' : num(n, 1));

const valueTerms = (p) => terms([
  [t('Buying order'), t('The set grows one step at a time: always the step that adds the most per gold. What is in your bags comes first. A stronger item replaces a weaker one of its kind once the gold it costs more buys the most there.')],
  [t('Adds'), t('What the step adds on top of the ones above it; for a replacement, what the stronger item adds more. Gains do not add up: once the mana lasts, more mana adds nothing.')],
  [t('Per hour'), t('What an hour of fighting costs more with the step. A buff counts for the time it lasts: a flask of two hours costs half its price an hour. A potion or a rune counts once in every fight. What is in your bags costs nothing.')],
  [t('Per gold'), t('What the step adds to your {unit} for each gold of that. The list is in the order of this number: stop where it gets too low for you.', { unit: p.unit })],
  [t('So far'), t('Your {unit} and what an hour of fighting costs with every step down to this one.', { unit: p.unit })],
  [t('Budget'), t('The most an hour of fighting may cost. The set ends where no further step fits.')],
  [t('Alone'), t('What the item adds to your {unit} when it is the only one you use. The combat model picks the best rotation again with it.', { unit: p.unit })],
  [t('To buy'), t('One of each item of the set you do not have, at the price of the last scan. A flask lasts two hours, a potion one fight.')],
  [t('on you'), t('Its buff was on you when the snapshot was taken: your numbers have it already.')],
  [t('assumption'), t('A rule nobody has confirmed for Forever. The “?” of the card says which.')],
], t('What a potion gives is spread over the fight; a buff counts for the part of the fight it lasts.'));

function valueTable(p) {
  if (!p.steps.length) return `<p class="muted">${esc(t('No consumable you can get now adds anything.'))}</p>`;
  const most = Math.max(1, ...p.steps.map((s) => s.adds));
  const labels = Object.fromEntries(p.kinds.map((k) => [k.key, k.label]));
  const row = (s) => {
    const r = s.item;
    const note = [
      s.replaces.length ? t('replaces {names}', { names: s.replaces.map((x) => x.name).join(', ') }) : '',
      s.replacedBy ? t('replaced further down by {name}', { name: s.replacedBy }) : '',
    ].filter(Boolean).join(' · ');
    const cost = s.costPerHour > 0 ? `+${perHour(s.costPerHour)}`
      : s.costPerHour < 0 ? `−${perHour(-s.costPerHour)}`
        : r.owned ? `<span class="muted">${esc(t('{n} in bags', { n: r.owned }))}</span>` : '<span class="muted">–</span>';
    return `<tr class="${s.replacedBy ? 'cons-replaced' : ''}">${toggleCell(r, p.metric, !!r.chosen)}<td class="num muted">${s.n}</td>
      <td><div class="gain"><b>${signed(s.adds)}</b><div class="bar"><span style="width:${Math.round((Math.max(0, s.adds) / most) * 100)}%"></span></div></div></td>
      <td>${itemName(r)}<div class="small muted">${esc([r.effect, r.duration, labels[r.kind]].filter(Boolean).join(' · '))}</div>
        ${note ? `<div class="small ${s.replaces.length ? 'cons-swap' : 'muted'}">${esc(note)}</div>` : ''}</td>
      <td class="num nowrap">${cost}</td>
      <td class="num nowrap"><b>${perGoldText(s.perGold)}</b></td>
      <td class="num nowrap">${num(s.value, 1)} <span class="small muted">${esc(p.unit)}</span><div class="small muted">${perHour(s.spent)}</div></td>
      ${priceCell(r)}${excludeActionCell(r)}</tr>`;
  };
  return `<table class="compact cons-set cons-value"><thead><tr><th class="cons-chk-col"></th><th class="num">#</th><th>${esc(t('Adds'))}</th><th>${esc(t('Item'))}</th>
      <th class="num">${esc(t('Per hour'))}</th><th class="num">${esc(t('Per gold'))}</th><th class="num">${esc(t('So far'))}</th>
      <th class="num">${esc(t('Price'))}</th><th class="act-col"></th></tr></thead><tbody>${p.steps.map(row).join('')}</tbody></table>`;
}

function kindRow(r, metric) {
  const badges = [
    r.chosen ? `<span class="badge new">${esc(t('in the set'))}</span>` : '',
    r.active ? `<span class="badge ok">${esc(t('on you'))}</span>` : '',
    r.excluded ? `<span class="badge warn">${esc(t('excluded'))}</span>` : '',
    r.owned ? `<span class="badge ok">${esc(t('{n} in bags', { n: r.owned }))}</span>` : '',
    r.craft?.learned ? `<span class="badge ok">${esc(t('you can craft it'))}</span>` : '',
  ].join(' ');
  const details = [r.effect, r.duration, r.uses > 1 ? t('{n} per fight', { n: r.uses }) : ''].filter(Boolean).join(' · ');
  const note = r.active ? ''
    : r.excluded && !r.chosen ? `<div class="small warn-text">${esc(t('excluded from the optimal setup'))}</div>`
    : r.onYou ? `<div class="small muted">${esc(t('{name} is on you already', { name: r.onYou }))}</div>`
    : !r.available ? `<div class="small warn-text">${esc(t('not in the AH right now'))}</div>`
      : r.tooCostly ? `<div class="small warn-text">${esc(t('costs more than half your health'))}</div>`
      : r.noPrice ? `<div class="small muted">${esc(t('no price known, so not rated per gold'))}</div>`
      : r.overBudget ? `<div class="small warn-text">${esc(t('does not fit the budget'))}</div>`
      : r.blockedBy ? `<div class="small muted">${esc(t('instead: {name}', { name: r.blockedBy }))}</div>` : '';
  // The set by value: what the item adds alone for each gold an hour of fighting costs with it.
  const worth = r.perGold === undefined || r.active ? '' : `<div class="small muted">${esc(t('{n} per gold', { n: num(r.perGold, 1) }))}</div>`;
  const rowCls = [r.chosen ? 'best' : '', r.excluded && !r.chosen ? 'cons-excluded' : ''].filter(Boolean).join(' ');
  return `<tr${rowCls ? ` class="${rowCls}"` : ''}>${toggleCell(r, metric)}<td>${itemName(r)} ${badges}<div class="small">${esc(details)}</div>${note}</td>
      <td class="num nowrap">${r.active ? '<span class="muted">–</span>' : `<b class="${r.gain > 0 ? 'good' : 'muted'}">${signed(r.gain)}</b>`}${worth}</td>
      ${priceCell(r)}${excludeActionCell(r)}</tr>`;
}

function kindCard(k, o, byValue, metric) {
  const rows = k.items.filter((r) => !o.onlyAvailable || r.available || r.active || r.chosen || r.excluded);
  const rule = `<p>${esc(k.rule)}</p>${k.assumed ? `<p><span class="badge warn">${esc(t('assumption'))}</span> ${esc(k.assumed)}</p>` : ''}`;
  const body = rows.length
    ? `<table><thead><tr><th class="cons-chk-col"></th><th>${esc(t('Item'))}</th><th class="num">${esc(t('Alone'))}</th><th class="num">${esc(t('Price'))}</th><th class="act-col"></th></tr></thead>
      <tbody>${rows.map((r) => kindRow(r, metric)).join('')}</tbody></table>`
    : `<p class="muted">${esc(t('Nothing for your level that you can get right now.'))}</p>`;
  return `<div class="card cons-card" data-kind="${esc(k.key)}"><h3>${esc(k.label)} ${help(rule)}${k.assumed ? ` <span class="badge warn"${hintAttr(k.assumed)}>${esc(t('assumption'))}</span>` : ''}</h3>
      ${body}${k.more ? `<p class="small muted cons-more">${esc(byValue ? t('… and {n} more that are worth less', { n: k.more }) : t('… and {n} more that add less', { n: k.more }))}</p>` : ''}</div>`;
}

function planSetCard(p, char, showKindsLink = false) {
  const fight = [t('Fight of {seconds} s', { seconds: num(p.seconds) }), t('enemy level +{n}', { n: p.targetDelta }), t('combat model {version}', { version: p.engine })].join(' · ');
  const tile = (label, value, sub = '') => `<div><h2>${esc(label)}</h2><div class="big">${value}</div>${sub ? `<div class="small muted">${sub}</div>` : ''}</div>`;
  const cost = p.cost ? money(p.cost) : '<span class="muted">–</span>';
  const byValue = p.mode === 'value';
  const isCustom = p.mode === 'custom';
  const hourly = (byValue || isCustom) ? tile(t('Per hour of fighting'), p.costPerHour ? money(p.costPerHour) : '<span class="muted">–</span>',
    byValue && p.budget ? t('of {budget} budget', { budget: money(p.budget) }) : esc(t('a potion in every fight'))) : '';
  const heading = isCustom ? t('Custom selection') : (byValue ? t('Buying order') : t('Best set'));
  const actions = [
    isCustom ? `<button type="button" class="ghost cons-action" data-cons-reset-selection="${esc(p.metric)}">${esc(t('Use optimal set'))}</button>` : '',
    p.chosen.length ? `<button type="button" class="ghost cons-action" data-cons-clear-all="${esc(p.metric)}">${esc(t('Turn all off'))}</button>` : '',
    showKindsLink ? `<button type="button" class="ghost cons-action" data-cons-open-kinds>${esc(t('Choose by kind'))}</button>` : '',
  ].filter(Boolean).join('');
  return `<div class="section cons-fight" id="cons-${esc(p.metric)}">
      <h2 class="heading">${esc(t('Consumables for a fight: {title}', { title: p.title }))} ${help(byValue ? valueTerms(p) : fightTerms(p))}
        <span class="spacer"></span><span class="small muted">${esc(fight)}</span></h2>
      <div class="card cons-plan"><div class="row cons-tiles">
          ${tile(t('Without'), `${num(p.base, 1)} <span class="small muted">${esc(p.unit)}</span>`)}
          ${tile(byValue || isCustom ? t('With this set') : t('With the best set'), `<span class="good">${num(p.value, 1)}</span> <span class="small muted">${esc(p.unit)}</span>`, `${signed(p.gain)} (${signed(p.gainPct)} %)`)}
          ${hourly}
          ${tile(t('To buy'), cost, p.unpriced ? esc(t('{n} without a price', { n: p.unpriced })) : esc(t('one of each')))}
          <span class="spacer"></span></div>
        <div class="row cons-set-bar">
          <h3>${esc(heading)}</h3>${isCustom ? `<span class="badge new">${esc(t('custom'))}</span>` : ''}
          <span class="spacer"></span>${actions}
        </div>
        ${byValue ? valueTable(p) : setTable(p, char)}
        ${p.active.length ? `<p class="small muted">${esc(t('On you at the snapshot, so already in the numbers: {names}', { names: p.active.join(', ') }))}</p>` : ''}</div></div>`;
}

function planKindsBlock(p, o) {
  const byValue = p.mode === 'value';
  return `<div class="section cons-fight" id="cons-kinds-${esc(p.metric)}">
      <h2 class="heading">${esc(t('Consumables for a fight: {title}', { title: p.title }))} ${help(byValue ? valueTerms(p) : fightTerms(p))}</h2>
      <div class="cons-grid">${p.kinds.map((k) => kindCard(k, o, byValue, p.metric)).join('')}</div></div>`;
}

function planSection(p, o, char) {
  const byValue = p.mode === 'value';
  return `${planSetCard(p, char, false)}<div class="cons-grid">${p.kinds.map((k) => kindCard(k, o, byValue, p.metric)).join('')}</div>`;
}

// The consumables for a fight: one block per metric of the class, or why there is none.
export function fightSections(d, o = state.consumables) {
  const char = state.char;
  const excl = renderExcludedConsumablesPanel(state.consumablePrefs);
  if (d.plans?.length) return `${excl}${d.plans.map((p) => planSection(p, o, char)).join('')}`;
  return d.planNote ? `${excl}<div class="notice small">${esc(t('No consumables for a fight: {why}', { why: d.planNote }))}</div>` : excl;
}

// The section "Consumables" of the Character page: by kind the best and its alternatives with the best set,
// then what restores health and mana. Without the combat engine the buffs by stat stand in.
export function consumablesSection(d) {
  const o = state.consumables;
  const buffs = d.plans?.length ? '' : `<div class="cons-grid" style="margin-bottom:16px">${d.buffs.filter((g) => g.relevant).map((g) => groupCard(g, o)).join('')}</div>`;
  return `${fightSections(d, o)}${buffs}
    <div class="section"><h2 class="heading">${esc(t('Restoring health and mana'))} ${help(pageTerms())}
        <span class="spacer"></span><span class="small muted">${esc(d.scanDate ? t('AH scan {date}', { date: d.scanDate }) : '')}</span></h2>
      <div class="cons-grid">${d.categories.map((g) => groupCard(g, o)).join('')}</div></div>`;
}

function activateConsTab(key) {
  state.consumables.tab = key;
  for (const panel of content.querySelectorAll('[data-cons-panel]')) panel.hidden = panel.dataset.consPanel !== key;
  for (const btn of document.querySelectorAll('#page-tabs button[data-tab]')) btn.classList.toggle('active', btn.dataset.tab === key);
  content.scrollTop = 0;
  saveView();
}

export async function renderConsumables(token = nextRenderToken(), opts = {}) {
  if (!state.status) await loadStatus();
  if (!isCurrentRender(token)) return;
  if (!state.char) { content.innerHTML = `<div class="notice">${esc(t('No character exported.'))}</div>`; return; }
  const prefs = await ensureConsumablePrefs();
  if (!isCurrentRender(token)) return;
  const o = state.consumables;
  const hasCustom = hasCustomForChar(prefs, state.char);
  const currentSet = hasCustom ? 'custom' : o.set;
  const savedScroll = opts.preserveScroll ? content.scrollTop : null;
  content.innerHTML = `<div class="controls">
      ${specSelectControl('c-spec')}
      <label><span class="label">${esc(t('Set'))} ${help(esc(t('Which consumables the set for a fight holds. The strongest: whatever adds the most, at any price. Best value: in the order of what an item adds per gold, so you see where more gold stops paying.')))}</span>
        <select id="c-set">${selectOption('best', t('the strongest'), currentSet)}${selectOption('value', t('best value per gold'), currentSet)}${selectOption('custom', t('custom selection'), currentSet)}</select></label>
      ${!hasCustom && o.set === 'value' ? `<label><span class="label">${esc(t('Budget (gold per hour)'))} ${help(esc(t('The most an hour of fighting may cost with the set. Empty: no limit, the list then runs on to the strongest set.')))}</span>
        <input type="number" id="c-budget" class="wide" min="0" step="0.5" value="${esc(o.budget)}" placeholder="${esc(t('no limit'))}"></label>` : ''}
      <label><span class="label">${esc(t('Fight length (s)'))} ${help(esc(t('The fight the consumables are rated for. In a longer fight mana counts more and a short buff less.')))}</span>
        <input type="number" id="c-fight" min="10" max="600" step="10" value="${o.fight}"></label>
      <label>${esc(t('Enemy level'))}<select id="c-target">${selectOption('', t('automatic'), o.target)}${[0, 1, 2, 3].map((n) => selectOption(String(n), `+${n}`, o.target)).join('')}</select></label>
      <label>${esc(t('Items per category'))}<input type="number" id="c-top" min="1" max="20" value="${o.top}"></label>
      <label class="check"><input type="checkbox" id="c-available" ${o.onlyAvailable ? 'checked' : ''}> ${esc(t('only what you can get now'))}</label>
      <span class="spacer"></span><div class="page-meta"><span id="c-meta"></span>${help(pageTerms())}</div>
    </div><div id="c-body">${loading(t('Looking for consumables for your level …'))}</div>`;
  $('#c-spec')?.addEventListener('change', (e) => { setActiveSpec(e.target.value); renderConsumables(); });
  $('#c-top').addEventListener('change', (e) => { o.top = Math.min(20, Math.max(1, Number(e.target.value) || 5)); renderConsumables(); });
  $('#c-fight').addEventListener('change', (e) => { o.fight = Math.min(600, Math.max(10, Number(e.target.value) || 60)); renderConsumables(); });
  $('#c-target').addEventListener('change', (e) => { o.target = e.target.value; renderConsumables(); });
  $('#c-set').addEventListener('change', async (e) => {
    const val = e.target.value;
    const char = state.char;
    if (val === 'custom') {
      const charPlans = [...lastPlans.entries()].filter(([k]) => k.startsWith(`${char}:`)).map(([, p]) => p);
      if (charPlans.length) {
        for (const p of charPlans) {
          state.consumablePrefs = (await api.setConsumableSelection(char, p.metric, p.chosen.map((r) => r.id))) || emptyConsumablePrefs();
        }
      } else {
        state.consumablePrefs = (await api.setConsumableSelection(char, 'dps', [])) || emptyConsumablePrefs();
      }
      renderConsumables();
      return;
    }
    o.set = val === 'value' ? 'value' : 'best';
    if (hasCustomForChar(state.consumablePrefs, char)) {
      for (const k of [...recentlyOff.keys()]) {
        if (k.startsWith(`${char}:`)) recentlyOff.delete(k);
      }
      state.consumablePrefs = (await api.clearConsumableSelection(char, '')) || emptyConsumablePrefs();
    }
    renderConsumables();
  });
  $('#c-budget')?.addEventListener('change', (e) => { o.budget = Number(e.target.value) > 0 ? String(Number(e.target.value)) : ''; renderConsumables(); });
  $('#c-available').addEventListener('change', (e) => { o.onlyAvailable = e.target.checked; renderConsumables(); });
  const d = await loadConsumables(state.char);
  if (!isCurrentRender(token)) return;
  const body = $('#c-body');
  if (!body) return;
  if (d.error) { body.innerHTML = errorBox(d.error); return; }
  const buffs = d.buffs.filter((g) => o.allBuffs || g.relevant);
  const hidden = d.buffs.length - buffs.length;
  $('#c-meta').textContent = [t('Level {level}', { level: d.level }), d.scanDate ? t('AH scan {date}', { date: d.scanDate }) : ''].filter(Boolean).join(' · ');
  const hasPlans = !!d.plans?.length;
  const tabDefs = [
    ...(hasPlans ? [{ key: 'fight', label: t('Fight set') }, { key: 'kinds', label: t('By kind') }] : []),
    { key: 'restore', label: t('Restoring health and mana') },
    { key: 'buffs', label: t('Buffs by stat') },
  ];
  const activeTab = tabDefs.some((x) => x.key === o.tab) ? o.tab : tabDefs[0].key;
  o.tab = activeTab;
  if (state.page === 'consumables') setTabs(tabDefs, activeTab, activateConsTab);
  const recipeNotice = d.recipesScanned ? '' : `<div class="notice small">${t('Open your profession windows once in the game and type <code>/reload</code>, then the page also knows what you can craft.')}</div>`;
  const excludedPanel = renderExcludedConsumablesPanel(state.consumablePrefs);
  const fightPanel = hasPlans ? `<div class="tab-panel" data-cons-panel="fight"${activeTab === 'fight' ? '' : ' hidden'}>
      ${d.plans.map((p) => planSetCard(p, state.char, true)).join('')}</div>
    <div class="tab-panel" data-cons-panel="kinds"${activeTab === 'kinds' ? '' : ' hidden'}>
      ${d.plans.map((p) => planKindsBlock(p, o)).join('')}</div>`
    : (d.planNote ? `<div class="notice small">${esc(t('No consumables for a fight: {why}', { why: d.planNote }))}</div>` : '');
  const restorePanel = `<div class="tab-panel" data-cons-panel="restore" id="c-restore"${activeTab === 'restore' ? '' : ' hidden'}>
      <div class="cons-grid">${d.categories.map((g) => groupCard(g, o)).join('')}</div></div>`;
  const buffsPanel = `<div class="tab-panel" data-cons-panel="buffs" id="c-buffs"${activeTab === 'buffs' ? '' : ' hidden'}>
      <div class="row" style="margin-bottom:12px">
        <label class="check"><input type="checkbox" id="c-all" ${o.allBuffs ? 'checked' : ''}> ${esc(t('also buffs your class does not need'))}</label>
        ${hidden ? `<span class="small muted">${esc(t('{n} more groups that do not help your class are hidden.', { n: hidden }))}</span>` : ''}
      </div>
      <div class="cons-grid">${buffs.map((g) => groupCard(g, o)).join('')}</div></div>`;
  body.innerHTML = `${recipeNotice}${excludedPanel}${fightPanel}${restorePanel}${buffsPanel}`;
  $('#c-all')?.addEventListener('change', (e) => { o.allBuffs = e.target.checked; renderConsumables(); });
  if (savedScroll !== null) content.scrollTop = savedScroll;
}

// Refresh either the Consumables page or the Character page's Consumables tab while keeping scroll position.
async function refreshConsumablesView() {
  if (state.page === 'consumables') {
    await renderConsumables(nextRenderToken(), { preserveScroll: true });
  } else if (state.page === 'character') {
    const char = state.char;
    const savedScroll = content.scrollTop;
    const d = await loadConsumables(char);
    const box = $('#c-cons');
    if (box && state.char === char && state.page === 'character') {
      box.innerHTML = d.error ? errorBox(d.error) : consumablesSection(d);
      content.scrollTop = savedScroll;
    }
  }
}

// Delegated interactions for individual consumable toggles and optimal-setup exclusions (works on both
// the Consumables page and the Character page's Consumables tab).
content.addEventListener('change', async (e) => {
  if (state.page !== 'consumables' && state.page !== 'character') return;
  const chk = e.target.closest('input[data-cons-toggle]');
  if (!chk) return;
  const char = state.char;
  const metric = chk.dataset.metric;
  const itemId = Number(chk.dataset.itemId);
  if (!char || !metric || !(itemId > 0)) return;
  const key = planKey(char, metric);
  const plan = lastPlans.get(key);
  const byId = planItemMap(plan);
  const prefs = await ensureConsumablePrefs();
  const existing = prefs.selections?.[char]?.[metric];
  let currentIds = Array.isArray(existing) ? [...existing] : (plan?.chosen || []).map((r) => r.id);
  let offMap = recentlyOff.get(key);
  if (!offMap) {
    offMap = new Map();
    recentlyOff.set(key, offMap);
  }
  if (chk.checked) {
    // Turning ON: automatically replace any currently active consumable sharing a slot.
    const toggled = byId.get(itemId);
    const slots = new Set(toggled?.slots || []);
    if (slots.size) {
      currentIds = currentIds.filter((id) => {
        if (id === itemId) return false;
        const other = byId.get(id);
        const conflicts = (other?.slots || []).some((s) => slots.has(s));
        if (conflicts && other) offMap.set(id, other);
        return !conflicts;
      });
    }
    if (!currentIds.includes(itemId)) currentIds.push(itemId);
  } else {
    // Turning OFF: remember it in recentlyOff so it stays visible for quick re-enabling.
    const row = byId.get(itemId);
    if (row) offMap.set(itemId, row);
    currentIds = currentIds.filter((id) => id !== itemId);
  }
  state.consumablePrefs = (await api.setConsumableSelection(char, metric, currentIds)) || emptyConsumablePrefs();
  await refreshConsumablesView();
});

content.addEventListener('click', async (e) => {
  if (state.page !== 'consumables' && state.page !== 'character') return;
  const openKinds = e.target.closest('[data-cons-open-kinds]');
  if (openKinds && state.page === 'consumables') {
    e.preventDefault();
    activateConsTab('kinds');
    return;
  }
  const resetSel = e.target.closest('[data-cons-reset-selection]');
  if (resetSel) {
    e.preventDefault();
    const metric = resetSel.dataset.consResetSelection;
    if (state.char && metric) {
      recentlyOff.delete(planKey(state.char, metric));
      state.consumablePrefs = (await api.clearConsumableSelection(state.char, metric)) || emptyConsumablePrefs();
      await refreshConsumablesView();
    }
    return;
  }
  const clearAll = e.target.closest('[data-cons-clear-all]');
  if (clearAll) {
    e.preventDefault();
    const metric = clearAll.dataset.consClearAll;
    if (state.char && metric) {
      const key = planKey(state.char, metric);
      const plan = lastPlans.get(key);
      let offMap = recentlyOff.get(key);
      if (!offMap) {
        offMap = new Map();
        recentlyOff.set(key, offMap);
      }
      for (const r of (plan?.chosen || [])) offMap.set(r.id, r);
      state.consumablePrefs = (await api.setConsumableSelection(state.char, metric, [])) || emptyConsumablePrefs();
      await refreshConsumablesView();
    }
    return;
  }
  const exclBtn = e.target.closest('[data-exclude-consumable]');
  if (exclBtn) {
    e.preventDefault();
    const id = Number(exclBtn.dataset.excludeConsumable);
    if (id > 0) {
      state.consumablePrefs = (await api.excludeConsumable(id)) || emptyConsumablePrefs();
      await refreshConsumablesView();
    }
    return;
  }
  const inclBtn = e.target.closest('[data-include-consumable]');
  if (inclBtn) {
    e.preventDefault();
    const id = Number(inclBtn.dataset.includeConsumable);
    if (id > 0) {
      state.consumablePrefs = (await api.includeConsumable(id)) || emptyConsumablePrefs();
      await refreshConsumablesView();
    }
    return;
  }
  const resetExcl = e.target.closest('[data-reset-excluded-consumables]');
  if (resetExcl) {
    e.preventDefault();
    e.stopPropagation();
    state.excludedConsumablesPanelOpen = false;
    state.consumablePrefs = (await api.resetExcludedConsumables()) || emptyConsumablePrefs();
    await refreshConsumablesView();
  }
});

content.addEventListener('toggle', (e) => {
  if (e.target?.matches?.('[data-excluded-consumables-panel]')) {
    state.excludedConsumablesPanelOpen = e.target.open;
  }
}, true);
