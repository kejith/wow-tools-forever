// Page "Consumables": the set of consumables for the chosen fight (the strongest, the one with the most gain per
// gold as a buying order up to a budget, or the user's own), and everything the character can use at its level:
// the kinds the set is made of, what restores health and mana, and the buffs by stat. The combat engine rates
// them; what is on the shopping list is the business of shopping.js and cart.js.
import {
  $, api, content, emptyConsumablePrefs, emptyState, ensureConsumablePrefs, errorBox, esc, help, hintAttr, hydrateIcons,
  isCurrentRender, itemIcon, loadStatus, loading, money, nextRenderToken, num, quality, rowMenu, saveView, selectOption, setTabs,
  signed, staleNote, state, terms,
} from '../core.js';
import { t } from '../i18n.js';
import { renderCart } from './cart.js';
import { bindFightBar, fightBar } from './fight.js';
import { listButton, loadConsumables } from './shopping.js';

// Last loaded fight plans per "char:metric", plus items recently taken out of the set, so one of them stays
// visible right underneath and can be put back with one click.
const lastPlans = new Map();
const recentlyOff = new Map();

const planKey = (char, metric) => `${char}:${metric}`;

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

// What a row offers: the shopping list, and behind "⋮" its place in the set and in the suggestions.
function actions(r, metric = '') {
  const use = !metric || r.active || r.onYou ? ''
    : `<button type="button" data-cons-toggle="${r.chosen ? 'off' : 'on'}" data-metric="${esc(metric)}" data-item-id="${r.id}">${esc(r.chosen ? t('Take it out of the set') : t('Use it in the set'))}</button>`;
  const suggest = r.active ? '' : r.excluded
    ? `<button type="button" data-include-consumable="${r.id}">${esc(t('Suggest this item again'))}</button>`
    : `<button type="button" data-exclude-consumable="${r.id}">${esc(t('Never suggest this item'))}</button>`;
  return `<td class="num nowrap acts">${r.active ? '' : listButton('consumables', r.id, r.name)}${metric ? rowMenu(use + suggest) : ''}</td>`;
}

const visible = (r, o) => !o.onlyAvailable || r.available || r.active || r.chosen || r.excluded;

function groupCard(g, o) {
  const rows = g.items.filter((r) => visible(r, o));
  const body = rows.length
    ? `<table><thead><tr><th>${esc(t('Item'))}</th><th class="num">${esc(t('Price'))}</th><th class="num">${esc(t('in bags'))}</th><th></th></tr></thead>
      <tbody>${rows.map((r) => `<tr${r.best ? ' class="best"' : ''}>${itemCell(r)}${priceCell(r)}<td class="num">${r.owned || '<span class="muted">–</span>'}</td>${actions(r)}</tr>`).join('')}</tbody></table>`
    : `<p class="muted">${esc(t('Nothing for your level that you can get right now.'))}</p>`;
  return `<div class="card cons-card"><h3>${esc(g.label)}</h3>${body}${nextLine(g.next)}</div>`;
}

// ---------- consumables for a fight ----------

const itemName = (r, size) => `<span class="item">${itemIcon(r.id, r.quality, size)}<span class="${quality(r.quality)}">${esc(r.name)}</span></span>`;
const bags = (r) => `<td class="num">${r.owned || '<span class="muted">–</span>'}</td>`;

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

const modelTerm = (p) => [t('Combat model'), t('{base} {unit} without the set and {value} with it in a fight of {seconds} s, from the estimate that also rates your gear.',
  { base: num(p.base, 1), value: num(p.value, 1), unit: p.unit, seconds: num(p.seconds) })];

