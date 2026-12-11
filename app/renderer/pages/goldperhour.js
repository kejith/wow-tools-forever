// Page "Gold per hour": live sessions, account & character wealth history, always-on loot/zone/run
// analytics, auction house sales, cashflow balance and addon settings. GoldPerHourDB is account-wide.
import { $, ago, api, cached, content, errorBox, esc, help, isCurrentRender, loadStatus, loading, nextRenderToken, resetTips, saveView, setTabs, state, when } from '../core.js';
import { t } from '../i18n.js';
import { addonCard, gphAbout } from './connection.js';
import { renderRatesTab } from './gph/rates.js';
import { renderAhTab, renderCashflowTab, renderHistoryTab, renderSessionTab, renderWealthTab } from './gph/tabs.js';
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
  if (!a.installed || !a.upToDate || a.lastInstall) top.push(`<div class="grid" style="margin-bottom:16px">${addonCard(a, gphAbout())}</div>`);
  if (state.gph.notice) top.push(`<div class="notice">${state.gph.notice}</div>`);
  if (!d.found) {
    setTabs([], null, null);
    content.innerHTML = `${top.join('')}<div class="notice">${esc(t('No GoldPerHour data yet.'))} ${a.installed
      ? t('Type <code>/reload</code> in the game, then <code>/gph</code> opens the window. WoW saves the values at every /reload and logout.')
      : esc(t('Install the addon first.'))}</div>${gphSettingsCard(d)}`;
    return;
  }

  const tabs = [
    { key: 'session', label: t('Session') },
    { key: 'rates', label: t('Per hour') },
    { key: 'wealth', label: t('Wealth') },
    { key: 'history', label: t('History & spots') },
    { key: 'ah', label: t('Auction House') },
    { key: 'cashflow', label: t('Cashflow') },
    { key: 'settings', label: t('Settings') },
  ];
  const activeTab = tabs.some((x) => x.key === state.gph.tab) ? state.gph.tab : 'session';
  state.gph.tab = activeTab;
  setTabs(tabs, activeTab, async (key) => {
    state.gph.tab = key;
    saveView();
    await renderGoldPerHour();
  });

  const saved = d.updated || d.modified;
  let body = '';
  if (activeTab === 'session') body = renderSessionTab(d, a);
  else if (activeTab === 'rates') body = renderRatesTab(d, a);
  else if (activeTab === 'wealth') body = renderWealthTab(d);
  else if (activeTab === 'history') body = renderHistoryTab(d);
  else if (activeTab === 'ah') body = renderAhTab(d);
  else if (activeTab === 'cashflow') body = renderCashflowTab(d);
  else if (activeTab === 'settings') body = gphSettingsCard(d);

  content.innerHTML = `${top.join('')}
    <div class="page-meta">${esc(t('As of the last save {when} ({ago})', { when: when(saved), ago: ago(saved) }))}
      ${help(t('WoW writes the values only on <code>/reload</code> or logout; a running session keeps counting in the game.'))}</div>
    ${body}`;
}

async function gphAction(action, button) {
  if (action === 'gph-reset' && !confirm(t('Reset the GoldPerHour session at the next /reload? It then moves into the history.'))) return;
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
    state.gph.tab = 'rates';
    state.gph.ratesScope = 'session';
    state.gph.ratesSession = inspBtn.dataset.gphInspect;
    saveView();
    await renderGoldPerHour();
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
