-- Frames with real anchor layout and a drawing list, for the pictures of the project page (scripts/store_images.py).
-- The game API comes from the stubs of tests/test_addon.py; this file only replaces their widgets, so it is loaded after
-- them. Scoopify and WoWToolsForever use this folder through their scripts/kit.py; what a picture shows is in the
-- scripts/store/scene.py of the addon.
local host = ...
local Sim = { frames = {}, missing = {}, fonts = {} }
local floor, max, min = math.floor, math.max, math.min
unpack = unpack or table.unpack

-- Regions ------------------------------------------------------------------------------------------------------------------

local Region, Frame, Texture, FontString, EditBox, Line = {}, {}, {}, {}, {}, {}
local order = 0

local function new(class, kind, parent, name)
    order = order + 1
    local o = setmetatable({
        kind = kind,
        parent = parent,
        name = name,
        shown = true,
        points = {},
        w = 0,
        h = 0,
        alpha = 1,
        scale = 1,
        order = order,
        scripts = {},
        children = {},
        regions = {},
        level = parent and (parent.level or 0) + 1 or 0,
    }, class)
    return o
end

local dirty = 0
local function touch() dirty = dirty + 1 end

local FRACTION = {
    TOPLEFT = { 0, 1 },
    TOP = { 0.5, 1 },
    TOPRIGHT = { 1, 1 },
    LEFT = { 0, 0.5 },
    CENTER = { 0.5, 0.5 },
    RIGHT = { 1, 0.5 },
    BOTTOMLEFT = { 0, 0 },
    BOTTOM = { 0.5, 0 },
    BOTTOMRIGHT = { 1, 0 },
}

local PRECEDENCE = { "TOPLEFT", "TOP", "TOPRIGHT", "LEFT", "CENTER", "RIGHT", "BOTTOMLEFT", "BOTTOM", "BOTTOMRIGHT" }
local function anchor(o, name)
    for _, p in ipairs(o.points) do
        if p.point == name then return p end
    end
end

-- Rectangle in the coordinates of UIParent: left, bottom, right, top; nil without anchors.
local function rect(o)
    if o.cacheAt == dirty then
        if o.cache == false then return nil end
        return unpack(o.cache)
    end
    if o.solving then error("anchor loop at " .. tostring(o.name or o.kind)) end
    o.solving = true
    local s = o:GetEffectiveScale()
    local l, b, r, t, cx, cy
    if o.isRoot then
        l, b, r, t = 0, 0, o.w, o.h
    else
        -- Two anchors may disagree on an edge: the client takes the upper one, then the left one.
        for _, name in ipairs(PRECEDENCE) do
            local p = anchor(o, name)
            if p then
                local rl, rb, rr, rt = rect(p.rel)
                if not rl then
                    o.solving = nil
                    o.cache, o.cacheAt = false, dirty
                    return nil
                end
                local fx, fy = unpack(FRACTION[p.relPoint])
                local x, y = rl + (rr - rl) * fx + p.x * s, rb + (rt - rb) * fy + p.y * s
                local mine = FRACTION[p.point]
                if mine[1] == 0 then
                    l = l or x
                elseif mine[1] == 1 then
                    r = r or x
                else
                    cx = cx or x
                end
                if mine[2] == 0 then
                    b = b or y
                elseif mine[2] == 1 then
                    t = t or y
                else
                    cy = cy or y
                end
            end
        end
        if #o.points == 0 then
            o.solving = nil
            o.cache, o.cacheAt = false, dirty
            return nil
        end
        -- One edge and the middle: the own size decides, the middle only without one.
        local function axis(lo, hi, mid, size)
            if lo and hi then return lo, hi end
            if lo and mid and size == 0 then return lo, 2 * mid - lo end
            if hi and mid and size == 0 then return 2 * mid - hi, hi end
            if lo then return lo, lo + size end
            if hi then return hi - size, hi end
            return mid - size / 2, mid + size / 2
        end
        local w, h = o.w * s, o.h * s
        if o.kind == "FontString" then
            if l and r then
                o.fixedW = (r - l) / s
            else
                o.fixedW = nil
            end
            if w == 0 then w = o:NaturalWidth() * s end
            if h == 0 then h = o:GetStringHeight() * s end
        elseif o.kind == "EditBox" and o.multi and h == 0 then
            h = o:GetHeight() * s
        end
        l, r = axis(l, r, cx or (not l and not r and 0) or nil, w)
        b, t = axis(b, t, cy or (not b and not t and 0) or nil, h)
    end
    o.solving = nil
    o.cache, o.cacheAt = { l, b, r, t }, dirty
    return l, b, r, t
end
Sim.rect = rect

