// Page "Gold per hour": one overview (session, sources, last sessions, wealth) whose boxes lead to the detail
// pages: sessions, per hour, wealth, farm spots, auction house, income and expenses, the addon's settings.
// GoldPerHourDB is account-wide.
import { $, ago, api, cached, content, errorBox, esc, help, isCurrentRender, loadStatus, loading, nextRenderToken, resetTips, saveView, shortDay, state, when } from '../core.js';
import { t } from '../i18n.js';
import { addonNote } from './connection.js';
import { renderRatesTab } from './gph/rates.js';
import { renderAhTab, renderCashflowTab, renderHistoryTab, renderSessionTab, renderWealthTab } from './gph/tabs.js';
import { VIEWS, detailHead, renderOverview } from './gph/overview.js';
import { gphFormSettings, gphSettingsCard } from './gph/settings.js';

export async function renderGoldPerHour(token = nextRenderToken()) {
  if (!state.status) await loadStatus();
  if (!isCurrentRender(token)) return;
  const a = state.gphAddon;
  if (!state.cache.has('goldperhour')) content.innerHTML = loading(t('Loading GoldPerHour …'));
  const d = await cached('goldperhour', () => api.bridge('goldperhour'));
  if (!isCurrentRender(token)) return;
  resetTips();
  if (d.error) { content.innerHTML = errorBox(d.error); return; }
  const top = [];
  if (!a.installed || !a.upToDate || a.lastInstall) top.push(addonNote(a));
  if (state.gph.notice) top.push(`<div class="notice">${state.gph.notice}</div>`);
  if (!d.found) {
    content.innerHTML = `${top.join('')}<div class="notice">${esc(t('No GoldPerHour data yet.'))} ${a.installed
      ? t('Type <code>/reload</code> in the game, then <code>/gph</code> opens the window. WoW saves the values at every /reload and logout.')
      : esc(t('Install the addon first.'))}</div>${gphSettingsCard(d)}`;
    return;
  }

  const g = state.gph;
  if (g.view && !VIEWS[g.view]) g.view = '';
  const saved = d.updated || d.modified;
  const detail = {
    session: () => renderSessionTab(d, a), rates: () => renderRatesTab(d, a), wealth: () => renderWealthTab(d), history: () => renderHistoryTab(d),
    ah: () => renderAhTab(d), cashflow: () => renderCashflowTab(d), settings: () => gphSettingsCard(d),
  }[g.view];
  const meta = `<div class="page-meta">${esc(t('As of the last save {when} ({ago})', { when: when(saved), ago: ago(saved) }))}
      ${help(t('WoW writes the values only on <code>/reload</code> or logout; a running session keeps counting in the game.'))}<span class="spacer"></span>${
    g.view ? '' : `<button type="button" class="ghost small" data-gph-view="settings">${esc(t('Settings'))}</button>`}</div>`;
  const day = (ts) => (ts ? shortDay(new Date(ts * 1000).toLocaleDateString('sv-SE')) : '');
  content.innerHTML = `${top.join('')}${meta}${detail ? `${detailHead(g.view)}${detail()}` : renderOverview(d, a.installed, day)}`;
}

// Opens a detail page, or the overview with ''.
async function openView(view) {
  state.gph.view = view;
  state.gph.notice = null;
  await renderGoldPerHour();
  content.scrollTop = 0;
}

async function gphAction(action, button) {
  if (action === 'gph-reset' && !confirm(t('Finish the session at the next /reload? It then moves into the list of sessions.'))) return;
  if (action === 'gph-resetglobal' && !confirm(t('Reset the Global (always-on) tracker at the next /reload?'))) return;
  button.disabled = true;
  let result;
  if (action === 'gph-clear') result = await api.gphClearRequest();
  else if (action === 'gph-save') result = await api.gphRequest({ settings: gphFormSettings() });
  else result = await api.gphRequest({ action: action.slice(4) });
  if (result.error) {
    state.gph.notice = `<span class="loss">${esc(result.error)}</span>`;
    await renderGoldPerHour();
    return;
  }
  state.gph.notice = action === 'gph-clear' ? esc(t('Request withdrawn.'))
    : t('Sent. Type <code>/reload</code> in the game so the addon runs the request.');
  state.gphAddon = await api.addonInfo('goldperhour');
  await renderGoldPerHour();
}

