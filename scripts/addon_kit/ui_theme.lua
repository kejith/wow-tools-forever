-- Canonical WoW Tools Forever / GoldPerHour dark-stone & bronze UI core library.
-- Copy into a new addon or generate via `scripts/addon_kit/scaffold.py`.
local _, ns = ...

local Theme = {
    -- Exact canonical Dark Stone & Bronze palette shared by WoWToolsForever and GoldPerHour
    BG = { 0.055, 0.043, 0.031, 0.96 },          -- #0e0b08 canvas
    HEADER_BG = { 0.086, 0.071, 0.051, 0.98 },   -- #16120d title/footer bar
    PANEL_BG = { 0.043, 0.035, 0.027, 0.96 },    -- #0b0907 inset panel
    CARD_BG = { 0.098, 0.078, 0.059, 0.96 },     -- #19140f elevated card
    BORDER = { 0.361, 0.275, 0.157, 0.95 },      -- #5c4628 bronze 1px border
    BORDER_HI = { 0.604, 0.471, 0.251, 1.0 },    -- #9a7840 hover/focus border
    BORDER_SUBTLE = { 0.220, 0.173, 0.114, 0.85 },
    OUTER_SHADOW = { 0.0, 0.0, 0.0, 0.85 },
    ACCENT = { 1.0, 0.82, 0.0, 1.0 },            -- #ffd100 WoW gold accent
    PRIMARY = { 0.431, 0.098, 0.082, 1.0 },      -- #6e1915 crimson primary button
    PRIMARY_HI = { 0.560, 0.145, 0.118, 1.0 },
    GHOST = { 0.125, 0.102, 0.078, 0.92 },
    GHOST_HI = { 0.185, 0.149, 0.110, 0.96 },
    CLOSE_HOVER = { 0.560, 0.145, 0.118, 0.95 },
    TEXT = { 0.945, 0.918, 0.867, 1.0 },
    MUTED = { 0.659, 0.600, 0.541, 1.0 },
    LINE = { 0.280, 0.220, 0.140, 0.70 },
}

function Theme.IsSecret(value)
    return issecretvalue ~= nil and issecretvalue(value)
end

function Theme.ColorTex(tex, c)
    tex:SetColorTexture(c[1], c[2], c[3], c[4] or 1)
    return tex
end

function Theme.Solid(parent, layer, c, sublevel)
    local tex = parent:CreateTexture(nil, layer or "BACKGROUND", nil, sublevel)
    if tex.SetSnapToPixelGrid then tex:SetSnapToPixelGrid(false) end
    if tex.SetTexelSnappingBias then tex:SetTexelSnappingBias(0) end
    return Theme.ColorTex(tex, c)
end

-- Crisp 1px pixel-aligned border made of four edge textures, plus optional fill.
function Theme.FrameBox(parent, bg, border, inset)
    local box = { edges = {} }
    inset = inset or 0
    if bg then
        box.bg = Theme.Solid(parent, "BACKGROUND", bg, -6)
        box.bg:SetPoint("TOPLEFT", parent, "TOPLEFT", inset, -inset)
        box.bg:SetPoint("BOTTOMRIGHT", parent, "BOTTOMRIGHT", -inset, inset)
    end
    if border then
        local top = Theme.Solid(parent, "BORDER", border, 2)
        top:SetPoint("TOPLEFT", parent, "TOPLEFT", inset, -inset)
        top:SetPoint("TOPRIGHT", parent, "TOPRIGHT", -inset, -inset)
        top:SetHeight(1)
        local bottom = Theme.Solid(parent, "BORDER", border, 2)
        bottom:SetPoint("BOTTOMLEFT", parent, "BOTTOMLEFT", inset, inset)
        bottom:SetPoint("BOTTOMRIGHT", parent, "BOTTOMRIGHT", -inset, inset)
        bottom:SetHeight(1)
        local left = Theme.Solid(parent, "BORDER", border, 2)
        left:SetPoint("TOPLEFT", parent, "TOPLEFT", inset, -inset - 1)
        left:SetPoint("BOTTOMLEFT", parent, "BOTTOMLEFT", inset, inset + 1)
        left:SetWidth(1)
        local right = Theme.Solid(parent, "BORDER", border, 2)
        right:SetPoint("TOPRIGHT", parent, "TOPRIGHT", -inset, -inset - 1)
        right:SetPoint("BOTTOMRIGHT", parent, "BOTTOMRIGHT", -inset, inset + 1)
        right:SetWidth(1)
        box.edges = { top, bottom, left, right }
    end
    function box:SetBorder(c)
        for _, edge in ipairs(self.edges) do Theme.ColorTex(edge, c) end
    end
    function box:SetBg(c)
        if self.bg then Theme.ColorTex(self.bg, c) end
    end
    return box