const fightTerms = (p) => terms([
  [t('Best set'), t('Built one item at a time: always the one that adds the most on top of those already in it, among what you can get now and what does not exclude an item of the set.')],
  [t('Adds'), t('What the item adds on top of the ones above it. Gains do not add up: once the mana lasts, more mana adds nothing.')],
  [t('Alone'), t('What the item adds to your {unit} when it is the only one you use. The combat model picks the best rotation again with it.', { unit: p.unit })],
  [t('To buy'), t('One of each item of the set you do not have, at the price of the last scan. A flask lasts two hours, a potion one fight.')],
  [t('instead: {name}', { name: '…' }), t('Shares its place with that item of the set, which adds more: use one or the other.')],
  [t('on you'), t('Its buff was on you when the snapshot was taken: your numbers have it already.')],
  [t('assumption'), t('A rule nobody has confirmed for Forever. The “?” of the card says which.')],
  modelTerm(p),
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

const adds = (n, most) => `<div class="gain"><b>${signed(n)}</b><div class="bar"><span style="width:${Math.round((Math.max(0, n) / most) * 100)}%"></span></div></div>`;

function setTable(p, char) {
  const offRows = turnedOffRows(p, char);
  if (!p.chosen.length && !offRows.length) {
    return `<p class="muted">${esc(p.mode === 'custom'
      ? t('Your set is empty. Put items into it on the tab “All by value”, or go back to the best set.')
      : t('No consumable you can get now adds anything.'))}</p>`;
  }
  const most = Math.max(1, ...p.chosen.map((r) => r.adds));
  const labels = Object.fromEntries(p.kinds.map((k) => [k.key, k.label]));
  const row = (r, gain, cls = '') => `<tr${cls ? ` class="${cls}"` : ''}>
      <td>${itemName(r)}${r.excluded ? ` <span class="badge warn">${esc(t('excluded'))}</span>` : ''}<div class="small muted">${esc([r.effect, r.duration, labels[r.kind]].filter(Boolean).join(' · '))}</div></td>
      <td>${gain}</td>${priceCell(r)}${bags(r)}${actions(r, p.metric)}</tr>`;
  return `<table class="compact cons-set"><thead><tr><th>${esc(t('Item'))}</th><th>${esc(t('Adds'))}</th>
      <th class="num">${esc(t('Price'))}</th><th class="num">${esc(t('in bags'))}</th><th></th></tr></thead><tbody>
    ${p.chosen.map((r) => row(r, adds(r.adds, most))).join('')}
    ${offRows.map((r) => row({ ...r, chosen: 0 }, `<span class="muted">${esc(t('not in the set'))}</span>`, 'cons-off')).join('')}</tbody></table>`;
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
  modelTerm(p),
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
    const cost = s.costPerHour > 0 ? `+${money(s.costPerHour)}`
      : s.costPerHour < 0 ? `−${money(-s.costPerHour)}`
        : r.owned ? `<span class="muted">${esc(t('{n} in bags', { n: r.owned }))}</span>` : '<span class="muted">–</span>';
    return `<tr${s.replacedBy ? ' class="cons-replaced"' : ''}><td class="num muted">${s.n}</td>
      <td>${itemName(r)}<div class="small muted">${esc([r.effect, r.duration, labels[r.kind]].filter(Boolean).join(' · '))}</div>
        ${note ? `<div class="small ${s.replaces.length ? 'cons-swap' : 'muted'}">${esc(note)}</div>` : ''}</td>
      <td>${adds(s.adds, most)}</td>
      <td class="num nowrap">${cost}</td>
      <td class="num nowrap"><b>${perGoldText(s.perGold)}</b></td>
      <td class="num nowrap wide-only">${num(s.value, 1)} <span class="small muted">${esc(p.unit)}</span><div class="small muted">${perHour(s.spent)}</div></td>
      ${priceCell(r)}${actions(r, p.metric)}</tr>`;
  };
  return `<table class="compact cons-set cons-value"><thead><tr><th class="num">#</th><th>${esc(t('Item'))}</th><th>${esc(t('Adds'))}</th>
      <th class="num">${esc(t('Per hour'))}</th><th class="num">${esc(t('Per gold'))}</th><th class="num wide-only">${esc(t('So far'))}</th>
      <th class="num">${esc(t('Price'))}</th><th></th></tr></thead><tbody>${p.steps.map(row).join('')}</tbody></table>`;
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
  return `<tr${rowCls ? ` class="${rowCls}"` : ''}><td>${itemName(r)} ${badges}<div class="small">${esc(details)}</div>${note}</td>
      <td class="num nowrap">${r.active ? '<span class="muted">–</span>' : `<b class="${r.gain > 0 ? 'good' : 'muted'}">${signed(r.gain)}</b>`}${worth}</td>
      ${priceCell(r)}${actions(r, metric)}</tr>`;
}

function kindCard(k, o, byValue, metric) {
  const rows = k.items.filter((r) => visible(r, o));
  const rule = `<p>${esc(k.rule)}</p>${k.assumed ? `<p><span class="badge warn">${esc(t('assumption'))}</span> ${esc(k.assumed)}</p>` : ''}`;
  const body = rows.length
    ? `<table><thead><tr><th>${esc(t('Item'))}</th><th class="num">${esc(t('Alone'))}</th><th class="num">${esc(t('Price'))}</th><th></th></tr></thead>
      <tbody>${rows.map((r) => kindRow(r, metric)).join('')}</tbody></table>`
    : `<p class="muted">${esc(t('Nothing for your level that you can get right now.'))}</p>`;
  return `<div class="card cons-card" data-kind="${esc(k.key)}"><h3>${esc(k.label)} ${help(rule)}${k.assumed ? ` <span class="badge warn"${hintAttr(k.assumed)}>${esc(t('assumption'))}</span>` : ''}</h3>
      ${body}${k.more ? `<p class="small muted cons-more">${esc(byValue ? t('… and {n} more that are worth less', { n: k.more }) : t('… and {n} more that add less', { n: k.more }))}</p>` : ''}</div>`;
}

// The set of one metric: what it brings for what it costs, which set it is, and its items.
function planSet(p, char, several) {
  const byValue = p.mode === 'value';
  const custom = p.mode === 'custom';
  const o = state.consumables;
  const buy = p.chosen.filter((r) => !r.active && (r.source === 'ah' || r.price > 0));
  const gain = `<span class="good">${signed(p.gain)} ${esc(p.unit)}</span>`;
  const facts = [
    p.unpriced ? esc(t('{n} without a price', { n: p.unpriced })) : '',
    (byValue || custom) && p.costPerHour ? `${t('{money} for an hour of fighting', { money: money(p.costPerHour) })}${byValue && p.budget ? ` ${t('of {budget} budget', { budget: money(p.budget) })}` : ''}` : '',
    p.active.length ? esc(t('already on you: {names}', { names: p.active.join(', ') })) : '',
  ].filter(Boolean).join(' · ');
  const current = custom ? 'custom' : o.set;
  return `<div class="cons-fight${several ? ' section' : ''}" id="cons-${esc(p.metric)}">
      <div class="headline"><div><p class="lead">${p.cost ? t('{gain} for {money}', { gain, money: money(p.cost) }) : gain}${several ? ` <span class="small muted">${esc(p.title)}</span>` : ''}
          ${help(byValue ? valueTerms(p) : fightTerms(p))}</p>${facts ? `<div class="small muted">${facts}</div>` : ''}</div>
        <span class="spacer"></span>
        <label class="field">${esc(t('Set'))}<select data-cons-set="${esc(p.metric)}">${selectOption('best', t('the strongest'), current)}${selectOption('value', t('best value per gold'), current)}${selectOption('custom', t('my own'), current)}</select></label>
        ${byValue ? `<label class="field"><span class="label">${esc(t('Gold per hour'))} ${help(esc(t('The most an hour of fighting may cost with the set. Empty: no limit, the list then runs on to the strongest set.')))}</span>
          <input type="number" data-cons-budget min="0" step="0.5" value="${esc(o.budget)}" placeholder="${esc(t('no limit'))}"></label>` : ''}
        ${buy.length ? listButton('consumables', buy.map((r) => r.id), t('the whole set')) : ''}</div>
      <div class="card cons-plan">${byValue ? valueTable(p) : setTable(p, char)}</div></div>`;
}

// Everything by group: the kinds of the fight, what restores health and mana, the buffs by stat.
function allGroups(d, o) {
  const groups = [];
  for (const p of (d.plans || [])) {
    for (const k of p.kinds) groups.push({ key: `${p.metric}-${k.key}`, label: d.plans.length > 1 ? `${k.label} (${p.unit})` : k.label, html: kindCard(k, o, p.mode === 'value', p.metric), part: 'fight' });
  }
  for (const g of d.categories) groups.push({ key: `restore-${g.key}`, label: g.label, html: groupCard(g, o), part: 'restore' });
  for (const g of d.buffs) if (o.allBuffs || g.relevant) groups.push({ key: `buff-${g.key}`, label: g.label, html: groupCard(g, o), part: 'buffs' });
  return groups;
}

function allPanel(d, o) {
  const groups = allGroups(d, o);
  const parts = { fight: t('For a fight'), restore: t('Restoring health and mana'), buffs: t('Buffs by stat') };
  const has = groups.some((g) => g.key === o.group || g.part === o.group);
  if (!has) o.group = groups[0]?.part || '';
  const one = groups.find((g) => g.key === o.group);
  const part = one ? one.part : o.group;
  const pill = (key, label, on) => `<button type="button" class="pill-btn${on ? ' active' : ''}" data-cons-group="${esc(key)}">${esc(label)}</button>`;
  const hidden = d.buffs.filter((g) => !g.relevant).length;
  return `<div class="slot-pills">${Object.entries(parts).filter(([key]) => groups.some((g) => g.part === key)).map(([key, label]) => pill(key, label, key === part)).join('')}
      <span class="spacer"></span>${help(pageTerms())}</div>
    <div class="slot-pills sub-pills">${pill(part, t('All'), !one)}${groups.filter((g) => g.part === part).map((g) => pill(g.key, g.label, g === one)).join('')}
      ${part === 'buffs' && hidden ? `<label class="check"><input type="checkbox" id="c-all" ${o.allBuffs ? 'checked' : ''}> ${esc(t('also buffs your class does not need'))}</label>` : ''}</div>
    <div class="cons-grid">${(one ? [one] : groups.filter((g) => g.part === part)).map((g) => g.html).join('')}</div>`;
}

export async function renderConsumables(token = nextRenderToken(), opts = {}) {
  if (!state.status) await loadStatus();
  if (!isCurrentRender(token)) return;
  if (!state.char) { content.innerHTML = emptyState(t('No character exported.'), 'connection', t('Open setup')); return; }
  await ensureConsumablePrefs();
  if (!isCurrentRender(token)) return;
  const o = state.consumables;
  const char = state.char;
  const again = () => renderConsumables();
  const tab = o.tab === 'all' ? 'all' : 'set';
  const extra = `<label>${esc(t('Items per category'))}<input type="number" id="c-top" min="1" max="20" value="${o.top}"></label>
      <label class="check"><input type="checkbox" id="c-available" ${o.onlyAvailable ? 'checked' : ''}> ${esc(t('only what you can get now'))}</label>`;
  setTabs([{ key: 'set', label: t('Fight set') }, { key: 'all', label: t('All by value') }], tab, (key) => { o.tab = key; saveView(); renderConsumables(); });
  const savedScroll = opts.preserveScroll ? content.scrollTop : null;
  if (savedScroll === null) content.innerHTML = `${fightBar({ basic: true, extra })}<div id="c-body">${loading(t('Looking for consumables for your level …'))}</div>`;
  else $('#c-body')?.classList.add('busy');
  const d = await loadConsumables(char);
  if (!isCurrentRender(token)) return;
  if (!d.error) for (const p of (d.plans || [])) lastPlans.set(planKey(char, p.metric), p);
  if (savedScroll !== null) content.innerHTML = `${fightBar({ basic: true, extra })}<div id="c-body"></div>`;
  bindFightBar(again);
  const save = (field, parse) => (e) => { o[field] = parse(e.target); saveView(); again(); };
  $('#c-top').addEventListener('change', save('top', (el) => Math.min(20, Math.max(1, Number(el.value) || 5))));
  $('#c-available').addEventListener('change', save('onlyAvailable', (el) => el.checked));
  const body = $('#c-body');
  if (d.error) { body.innerHTML = errorBox(d.error); return; }
  const recipeNotice = d.recipesScanned ? '' : `<div class="notice small">${t('Open your profession windows once in the game and type <code>/reload</code>, then the page also knows what you can craft.')}</div>`;
  const plans = d.plans || [];
  const set = plans.length ? plans.map((p) => planSet(p, char, plans.length > 1)).join('')
    : `<div class="notice small">${esc(t('No consumables for a fight: {why}', { why: d.planNote || '' }))}</div>`;
  body.innerHTML = `${staleNote()}${tab === 'set' ? set : `${recipeNotice}${allPanel(d, o)}`}${renderExcludedConsumablesPanel(state.consumablePrefs)}
    <p class="small muted">${esc([t('Level {level}', { level: d.level }), d.scanDate ? t('AH scan {date}', { date: d.scanDate }) : ''].filter(Boolean).join(' · '))}</p>`;
  $('#c-all')?.addEventListener('change', save('allBuffs', (el) => el.checked));
  if (savedScroll !== null) content.scrollTop = savedScroll;
  hydrateIcons();
  renderCart(token);
}

const refresh = () => renderConsumables(nextRenderToken(), { preserveScroll: true });

// ---------- Changing the set ----------

async function chooseSet(value) {
  const char = state.char;
  const o = state.consumables;
  if (value === 'custom') {
    // The user's own set starts as the one on the page.
    for (const [key, p] of lastPlans) {
      if (key.startsWith(`${char}:`)) state.consumablePrefs = (await api.setConsumableSelection(char, p.metric, p.chosen.map((r) => r.id))) || emptyConsumablePrefs();
    }
  } else {
    o.set = value === 'value' ? 'value' : 'best';
    saveView();
    if (hasCustomForChar(state.consumablePrefs, char)) {
      for (const key of [...recentlyOff.keys()]) if (key.startsWith(`${char}:`)) recentlyOff.delete(key);
      state.consumablePrefs = (await api.clearConsumableSelection(char, '')) || emptyConsumablePrefs();
    }
  }
  await refresh();
}

async function toggleItem(metric, itemId, on) {
  const char = state.char;
  const key = planKey(char, metric);
  const plan = lastPlans.get(key);
  const byId = planItemMap(plan);
  const prefs = await ensureConsumablePrefs();
  const existing = prefs.selections?.[char]?.[metric];
  let ids = Array.isArray(existing) ? [...existing] : (plan?.chosen || []).map((r) => r.id);
  if (!recentlyOff.has(key)) recentlyOff.set(key, new Map());
  const offMap = recentlyOff.get(key);
  if (on) {
    // An item takes its place from whatever shares it: two flasks do not work together.
    const slots = new Set(byId.get(itemId)?.slots || []);
    ids = ids.filter((id) => {
      if (id === itemId) return false;
      const other = byId.get(id);
      const conflicts = (other?.slots || []).some((s) => slots.has(s));
      if (conflicts && other) offMap.set(id, other);
      return !conflicts;
    });
    ids.push(itemId);
  } else {
    const row = byId.get(itemId);
    if (row) offMap.set(itemId, row);
    ids = ids.filter((id) => id !== itemId);
  }
  state.consumablePrefs = (await api.setConsumableSelection(char, metric, ids)) || emptyConsumablePrefs();
  await refresh();
}

content.addEventListener('change', (e) => {
  if (state.page !== 'consumables' || !state.char) return;
  if (e.target.matches('[data-cons-set]')) chooseSet(e.target.value);
  if (e.target.matches('[data-cons-budget]')) {
    state.consumables.budget = Number(e.target.value) > 0 ? String(Number(e.target.value)) : '';
    saveView();
    renderConsumables();
  }
});

content.addEventListener('click', async (e) => {
  if (state.page !== 'consumables' || !state.char) return;
  const toggle = e.target.closest('[data-cons-toggle]');
  if (toggle) { await toggleItem(toggle.dataset.metric, Number(toggle.dataset.itemId), toggle.dataset.consToggle === 'on'); return; }
  const group = e.target.closest('[data-cons-group]');
  if (group) { state.consumables.group = group.dataset.consGroup; saveView(); await refresh(); return; }
  const out = e.target.closest('[data-exclude-consumable]');
  if (out) { state.consumablePrefs = (await api.excludeConsumable(Number(out.dataset.excludeConsumable))) || emptyConsumablePrefs(); await refresh(); return; }
  const back = e.target.closest('[data-include-consumable]');
  if (back) { state.consumablePrefs = (await api.includeConsumable(Number(back.dataset.includeConsumable))) || emptyConsumablePrefs(); await refresh(); return; }
  if (e.target.closest('[data-reset-excluded-consumables]')) {
    e.preventDefault();
    state.excludedConsumablesPanelOpen = false;
    state.consumablePrefs = (await api.resetExcludedConsumables()) || emptyConsumablePrefs();
    await refresh();
  }
});

content.addEventListener('toggle', (e) => {
  if (e.target?.matches?.('[data-excluded-consumables-panel]')) {
    state.excludedConsumablesPanelOpen = e.target.open;
  }
}, true);
