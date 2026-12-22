// Page "Home": what to do next with the selected character, by occasion: how ready it is for the next evening,
// what costs nothing, what brings the most for its gold, and the consumables of the next fight. It computes
// nothing itself: it asks the same bridge commands as the pages, with the same fight and options.
import { $, ago, api, cached, classColor, content, emptyState, errorBox, esc, help, hintAttr, hydrateIcons, isCurrentRender, itemIcon, loading, money, nextRenderToken, quality, resetTips, saveView, selectChar, signed, snapshotHealth, staleNote, state, th, tipAttr, unitOf } from '../core.js';
import { t } from '../i18n.js';
import { renderCart } from './cart.js';
import { loadEnchants } from './enchants.js';
import { fightText } from './fight.js';
import { checkLabel, checkTarget, loadPrep } from './prep.js';
import { openUpgrade } from './upgrades/ah.js';
import { listButton, loadAltGear, loadConsumables, loadUpgrades } from './shopping.js';

const SHOW = 5; // rows of "Brings the most for its gold"
const TOME = 18600; // the item whose icon stands for the trainer: the tome of the Rotations page

// Problems that keep the app from working at all, as [class, text]. Empty when the setup is fine.
export function setupIssues() {
  const s = state.status;
  if (!s) return [];
  const out = [];
  if (!s.wowFound) out.push(['bad', t('The game folder is not found.')]);
  else {
    if (!state.addon?.installed) out.push(['bad', t('The WoW Tools Forever addon is not installed.')]);
    else if (state.addon.source && !state.addon.upToDate && !state.addon.ahead) out.push(['warn', t('The WoW Tools Forever addon can be updated.')]);
    if (!(s.characters || []).some((c) => !c.error)) out.push(['bad', t('No character exported yet. Log in and type <code>/wtf sync</code>.')]);
    if (!s.auctionator || s.auctionator.error) out.push(['warn', t('No Auctionator data')]);
  }
  return out;
}

// ---------- The answers ----------

const usable = (r) => (r.status === 'fulfilled' && r.value && !r.value.error ? r.value : null);

async function loadAnswers(char) {
  const alts = (state.status.characters || []).filter((c) => !c.error).length > 1;
  const asked = {
    prep: loadPrep(char), upgrades: loadUpgrades(char), enchants: loadEnchants(char), consumables: loadConsumables(char),
    trainer: cached(`trainer:${char}`, () => api.bridge('trainer', { char })),
    alts: alts ? loadAltGear(char) : Promise.resolve(null),
  };
  const settled = await Promise.allSettled(Object.values(asked));
  return Object.fromEntries(Object.keys(asked).map((key, i) => [key, usable(settled[i])]));
}

// {id, quality, name, sub, tip, compareTip, gain, price, where, go}: gear of the character's own, of its alts
// (the best piece per slot that can be sent) and the trainer.
function freeSteps({ upgrades, alts, trainer }) {
  const own = (upgrades?.package?.items || []).filter((c) => !c.price && c.gain > 0 && !(alts && c.owner))
    .map((c) => ({ ...c, sub: c.slotName, where: c.where, go: 'upgrades' }));
  const sent = (alts?.rows || []).filter((c) => c.transferable && c.best && c.gain > 0)
    .map((c) => ({ ...c, sub: c.slotName, where: t('from {name}', { name: c.from }), go: 'upgrades' }));
  const steps = [...own, ...sent].sort((a, b) => b.gain - a.gain);
  const ranks = trainer?.ranks || [];
  if (ranks.length) {
    const names = ranks.slice(0, 3).map((r) => `${r.name} ${t('rank {n}', { n: r.rank })}`).join(', ');
    steps.push({ id: TOME, quality: 1, name: ranks.length === 1 ? t('Learn 1 new spell rank') : t('Learn {n} new spell ranks', { n: ranks.length }), sub: ranks.length > 3 ? `${names} ${t('+{n} more', { n: ranks.length - 3 })}` : names,
      gain: trainer.total || 0, where: t('at the trainer') });
  }
  return steps;
}

