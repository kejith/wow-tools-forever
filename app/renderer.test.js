// Checks the page's German catalog against its source: node renderer.test.js (from app/, no dependencies).
// Every text handed to t() or mark(), and every data-i18n text of index.html, needs an entry in
// renderer/locales/de.js with the same placeholders and the same HTML tags, and the catalog must not hold
// entries nothing uses any more. The app's own texts (the Go code) have their test in i18n_test.go.
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');

const CALL = /\b(?:t|mark)\(\s*(?:'((?:[^'\\\n]|\\.)*)'|"((?:[^"\\\n]|\\.)*)")/g;
const ATTRIBUTE = /\bdata-i18n(?:-title|-help)?="([^"]*)"/g;

// Texts of one file as Map text -> "file:line" of the first use.
function textsIn(file, into) {
  const source = fs.readFileSync(file, 'utf8');
  const pattern = file.endsWith('.html') ? ATTRIBUTE : CALL;
  for (const m of source.matchAll(pattern)) {
    const raw = m[1] ?? m[2];
    assert.ok(!/\\[^'"\\]/.test(raw), `${file}: escape sequence in ${raw}`);
    const text = raw.replace(/\\(.)/g, '$1');
    const line = source.slice(0, m.index).split('\n').length;
    if (!into.has(text)) into.set(text, `${path.relative(__dirname, file)}:${line}`);
  }
  return into;
}

function scripts(dir) {
  const out = [];
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      if (entry.name === 'locales' || entry.name === 'fonts') continue;
      out.push(...scripts(full));
    } else if (entry.name.endsWith('.js')) {
      out.push(full);
    }
  }
  return out;
}
const sorted = (text, pattern) => (text.match(pattern) || []).sort().join(' ');

function checkCatalog(name, used, catalog, atLeast) {
  assert.ok(used.size >= atLeast, `${name}: only ${used.size} texts found, the scan is broken`);
  const missing = [...used].filter(([text]) => !Object.hasOwn(catalog, text)).map(([text, where]) => `  ${where}: ${JSON.stringify(text)}`);
  assert.deepStrictEqual(missing, [], `${name}: no German text for\n${missing.join('\n')}`);
  const unused = Object.keys(catalog).filter((text) => !used.has(text));
  assert.deepStrictEqual(unused, [], `${name}: entries nothing uses\n  ${unused.join('\n  ')}`);
  for (const [text, german] of Object.entries(catalog)) {
    assert.ok(typeof german === 'string' && german.trim(), `${name}: empty entry for ${text}`);
    assert.strictEqual(sorted(german, /\{\w+\}/g), sorted(text, /\{\w+\}/g), `${name}: placeholders differ in ${JSON.stringify(text)}`);
    assert.strictEqual(sorted(german, /<\/?\w+>/g), sorted(text, /<\/?\w+>/g), `${name}: HTML tags differ in ${JSON.stringify(text)}`);
  }
  return used.size;
}

