// The overview of the Gold per hour page: the session with its buttons, where the gold comes from, the last
// sessions and the wealth of the account. Every box leads to its detail page (VIEWS).
import { esc, help, money, num, rowMenu, state, th } from '../../core.js';
import { mark, t } from '../../i18n.js';
import {
  activeCategories, catColor, catLabel, duration, gphChart, gphRequestState, gphSignedMoney, rate, sessionCatLabel, sessionKey, shareBar,
} from './shared.js';

// The detail pages behind the boxes, by the value of state.gph.view.
export const VIEWS = {
  session: mark('Sessions'),
  rates: mark('Per hour: gold, XP, honor, reputation'),
  wealth: mark('Wealth'),
  history: mark('Farm spots, mobs and drops'),
  ah: mark('Auction House'),
  cashflow: mark('Income & expenses'),
  settings: mark('Settings'),
};

const LAST = 5; // sessions and characters in their boxes

const open = (view, label) => `<button type="button" class="link small" data-gph-view="${view}">${esc(label)}</button>`;
const box = (title, body, links = '', cls = '') => `<div class="card gph-box${cls ? ` ${cls}` : ''}">${title ? `<h2 class="heading">${title}<span class="spacer"></span></h2>` : ''}${body}${links ? `<div class="gph-links">${links}</div>` : ''}</div>`;

function sessionBox(d, installed) {
  const c = d.current;
  const off = installed ? '' : ' disabled';
  const button = (action, label, cls) => `<button type="button" class="${cls}" data-action="gph-${action}"${off}>${esc(label)}</button>`;
  const started = c.elapsed > 0 || c.total > 0 || c.runningAtSave;
  const buttons = c.runningAtSave
    ? button('stop', t('Pause'), 'primary') + button('reset', t('Finish'), 'ghost')
    : button('start', started ? t('Continue') : t('Start'), 'primary') + (started ? button('reset', t('Finish'), 'ghost') : '');
  const info = help(t('Takes effect at the next <code>/reload</code>. In the game it is immediate: <code>/gph start</code>, <code>/gph stop</code>, the buttons of the window. “Finish” moves the session into the list of sessions.'));
  const facts = [duration(c.elapsed), c.runningAtSave ? t('was running when saved') : t('paused'), c.name || c.zones?.[0]?.zone || ''].filter(Boolean).join(', ');
  const menu = rowMenu(`${started ? `<button type="button" data-gph-view="session">${esc(t('Items, zones and name of the session'))}</button>` : ''}
    <button type="button" data-gph-view="rates">${esc(t('XP, honor and reputation'))}</button>`);
  const head = started
    ? `<div><p class="lead">${c.perHour ? `${rate(c.perHour)} <span class="small muted">${esc(t('per hour'))}</span>` : money(c.total)} ${info}</p><div class="small muted">${c.perHour ? `${money(c.total)} · ` : ''}${esc(facts)}</div></div>`
    : `<div><p class="lead">${esc(t('No session is running'))} ${info}</p><div class="small muted">${esc(t('Loot, sales and wealth are recorded all the same.'))}</div></div>`;
  return box('', `<div class="headline">${head}<span class="spacer"></span><div class="row">${buttons}${menu}</div></div>
      ${started ? gphChart(c.samples) : ''}${gphRequestState(d)}`, '', 'gph-live');
}