end

function Theme.Divider(parent, pointA, xA, yA, pointB, xB, yB, c)
    local line = Theme.Solid(parent, "BORDER", c or Theme.LINE, 1)
    line:SetPoint(pointA, parent, pointA, xA, yA)
    line:SetPoint(pointB, parent, pointB, xB, yB)
    line:SetHeight(1)
    return line
end

function Theme.FlatButton(parent, kind)
    local btn = CreateFrame("Button", nil, parent)
    btn.kind = kind or "ghost"
    btn.active = false
    btn.hovered = false
    btn.box = Theme.FrameBox(btn, btn.kind == "primary" and Theme.PRIMARY or Theme.GHOST, Theme.BORDER)
    local label = btn:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
    label:SetPoint("CENTER", btn, "CENTER", 0, 0)
    btn.label = label
    function btn:Paint()
        if self.kind == "primary" then
            self.box:SetBg(self.hovered and Theme.PRIMARY_HI or Theme.PRIMARY)
            self.box:SetBorder(self.hovered and Theme.ACCENT or Theme.BORDER_HI)
            self.label:SetTextColor(1, 0.95, 0.85)
        else
            self.box:SetBg((self.active or self.hovered) and Theme.GHOST_HI or Theme.GHOST)
            self.box:SetBorder(self.active and Theme.ACCENT or (self.hovered and Theme.BORDER_HI or Theme.BORDER))
            local tc = self.active and Theme.ACCENT or Theme.TEXT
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

function Theme.RegisterSettings(panel, name)
    if Settings and Settings.RegisterCanvasLayoutCategory and Settings.RegisterAddOnCategory then
        local ok, cat = pcall(Settings.RegisterCanvasLayoutCategory, panel, name or panel.name)
        if ok and cat then
            pcall(Settings.RegisterAddOnCategory, cat)
            return cat
        end
    elseif InterfaceOptions_AddCategory then
        pcall(InterfaceOptions_AddCategory, panel)
    end
    return nil
end

function Theme.ApplyWindow(frame, titleText, minW, minH)
    frame.outerBox = Theme.FrameBox(frame, nil, Theme.OUTER_SHADOW, -1)
    frame.mainBox = Theme.FrameBox(frame, Theme.BG, Theme.BORDER, 0)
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
    Theme.Solid(header, "BACKGROUND", Theme.HEADER_BG, -4):SetAllPoints()
    Theme.Divider(header, "BOTTOMLEFT", 0, 0, "BOTTOMRIGHT", 0, 0, Theme.BORDER)

    local title = header:CreateFontString(nil, "OVERLAY", "GameFontNormal")
    title:SetPoint("LEFT", 10, 0)
    title:SetTextColor(unpack(Theme.ACCENT))
    title:SetText(titleText or "")

    local close = Theme.FlatButton(header, "ghost")
    close:SetSize(22, 22)
    close:SetPoint("RIGHT", -4, 0)
    close.label:SetText("×")
    close:SetScript("OnClick", function() frame:Hide() end)
    close:SetScript("OnEnter", function(self) self.box:SetBg(Theme.CLOSE_HOVER); self.box:SetBorder(Theme.BORDER_HI) end)
    close:SetScript("OnLeave", function(self) self:Paint() end)

    -- Crisp 6-dot triangular resize grip with OnHide safety cleanup
    local grip = CreateFrame("Button", nil, frame)
    grip:SetSize(16, 16)
    grip:SetPoint("BOTTOMRIGHT", -3, 3)
    local dots = {}
    for _, pos in ipairs({ { 11, 3 }, { 7, 3 }, { 3, 3 }, { 11, 7 }, { 7, 7 }, { 11, 11 } }) do
        local dot = Theme.Solid(grip, "ARTWORK", Theme.BORDER, 1)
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
        for _, d in ipairs(dots) do Theme.ColorTex(d, Theme.ACCENT) end
    end)
    grip:SetScript("OnLeave", function()
        for _, d in ipairs(dots) do Theme.ColorTex(d, Theme.BORDER) end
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

ns.Theme = Theme