content.addEventListener('click', async (e) => {
  const button = e.target.closest('button[data-action^="gph-"]');
  if (button) { gphAction(button.dataset.action, button); return; }
  if (state.page !== 'goldperhour') return;
  const view = e.target.closest('[data-gph-view]');
  if (view) { await openView(view.dataset.gphView); return; }
  const session = e.target.closest('[data-gph-session]');
  if (session) {
    state.gph.open = session.dataset.gphSession;
    await openView('session');
    content.querySelector('tr.clickable.open')?.scrollIntoView({ block: 'start' });
    return;
  }
  const more = e.target.closest('[data-gph-more]');
  if (more) { state.gph.more[more.dataset.gphMore] = !state.gph.more[more.dataset.gphMore]; await renderGoldPerHour(); return; }
  const periodBtn = e.target.closest('[data-gph-period]');
  if (periodBtn) {
    const [key, val] = periodBtn.dataset.gphPeriod.split(':');
    state.gph[key] = val;
    saveView();
    await renderGoldPerHour();
    return;
  }
  const rscope = e.target.closest('[data-gph-rscope]');
  if (rscope) {
    state.gph.ratesScope = rscope.dataset.gphRscope;
    saveView();
    await renderGoldPerHour();
    return;
  }
  const wr = e.target.closest('[data-gph-wrange]');
  if (wr) {
    state.gph.wealthRange = Number(wr.dataset.gphWrange);
    saveView();
    await renderGoldPerHour();
    return;
  }
  const wc = e.target.closest('[data-gph-wchar]');
  if (wc) {
    state.gph.wealthChar = state.gph.wealthChar === wc.dataset.gphWchar ? 'account' : wc.dataset.gphWchar;
    saveView();
    await renderGoldPerHour();
    return;
  }
  const editBtn = e.target.closest('[data-gph-editsession]');
  if (editBtn) {
    const key = editBtn.dataset.gphEditsession;
    const nameEl = content.querySelector(`[data-gph-sname="${CSS.escape(key)}"]`);
    const catEl = content.querySelector(`[data-gph-scat="${CSS.escape(key)}"]`);
    editBtn.disabled = true;
    const result = await api.gphRequest({
      action: 'editsession',
      sessionId: Number(editBtn.dataset.gphSid || 0),
      sessionStarted: Number(editBtn.dataset.gphSts || 0),
      name: nameEl ? nameEl.value : '',
      category: catEl ? catEl.value : '',
    });
    state.gph.notice = result.error
      ? `<span class="loss">${esc(result.error)}</span>`
      : t('Sent. Type <code>/reload</code> in the game so the addon runs the request.');
    state.gphAddon = await api.addonInfo('goldperhour');
    await renderGoldPerHour();
    return;
  }
  const delBtn = e.target.closest('[data-gph-deletesession]');
  if (delBtn) {
    if (!confirm(t('Delete this session from GoldPerHour history at the next /reload?'))) return;
    delBtn.disabled = true;
    const result = await api.gphRequest({
      action: 'deletesession',
      sessionId: Number(delBtn.dataset.gphSid || 0),
      sessionStarted: Number(delBtn.dataset.gphSts || 0),
    });
    state.gph.notice = result.error
      ? `<span class="loss">${esc(result.error)}</span>`
      : t('Sent. Type <code>/reload</code> in the game so the addon runs the request.');
    state.gphAddon = await api.addonInfo('goldperhour');
    await renderGoldPerHour();
    return;
  }
  const inspBtn = e.target.closest('[data-gph-inspect]');
  if (inspBtn) {
    state.gph.ratesScope = 'session';
    state.gph.ratesSession = inspBtn.dataset.gphInspect;
    saveView();
    await openView('rates');
    return;
  }
  const row = e.target.closest('[data-gph-open]');
  if (!row) return;
  const id = row.dataset.gphOpen;
  state.gph.open = String(state.gph.open || '') === id ? null : id;
  await renderGoldPerHour();
});

content.addEventListener('change', async (e) => {
  if (e.target.id === 'gph-wealth-char') {
    state.gph.wealthChar = e.target.value;
    saveView();
    await renderGoldPerHour();
  } else if (e.target.id === 'gph-rates-char') {
    state.gph.ratesChar = e.target.value;
    saveView();
    await renderGoldPerHour();
  } else if (e.target.id === 'gph-rates-session') {
    state.gph.ratesSession = e.target.value;
    saveView();
    await renderGoldPerHour();
  } else if (e.target.id === 'gph-history-cat') {
    state.gph.historyCat = e.target.value;
    saveView();
    await renderGoldPerHour();
  }
});

let gphSearchTimer;
content.addEventListener('input', (e) => {
  if (e.target.id !== 'gph-ah-search' && e.target.id !== 'gph-history-search') return;
  const id = e.target.id;
  if (id === 'gph-ah-search') state.gph.ahQuery = e.target.value;
  else state.gph.historyQuery = e.target.value;
  const pos = e.target.selectionStart;
  clearTimeout(gphSearchTimer);
  gphSearchTimer = setTimeout(async () => {
    await renderGoldPerHour();
    const inp = $(`#${id}`);
    if (inp) { inp.focus(); inp.setSelectionRange(pos, pos); }
  }, 120);
});
