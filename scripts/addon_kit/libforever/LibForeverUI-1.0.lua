-- LibForeverUI-1.0: Canonical Dark Stone & Bronze UI widget library for WoW Forever addons.
local MAJOR, MINOR = "LibForeverUI-1.0", 1
local UI = LibStub and LibStub:NewLibrary(MAJOR, MINOR)
if not UI then return end

UI.THEME = {
    bg           = { 0.055, 0.043, 0.031, 0.96 }, -- #0e0b08 canvas
    bar          = { 0.086, 0.071, 0.051, 0.98 }, -- #16120d title/footer bar
    panel        = { 0.043, 0.035, 0.027, 0.96 }, -- #0b0907 inset panel
    card         = { 0.098, 0.078, 0.059, 0.96 }, -- #19140f elevated card
    border       = { 0.361, 0.275, 0.157, 0.95 }, -- #5c4628 bronze 1px border
    borderHi     = { 0.604, 0.471, 0.251, 1.00 }, -- #9a7840 hover/focus border
    borderSubtle = { 0.220, 0.173, 0.114, 0.85 },
    outerShadow  = { 0.000, 0.000, 0.000, 0.85 },
    gold         = { 1.000, 0.820, 0.000, 1.00 }, -- #ffd100 WoW gold accent
    primary      = { 0.431, 0.098, 0.082, 1.00 }, -- #6e1915 crimson primary button
    primaryHi    = { 0.560, 0.145, 0.118, 1.00 },
    ghost        = { 0.125, 0.102, 0.078, 0.92 },
    ghostHi      = { 0.185, 0.149, 0.110, 0.96 },
    closeHover   = { 0.560, 0.145, 0.118, 0.95 },
    text         = { 0.945, 0.918, 0.867, 1.00 },
    muted        = { 0.659, 0.600, 0.541, 1.00 },
    line         = { 0.280, 0.220, 0.140, 0.70 },
    rowAlt       = { 1.000, 1.000, 1.000, 0.03 },
    rowHover     = { 1.000, 0.820, 0.000, 0.08 },
}

local T = UI.THEME

function UI.ColorTex(tex, c)
    tex:SetColorTexture(c[1], c[2], c[3], c[4] or 1)
    return tex
end

function UI.Solid(parent, layer, c, sublevel)
    local tex = parent:CreateTexture(nil, layer or "BACKGROUND", nil, sublevel)
    if tex.SetSnapToPixelGrid then tex:SetSnapToPixelGrid(false) end
    if tex.SetTexelSnappingBias then tex:SetTexelSnappingBias(0) end
    return UI.ColorTex(tex, c)
end

function UI.FrameBox(parent, bg, border, inset)
    local box = { edges = {} }
    inset = inset or 0
    if bg then
        box.bg = UI.Solid(parent, "BACKGROUND", bg, -6)
        box.bg:SetPoint("TOPLEFT", parent, "TOPLEFT", inset, -inset)
        box.bg:SetPoint("BOTTOMRIGHT", parent, "BOTTOMRIGHT", -inset, inset)
    end
    if border then
        local top = UI.Solid(parent, "BORDER", border, 2)
        top:SetPoint("TOPLEFT", parent, "TOPLEFT", inset, -inset)
        top:SetPoint("TOPRIGHT", parent, "TOPRIGHT", -inset, -inset)
        top:SetHeight(1)
        local bottom = UI.Solid(parent, "BORDER", border, 2)
        bottom:SetPoint("BOTTOMLEFT", parent, "BOTTOMLEFT", inset, inset)
        bottom:SetPoint("BOTTOMRIGHT", parent, "BOTTOMRIGHT", -inset, inset)
        bottom:SetHeight(1)
        local left = UI.Solid(parent, "BORDER", border, 2)
        left:SetPoint("TOPLEFT", parent, "TOPLEFT", inset, -inset - 1)
        left:SetPoint("BOTTOMLEFT", parent, "BOTTOMLEFT", inset, inset + 1)
        left:SetWidth(1)
        local right = UI.Solid(parent, "BORDER", border, 2)
        right:SetPoint("TOPRIGHT", parent, "TOPRIGHT", -inset, -inset - 1)
        right:SetPoint("BOTTOMRIGHT", parent, "BOTTOMRIGHT", -inset, inset + 1)
        right:SetWidth(1)
        box.edges = { top, bottom, left, right }
    end
    function box:SetBorder(c)
        for _, edge in ipairs(self.edges) do UI.ColorTex(edge, c) end
    end
    function box:SetBg(c)
        if self.bg then UI.ColorTex(self.bg, c) end
    end
    return box
end

function UI.Divider(parent, pointA, xA, yA, pointB, xB, yB, c)
    local line = UI.Solid(parent, "BORDER", c or T.line, 1)
    line:SetPoint(pointA, parent, pointA, xA, yA)
    line:SetPoint(pointB, parent, pointB, xB, yB)
    line:SetHeight(1)
    return line
end

