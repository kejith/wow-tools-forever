// The section "Damage" of the tab "Spell values": every damage spell the character knows with what one cast does
// and costs, and what a point of each stat adds. Only asked for when the combat engine has a damage metric for
// the class.
import { DASH as dash, esc, help, hintAttr, num, percent, statRow, terms, th } from '../core.js';
import { t } from '../i18n.js';
import { clock, spellbookNotice } from './rotations.js';

// The rotations a spell names one by one; the other fights are a count.
const TOP = ['max', 'endurance', 'pack', 'crowd'];

// What one cast does without a crit, as a tooltip says it: the hit, and below it the ticks.
function hit(r) {
  const parts = [];
  if (r.max) parts.push(r.min === r.max ? num(r.min) : `${num(r.min)}–${num(r.max)}`);
  if (r.ticks) parts.push(t('{ticks} × {tick} over {seconds} s', { ticks: num(r.ticks), tick: num(r.perTick, 0), seconds: num(r.durationSec) }));
  return parts.map((part, i) => `<div>${i ? '+ ' : ''}${esc(part)}</div>`).join('');
}

const best = (text, is, why) => (is ? `<b class="heal-best"${hintAttr(why)}>★ ${text}</b>` : text);

function spellRow(r, first) {
  const limit = r.limit === 'kept' ? t('kept up') : r.limit === 'cooldown' ? t('per cooldown') : '';
  const dps = `${best(num(r.dps, 1), r.best.includes('dps'), t('The most damage per second among the spells you can cast back to back on one enemy.'))}
      ${limit ? `<div class="small muted">${esc(limit)}</div><div class="small muted nowrap">${esc(t('{n} while casting', { n: num(r.perCastSec, 1) }))}</div>` : ''}`;
  const alone = !r.spammable ? dash
    : r.spamSeconds === null ? `<span class="good">${esc(t('lasts'))}</span>`
      : `<span${hintAttr(t('{n} damage until the mana is gone', { n: num(r.spamDamage) }))}>${esc(clock(r.spamSeconds))}<div class="small muted">${num(r.spamDamage)}</div></span>`;
  const other = r.uses.filter((u) => !TOP.includes(u.key));
  const uses = [...r.uses.filter((u) => TOP.includes(u.key)).map((u) => `<span class="badge ok">${esc(u.title)}</span>`),
    other.length ? `<span class="badge"${hintAttr(other.map((u) => u.title).join(', '))}>${esc(other.length === 1 ? other[0].title : t('+{n} fights', { n: other.length }))}</span>` : ''].join(' ');
  const about = [t('from level {level}', { level: r.level }), r.schoolLabel,
    r.cooldownSec ? t('cooldown {time}', { time: clock(r.cooldownSec) }) : '', r.area ? t('hits every enemy') : '', r.leech ? t('returns {n} health', { n: num(r.leech) }) : '',
    r.selfDamage ? t('costs you {n} health', { n: num(r.selfDamage) }) : ''].filter(Boolean).join(' · ');
  return `<tr${first ? ' class="heal-chain"' : ''}>
      <td>${esc(r.label)}
        <div class="small muted">${esc(about)}</div>
        ${uses ? `<div class="heal-uses">${uses}</div>` : ''}</td>
      <td class="nowrap">${hit(r)}${r.critPct ? `<div class="small muted">${esc(t('{pct} crit', { pct: percent(num(r.critPct, 1)) }))}</div>` : ''}</td>
      <td class="num"><b>${num(r.perCast, 0)}</b></td>
      <td class="num">${num(r.mana)}</td>
      <td class="num">${r.castSec ? esc(t('{n} s', { n: num(r.castSec, 1) })) : esc(t('instant'))}</td>
      <td class="num">${dps}</td>
      <td class="num">${best(num(r.dpm, 2), r.best.includes('dpm'), t('The most damage per mana of all your spells.'))}</td>
      <td class="num">${esc(percent(num(r.coefPct, 0)))}<div class="small muted">+${num(r.bonus, 0)}</div></td>
      <td class="num">${alone}</td></tr>`;
}

function rows(list) {
  let chain = null;
  return list.map((r) => {
    const first = chain !== null && r.baseId !== chain;
    chain = r.baseId;
    return spellRow(r, first);
  }).join('');
}

