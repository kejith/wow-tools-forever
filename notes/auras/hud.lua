-- HUD for an Enhancement Shaman in ForeverAuras (WoW: Forever).
-- Returns { d = <group>, c = { <children, parents before their children> } }.

local INTERNAL_VERSION = 93
local TOC = 16001
local WIDTH = 212          -- five 40 px icons with 3 px between them
local GROUP = "HUD Mitte"
local CD_GROUP = "HUD Abklingzeiten"

local uidSeed = 0
local ALPHABET = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789()"
local function uid(tag)
  -- Stable per aura, so a later import updates the same auras.
  uidSeed = uidSeed + 1
  local h = 5381
  for i = 1, #tag do h = (h * 33 + tag:byte(i)) % 2147483647 end
  local s = {}
  for i = 1, 11 do
    h = (h * 48271 + uidSeed) % 2147483647
    local n = h % 64 + 1
    s[i] = ALPHABET:sub(n, n)
  end
  return table.concat(s)
end

local function animation()
  local function none() return { type = "none", duration_type = "seconds", easeType = "none", easeStrength = 3 } end
  return { start = none(), main = none(), finish = none() }
end

local function load(class)
  local l = { size = { multi = {} }, spec = { multi = {} }, class = { multi = {} }, talent = { multi = {} } }
  if class then
    l.use_class = true
    l.class = { single = class, multi = { [class] = true } }
  end
  return l
end

local function base(id, regionType, extra)
  local data = {
    id = id,
    uid = uid(id),
    internalVersion = INTERNAL_VERSION,
    tocversion = TOC,
    regionType = regionType,
    anchorFrameType = "SCREEN",
    anchorPoint = "CENTER",
    selfPoint = "CENTER",
    xOffset = 0,
    yOffset = 0,
    frameStrata = 1,
    alpha = 1,
    load = load(),
    actions = { init = {}, start = {}, finish = {} },
    animation = animation(),
    conditions = {},
    config = {},
    authorOptions = {},
    information = {},
    subRegions = {},
  }
  for k, v in pairs(extra or {}) do data[k] = v end
  return data
end

local function triggers(...)
  local list = { activeTriggerMode = -10, disjunctive = "any" }
  for i, trigger in ipairs({ ... }) do
    -- The fields every trigger carries in a saved aura (Private.data_stub).
    trigger.names = trigger.names or {}
    trigger.spellIds = trigger.spellIds or {}
    trigger.subeventPrefix = trigger.subeventPrefix or "SPELL"
    trigger.subeventSuffix = trigger.subeventSuffix or "_CAST_START"
    trigger.unit = trigger.unit or "player"
    trigger.debuffType = trigger.debuffType or "HELPFUL"
    list[i] = { trigger = trigger, untrigger = {} }
  end
  return list
end

local function border(parentType)
  local b = {
    type = "subborder",
    border_visible = true,
    border_color = { 0, 0, 0, 1 },
    border_edge = "Square Full White",
    border_offset = 1,
    border_size = 1,
  }
  if parentType == "aurabar" then b.anchor_area = "bar" end
  return b
end

local function text(str, anchor, size, extra)
  local t = {
    type = "subtext",
    text_text = str,
    text_color = { 1, 1, 1, 1 },
    text_font = "Friz Quadrata TT",
    text_fontSize = size,
    text_fontType = "OUTLINE",
    text_visible = true,
    text_justify = "CENTER",
    text_selfPoint = "AUTO",
    anchor_point = anchor,
    anchorXOffset = 0,
    anchorYOffset = 0,
    text_shadowColor = { 0, 0, 0, 1 },
    text_shadowXOffset = 0,
    text_shadowYOffset = 0,
    rotateText = "NONE",
    text_automaticWidth = "Auto",
    text_fixedWidth = 64,
    text_wordWrap = "WordWrap",
  }
  for k, v in pairs(extra or {}) do t[k] = v end
  return t
end

-- Faded while not fighting.
local function calm(alpha)
  return {
    check = { trigger = -1, variable = "incombat", value = 0 },
    changes = { { property = "alpha", value = alpha } },
  }