function Region:GetEffectiveScale() return self.scale * (self.parent and self.parent:GetEffectiveScale() or 1) end
function Region:SetPoint(point, a, b, c, d)
    local rel, relPoint, x, y
    if type(a) == "table" then
        rel, relPoint, x, y = a, b, c, d
        if type(b) == "number" then
            relPoint, x, y = point, b, c
        end
    elseif type(a) == "number" then
        rel, relPoint, x, y = self.parent, point, a, b
    else
        assert(a == nil, "bad anchor " .. tostring(a))
        rel, relPoint, x, y = self.parent, b or point, c, d
    end
    assert(FRACTION[point], "bad point " .. tostring(point))
    assert(rel, "no anchor frame")
    local p = { point = point, rel = rel, relPoint = relPoint or point, x = x or 0, y = y or 0 }
    for i, old in ipairs(self.points) do
        if old.point == point then
            if old.rel == p.rel and old.relPoint == p.relPoint and old.x == p.x and old.y == p.y then return end
            self.points[i] = p
            touch()
            return Sim.Resized(self)
        end
    end
    self.points[#self.points + 1] = p
    touch()
    Sim.Resized(self)
end
function Region:ClearAllPoints()
    self.points = {}
    touch()
end
function Region:SetAllPoints(rel)
    self:ClearAllPoints()
    self:SetPoint("TOPLEFT", rel or self.parent, "TOPLEFT", 0, 0)
    self:SetPoint("BOTTOMRIGHT", rel or self.parent, "BOTTOMRIGHT", 0, 0)
end
function Region:GetPoint(i)
    local p = self.points[i or 1]
    if p then return p.point, p.rel, p.relPoint, p.x, p.y end
end
function Region:SetSize(w, h)
    if self.w == w and self.h == h then return end
    self.w, self.h = w, h
    touch()
    Sim.Resized(self)
end
function Region:SetWidth(w) self:SetSize(w, self.h) end
function Region:SetHeight(h) self:SetSize(self.w, h) end
function Region:GetWidth()
    local l, _, r = rect(self)
    return l and (r - l) / self:GetEffectiveScale() or self.w
end
function Region:GetHeight()
    local _, b, _, t = rect(self)
    return b and (t - b) / self:GetEffectiveScale() or self.h
end
function Region:GetSize() return self:GetWidth(), self:GetHeight() end
function Region:GetRight() return select(3, rect(self)) / self:GetEffectiveScale() end
function Region:GetBottom() return select(2, rect(self)) / self:GetEffectiveScale() end
function Region:GetLeft() return (rect(self)) / self:GetEffectiveScale() end
function Region:GetTop() return select(4, rect(self)) / self:GetEffectiveScale() end
function Region:GetCenter()
    local l, b, r, t = rect(self)
    local s = self:GetEffectiveScale()
    return (l + r) / 2 / s, (b + t) / 2 / s
end
function Region:IsShown() return self.shown end
function Region:IsVisible() return self.shown and (self.parent == nil or self.parent:IsVisible()) end
function Region:Show() self:SetShown(true) end
function Region:Hide() self:SetShown(false) end
function Region:SetShown(on)
    assert(type(on) == "boolean", "SetShown needs a boolean, got " .. type(on))
    if self.shown == on then return end
    local was = self:IsVisible()
    self.shown = on
    if self:IsVisible() ~= was then Sim.Visibility(self, on) end
end
function Region:SetAlpha(a)
    assert(type(a) == "number")
    self.alpha = a
end
function Region:GetAlpha() return self.alpha end
function Region:GetObjectType() return self.kind end
function Region:GetName() return self.name end
function Region:GetParent() return self.parent end
function Region:SetParent(p)
    if self.parent then
        for i, c in ipairs(self.parent.children) do
            if c == self then
                table.remove(self.parent.children, i)
                break
            end
        end
    end
    self.parent = p
    if self.scripts then p.children[#p.children + 1] = self end
    touch()
end
function Region:IsMouseOver() return Sim.mouse == self end

function Sim.Visibility(o, on)
    local fn = o.scripts[on and "OnShow" or "OnHide"]
    if fn then fn(o) end
    for _, child in ipairs({ unpack(o.children) }) do
        if child.shown then Sim.Visibility(child, on) end
    end
end

-- OnSizeChanged is delivered when the layout settles, as in the client.
function Sim.Resized() Sim.sizeDirty = true end
function Sim.Settle()
    for _ = 1, 12 do
        if not Sim.sizeDirty then return end
        Sim.sizeDirty = nil
        for _, f in ipairs(Sim.frames) do
            if f.scripts.OnSizeChanged and f:IsVisible() then
                local w, h = f:GetSize()
                if w ~= f.lastW or h ~= f.lastH then
                    f.lastW, f.lastH = w, h
                    f.scripts.OnSizeChanged(f, w, h)
                end
            end
        end
    end
end

-- Frames ----------------------------------------------------------------------------------------------------------------------------

-- What the pictures do not show: input, movement, sounds.
for name in
    ("SetClampedToScreen SetToplevel RegisterForDrag RegisterForClicks SetMovable SetResizable StartMoving StartSizing StopMovingOrSizing EnableMouseWheel SetClipsChildren EnableKeyboard SetPropagateKeyboardInput SetHitRectInsets SetResizeBounds SetHighlightTexture SetPushedTexture SetID UpdateScrollChildRect LockHighlight UnlockHighlight SetMotionScriptsWhileDisabled SetMouseClickEnabled SetHyperlinksEnabled"):gmatch(
        "%S+"
    )
do
    Frame[name] = function() end
end
function Frame:EnableMouse(on) self.mouse = on end
function Frame:SetFrameStrata(s) self.strata = s end
function Frame:SetFrameLevel(l)
    local shift = l - self.level
    self.level = l
    for _, c in ipairs(self.children) do
        c:SetFrameLevel(c.level + shift)
    end
end
local function highest(f)
    local top = f.level
    for _, c in ipairs(f.children) do
        top = max(top, highest(c))
    end
    return top
end
function Frame:Raise()
    local top = 0
    for _, other in ipairs(self.parent.children) do
        if other ~= self and other.strata == self.strata and other.shown then top = max(top, highest(other)) end
    end
    if self.level <= top then self:SetFrameLevel(top + 1) end
end
function Frame:GetFrameLevel() return self.level end
function Frame:SetScale(s)
    assert(s > 0)
    self.scale = s
    touch()
    Sim.sizeDirty = true
end
function Frame:GetScale() return self.scale end
local SCRIPTS = {}
for s in
    ("OnEvent OnUpdate OnShow OnHide OnClick OnEnter OnLeave OnMouseDown OnMouseUp OnMouseWheel OnDragStart OnDragStop OnSizeChanged OnTextChanged OnEnterPressed OnEscapePressed OnTabPressed OnArrowPressed OnEditFocusGained OnEditFocusLost OnCursorChanged OnKeyDown OnValueChanged OnHyperlinkClick OnHyperlinkEnter OnHyperlinkLeave"):gmatch(
        "%S+"
    )
do
    SCRIPTS[s] = true
end
function Frame:SetScript(name, fn)
    assert(SCRIPTS[name], "unknown script " .. name)
    self.scripts[name] = fn
end
function Frame:GetScript(name) return self.scripts[name] end
function Frame:HookScript(name, fn)
    local old = self.scripts[name]
    self:SetScript(name, old and function(...)
        old(...)
        fn(...)
    end or fn)
end
function Frame:RegisterEvent(e)
    self.events = self.events or {}
    self.events[e] = true
end
Frame.RegisterUnitEvent = Frame.RegisterEvent
function Frame:UnregisterEvent(e)
    if self.events then self.events[e] = nil end
end
function Frame:UnregisterAllEvents() self.events = nil end
function Frame:CreateTexture(name, layer, _, sub)
    local t = new(Texture, "Texture", self, name)
    t.layer, t.sub, t.color = layer or "ARTWORK", sub or 0, { 1, 1, 1, 1 }
    self.regions[#self.regions + 1] = t
    return t
end
-- Cuts the button beside the minimap round, which no picture shows.
function Frame:CreateMaskTexture() return new(Texture, "Texture", self) end
function Texture:AddMaskTexture() end
function Frame:CreateFontString(name, layer, template)
    local t = new(FontString, "FontString", self, name)
    t.layer, t.sub, t.color, t.text, t.justify = layer or "ARTWORK", 0, { 1, 1, 1, 1 }, "", "CENTER"
    t.wrap, t.spacing = true, 0
    t:SetFontObject(template or "GameFontHighlight")
    self.regions[#self.regions + 1] = t
    return t
end
function Frame:CreateLine(name, layer)
    local t = new(Line, "Line", self, name)
    t.layer, t.sub, t.color, t.thickness = layer or "ARTWORK", 0, { 1, 1, 1, 1 }, 1
    self.regions[#self.regions + 1] = t
    return t
end
function Frame:Click(button)
    assert(self:IsVisible() and self:IsEnabled(), "click on a hidden or disabled button")
    if self.scripts.OnClick then self.scripts.OnClick(self, button or "LeftButton") end
    Sim.Settle()
end
function Frame:SetAttribute(k, v)
    self.attributes = self.attributes or {}
    self.attributes[k] = v
end
function Frame:GetAttribute(k) return self.attributes and self.attributes[k] end
-- ScrollFrame
function Frame:SetScrollChild(c)
    self.scrollChild = c
    c.scrollParent = self
    c:SetPoint("TOPLEFT", self, "TOPLEFT", 0, 0)
end
-- The client only shifts the child. A child whose anchors were cleared is gone from the screen, as in the game.
function Frame:SetVerticalScroll(v)
    assert(v == v and v >= 0, "bad scroll")
    self.scrolled = v
    if #self.scrollChild.points == 0 then return end
    self.scrollChild:SetPoint("TOPLEFT", self, "TOPLEFT", 0, v)
end
function Frame:GetVerticalScroll() return self.scrolled or 0 end
function Frame:GetVerticalScrollRange() return max(0, self.scrollChild:GetHeight() - self:GetHeight()) end
-- Sliders and status bars. The thumb is placed when the slider is drawn, because its height is known only then.
function Frame:SetOrientation(way) self.orientation = way end
function Frame:SetMinMaxValues(a, b)
    self.low, self.high = a, b
end
function Frame:SetValueStep() end
function Frame:SetObeyStepOnDrag() end
function Frame:SetThumbTexture(t) self.thumb = t end
function Frame:SetValue(v)
    v = max(self.low or 0, min(self.high or v, v))
    if v == self.value then return end
    self.value = v
    if self.scripts.OnValueChanged then self.scripts.OnValueChanged(self, v, false) end
end
function Frame:GetValue() return self.value end
local function fill(bar)
    if not bar.fill then
        bar.fill = bar:CreateTexture(nil, "BORDER")
        bar.fill.isFill = true
    end
    return bar.fill
end
function Frame:SetStatusBarTexture(file) fill(self).file = file end
function Frame:SetStatusBarColor(r, g, b, a) fill(self).color = { r, g, b, a or 1 } end

-- Buttons: one texture per state, and a label.
local function stateTexture(f, state, value)
    local t = value
    if type(value) ~= "table" then
        t = f[state .. "Tex"] or f:CreateTexture(nil, "ARTWORK")
        t:SetTexture(value)
    end
    if #t.points == 0 then t:SetAllPoints(f) end
    t.state = state
    f[state .. "Tex"] = t
end
function Frame:SetNormalTexture(v) stateTexture(self, "normal", v) end
function Frame:GetNormalTexture() return self.normalTex end
function Frame:SetDisabledTexture(v) stateTexture(self, "disabled", v) end
function Frame:GetDisabledTexture() return self.disabledTex end
function Frame:SetCheckedTexture(v) stateTexture(self, "checked", v) end
function Frame:SetEnabled(on)
    self.enabled = on and true or false
    if self.fonts then self.label_:SetFontObject(self.enabled and self.fonts[1] or self.fonts[2]) end
end
function Frame:Enable() self:SetEnabled(true) end
function Frame:Disable() self:SetEnabled(false) end
function Frame:IsEnabled() return self.enabled ~= false end
function Frame:SetChecked(on) self.checked = on and true or false end
function Frame:GetChecked() return self.checked or false end
function Frame:SetFontString(label) self.label_ = label end
function Frame:SetText(t)
    assert(self.label_, "a button without a label")
    self.label_:SetText(t)
end
function Frame:GetText() return self.label_ and self.label_:GetText() end
function Frame:GetTextWidth() return self.label_ and self.label_:GetStringWidth() or 0 end

-- Backdrops: the frame of the game's tooltips, or a plain area with a thin edge.
function Frame:SetBackdrop(info)
    if not info then
        self.backdrop = nil
        return
    end
    local old = self.backdrop or {}
    self.backdrop = {
        style = tostring(info.edgeFile):find("Tooltip") and "tooltip" or "plain",
        bg = old.bg or { 1, 1, 1, 1 },
        edge = old.edge or { 1, 1, 1, 1 },
    }
end
function Frame:SetBackdropColor(r, g, b, a) self.backdrop.bg = { r, g, b, a or 1 } end
function Frame:SetBackdropBorderColor(r, g, b, a) self.backdrop.edge = { r, g, b, a or 1 } end

-- Textures
function Texture:SetTexture(f)
    self.file, self.atlas, self.solid = f, nil, false
end
function Texture:SetColorTexture(r, g, b, a)
    self.file, self.atlas, self.gradient, self.color = nil, nil, nil, { r, g, b, a or 1 }
    self.solid = true
end
function Texture:SetAtlas(name)
    self.atlas, self.file, self.solid = name, nil, false
end
function Texture:SetTexCoord(l, r, t, b) self.coords = { l, r, t, b } end
function Texture:SetBlendMode(mode) self.add = mode == "ADD" end
function Texture:SetRotation(angle) self.rotation = angle end
function Texture:SetDesaturated(on)
    assert(type(on) == "boolean")
    self.gray = on
end
function Texture:SetVertexColor(r, g, b, a)
    self.color = { r, g, b, a or 1 }
    self.gradient = nil
end
function Texture:SetGradient(dir, a, b) self.gradient = { dir, a, b } end
function Texture:SetTextureSliceMargins(l, t, r, b) self.slice = { l, t, r, b } end
function Texture:SetSnapToPixelGrid() end
function Texture:SetTexelSnappingBias() end

-- Font strings
function FontString:SetFontObject(f)
    f = type(f) == "string" and assert(Sim.fonts[f], "unknown font " .. f) or f
    self.font = f
    self.color = { f.color[1], f.color[2], f.color[3], 1 }
    touch()
end
function FontString:SetFont(_, size)
    self.font = { file = self.font.file, size = size, color = self.color, shadow = self.font.shadow }
    touch()
    return true
end
function FontString:SetShadowOffset() end
function FontString:SetShadowColor() end
function FontString:SetMaxLines(n) self.maxLines = n end
function FontString:SetJustifyV() end
function FontString:GetFont() return self.font.file, self.font.size end
function FontString:SetText(t)
    assert(self.font, "Font not set")
    t = t == nil and "" or tostring(t)
    if t ~= self.text then
        self.text = t
        touch()
    end
end
function FontString:GetText() return self.text end
function FontString:SetTextColor(r, g, b, a) self.color = { r, g, b, a or 1 } end
function FontString:SetJustifyH(j) self.justify = j end
function FontString:SetWordWrap(on)
    self.wrap = on
    touch()
end
function FontString:SetNonSpaceWrap(on) self.nonSpace = on end
function FontString:SetSpacing(s)
    self.spacing = s
    touch()
end
function FontString:Lines(width)
    if width == 0 or not self.wrap then width = 100000 end
    return host.wrap(self.text, self.font.file, self.font.size, width),
        host.lines(self.text, self.font.file, self.font.size, width)
end
function FontString:NaturalWidth() return self:GetUnboundedStringWidth() end
function FontString:Limit() return self.w > 0 and self.w or self.fixedW or 0 end
function FontString:GetUnboundedStringWidth() return (host.measure(self.text, self.font.file, self.font.size)) end
function FontString:GetStringWidth()
    local limit = self:Limit()
    local w = self:GetUnboundedStringWidth()
    return limit > 0 and min(limit, w) or w
end
function FontString:IsTruncated()
    local limit = self:Limit()
    return limit > 0 and self:GetUnboundedStringWidth() > limit
end
function FontString:GetWrappedWidth() return (self:Lines(self:Limit())) end
function FontString:GetStringHeight()
    if #self.points > 0 and self.w == 0 and self.cacheAt ~= dirty and not self.solving then rect(self) end
    local _, n = self:Lines(self:Limit())
    return n * (floor(self.font.size * 1.21 + 0.5) + self.spacing) - self.spacing
end

-- Edit boxes
function EditBox:SetMultiLine(on) self.multi = on end
function EditBox:SetAutoFocus() end
function EditBox:SetFontObject(f) self.font = type(f) == "string" and Sim.fonts[f] or f end
function EditBox:SetTextInsets(l, r) self.insets = { l, r } end
function EditBox:SetSpacing(s) self.spacing = s end
function EditBox:SetTextColor(r, g, b, a) self.color = { r, g, b, a or 1 } end
function EditBox:HighlightText() end
function EditBox:SetCursorPosition() end
function EditBox:GetText() return self.text or "" end
function EditBox:SetText(t, user)
    self.text = t or ""
    touch()
    if self.scripts.OnTextChanged then self.scripts.OnTextChanged(self, user == true) end
end
function EditBox:Insert(t) self:SetText(self:GetText() .. t, true) end
function EditBox:GetCursorPosition() return #self:GetText() end
function EditBox:SetFocus()
    if Sim.focus == self then return end
    if Sim.focus then Sim.focus:ClearFocus() end
    Sim.focus = self
    if self.scripts.OnEditFocusGained then self.scripts.OnEditFocusGained(self) end
end
function EditBox:ClearFocus()
    if Sim.focus ~= self then return end
    Sim.focus = nil
    if self.scripts.OnEditFocusLost then self.scripts.OnEditFocusLost(self) end
end
function EditBox:HasFocus() return Sim.focus == self end
function EditBox:GetHeight()
    if not self.multi then return Region.GetHeight(self) end
    local n = host.lines(self:GetText(), self.font.file, self.font.size, self.w > 0 and self.w or 100000)
    return n * (floor(self.font.size * 1.21 + 0.5) + (self.spacing or 0))
end

-- Lines of the charts.
function Line:SetStartPoint(point, rel, x, y) self.from = { point, rel, x or 0, y or 0 } end
function Line:SetEndPoint(point, rel, x, y) self.to = { point, rel, x or 0, y or 0 } end
function Line:SetThickness(n) self.thickness = n end
function Line:SetColorTexture(r, g, b, a) self.color = { r, g, b, a or 1 } end

-- An unknown method is noted and fails the run. Methods an addon only asks for because other clients have them:
local PROBED = { SetGradientAlpha = true, SetMinResize = true, SetMaxResize = true, NineSlice = true }

local function strict(class, name, bases)
    class.__index = function(_, key)
        local v = rawget(class, key)
        for _, base in ipairs(bases) do
            if v == nil then v = rawget(base, key) end
        end
        if v == nil and type(key) == "string" and not PROBED[key] and key:match("^%u%l+%u") then
            Sim.missing[name .. ":" .. key] = true
        end
        return v
    end
end
strict(Frame, "Frame", { Region })
strict(EditBox, "EditBox", { Frame, Region })
strict(Texture, "Texture", { Region })
strict(FontString, "FontString", { Region })
strict(Line, "Line", { Region })

-- Font objects of the game: size and default color.
local GOLD, WHITE, GREY = { 1, 0.82, 0 }, { 1, 1, 1 }, { 0.5, 0.5, 0.5 }
for name, def in pairs({
    GameFontNormal = { 12, GOLD },
    GameFontNormalSmall = { 10, GOLD },
    GameFontNormalLarge = { 16, GOLD },
    GameFontHighlight = { 12, WHITE },
    GameFontHighlightSmall = { 10, WHITE },
    GameFontHighlightLarge = { 16, WHITE },
    GameFontDisableSmall = { 10, GREY },
    GameFontDisable = { 12, GREY },
    ChatFontNormal = { 14, WHITE },
    GameTooltipHeaderText = { 14, GOLD },
    GameTooltipText = { 12, WHITE },
}) do
    Sim.fonts[name] = { file = "Fonts\\FRIZQT__.TTF", size = def[1], color = def[2], shadow = true }
    _G[name] = Sim.fonts[name]
end

UIParent = new(Frame, "Frame", nil, "UIParent")
UIParent.isRoot, UIParent.w, UIParent.h = true, 1366, 768
UISpecialFrames = {}

-- The game's own templates, as Blizzard_SharedXML of Forever defines them: art, offsets, fonts.
local function piece(f, layer, file, w, h, coords)
    local t = f:CreateTexture(nil, layer)
    t:SetTexture(file)
    t:SetSize(w, h)
    if coords then t:SetTexCoord(unpack(coords)) end
    return t
end
local TEMPLATES = {
    BackdropTemplate = function() end,
    TooltipBackdropTemplate = function(f)
        f.backdrop = { style = "tooltip", bg = { 0.03, 0.03, 0.03, 0.95 }, edge = { 1, 1, 1, 1 } }
    end,
    UIPanelCloseButton = function(f)
        f:SetSize(24, 24)
        local t = f:CreateTexture(nil, "ARTWORK")
        t:SetAtlas("RedButton-Exit")
        f:SetNormalTexture(t)
    end,
    UICheckButtonTemplate = function(f)
        f:SetSize(32, 32)
        f:SetNormalTexture("Interface\\Buttons\\UI-CheckBox-Up")
        local check = f:CreateTexture(nil, "OVERLAY")
        check:SetTexture("Interface\\Buttons\\UI-CheckBox-Check")
        f:SetCheckedTexture(check)
        f.Text = f:CreateFontString(nil, "ARTWORK", "GameFontNormalSmall")
        f.Text:SetPoint("LEFT", f, "RIGHT", -2, 0)
    end,
    UIPanelButtonTemplate = function(f)
        f:SetSize(40, 22)
        f.panelArt = {}
        local left = piece(f, "BACKGROUND", nil, 12, 22, { 0, 0.09375, 0, 0.6875 })
        left:SetPoint("TOPLEFT")
        left:SetPoint("BOTTOMLEFT")
        local right = piece(f, "BACKGROUND", nil, 12, 22, { 0.53125, 0.625, 0, 0.6875 })
        right:SetPoint("TOPRIGHT")
        right:SetPoint("BOTTOMRIGHT")
        local middle = piece(f, "BACKGROUND", nil, 12, 22, { 0.09375, 0.53125, 0, 0.6875 })
        middle:SetPoint("TOPLEFT", left, "TOPRIGHT")
        middle:SetPoint("BOTTOMRIGHT", right, "BOTTOMLEFT")
        f.panelArt = { left, middle, right }
        f.fonts = { "GameFontNormal", "GameFontDisable" }
        f.label_ = f:CreateFontString(nil, "ARTWORK", "GameFontNormal")
        f.label_:SetPoint("CENTER")
        f.label_:SetWordWrap(false)
    end,
    InputBoxTemplate = function(f)
        f:SetFontObject("ChatFontNormal")
        local function border(side, w)
            local t = f:CreateTexture(nil, "BACKGROUND")
            t:SetAtlas("common-search-border-" .. side)
            t:SetSize(w, 20)
            return t
        end
        local left, right, middle = border("left", 8), border("right", 8), border("middle", 10)
        left:SetPoint("LEFT", -5, 0)
        right:SetPoint("RIGHT", 0, 0)
        middle:SetPoint("LEFT", left, "RIGHT")
        middle:SetPoint("RIGHT", right, "LEFT")
    end,
    UIPanelScrollFrameTemplate = function(f)
        local bar = CreateFrame("Slider", nil, f)
        bar:SetWidth(16)
        bar:SetPoint("TOPLEFT", f, "TOPRIGHT", 6, -16)
        bar:SetPoint("BOTTOMLEFT", f, "BOTTOMRIGHT", 6, 16)
        local arrow = { 0.2, 0.8, 0.25, 0.75 }
        piece(bar, "ARTWORK", "Interface\\Buttons\\UI-ScrollBar-ScrollUpButton-Up", 18, 16, arrow):SetPoint(
            "BOTTOM",
            bar,
            "TOP"
        )
        piece(bar, "ARTWORK", "Interface\\Buttons\\UI-ScrollBar-ScrollDownButton-Up", 18, 16, arrow):SetPoint(
            "TOP",
            bar,
            "BOTTOM"
        )
        bar:SetThumbTexture(
            piece(bar, "ARTWORK", "Interface\\Buttons\\UI-ScrollBar-Knob", 18, 24, { 0.2, 0.8, 0.125, 0.875 })
        )
        bar.scrolls = f
    end,
}

function CreateFrame(kind, name, parent, template)
    local f = new(kind == "EditBox" and EditBox or Frame, kind, parent, name)
    if kind == "Button" or kind == "CheckButton" or kind == "EditBox" then f.mouse = true end
    if kind == "EditBox" then f.color = { 1, 1, 1, 1 } end
    Sim.frames[#Sim.frames + 1] = f
    if parent then parent.children[#parent.children + 1] = f end
    if name then _G[name] = f end
    if template then assert(TEMPLATES[template], "unknown template " .. template)(f) end
    return f
end
function CreateColor(r, g, b, a) return { r = r, g = g, b = b, a = a or 1 } end
C_Texture = { GetAtlasInfo = function(name) return host.atlas(name) end }

Minimap = CreateFrame("Frame", "Minimap", UIParent)
Minimap:SetSize(140, 140)
Minimap:SetPoint("TOPRIGHT", -20, -20)
Minimap.strata, Minimap.shown = "LOW", false -- in no picture

-- Events reach every frame that registered for them, in the order the frames were created.
function Sim.Fire(event, ...)
    for _, f in ipairs({ unpack(Sim.frames) }) do
        if f.events and f.events[event] and f.scripts.OnEvent then f.scripts.OnEvent(f, event, ...) end
    end
    Sim.Settle()
end

-- The tooltips of the game, as far as addons fill them. A line with wrap breaks at WRAP or at the longest other line.
local WRAP = 250
local function tooltip(name)
    local tip = CreateFrame("Frame", name, UIParent, "TooltipBackdropTemplate")
    tip.strata, tip.shown, tip.rows, tip.used = "FULLSCREEN", false, {}, 0
    tip.backdrop.bg = { 0.085, 0.09, 0.16, 0.95 } -- measured in a screenshot of Forever
    function tip:ClearLines()
        for _, row in ipairs(self.rows) do
            row.left:Hide()
            row.right:Hide()
        end
        self.used = 0
    end
    function tip:SetOwner(owner)
        self.owner = owner
        self:ClearAllPoints()
        self:ClearLines()
        self:Hide()
    end
    function tip:GetOwner() return self.owner end
    function tip:IsOwned(f) return self.owner == f end
    function tip:row(text, r, g, b, wrap)
        self.used = self.used + 1
        local n = self.used
        local row = self.rows[n]
        if not row then
            local font = n == 1 and "GameTooltipHeaderText" or "GameTooltipText"
            row = {
                left = self:CreateFontString(nil, "ARTWORK", font),
                right = self:CreateFontString(nil, "ARTWORK", font),
            }
            row.left:SetJustifyH("LEFT")
            row.right:SetJustifyH("RIGHT")
            row.right:SetWordWrap(false)
            self.rows[n] = row
        end
        row.wrap = wrap and true or false
        row.left:SetWordWrap(row.wrap)
        row.left:SetText(text or "")
        row.left:SetTextColor(r or 1, g or (r and 1 or 0.82), b or (r and 1 or 0))
        row.right:SetText("")
        row.left:Show()
        row.right:Show()
        return row
    end
    function tip:AddLine(text, r, g, b, wrap) self:row(text, r, g, b, wrap) end
    function tip:SetText(text, r, g, b, _, wrap)
        self:ClearLines()
        self:row(text, r, g, b, wrap)
    end
    function tip:AddDoubleLine(left, right, lr, lg, lb, rr, rg, rb)
        local row = self:row(left, lr, lg, lb)
        row.right:SetText(right or "")
        row.right:SetTextColor(rr or 1, rg or 0.82, rb or 0)
    end
    function tip:Show()
        local width = 0
        for n = 1, self.used do
            local row = self.rows[n]
            local w = row.left:GetUnboundedStringWidth()
            if row.right:GetText() ~= "" then w = w + row.right:GetUnboundedStringWidth() + 24 end
            width = max(width, row.wrap and min(w, WRAP) or w)
        end
        width = math.ceil(width)
        local y = -10
        for n = 1, self.used do
            local row = self.rows[n]
            row.left:ClearAllPoints()
            row.left:SetPoint("TOPLEFT", self, "TOPLEFT", 10, y)
            row.left:SetWidth(row.wrap and width or 0)
            row.right:ClearAllPoints()
            row.right:SetPoint("TOPRIGHT", self, "TOPRIGHT", -10, y)
            y = y - max(row.left:GetStringHeight(), n == 1 and 17 or 15) - (n == 1 and 2 or 0)
        end
        self:SetSize(width + 20, -y + 8)
        if #self.points == 0 then self:SetPoint("TOPRIGHT", self.owner, "TOPLEFT", -6, 0) end
        Region.Show(self)
    end
    return tip
end
tooltip("GameTooltip")
tooltip("ItemRefTooltip")

-- Drawing list for the host --------------------------------------------------------------------------------------------------------------------------

local LAYER = { BACKGROUND = 1, BORDER = 2, ARTWORK = 3, OVERLAY = 4, HIGHLIGHT = 5 }
local STRATA = { BACKGROUND = 0, LOW = 1, MEDIUM = 2, HIGH = 3, DIALOG = 4, FULLSCREEN = 5, FULLSCREEN_DIALOG = 6 }

local function placeThumb(f)
    local low, high, value = f.low or 0, f.high or 0, f.value or 0
    if f.scrolls then
        high, value = f.scrolls:GetVerticalScrollRange(), f.scrolls:GetVerticalScroll()
    end
    local part = high > low and (value - low) / (high - low) or 0
    f.thumb:ClearAllPoints()
    f.thumb:SetPoint("TOP", f, "TOP", 0, -part * (f:GetHeight() - f.thumb.h))
end

-- Which texture of a button shows: the one of its state.
local function hidden(f, o)
    if o.state == "normal" then return not f:IsEnabled() and f.disabledTex ~= nil end
    if o.state == "disabled" then return f:IsEnabled() end
    return o.state == "checked" and not f.checked
end

function Sim.Draw()
    Sim.Settle()
    local out = {}
    local function visit(f, alpha, clip, strata)
        if not f.shown then return end
        alpha = alpha * f.alpha
        strata = f.strata and STRATA[f.strata] or strata
        if f.scrollParent then
            local l, b, r, t = rect(f.scrollParent)
            clip = l and { max(clip[1], l), max(clip[2], b), min(clip[3], r), min(clip[4], t) } or clip
        end
        if f.thumb then placeThumb(f) end
        for _, t in ipairs(f.panelArt or {}) do
            t.file = "Interface\\Buttons\\UI-Panel-Button-" .. (f:IsEnabled() and "Up" or "Disabled")
        end
        local s = f:GetEffectiveScale()
        local function add(o, item)
            local l, b, r, t = rect(o)
            if not l or r <= l and o.kind ~= "FontString" then return end
            item.l, item.b, item.r, item.t, item.clip, item.scale = l, b, r, t, clip, s
            item.key =
                { strata, f.level, LAYER[o.layer or "ARTWORK"], o.kind == "FontString" and 1 or 0, o.sub or 0, o.order }
            out[#out + 1] = item
        end
        for _, o in ipairs(f.regions) do
            if o.shown and alpha * o.alpha > 0 and o.layer ~= "HIGHLIGHT" and not hidden(f, o) then
                local c = o.color
                if o.isFill then
                    local span = (f.high or 1) - (f.low or 0)
                    local part = span > 0 and max(0, min(1, ((f.value or 0) - (f.low or 0)) / span)) or 0
                    local l, b, r, t = rect(f)
                    if l and part > 0 then
                        out[#out + 1] = {
                            kind = "tex",
                            file = o.file,
                            l = l,
                            b = b,
                            r = l + (r - l) * part,
                            t = t,
                            clip = clip,
                            scale = s,
                            r1 = c[1],
                            g1 = c[2],
                            b1 = c[3],
                            a = c[4] * alpha,
                            key = { strata, f.level, LAYER.BORDER, 0, 0, o.order },
                        }
                    end
                elseif o.kind == "Line" then
                    local function at(p)
                        local l, b, r, t = rect(p[2])
                        if not l then return nil end
                        local fx, fy = unpack(FRACTION[p[1]])
                        return l + (r - l) * fx + p[3] * s, b + (t - b) * fy + p[4] * s
                    end
                    if o.from and o.to then
                        local x1, y1 = at(o.from)
                        local x2, y2 = at(o.to)
                        if x1 and x2 then
                            out[#out + 1] = {
                                kind = "line",
                                l = x1,
                                b = y1,
                                r = x2,
                                t = y2,
                                width = o.thickness * s,
                                clip = clip,
                                scale = s,
                                r1 = c[1],
                                g1 = c[2],
                                b1 = c[3],
                                a = c[4] * alpha,
                                key = { strata, f.level, LAYER[o.layer], 0, o.sub or 0, o.order },
                            }
                        end
                    end
                else
                    if o.kind == "Texture" then
                        if o.file or o.solid or o.atlas then
                            add(o, {
                                kind = "tex",
                                file = o.file,
                                atlas = o.atlas,
                                coords = o.coords,
                                r1 = c[1],
                                g1 = c[2],
                                b1 = c[3],
                                a = c[4] * alpha * o.alpha,
                                slice = o.slice,
                                gradient = o.gradient,
                                rotation = o.rotation,
                                add = o.add,
                                gray = o.gray,
                            })
                        end
                    elseif o.text ~= "" then
                        add(o, {
                            kind = "text",
                            text = o.text,
                            font = o.font.file,
                            size = o.font.size,
                            shadow = o.font.shadow,
                            r1 = c[1],
                            g1 = c[2],
                            b1 = c[3],
                            a = c[4] * alpha * o.alpha,
                            justify = o.justify,
                            wrap = o.wrap,
                            spacing = o.spacing,
                        })
                    end
                end
            end
        end
        if f.backdrop then
            local l, b, r, t = rect(f)
            if l then
                local d = f.backdrop
                out[#out + 1] = {
                    kind = "panel",
                    style = d.style,
                    l = l,
                    b = b,
                    r = r,
                    t = t,
                    clip = clip,
                    scale = s,
                    a = alpha,
                    bg = d.bg,
                    edge = d.edge,
                    key = { strata, f.level, 0, 0, 0, f.order },
                }
            end
        end
        if f.kind == "EditBox" and f:GetText() ~= "" then
            add(f, {
                kind = "text",
                text = f:GetText(),
                font = f.font.file,
                size = f.font.size,
                shadow = f.font.shadow,
                r1 = f.color[1],
                g1 = f.color[2],
                b1 = f.color[3],
                a = alpha,
                justify = "LEFT",
                wrap = f.multi or false,
                spacing = f.spacing or 0,
                top = f.multi,
                inset = f.insets and f.insets[1] or 0,
            })
        end
        for _, c in ipairs(f.children) do
            visit(c, alpha, clip, strata)
        end
    end
    visit(UIParent, 1, { 0, 0, UIParent.w, UIParent.h }, 2)
    table.sort(out, function(x, y)
        for i = 1, 6 do
            if x.key[i] ~= y.key[i] then return x.key[i] < y.key[i] end
        end
        return false
    end)
    return out
end

return Sim
