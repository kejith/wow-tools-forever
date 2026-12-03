// Page "Upgrades": two tabs — "AH upgrades" (auction house & owned gear against equipped gear)
// and "BiS list" (top N best-in-slot items per equipment slot, filterable by source category & level).
import {
  api, content, emptyShoppingLists, ensureConsumablePrefs, ensureShoppingLists,
  formatShoppingSendNotice, hydrateIcons, isCurrentRender, loadStatus, nextRenderToken,
  saveView, setTabs, shoppingConfigFor, state,
} from '../core.js';
import { t } from '../i18n.js';
import { BIS_SOURCE_DEFS, emptyFilters } from './upgrades/shared.js';
import { autoUpgradeShopItems, effectiveUpgradeShopItems, renderAHTab } from './upgrades/ah.js';
import { renderBiSTab } from './upgrades/bis.js';

export async function renderUpgrades(token = nextRenderToken(), opts = {}) {
  if (!state.status) await loadStatus();
  if (!isCurrentRender(token)) return;
  if (!state.itemFilters) {
    try {
      state.itemFilters = (await api.getItemFilters()) || emptyFilters();
    } catch {
      state.itemFilters = emptyFilters();
    }
    if (!isCurrentRender(token)) return;
  }
  await ensureConsumablePrefs();
  if (!isCurrentRender(token)) return;
  await ensureShoppingLists();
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
  if (activeTab === 'bis') {
    await renderBiSTab(o, token, renderUpgrades);
  } else {
    await renderAHTab(o, token, renderUpgrades, opts);
  }
  if (isCurrentRender(token)) hydrateIcons();
}

content.addEventListener('change', async (e) => {
  if (state.page !== 'upgrades') return;
  const chk = e.target.closest('input[data-shop-toggle="upgrades"]');
  if (!chk) return;
  const char = state.char;
  const id = Number(chk.dataset.itemId);
  if (!char || !(id > 0)) return;
  const items = effectiveUpgradeShopItems(char);
  if (chk.checked) items[id] = 1;
  else delete items[id];
  delete state.shoppingNotice[`${char}:upgrades`];
  state.shoppingLists = (await api.setShoppingList(char, 'upgrades', items)) || emptyShoppingLists();
  await renderUpgrades(nextRenderToken(), { preserveScroll: true });
});

content.addEventListener('click', async (e) => {
  if (state.page !== 'upgrades') return;
  const resetShop = e.target.closest('[data-reset-shopping="upgrades"]');
  if (resetShop) {
    e.preventDefault();
    const char = state.char;
    if (char) {
      delete state.shoppingNotice[`${char}:upgrades`];
      state.shoppingLists = (await api.resetShoppingList(char, 'upgrades')) || emptyShoppingLists();
      await renderUpgrades(nextRenderToken(), { preserveScroll: true });
    }
    return;
  }
  const clearShop = e.target.closest('[data-clear-shopping="upgrades"]');
  if (clearShop) {
    e.preventDefault();
    const char = state.char;
    if (char) {
      delete state.shoppingNotice[`${char}:upgrades`];
      state.shoppingLists = (await api.setShoppingList(char, 'upgrades', {})) || emptyShoppingLists();
      await renderUpgrades(nextRenderToken(), { preserveScroll: true });
    }
    return;
  }
  const sendShop = e.target.closest('[data-send-shopping="upgrades"]');
  if (sendShop) {
    e.preventDefault();
    const char = state.char;
    if (!char) return;
    sendShop.disabled = true;
    const cfg = shoppingConfigFor(char, 'upgrades');
    const useCustom = cfg.mode === 'custom' || Boolean(state.upgrades.maxPrice);
    const items = cfg.mode === 'custom' ? cfg.items : autoUpgradeShopItems(char);
    const res = await api.sendShoppingList(char, 'upgrades', useCustom ? 'custom' : 'auto', useCustom ? items : {});
    if (res?.gameData) state.ingame = res.gameData;
    if (res?.shoppingLists) state.shoppingLists = res.shoppingLists;
    state.shoppingNotice[`${char}:upgrades`] = formatShoppingSendNotice(res?.gameData);
    await renderUpgrades(nextRenderToken(), { preserveScroll: true });
    return;
  }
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
  const uSlot = e.target.closest('[data-u-slot]');
  if (uSlot) {
    state.upgrades.slot = uSlot.dataset.uSlot;
    saveView();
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
