// Page "Upgrades": two tabs — "AH upgrades" (auction house & owned gear against equipped gear)
// and "BiS list" (top N best-in-slot items per equipment slot, filterable by source category & level).
import { api, content, ensureConsumablePrefs, ensureShoppingLists, hydrateIcons, isCurrentRender, loadStatus, nextRenderToken, saveView, setTabs, state } from '../core.js';
import { t } from '../i18n.js';
import { renderCart } from './cart.js';
import { emptyFilters, ensureItemFilters } from './shopping.js';
import { BIS_SOURCE_DEFS } from './upgrades/shared.js';
import { renderAHTab, showSlots } from './upgrades/ah.js';
import { renderBiSTab } from './upgrades/bis.js';

export async function renderUpgrades(token = nextRenderToken()) {
  if (!state.status) await loadStatus();
  await Promise.all([ensureItemFilters(), ensureConsumablePrefs(), ensureShoppingLists()]);
  if (!isCurrentRender(token)) return;
  const o = state.upgrades;
  const activeTab = o.tab === 'bis' ? 'bis' : 'ah';
  setTabs([
    { key: 'ah', label: t('AH upgrades') },
    { key: 'bis', label: t('BiS list'), meta: t('Top {n}', { n: o.bisTop || 10 }) },
  ], activeTab, (key) => {
    o.tab = key;
    saveView();
    renderUpgrades();
  });
  const again = () => renderUpgrades();
  if (activeTab === 'bis') await renderBiSTab(o, token, again);
  else await renderAHTab(o, token, again);
  if (!isCurrentRender(token)) return;
  hydrateIcons();
  renderCart(token);
}

content.addEventListener('click', async (e) => {
  if (state.page !== 'upgrades') return;
  const exclBtn = e.target.closest('[data-exclude-item]');
  if (exclBtn) {
    e.preventDefault();
    const id = Number(exclBtn.dataset.excludeItem);
    if (id > 0) {
      api.excludeItem(id).then((f) => { state.itemFilters = f || emptyFilters(); renderUpgrades(); });
    }
    return;
  }
  const inclBtn = e.target.closest('[data-include-item]');
  if (inclBtn) {
    e.preventDefault();
    const id = Number(inclBtn.dataset.includeItem);
    if (id > 0) {
      api.includeItem(id).then((f) => { state.itemFilters = f || emptyFilters(); renderUpgrades(); });
    }
    return;
  }
  const resetBtn = e.target.closest('[data-reset-excluded]');
  if (resetBtn) {
    e.preventDefault();
    e.stopPropagation();
    state.excludedPanelOpen = false;
    api.resetExcludedItems().then((f) => { state.itemFilters = f || emptyFilters(); renderUpgrades(); });
    return;
  }
  const uSlot = e.target.closest('[data-u-slot], [data-u-all]');
  if (uSlot) {
    showSlots(uSlot.dataset.uAll !== '0', uSlot.dataset.uSlot || '');
    renderUpgrades();
    return;
  }
  const bSlot = e.target.closest('[data-bis-slot]');
  if (bSlot) {
    state.upgrades.bisSlot = bSlot.dataset.bisSlot;
    saveView();
    renderUpgrades();
    return;
  }
  const srcBtn = e.target.closest('[data-bis-src]');
  if (srcBtn) {
    const key = srcBtn.dataset.bisSrc;
    const cur = (state.upgrades.bisSources || 'quest,dungeon,raid,crafted').split(',').filter(Boolean);
    const set = new Set(cur);
    if (set.has(key)) {
      if (set.size <= 1) return; // keep at least one category active
      set.delete(key);
    } else {
      set.add(key);
    }
    state.upgrades.bisSources = BIS_SOURCE_DEFS.map((d) => d.key).filter((k) => set.has(k)).join(',');
    saveView();
    renderUpgrades();
    return;
  }
  const presetBtn = e.target.closest('[data-bis-preset]');
  if (presetBtn) {
    state.upgrades.bisSources = presetBtn.dataset.bisPreset;
    saveView();
    renderUpgrades();
  }
});