end

local children = {}
local order = {}
local function add(data, parent)
  data.parent = parent or GROUP
  children[#children + 1] = data
  if data.parent == GROUP then order[#order + 1] = data.id end
  return data
end

local function bar(id, y, height, color, extra)
  local data = base(id, "aurabar", {
    yOffset = y,
    width = WIDTH,
    height = height,
    texture = "Clean",
    textureSource = "LSM",
    orientation = "HORIZONTAL",
    inverse = false,
    icon = false,
    spark = false,
    barColor = color,
    barColor2 = { 1, 1, 0, 1 },
    enableGradient = false,
    backgroundColor = { 0, 0, 0, 0.6 },
    zoom = 0.3,
  })
  for k, v in pairs(extra or {}) do data[k] = v end
  return data
end

-- Health -----------------------------------------------------------------
do
  local data = bar("HUD Leben", 18, 16, { 0.20, 0.72, 0.28, 1 })
  data.triggers = triggers({ type = "unit", event = "Health", unit = "player", use_unit = true })
  data.subRegions = {
    { type = "subbackground" },
    { type = "subforeground" },
    text("%1.percenthealth", "INNER_CENTER", 11, {
      ["text_text_format_1.percenthealth_format"] = "Number",
      ["text_text_format_1.percenthealth_decimal_precision"] = 0,
      ["text_text_format_1.percenthealth_round_type"] = "floor",
    }),
    border("aurabar"),
  }
  data.conditions = {
    {
      check = { trigger = 1, variable = "percenthealth", op = "<", value = "35" },
      changes = { { property = "barColor", value = { 0.85, 0.15, 0.12, 1 } } },
    },
    calm(0.4),
  }
  add(data)
end

-- Mana (or whatever the character's power is) -----------------------------
do
  local data = bar("HUD Mana", 5, 7, { 0.22, 0.48, 0.95, 1 })
  data.triggers = triggers({ type = "unit", event = "Power", unit = "player", use_unit = true })
  data.subRegions = {
    { type = "subbackground" },
    { type = "subforeground" },
    border("aurabar"),
  }
  data.conditions = { calm(0.4) }
  add(data)
end

-- Cooldowns ---------------------------------------------------------------
do
  local group = base(CD_GROUP, "dynamicgroup", {
    yOffset = -26,
    grow = "HORIZONTAL",
    align = "CENTER",
    selfPoint = "CENTER",
    space = 3,
    stagger = 0,
    sort = "none",
    animate = false,
    border = false,
    scale = 1,
    useLimit = false,
    limit = 5,
    controlledChildren = {},
    load = load("SHAMAN"),
  })
  group.triggers = nil
  group.conditions = {}
  add(group)

  -- The highest rank the character knows; the trigger follows the spell by name.
  local spells = {
    { "Sturmschlag", 17364 },
    { "Flammenschock", 8053 },
    { "Erdschock", 10412 },
    { "Feuernova", 408343 },
    { "Kettenblitzschlag", 421 },
  }
  for _, spell in ipairs(spells) do
    local id = "HUD " .. spell[1]
    local data = base(id, "icon", {
      width = 40,
      height = 40,
      zoom = 0.3,
      keepAspectRatio = false,
      icon = true,
      iconSource = -1,
      desaturate = false,
      inverse = false,
      color = { 1, 1, 1, 1 },
      cooldown = true,
      cooldownSwipe = true,
      cooldownEdge = false,
      cooldownTextDisabled = false,
      useCooldownModRate = true,
      load = load("SHAMAN"),
    })
    data.triggers = triggers({
      type = "spell",
      event = "Cooldown Progress (Spell)",
      spellName = spell[2],
      realSpellName = spell[1],
      use_spellName = true,
      use_genericShowOn = true,
      genericShowOn = "showAlways",
      use_track = true,
      track = "auto",
    })
    data.subRegions = {
      { type = "subbackground" },
      border("icon"),
    }
    data.conditions = {
      {
        check = { trigger = 1, variable = "onCooldown", value = 1 },
        changes = { { property = "desaturate", value = true } },
      },
      {
        check = { trigger = 1, variable = "insufficientResources", value = 1 },
        changes = { { property = "color", value = { 0.45, 0.55, 1, 1 } } },
      },
      {
        check = { trigger = 1, variable = "spellInRange", value = 0 },
        changes = { { property = "color", value = { 0.9, 0.25, 0.2, 1 } } },
      },
      calm(0.4),
    }
    add(data, CD_GROUP)
    group.controlledChildren[#group.controlledChildren + 1] = id
  end
end

-- Cast bar ----------------------------------------------------------------
do
  local data = bar("HUD Zauberleiste", -58, 14, { 0.95, 0.72, 0.18, 1 }, {
    icon = true,
    icon_side = "LEFT",
    iconSource = -1,
    spark = true,
    sparkWidth = 6,
    sparkHeight = 22,
  })
  data.triggers = triggers({ type = "unit", event = "Cast", unit = "player", use_unit = true })
  data.subRegions = {
    { type = "subbackground" },
    { type = "subforeground" },
    text("%n", "INNER_LEFT", 10, { text_justify = "LEFT", anchorXOffset = 3 }),
    text("%p", "INNER_RIGHT", 10, {
      text_justify = "RIGHT",
      anchorXOffset = -3,
      text_text_format_p_format = "timed",
      text_text_format_p_time_format = 0,
      text_text_format_p_time_precision = 1,
      text_text_format_p_time_dynamic_threshold = 60,
      text_text_format_p_time_mod_rate = true,
      text_text_format_p_time_legacy_floor = false,
    }),
    border("aurabar"),
  }
  add(data)
end

-- Own debuffs on the target ------------------------------------------------
-- Auras are hidden from addons in combat, so these use the "Aura (Modern)"
-- trigger: the client itself draws the aura into the display.
do
  local debuffs = {
    { "Flammenschock", 8050, -17 },
    { "Sturmschlag", 17364, 17 },
  }
  for _, debuff in ipairs(debuffs) do
    local id = "HUD Ziel " .. debuff[1]
    local data = base(id, "icon", {
      xOffset = debuff[3],
      yOffset = 46,
      width = 30,
      height = 30,
      zoom = 0.3,
      keepAspectRatio = false,
      icon = true,
      iconSource = -1,
      desaturate = false,
      inverse = false,
      color = { 1, 1, 1, 1 },
      cooldown = true,
      cooldownSwipe = true,
      cooldownEdge = false,
      cooldownTextDisabled = true,
      useCooldownModRate = true,
      load = load("SHAMAN"),
    })
    data.triggers = triggers({
      type = "secretAura",
      auraTracking = "native",
      unit = "target",
      debuffType = "HARMFUL",
      useExactSpellId = true,
      auraspellids = {},
      -- A spell ID here stands for every spell of the same name (all ranks).
      secretUseRankSpellIDs = true,
      auraRankSpellIDs = { tostring(debuff[2]) },
      nativeFilters = { PLAYER = true },
      processedAuraType = "any",
    })
    data.triggers.activeTriggerMode = 1
    data.subRegions = {
      { type = "subbackground" },
      text("%p", "CENTER", 13, {
        text_text_format_p_format = "timed",
        text_text_format_p_time_format = 0,
        text_text_format_p_time_precision = 1,
        text_text_format_p_time_dynamic_threshold = 3,
        text_text_format_p_time_mod_rate = true,
        text_text_format_p_time_legacy_floor = false,
      }),
      text("%s", "BOTTOMRIGHT", 11, { text_selfPoint = "BOTTOMRIGHT", anchorXOffset = -1, anchorYOffset = 1 }),
      border("icon"),
    }
    add(data)
  end
end

local group = base(GROUP, "group", {
  yOffset = -124,
  border = false,
  scale = 1,
  controlledChildren = order,
  desc = "HUD unter dem Charakter: Leben, Mana, Zauberleiste, Abklingzeiten und eigene Debuffs auf dem Ziel.",
})
group.triggers = nil
group.subRegions = nil

return { d = group, c = children }
