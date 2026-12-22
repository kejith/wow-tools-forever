// The shopping list at the right edge of the pages that tell you what to buy: every upgrade and consumable on
// the character's lists, the sum against the gold of the character, and one button that sends all of it into
// the game. The button in the top bar opens and closes it; in a narrow window it lies over the page.
import { $, currentCharacter, esc, help, hintAttr, isCurrentRender, itemIcon, money, num, nextRenderToken, quality, saveView, shoppingConfigFor, state } from '../core.js';
import { mark, t } from '../i18n.js';
import { LISTS, listEntries, listItems, loadLists, onListChange, putOnList, resetList, sendLists, setList } from './shopping.js';

const PAGES = new Set(['home', 'character', 'upgrades', 'consumables']);
const NARROW = 1240; // below it the list would squeeze the page
const box = $('#cart');
const toggle = $('#cart-toggle');
let over = false; // open in a narrow window: not remembered, it covers the page
let loadedFor = '';

const narrow = () => window.innerWidth < NARROW;
const isOpen = () => (narrow() ? over : state.cart.open);
const title = (list) => (list === 'upgrades' ? t('Upgrades') : t('Consumables'));

function row(e) {
  const qty = e.list === 'consumables'
    ? `<input type="number" class="cart-qty" data-cart-qty="${e.id}" min="1" max="999" value="${esc(e.qty)}" aria-label="${esc(t('Quantity of {name}', { name: e.name }))}">` : '';
  return `<li>${itemIcon(e.id, e.quality)}<span class="cart-name"><span class="${quality(e.quality)}">${esc(e.name)}</span></span>${qty}
    <span class="cart-price">${e.price ? money(e.price * e.qty) : `<span class="muted"${hintAttr(t('Nobody had listed it at the last AH scan.'))}>–</span>`}</span>
    <button type="button" class="cart-x" data-cart-remove="${e.id}" data-cart-list="${e.list}" aria-label="${esc(t('Take {name} off the list', { name: e.name }))}">×</button></li>`;
}

function section(list, entries) {
  if (!entries.length) return '';
  const custom = shoppingConfigFor(state.char, list).mode === 'custom';
  const how = custom
    ? `<button type="button" class="link small" data-cart-reset="${list}"${hintAttr(t('Drops your changes: the app fills this part with its recommendation again.'))}>${esc(t('Back to the recommendation'))}</button>`
    : `<span class="small muted">${esc(t('recommended'))}</span>`;
  return `<div class="cart-part"><div class="cart-head"><b>${esc(title(list))}</b><span class="spacer"></span>${how}</div>
    <ul>${entries.map(row).join('')}</ul></div>`;
}

function draw() {
  const usable = PAGES.has(state.page) && Boolean(state.char);
  const open = usable && isOpen();
  const count = usable ? LISTS.reduce((n, list) => n + Object.keys(listItems(list)).length, 0) : 0;
  toggle.hidden = !usable;
  toggle.innerHTML = `${esc(t('Shopping list'))} <span class="count">${count}</span>`;
  toggle.classList.toggle('on', open);
  toggle.setAttribute('aria-expanded', String(open));
  box.hidden = !open;
  if (!open) return;
  const parts = LISTS.map((list) => [list, listEntries(list)]);
  const all = parts.flatMap(([, entries]) => entries);
  const sum = all.reduce((n, e) => n + e.price * e.qty, 0);
  const unpriced = all.filter((e) => !e.price).length;
  const gold = currentCharacter()?.money;
  const ready = state.ingame?.addon?.ready !== false;
  const notice = state.shoppingNotice[state.char];
  const broken = parts.filter(([list]) => shoppingConfigFor(state.char, list).mode !== 'custom').length;
  const empty = loadedFor !== state.char && broken
    ? `<p class="muted small">${esc(t('Loading the recommendation …'))}</p>`
    : `<p class="muted small">${esc(t('Nothing on the list yet. “+ List” in a row puts an item here.'))}</p>`;
  box.innerHTML = `<div class="cart-title"><h2>${esc(t('Shopping list'))}
      ${help(esc(t('What you want to buy with this character. As long as you change nothing, it holds what the app recommends. Items you add or remove stay that way until you go back to the recommendation.')))}</h2>
      <button type="button" class="cart-x" data-cart-close aria-label="${esc(t('Close'))}">×</button></div>
    <div class="cart-body">${parts.map(([list, entries]) => section(list, entries)).join('') || empty}</div>
    <div class="cart-foot">
      <div class="cart-sum"><span>${esc(t('Total'))}</span><b>${money(sum)}</b></div>
      ${unpriced ? `<div class="small muted">${esc(t('{n} without a price', { n: num(unpriced) }))}</div>` : ''}
      ${gold != null ? `<div class="small ${sum > gold ? 'warn-text' : 'muted'}">${t(sum > gold ? mark('You have {money}, that is not enough.') : mark('You have {money}.'), { money: money(gold) })}</div>` : ''}
      <button type="button" class="primary" data-cart-send ${ready ? '' : 'disabled'}>${esc(t('Send to the game'))}</button>
      <div class="small muted">${notice ? `<span class="dot ${esc(notice.cls)}"></span> ${esc(notice.text)}`
    : ready ? t('Then type <code>/reload</code> in the game. The addon finds the items in the auction house.')
      : esc(t('Update the WoW Tools Forever addon on the page “Setup” first.'))}</div>
    </div>`;
}

// Draws the list for the open page; with wait it first loads what the recommendation is made of.
export async function renderCart(token = nextRenderToken(), { wait = true } = {}) {
  draw();
  if (!wait || !PAGES.has(state.page) || !state.char) return;
  const char = state.char;
  if (!await loadLists(char, token) || !isCurrentRender(token)) return;
  loadedFor = char;
  draw();
}

onListChange(draw);

function setOpen(open) {
  if (narrow()) over = open;
  else { state.cart.open = open; saveView(); }
  draw();
}
toggle.addEventListener('click', () => setOpen(!isOpen()));
window.addEventListener('resize', () => { if (box.hidden === isOpen()) draw(); });

box.addEventListener('click', async (e) => {
  if (e.target.closest('[data-cart-close]')) { setOpen(false); return; }
  const remove = e.target.closest('[data-cart-remove]');
  if (remove) { await putOnList(remove.dataset.cartList, { [remove.dataset.cartRemove]: 1 }, false); return; }
  const reset = e.target.closest('[data-cart-reset]');
  if (reset) { await resetList(reset.dataset.cartReset); return; }
  const send = e.target.closest('[data-cart-send]');
  if (send) {
    send.disabled = true;
    send.textContent = t('Sending …');
    await sendLists();
  }
});

box.addEventListener('change', async (e) => {
  const input = e.target.closest('[data-cart-qty]');
  if (!input) return;
  const items = listItems('consumables');
  items[input.dataset.cartQty] = Math.max(1, Math.min(999, Math.round(Number(input.value) || 1)));
  await setList('consumables', items);
});