// Purchases by gain per gold; an enchant is bought on its own tab, because its price is that of its reagents.
function paidSteps({ upgrades, enchants }) {
  const gear = (upgrades?.package?.items || []).filter((c) => c.price > 0 && c.gain > 0).map((c) => ({ ...c, sub: c.slotName, go: 'upgrades' }));
  const ench = (enchants?.slots || []).flatMap((s) => {
    const best = (s.candidates || []).filter((c) => c.cost > 0 && c.gain > 0 && !c.current).sort((a, b) => b.gain / b.cost - a.gain / a.cost)[0];
    return best ? [{ name: best.name, id: best.itemId || best.reagents?.[0]?.id, quality: best.quality || 1, sub: `${s.slotName}, ${t('Enchant')}`, gain: best.gain, price: best.cost, go: 'character:ench', enchant: true }] : [];
  });
  return [...gear, ...ench].sort((a, b) => b.gain / b.price - a.gain / a.price);
}

// ---------- The sections ----------

function step(x, most) {
  const icon = x.id ? itemIcon(x.id, x.quality, 'md') : '<span class="icon md empty"></span>';
  const last = x.price ? `<td class="num">${money(x.price)}</td><td class="num list-col">${x.enchant ? `<button type="button" class="ghost add-btn" data-go="${x.go}">${esc(t('Details'))}</button>` : listButton('upgrades', x.id, x.name)}</td>`
    : `<td class="num muted" colspan="2">${esc(x.where || '')}</td>`;
  return `<tr${x.go ? ` class="home-row" data-go="${x.go}" data-go-row="${esc(`${x.slotName || ''}:${x.id || ''}`)}"` : ''}>
      <td><span class="step">${icon}<span><span class="${x.id ? quality(x.quality) : ''}"${tipAttr(x.tip, x.compareTip)}>${esc(x.name)}</span><small>${esc(x.sub || '')}</small></span></span></td>
      <td>${x.gain > 0 ? `<div class="gain"><b>${signed(x.gain)}</b><div class="bar"><span style="width:${Math.round((x.gain / most) * 100)}%"></span></div></div>`
    : `<span class="muted small"${hintAttr(t('The combat model sees no gain in them for your rotation. They can still be useful.'))}>${esc(t('no gain in the model'))}</span>`}</td>${last}</tr>`;
}

function steps(title, list, unit, most, { more = '', info = '' } = {}) {
  if (!list.length) return '';
  return `<div class="section"><h2>${esc(title)} ${info ? help(esc(info)) : ''}<span class="spacer"></span>${more}</h2>
    <table class="steps-table"><thead><tr><th>${esc(t('Step'))}</th><th>${esc(unit)}</th><th class="num" colspan="2"></th></tr></thead><tbody>${list.map((x) => step(x, most)).join('')}</tbody></table></div>`;
}

function readiness(prep) {
  if (!prep?.checks?.length) return '';
  const open = prep.checks.filter((c) => c.status !== 'ok');
  const chip = (c) => `<button type="button" class="check-chip" data-go="${esc(checkTarget(c.key))}"${hintAttr(c.detail)}><span class="dot ${esc(c.status)}"></span>${esc(checkLabel(c.key))}</button>`;
  return `<p class="lead">${esc(t('{n}% ready for the next dungeon or raid evening', { n: prep.percent }))}</p>
    ${open.length ? `<div class="check-chips"><span class="small muted">${esc(t('{open} of {n} checks are open:', { open: open.length, n: prep.checks.length }))}</span>${open.map(chip).join('')}</div>`
    : `<div class="small muted">${esc(t('All {n} checks are met.', { n: prep.checks.length }))}</div>`}`;
}

function nextFight(d) {
  const plan = d?.plans?.[0];
  if (!plan || !(plan.gain > 0) || !plan.chosen.length) return '';
  const buy = plan.chosen.filter((r) => !r.active && (r.source === 'ah' || r.price > 0));
  return `<div class="section"><h2>${esc(t('For the next fight'))}</h2>
    <div class="card fight-set"><span class="set-icons">${plan.chosen.map((r) => `<span${hintAttr(`${r.name}: ${signed(r.adds)}`)}>${itemIcon(r.id, r.quality, 'md')}</span>`).join('')}</span>
      <span><button type="button" class="link" data-go="consumables">${esc(plan.mode === 'custom' ? t('Your set, {n} consumables', { n: plan.chosen.length }) : t('Best set, {n} consumables', { n: plan.chosen.length }))}</button>
        <small>${esc(fightText(state.fight, true))}</small></span>
      <b class="good">${signed(plan.gain)} ${esc(plan.unit)}</b><span class="spacer"></span>
      ${plan.cost ? money(plan.cost) : ''}${buy.length ? listButton('consumables', buy.map((r) => r.id), t('the whole set')) : ''}</div></div>`;
}