(async () => {
  const renderer = path.join(__dirname, 'renderer');
  const files = scripts(renderer);
  const used = textsIn(path.join(renderer, 'index.html'), new Map());
  for (const file of files) textsIn(file, used);
  const page = await import('./renderer/i18n.js');
  const count = checkCatalog('renderer/locales/de.js', used, (await import('./renderer/locales/de.js')).default, 250);

  assert.strictEqual(page.t('{n} days old', { n: 3 }), '3 days old');
  assert.strictEqual(page.locale(), 'en-US');
  assert.strictEqual(page.setLanguage('de'), 'de');
  assert.strictEqual(page.t('{n} days old', { n: 3 }), '3 Tage alt');
  assert.strictEqual(page.locale(), 'de-DE');
  assert.strictEqual(page.setLanguage('xx'), 'en');

  // No German left in the code: umlauts only belong into the catalog (and into test data).
  const german = /[äöüÄÖÜß]/;
  for (const file of [...files, path.join(renderer, 'index.html')]) {
    const lines = fs.readFileSync(file, 'utf8').split('\n');
    const hit = lines.findIndex((line) => german.test(line));
    assert.strictEqual(hit, -1, `${path.relative(__dirname, file)}:${hit + 1}: German text outside the catalog: ${lines[hit]}`);
  }

  // window.wow: every method the pages call exists in wails.js, and every method wails.js calls is an exported
  // method of App (Wails binds exactly those).
  const shim = fs.readFileSync(path.join(renderer, 'wails.js'), 'utf8');
  const offered = new Set([...shim.matchAll(/^ {4}(\w+):/gm)].map((m) => m[1]));
  const called = new Set(files.flatMap((f) => [...fs.readFileSync(f, 'utf8').matchAll(/\bapi\.(\w+)\(/g)].map((m) => m[1])));
  for (const name of called) assert.ok(offered.has(name), `window.wow.${name} is called but wails.js has no such method`);
  const go = fs.readdirSync(__dirname).filter((f) => f.endsWith('.go') && !f.endsWith('_test.go'))
    .map((f) => fs.readFileSync(path.join(__dirname, f), 'utf8')).join('\n');
  for (const [, method] of shim.matchAll(/call\('(\w+)'/g)) {
    assert.ok(new RegExp(`^func \\(a \\*App\\) ${method}\\(`, 'm').test(go), `wails.js calls App.${method}, which the Go code does not have`);
  }

  // Guard against regressions in tooltip escaping & semver comparison.
  const enchSrc = fs.readFileSync(path.join(renderer, 'pages', 'enchants.js'), 'utf8');
  assert.ok(!enchSrc.includes('money(rg.totalPrice)'), 'enchants.js must use plain-text moneyText() inside hintAttr');
  const clSrc = fs.readFileSync(path.join(renderer, 'pages', 'combatlog.js'), 'utf8');
  assert.ok(!clSrc.includes("|| dash)}"), 'combatlog.js must not wrap HTML dash inside esc()');
  const recSrc = fs.readFileSync(path.join(renderer, 'pages', 'recipes.js'), 'utf8');
  assert.ok(!recSrc.includes("addonVersion < '1.4'"), 'recipes.js must use numeric versionLt() instead of string <');

  // Direct helper unit tests (mock minimal DOM for core.js import).
  const noopEl = () => ({
    classList: { add() {}, remove() {}, toggle() {}, contains() { return false; } },
    style: {},
    dataset: {},
    innerHTML: '',
    textContent: '',
    setAttribute() {},
    addEventListener() {},
    getBoundingClientRect: () => ({ left: 0, top: 0, right: 0, bottom: 0, width: 0, height: 0 }),
    contains: () => false,
  });
  globalThis.window = {
    innerWidth: 1280,
    innerHeight: 800,
    addEventListener() {},
    localStorage: { getItem: () => null, setItem() {} },
    wow: {},
  };
  globalThis.localStorage = globalThis.window.localStorage;
  globalThis.document = {
    querySelector: () => noopEl(),
    querySelectorAll: () => [],
    addEventListener() {},
    documentElement: { lang: 'en' },
  };
  globalThis.MutationObserver = class { observe() {} };
  const core = await import('./renderer/core.js');
  assert.strictEqual(core.versionLt('1.3', '1.4'), true);
  assert.strictEqual(core.versionLt('1.4', '1.4'), false);
  assert.strictEqual(core.versionLt('1.12', '1.4'), false);
  assert.strictEqual(core.versionLt('2.0.0', '1.4'), false);
  assert.strictEqual(core.versionLt('1.3.9', '1.4.0'), true);
  assert.strictEqual(core.moneyText(null), '–');
  assert.strictEqual(core.moneyText(123456), '12g 34s');
  assert.strictEqual(core.moneyText(4502), '45s 02c');
  assert.strictEqual(core.moneyText(-10500), '−1g 05s');
  assert.strictEqual(core.esc('<a & "b">'), '&lt;a &amp; &quot;b&quot;&gt;');
  const t1 = core.nextRenderToken();
  assert.strictEqual(core.isCurrentRender(t1), true);
  const t2 = core.nextRenderToken();
  assert.strictEqual(core.isCurrentRender(t1), false);
  assert.strictEqual(core.isCurrentRender(t2), true);
  assert.strictEqual(core.consumablePrefsKey(null, 'Realm-Char'), '|');
  assert.strictEqual(
    core.consumablePrefsKey({ excludedIds: [9264, 13512], selections: { 'Realm-Char': { hps: [], dps: [18254, 20749] } } }, 'Realm-Char'),
    '9264,13512|dps:18254,20749;hps:',
  );

  // Per-character spec override helpers (with cross-class validation).
  core.state.status = {
    characters: [
      { key: 'R-Shaman', classFile: 'SHAMAN' },
      { key: 'R-Lock', classFile: 'WARLOCK' },
    ],
  };
  core.state.char = 'R-Shaman';
  assert.strictEqual(core.activeSpec(), '');
  core.setActiveSpec('enhancement');
  assert.strictEqual(core.activeSpec(), 'enhancement');
  assert.strictEqual(core.activeSpec('R-Lock', 'WARLOCK'), '');
  core.state.specByChar['R-Lock'] = 'enhancement'; // invalid for warlock -> ignored
  assert.strictEqual(core.activeSpec('R-Lock', 'WARLOCK'), '');
  assert.ok(core.specSelectControl('test-spec', 'SHAMAN', 'enhancement').includes('value="enhancement" selected'));
  core.setActiveSpec('');
  assert.strictEqual(core.activeSpec(), '');

  // The shared fight: typical fights are recognized, and its options leave out what is not set.
  const fight = await import('./renderer/pages/fight.js');
  const standard = { ...core.state.fight, fight: 60, target: '', targets: '1', adds: '0' };
  assert.strictEqual(fight.presetOf(standard), 'standard');
  assert.strictEqual(fight.presetOf({ ...standard, fight: 180, target: '3' }), 'boss');
  assert.strictEqual(fight.presetOf({ ...standard, fight: 75 }), '');
  assert.strictEqual(fight.presetOf({ ...standard, adds: '2' }), '');
  assert.strictEqual(fight.isDefaultFight(standard), true);
  assert.strictEqual(fight.isDefaultFight({ ...standard, worldBuffs: true }), false);
  assert.deepStrictEqual(fight.fightOptions({ basic: true, f: standard }).params, { spec: '', fightSeconds: 60, targetDelta: -1 });
  assert.strictEqual(fight.fightOptions({ f: { ...standard, targets: '3' } }).params.targets, 3);
  assert.notStrictEqual(fight.fightOptions({ f: standard }).key, fight.fightOptions({ f: { ...standard, bloodlust: true } }).key);

  // A view saved by 3.25 or older: the fight of the Upgrades page becomes the shared one.
  const saved = core.state.fight;
  const before = { ...saved };
  globalThis.localStorage.getItem = () => JSON.stringify({ page: 'home', upgrades: { fight: 180, target: '3', raidBuffs: 'raid' } });
  core.restoreView();
  assert.strictEqual(core.state.fight.target, '3');
  assert.strictEqual(core.state.fight.raidBuffs, 'raid');
  assert.strictEqual(fight.presetOf(), 'boss');
  Object.assign(saved, before);
  globalThis.localStorage.getItem = () => null;

  // GoldPerHour dynamic categories & chart rendering (dynamic + legacy sample formats).
  const gphShared = await import('./renderer/pages/gph/shared.js');
  assert.deepStrictEqual(
    gphShared.activeCategories({ herb: { gold: 0, items: [] }, loot: { gold: 0, items: [] } }),
    [],
  );
  assert.deepStrictEqual(
    gphShared.activeCategories({
      herb: { gold: 0, items: [] },
      mining: { gold: 1500, items: [] },
      raid: { gold: 9000, items: [] },
      loot: { gold: 0, items: [{ id: 1 }] },
    }),
    ['raid', 'mining', 'loot'],
  );
  const dynSvg = gphShared.gphChart([
    { t: 0, total: 0, cats: {} },
    { t: 300, total: 10500, cats: { mining: 1500, raid: 9000 } },
  ]);
  assert.ok(dynSvg.includes('Raid') && dynSvg.includes('Mining') && !dynSvg.includes('Herbalism'));
  const legSvg = gphShared.gphChart([
    { t: 0, herb: 0, loot: 0, gather: 0, dungeon: 0 },
    { t: 300, herb: 1000, loot: 0, gather: 500, dungeon: 0 },
  ]);
  assert.ok(legSvg.includes('Herbalism') && legSvg.includes('Gathering') && !legSvg.includes('Dungeon'));

  // GoldPerHour per-hour metrics (Gold, XP, Honor, Reputation) graphs & formatters.
  const gphRates = await import('./renderer/pages/gph/rates.js');
  assert.strictEqual(gphRates.fmtCompact(15400), '15.4k');
  assert.strictEqual(gphRates.fmtEta(4500), '1h 15m');
  const ratesHtml = gphRates.renderRatesTab({
    global: {
      activeChar: 'Tester-Everlook',
      chars: [{
        key: 'Tester-Everlook', elapsed: 3600, total: 25000, perHour: 25000,
        xp: 72000, xpPerHour: 72000, xpSources: { mob: 50000, quest: 22000 },
        level: 58, xpCurrent: 40000, xpMax: 112000, xpRested: 15000, maxLevel: 60, ttlSeconds: 3600,
        honor: 3000, honorPerHour: 3000, honorSources: { hk: 1000, bonus: 2000 }, hk: 15, pvpRank: 4, pvpRankPoints: 2200, pvpRankThreshold: 5000,
        rep: 1500, repPerHour: 1500, repFactions: [{ id: 529, name: 'Argent Dawn', standing: 'Honored', gained: 1500, perHour: 1500, etaSeconds: 21600 }],
        samples: [
          { t: 0, total: 0, cats: {}, xp: 0, honor: 0, rep: 0 },
          { t: 3600, total: 25000, cats: { loot: 25000 }, xp: 72000, honor: 3000, rep: 1500 },
        ],
      }],
    },
    current: { elapsed: 0, total: 0, samples: [] },
    daily: [],
    periods: {},
  }, { installed: true });
  assert.ok(ratesHtml.includes('Argent Dawn') && ratesHtml.includes('72k/h') && ratesHtml.includes('3k/h') && ratesHtml.includes('gph-metric-chart'));

  // The overview: a session that just started is one, and an empty account says so.
  const { renderOverview, VIEWS } = await import('./renderer/pages/gph/overview.js');
  const session = { elapsed: 0, total: 0, perHour: null, categories: {}, samples: [] };
  const board = (current, history = []) => renderOverview({ current, history, wealth: {}, periods: {} }, true, () => '');
  assert.ok(board(session).includes('No session is running') && board(session).includes('gph-start'));
  assert.ok(board({ ...session, runningAtSave: true }).includes('gph-stop') && !board({ ...session, runningAtSave: true }).includes('No session is running'));
  for (const [, view] of board(session, [{ zones: [], elapsed: 60, perHour: 1 }]).matchAll(/data-gph-view="(\w+)"/g)) assert.ok(view in VIEWS, `unknown view ${view}`);

  console.log(`renderer.test.js: ok (${count} texts, ${called.size} API methods)`);
})().catch((err) => {
  console.error(err.message);
  process.exitCode = 1;
});