function sourcesBox(d) {
  const c = d.current;
  const cats = activeCategories(c.categories).filter((k) => c.categories[k].gold > 0);
  const links = open('history', t('Farm spots, mobs and drops'));
  if (cats.length) {
    return box(`${esc(t('Where the gold comes from'))} <span class="small muted">${esc(t('this session'))}</span>`, `<table class="compact"><thead><tr>${th([t('Source')], [t('Gold'), 'num'], [t('per hour'), 'num'])}</tr></thead><tbody>
      ${cats.map((k) => `<tr><td><span class="cat-dot" style="background:${catColor(k)}"></span> ${esc(catLabel(k))}</td><td class="num">${money(c.categories[k].gold)}</td><td class="num">${rate(c.categories[k].perHour)}</td></tr>`).join('')}</tbody></table>`, links);
  }
  const p = d.periods?.days30 || {};
  const month = Object.entries(p.lootByCat || {}).filter(([, v]) => v > 0).sort(([, a], [, b]) => b - a);
  return box(`${esc(t('Where the gold comes from'))} <span class="small muted">${esc(t('last 30 days'))}</span>`, month.length ? `<table class="compact"><thead><tr>${th([t('Source')], [t('Gold'), 'num'], [t('Share')])}</tr></thead><tbody>
    ${month.map(([k, v]) => `<tr><td><span class="cat-dot" style="background:${catColor(k)}"></span> ${esc(catLabel(k))}</td><td class="num">${money(v)}</td><td>${shareBar(p.lootTotal ? (v / p.lootTotal) * 100 : 0)}</td></tr>`).join('')}</tbody></table>`
    : `<p class="muted small">${esc(t('Nothing looted yet.'))}</p>`, links);
}

function lastSessionsBox(d, day) {
  const last = d.history.slice(0, LAST);
  const name = (h) => h.name || h.zones.slice(0, 2).map((z) => z.zone).join(', ') || sessionCatLabel(h.category || '');
  return box(esc(t('Last sessions')), last.length ? `<table class="compact"><thead><tr>${th([t('Session')], [t('Duration'), 'num'], [t('per hour'), 'num'])}</tr></thead><tbody>
    ${last.map((h) => `<tr class="home-row" data-gph-session="${esc(sessionKey(h))}"><td>${esc(name(h))} <span class="small muted">${esc(day(h.started || h.archived))}</span></td>
      <td class="num">${duration(h.elapsed)}</td><td class="num">${rate(h.perHour)}</td></tr>`).join('')}</tbody></table>`
    : `<p class="muted small">${esc(t('No finished session yet. “Finish” puts the current one here.'))}</p>`,
  last.length ? open('session', d.history.length > LAST ? t('All {n} sessions', { n: num(d.history.length) }) : t('Details of the sessions')) : '');
}

function wealthBox(d) {
  const w = d.wealth || {};
  const chars = (w.chars || []).slice(0, LAST);
  const rest = (w.chars || []).length - chars.length;
  const ah = d.auctionHouse?.summary?.days7 || {};
  const net = d.periods?.days7?.net || 0;
  const line = (label, value, view) => `<tr class="home-row" data-gph-view="${view}"><td>${esc(label)}</td><td class="num">${value}</td></tr>`;
  return box(esc(t('Wealth')), `<p class="lead">${money(w.total || 0)} <span class="small muted">${gphSignedMoney(w.deltas?.week)} ${esc(t('in 7 days'))}</span></p>
    <table class="compact"><tbody>${chars.map((c) => line(c.name, money(c.money), 'wealth')).join('')}
      ${rest > 0 ? line(t('{n} more characters', { n: rest }), '', 'wealth') : ''}
      ${line(t('Auction house sales, 7 days ({n})', { n: num(ah.sales || 0) }), money(ah.net || 0), 'ah')}
      ${line(t('Income minus expenses, 7 days'), gphSignedMoney(net), 'cashflow')}</tbody></table>`,
  open('wealth', t('Wealth over time')) + open('ah', t('Auction House')) + open('cashflow', t('Income & expenses')));
}

export function renderOverview(d, installed, day) {
  return `<div class="gph-board">${sessionBox(d, installed)}${sourcesBox(d)}${lastSessionsBox(d, day)}${wealthBox(d)}</div>`;
}

export const detailHead = (view) => `<div class="row gph-detail-head"><button type="button" class="ghost small" data-gph-view="">← ${esc(t('Overview'))}</button><h2 class="heading">${esc(t(VIEWS[view]))}</h2></div>`;