function advice(a) {
  const unit = unitOf(a.upgrades?.engine?.metric || a.enchants?.metric);
  const free = freeSteps(a);
  const paid = paidSteps(a);
  const most = Math.max(1, ...[...free, ...paid.slice(0, SHOW)].map((x) => x.gain));
  const missing = [['upgrades', t('Upgrades')], ['enchants', t('Enchants')], ['consumables', t('Consumables')], ['prep', t('Prep')]].filter(([key]) => !a[key]).map(([, label]) => label);
  const all = `<button type="button" class="ghost small" data-go="upgrades">${esc(t('All upgrades'))}</button>`;
  const body = steps(t('Costs nothing'), free, unit, most)
    + steps(t('Brings the most for its gold'), paid.slice(0, SHOW), unit, most, { more: all, info: t('Gear within your budget and enchants, by what they add for each gold. Gains overlap a little; the real total can be smaller.') })
    + nextFight(a.consumables);
  return `${readiness(a.prep)}${body || `<p class="muted">${esc(t('Nothing to improve with the prices of the last scan.'))}</p>`}
    ${missing.length ? `<p class="muted small">${esc(t('Not available: {names}', { names: missing.join(', ') }))}</p>` : ''}`;
}

// ---------- The account ----------

function roster() {
  const chars = (state.status.characters || []).filter((c) => !c.error);
  if (chars.length < 2) return '';
  const rows = chars.map((c) => `<tr class="char-row${c.key === state.char ? ' active' : ''}" data-char-select="${esc(c.key)}">
      <td><span class="dot ${snapshotHealth(c.updated)}"></span> <b style="color:${classColor(c.classFile)}">${esc(c.name)}</b></td>
      <td>${esc(c.level)} ${esc(c.class || '')}</td><td class="num">${money(c.money)}</td><td>${esc(c.zone || '')}</td><td>${esc(ago(c.updated))}</td></tr>`).join('');
  const total = chars.reduce((n, c) => n + (c.money || 0), 0);
  return `<div class="section"><h2>${esc(t('Characters'))} <span class="muted small">${esc(t('{n} characters', { n: chars.length }))} · ${money(total)}</span></h2>
    <table class="compact"><thead><tr>${th([t('Character')], [t('Level/class')], [t('Gold'), 'num'], [t('Zone')], [t('Snapshot')])}</tr></thead><tbody>${rows}</tbody></table></div>`;
}

export async function renderHome(token = nextRenderToken()) {
  if (!state.status) return;
  if (state.status.error) { content.innerHTML = errorBox(state.status.error); return; }
  const issues = setupIssues();
  const worst = issues.some(([cls]) => cls === 'bad') ? 'bad' : 'warn';
  const setup = issues.length ? `<div class="notice setup-note"><span class="dot ${worst}"></span>
      <span>${issues.map(([, text]) => text).join(' ')}</span>
      <button type="button" class="${worst === 'bad' ? 'primary' : 'ghost'} small" data-goto="connection">${esc(t('Open setup'))}</button></div>` : '';
  const char = (state.status.characters || []).find((c) => c.key === state.char);
  if (!char || char.error) {
    content.innerHTML = `${setup}${setup ? '' : emptyState(t('No character exported yet. Log in and type <code>/wtf sync</code>.').replace(/<[^>]+>/g, ''), 'connection', t('Open setup'))}${roster()}`;
    return;
  }
  content.innerHTML = `${setup}${staleNote()}<div id="home-steps">${loading(t('Comparing gear, enchants and consumables …'))}</div>${roster()}`;
  const answers = await loadAnswers(state.char);
  if (!isCurrentRender(token)) return;
  resetTips();
  $('#home-steps').innerHTML = advice(answers);
  hydrateIcons();
  renderCart(token);
}

content.addEventListener('click', (e) => {
  if (state.page !== 'home' || e.target.closest('[data-list-ids]')) return;
  const target = e.target.closest('[data-go]');
  if (target) {
    const [page, tab] = target.dataset.go.split(':');
    if (page === 'character' && tab) state.character.tab = tab;
    if (page === 'upgrades') openUpgrade(target.dataset.goRow);
    saveView();
    window.__showPage?.(page);
    return;
  }
  const charRow = e.target.closest('[data-char-select]');
  if (charRow) selectChar(charRow.dataset.charSelect);
});
