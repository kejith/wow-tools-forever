package combatlog

import (
	"strconv"
	"strings"

	"github.com/kejith/wow-tools-forever/sim/internal/i18n"
)

const (
	// Gap is how long nothing happens between the character and an enemy before the fight is over.
	Gap = 8.0
	// lead: a cast that starts at most this long before the first hit opens the fight.
	lead = 6.0
	// advanced is the number of fields advanced logging puts in front of the amounts.
	advanced = 19
	// stale: a debuff the log never saw end is forgotten after this many seconds.
	stale       = 300.0
	maxTimeline = 80
	// slack: seconds a channel's last tick may be late.
	slack = 0.5
	// pulse: hits of an area channel at most this far apart are one tick.
	pulse = 0.3
)

// Unit flags of the log (COMBATLOG_OBJECT_*).
const (
	flagMine     = 0x1
	flagFriendly = 0x10
	flagPlayer   = 0x400
	flagPet      = 0x1000
	flagGuardian = 0x2000
)

var schools = map[int64]string{2: "holy", 4: "fire", 8: "nature", 16: "frost", 32: "shadow", 64: "arcane"}

func set(xs ...string) map[string]bool {
	m := map[string]bool{}
	for _, x := range xs {
		m[x] = true
	}
	return m
}

var (
	damageEvents   = set("SPELL_DAMAGE", "SPELL_PERIODIC_DAMAGE", "RANGE_DAMAGE", "SWING_DAMAGE", "DAMAGE_SHIELD")
	missedEvents   = set("SPELL_MISSED", "SPELL_PERIODIC_MISSED", "RANGE_MISSED", "SWING_MISSED", "DAMAGE_SHIELD_MISSED")
	healEvents     = set("SPELL_HEAL", "SPELL_PERIODIC_HEAL")
	energizeEvents = set("SPELL_ENERGIZE", "SPELL_PERIODIC_ENERGIZE")
	auraOn         = set("SPELL_AURA_APPLIED", "SPELL_AURA_REFRESH")
	// notAMiss: the cast was not missed or resisted.
	notAMiss = set("ABSORB", "IMMUNE", "EVADE", "REFLECT", "DEFLECT")
)

const nobody = "0000000000000000"

// omap is a Python dict: its keys in the order they were first set; a key popped and set again goes last.
type omap[K comparable, V any] struct {
	keys []K
	m    map[K]V
}

func newOmap[K comparable, V any]() *omap[K, V] { return &omap[K, V]{m: map[K]V{}} }

func (o *omap[K, V]) get(k K) (V, bool) { v, ok := o.m[k]; return v, ok }

func (o *omap[K, V]) setdefault(k K, v V) V {
	if old, ok := o.m[k]; ok {
		return old
	}
	o.keys = append(o.keys, k)
	o.m[k] = v
	return v
}

func (o *omap[K, V]) pop(k K) (V, bool) {
	v, ok := o.m[k]
	if !ok {
		return v, false
	}
	delete(o.m, k)
	for i, x := range o.keys {
		if x == k {
			o.keys = append(o.keys[:i], o.keys[i+1:]...)
			break
		}
	}
	return v, true
}

func (o *omap[K, V]) values() []V {
	out := make([]V, len(o.keys))
	for i, k := range o.keys {
		out[i] = o.m[k]
	}
	return out
}

func (o *omap[K, V]) len() int { return len(o.keys) }

// event is one line of the character or its pets, as combatlog.collect keeps it.
type event struct {
	t                                         float64
	spell                                     int64
	name                                      string
	school                                    int64
	dst, dstName                              string
	hostile                                   bool
	pet                                       string
	kind                                      string
	amount, base, resisted, blocked, absorbed float64
	over                                      float64
	crit, periodic                            bool
	how                                       string
	hp, hpMax, power, mana, manaMax           float64
	own                                       bool
}

type logChar struct {
	guid, name string
	events     []*event
}

type encounter struct {
	name       string
	start, end float64
	ended      bool
}