function UI.FlatButton(parent, kind)
    local btn = CreateFrame("Button", nil, parent)
    btn.kind = kind or "ghost"
    btn.active = false
    btn.hovered = false
    btn.box = UI.FrameBox(btn, btn.kind == "primary" and T.primary or T.ghost, T.border)
    local label = btn:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
    label:SetPoint("CENTER", btn, "CENTER", 0, 0)
    btn.label = label
    function btn:SetText(txt) self.label:SetText(txt) end
    function btn:GetText() return self.label:GetText() end
    function btn:Paint()
        if self.kind == "primary" then
            self.box:SetBg(self.hovered and T.primaryHi or T.primary)
            self.box:SetBorder(self.hovered and T.gold or T.borderHi)
            self.label:SetTextColor(1, 0.95, 0.85)
        else
            self.box:SetBg((self.active or self.hovered) and T.ghostHi or T.ghost)
            self.box:SetBorder(self.active and T.gold or (self.hovered and T.borderHi or T.border))
            local tc = self.active and T.gold or T.text
            self.label:SetTextColor(tc[1], tc[2], tc[3])
        end
    end
    function btn:SetActive(on)
        self.active = on and true or false
        self:Paint()
    end
    btn:SetScript("OnEnter", function(self) self.hovered = true; self:Paint() end)
    btn:SetScript("OnLeave", function(self) self.hovered = false; self:Paint() end)
    btn:Paint()
    return btn
end

-- Compact horizontal segmented radio control (options = { { value = "...", label = "..." }, ... }).
function UI.SegmentedControl(parent, options, getValue, onChange, btnWidth, height)
    local holder = CreateFrame("Frame", nil, parent)
    local bw = btnWidth or 88
    local bh = height or 22
    holder:SetSize(#options * bw + math.max(0, #options - 1) * 4, bh)
    holder.buttons = {}

    local function sync()
        local cur = getValue and getValue()
        for _, b in ipairs(holder.buttons) do
            b:SetActive(b._value == cur)
        end
    end
    holder.Refresh = sync

    for i, opt in ipairs(options) do
        local b = UI.FlatButton(holder, "ghost")
        b:SetSize(bw, bh)
        b:SetPoint("LEFT", holder, "LEFT", (i - 1) * (bw + 4), 0)
        b:SetText(opt.label or tostring(opt.value))
        b._value = opt.value
        b:SetScript("OnClick", function()
            if onChange then onChange(opt.value) end
            sync()
        end)
        holder.buttons[i] = b
    end
    sync()
    return holder
end

function UI.ApplyWindow(frame, titleText, minW, minH)
    frame.outerBox = UI.FrameBox(frame, nil, T.outerShadow, -1)
    frame.mainBox = UI.FrameBox(frame, T.bg, T.border, 0)
    frame:SetMovable(true)
    frame:SetResizable(true)
    frame:SetClampedToScreen(true)
    frame:EnableMouse(true)
    frame:RegisterForDrag("LeftButton")
    if frame.SetResizeBounds then
        frame:SetResizeBounds(minW or 260, minH or 180)
    elseif frame.SetMinResize then
        frame:SetMinResize(minW or 260, minH or 180)
    end
    frame:SetScript("OnDragStart", frame.StartMoving)
    frame:SetScript("OnDragStop", frame.StopMovingOrSizing)

    local fname = frame.GetName and frame:GetName()
    if fname and UISpecialFrames then
        table.insert(UISpecialFrames, fname)
    end

    local header = CreateFrame("Frame", nil, frame)
    header:SetHeight(30)
    header:SetPoint("TOPLEFT", 1, -1)
    header:SetPoint("TOPRIGHT", -1, -1)
    UI.Solid(header, "BACKGROUND", T.bar, -4):SetAllPoints()
    UI.Divider(header, "BOTTOMLEFT", 0, 0, "BOTTOMRIGHT", 0, 0, T.border)

    local title = header:CreateFontString(nil, "OVERLAY", "GameFontNormal")
    title:SetPoint("LEFT", 10, 0)
    title:SetTextColor(T.gold[1], T.gold[2], T.gold[3])
    title:SetText(titleText or "")

    local close = UI.FlatButton(header, "ghost")
    close:SetSize(22, 22)
    close:SetPoint("RIGHT", -4, 0)
    close:SetText("\195\151")
    close:SetScript("OnClick", function() frame:Hide() end)
    close:SetScript("OnEnter", function(self) self.box:SetBg(T.closeHover); self.box:SetBorder(T.borderHi) end)
    close:SetScript("OnLeave", function(self) self:Paint() end)

    local grip = CreateFrame("Button", nil, frame)
    grip:SetSize(16, 16)
    grip:SetPoint("BOTTOMRIGHT", -3, 3)
    local dots = {}
    for _, pos in ipairs({ { 11, 3 }, { 7, 3 }, { 3, 3 }, { 11, 7 }, { 7, 7 }, { 11, 11 } }) do
        local dot = UI.Solid(grip, "ARTWORK", T.border, 1)
        dot:SetSize(2, 2)
        dot:SetPoint("BOTTOMLEFT", grip, "BOTTOMLEFT", pos[1], pos[2])
        dots[#dots + 1] = dot
    end
    grip:SetScript("OnMouseDown", function()
        frame._sizing = true
        frame:StartSizing("BOTTOMRIGHT")
    end)
    grip:SetScript("OnMouseUp", function()
        if frame._sizing then
            frame._sizing = false
            frame:StopMovingOrSizing()
        end
    end)
    grip:SetScript("OnEnter", function()
        for _, d in ipairs(dots) do UI.ColorTex(d, T.gold) end
    end)
    grip:SetScript("OnLeave", function()
        for _, d in ipairs(dots) do UI.ColorTex(d, T.border) end
    end)
    grip:SetScript("OnHide", function()
        if frame._sizing then
            frame._sizing = false
            frame:StopMovingOrSizing()
        end
    end)

    frame.header = header
    frame.title = title
    frame.closeButton = close
    frame.resizeGrip = grip
    return frame
end