function spellTable(d) {
  const head = th(
    [t('Spell'), '', `${esc(t('Every damage spell you know in its highest rank, with your talents, your spell power and the enemy’s level in the numbers. A lower rank is listed here only if it is the best per mana; the others are below the table.'))}
      <p>${esc(t('The labels below a spell are the fights whose rotation casts it. A row is one cast alone: what your other spells add to it shows in the rotations.'))}</p>`],
    [t('One cast'), '', esc(t('What one cast does without a crit, as the tooltip shows it: the range of a direct hit, the ticks of a spell over time or of a channel.'))],
    [t('Average'), 'num', esc(t('Damage of one cast on average: misses and crits weighed in, all ticks counted.'))],
    [t('Mana'), 'num', esc(t('Mana cost with your talents.'))],
    [t('Cast time'), 'num', esc(t('An instant spell still takes the global cooldown of 1.5 seconds.'))],
    ['DPS', 'num', `${esc(t('Damage per second on one enemy when you use the spell as much as you can: cast back to back, kept on the enemy for a spell over time, or cast whenever its cooldown is ready.'))}
      <p>${esc(t('“while casting”: the average divided by the time the cast takes. That is what a second of casting buys, and why the spells over time come first in a rotation.'))}</p>`],
    [t('Per mana'), 'num', esc(t('Damage per point of mana: the number that decides how long your mana lasts.'))],
    [t('Coefficient'), 'num', esc(t('What a point of spell power adds to one cast, in percent: with talents, misses and crits in it. Below: what your spell power adds to the average now.'))],
    [t('Alone'), 'num', esc(t('Casting only this spell without a pause: how long a full mana bar lasts with the regeneration while casting, and below it the damage until then. “lasts”: the regeneration pays for it.'))],
  );
  const shown = d.rows.filter((r) => r.top || r.best.length);
  const lower = d.rows.filter((r) => !r.top && !r.best.length);
  const wand = d.stats.wandDps ? `<tr class="heal-chain"><td>${esc(t('Wand'))}<div class="small muted">${esc(t('what you do when the mana is gone'))}</div></td>
      <td></td><td class="num">${dash}</td><td class="num">0</td><td class="num">${dash}</td><td class="num">${num(d.stats.wandDps, 1)}</td>
      <td class="num">${dash}</td><td class="num">${dash}</td>
      <td class="num"><span class="good">${esc(t('lasts'))}</span></td></tr>` : '';
  const table = (body) => `<table class="sticky compact heal-table"><thead><tr>${head}</tr></thead><tbody>${body}</tbody></table>`;
  return `${table(rows(shown) + wand)}
    ${lower.length ? `<details class="scale dmg-lower"><summary>${esc(t('Lower ranks ({n})', { n: lower.length }))}</summary>${table(rows(lower))}</details>` : ''}`;
}

function statTiles(d) {
  const s = d.stats;
  const tile = (label, value, sub = '') => [label, value, esc(sub)];
  const crit = (pct) => t('{pct} crit on the character sheet', { pct: percent(num(pct, 1)) });
  const manaSub = t('{casting} per 5 sec. while casting, {idle} after 5 s without a cast', { casting: num(s.castingPer5, 1), idle: num(s.idlePer5, 1) });
  if (s.physical) {
    return statRow([
      tile(s.ranged ? t('Ranged attack power') : t('Attack power'), num(s.attackPower || 0), crit(s.physCritPct || 0)),
      s.weaponDps ? tile(s.ranged ? t('Ranged DPS') : t('Weapon DPS'), `${num(s.weaponDps, 1)} <span class="small muted">DPS</span>`, t('enemy {delta} levels above you', { delta: s.targetDelta })) : null,
      s.manaMax > 100 ? tile(t('Mana'), num(s.manaMax), manaSub) : null,
    ]);
  }
  return statRow([
    ...s.schools.map((x) => tile(t('Spell power: {school}', { school: x.label }), num(x.power), crit(x.critPct))),
    tile(t('Spells that miss'), esc(percent(num(s.missPct, 1))), t('enemy {delta} levels above you', { delta: s.targetDelta })),
    tile(t('Mana'), num(s.manaMax), manaSub),
    s.tapMana ? tile(t('Mana for health'), num(s.tapMana), t('one cast, for {health} of your {max} health', { health: num(s.tapHealth), max: num(s.healthMax) })) : null,
    s.wandDps ? tile(t('Wand'), `${num(s.wandDps, 1)} <span class="small muted">DPS</span>`, t('costs no mana')) : null,
  ]);
}

function weightTable(d) {
  const w = d.weights;
  const refCol = d.stats.physical ? t('= attack power') : t('= spell power');
  const cell = (row, name, sep = '') => `<td class="num${sep}">${num(row[name], 2)}</td>
      <td class="num muted">${row[`${name}Power`] === null ? dash : num(row[`${name}Power`], 2)}</td>`;
  const body = w.rows.map((row) => `<tr><td>${esc(row.label)}</td>${cell(row, 'short')}${cell(row, 'long', ' group-sep')}</tr>`).join('');
  const fight = (seconds) => esc(t('Fight of {seconds} s', { seconds: num(seconds) }));
  return `<table class="compact heal-weights"><thead>
      <tr><th></th><th class="num" colspan="2">${fight(w.seconds)}</th><th class="num group-sep" colspan="2">${fight(w.longSeconds)}</th></tr>
      <tr><th>${esc(t('One point of'))}</th><th class="num">${esc(d.unit)}</th><th class="num">${esc(refCol)}</th>
        <th class="num group-sep">${esc(d.unit)}</th><th class="num">${esc(refCol)}</th></tr></thead><tbody>${body}</tbody></table>`;
}

// The whole section from the answer of the bridge command "damage".
export function damageSection(d) {
  const weightTerms = terms([
    ['DPS', t('Damage per second a point of the stat adds to the fight your gear is rated for.')],
    d.stats.physical
      ? [t('= attack power'), t('How many points of attack power add the same.')]
      : [t('= spell power'), t('How many points of spell power add the same.')],
  ], t('Hit counts only until no spell misses any more. A stat that gives mana or health counts only where the mana runs out.'));
  return `<h2 class="heading">${esc(t('Damage'))} ${help(d.notes.map((n) => `<p>${esc(n)}</p>`).join(''))}</h2>
    ${d.engine.spellbookSource === 'assumed' ? spellbookNotice() : ''}
    ${statTiles(d)}
    <div class="card heal-card dmg-spells">${spellTable(d)}</div>
    <div class="card section"><h2 class="heading">${esc(t('What a point adds'))} ${help(weightTerms)}</h2>${weightTable(d)}</div>`;
}