type logData struct {
	version    int64
	advanced   bool
	build      string
	first      float64
	last       float64
	lines      int
	chars      *omap[string, *logChar]
	deaths     map[string][]float64
	levels     map[string]int64
	encounters []*encounter
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// collect is combatlog.collect: one pass over the log.
func collect(path string) (*logData, error) {
	lines, err := readLog(path)
	if err != nil {
		return nil, err
	}
	log := &logData{chars: newOmap[string, *logChar](), deaths: map[string][]float64{}, levels: map[string]int64{}}
	var current *logChar
	for _, l := range lines {
		row, t := l.row, l.t
		if len(row) == 0 {
			continue
		}
		ev := row[0]
		log.lines++
		if log.first == 0 {
			log.first = t
		}
		log.last = t
		if ev == "COMBAT_LOG_VERSION" {
			head := map[string]string{}
			for i := 0; i+1 < len(row); i += 2 {
				head[row[i]] = row[i+1]
			}
			log.version = int64(num(head["COMBAT_LOG_VERSION"]))
			log.advanced = head["ADVANCED_LOG_ENABLED"] == "1"
			log.build = head["BUILD_VERSION"]
			continue
		}
		if ev == "ENCOUNTER_START" && len(row) > 2 {
			log.encounters = append(log.encounters, &encounter{name: row[2], start: t})
			continue
		}
		if ev == "ENCOUNTER_END" && len(log.encounters) > 0 && !log.encounters[len(log.encounters)-1].ended {
			last := log.encounters[len(log.encounters)-1]
			last.end, last.ended = t, true
			continue
		}
		if len(row) < 9 {
			continue
		}
		src, srcName, srcFlags := row[1], row[2], flags(row[3])
		dst, dstName, dstFlags := row[5], row[6], flags(row[7])
		if ev == "UNIT_DIED" {
			log.deaths[dst] = append(log.deaths[dst], t)
			continue
		}
		adv := 0
		if log.advanced {
			adv = advanced
		}
		swing := strings.HasPrefix(ev, "SWING")
		if strings.HasPrefix(ev, "ENVIRONMENTAL") || (!swing && len(row) < 12) {
			continue // falling and drowning are no fight; PARTY_KILL and the like have no spell
		}
		at := 12 // where the event's own fields start: a swing has no spell
		if swing {
			at = 9
		}
		var block []string
		if adv > 0 && len(row) >= at+adv {
			block = row[at : at+adv]
		}
		// The block's last field is a creature's level; for a player it is the item level.
		if block != nil && (strings.HasPrefix(block[0], "Creature-") || strings.HasPrefix(block[0], "Vehicle-")) &&
			isDigits(block[18]) {
			if n, err := strconv.ParseInt(block[18], 10, 64); err == nil {
				log.levels[block[0]] = n
			}
		}

		mineSrc, mineDst := srcFlags&flagMine != 0, dstFlags&flagMine != 0
		if !mineSrc && !mineDst {
			continue
		}
		for _, u := range []struct {
			guid, name string
			fl         int64
		}{{src, srcName, srcFlags}, {dst, dstName, dstFlags}} {
			if u.fl&flagMine != 0 && u.fl&flagPlayer != 0 {
				name, _, _ := strings.Cut(u.name, "-")
				current = log.chars.setdefault(u.guid, &logChar{guid: u.guid, name: name})
			}
		}
		if current == nil {
			continue
		}
		me := current.guid
		pet := mineSrc && src != me && srcFlags&(flagPet|flagGuardian) != 0
		if mineSrc && src != me && !pet {
			continue
		}
		e := &event{t: t, dst: dst, dstName: dstName,
			hostile: dst != nobody && dst != me && dstFlags&flagFriendly == 0}
		if swing {
			e.spell, e.name, e.school = 0, i18n.T("Melee"), 1
		} else {
			e.spell, e.name, e.school = int64(num(row[9])), row[10], flags(row[11])
		}
		if pet {
			e.pet = srcName
		}
		var rest []string
		if at+adv <= len(row) {
			rest = row[at+adv:]
		}
		switch {
		case damageEvents[ev] && len(rest) >= 8:
			e.amount, e.base, e.resisted = num(rest[0]), num(rest[1]), num(rest[4])
			e.blocked, e.absorbed, e.crit = num(rest[5]), num(rest[6]), rest[7] == "1"
			e.periodic = ev == "SPELL_PERIODIC_DAMAGE"
			switch {
			case mineSrc && dst == me:
				e.kind = "self" // a spell that burns its caster
			case mineSrc:
				e.kind = "damage"
			case srcFlags&flagFriendly == 0:
				e.kind = "taken"
			default:
				continue
			}
		case missedEvents[ev] && mineSrc:
			e.kind = "miss"
			if len(row) > at {
				e.how = row[at]
			}
			e.periodic = ev == "SPELL_PERIODIC_MISSED"
		case missedEvents[ev] && srcFlags&flagFriendly == 0:
			e.kind, e.amount = "taken", 0
		case healEvents[ev] && src == me && len(rest) >= 5:
			e.kind, e.amount, e.base, e.over = "heal", num(rest[0]), num(rest[1]), num(rest[2])
			e.crit, e.periodic = rest[4] == "1", ev == "SPELL_PERIODIC_HEAL"
		case energizeEvents[ev] && src == me && dst == me && len(rest) > 0:
			e.kind, e.amount = "energize", num(rest[0])
		case ev == "SPELL_CAST_SUCCESS" && src == me:
			e.kind = "cast"
			if block != nil && block[0] == me {
				e.hp, e.hpMax, e.power = num(block[2]), num(block[3]), num(block[5])
				if block[10] == "0" {
					e.mana, e.manaMax = num(block[11]), num(block[12])
				}
			}
		case ev == "SPELL_CAST_START" && src == me:
			e.kind = "start"
		case dst == me && len(row) > 12 && row[12] == "BUFF" && (auraOn[ev] || ev == "SPELL_AURA_REMOVED"):
			// A buff on the character, whoever cast it: it explains spell power and regeneration.
			e.kind = "buff-"
			if auraOn[ev] {
				e.kind = "buff+"
			}
			e.own = src == me
		case auraOn[ev] && mineSrc && !pet && dst != me && len(row) > 12 && row[12] == "DEBUFF":
			e.kind = "aura+"
		case ev == "SPELL_AURA_REMOVED" && mineSrc && !pet && dst != me && len(row) > 12 && row[12] == "DEBUFF":
			e.kind = "aura-"
		default:
			continue
		}
		current.events = append(current.events, e)
	}
	return log, nil
}

type span struct{ a, b float64 }

// fightsOf is combatlog.fights_of: the fights as (start, end).
func fightsOf(events []*event, gap float64) []span {
	var out []span
	var opener *event
	for _, e := range events {
		k := e.kind
		if k == "start" {
			opener = e
			continue
		}
		fights := ((k == "damage" || k == "miss") && e.hostile) || k == "taken" || (k == "cast" && e.hostile)
		if !fights {
			continue
		}
		if len(out) > 0 && e.t-out[len(out)-1].b <= gap {
			out[len(out)-1].b = e.t
			continue
		}
		start := e.t
		if opener != nil && opener.spell == e.spell && 0 <= start-opener.t && start-opener.t <= lead &&
			(len(out) == 0 || opener.t > out[len(out)-1].b) {
			start = opener.t
		}
		out = append(out, span{start, e.t})
	}
	return out
}

