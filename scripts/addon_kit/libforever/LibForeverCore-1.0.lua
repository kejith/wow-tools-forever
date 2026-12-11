-- LibForeverCore-1.0: Shared non-visual utilities for WoW Forever addons
-- (secret-value safety, money/number formatting, Blizzard Settings registration,
-- minimap button, LDB registration, and frame position persistence).
local MAJOR, MINOR = "LibForeverCore-1.0", 1
local Lib = LibStub and LibStub:NewLibrary(MAJOR, MINOR)
if not Lib then return end

function Lib.IsSecret(value)
    return issecretvalue ~= nil and issecretvalue(value)
end

function Lib.SafeNumber(value)
    if Lib.IsSecret(value) then return nil end
    local n = tonumber(value)
    if n == nil or n ~= n or n == math.huge or n == -math.huge then return nil end
    return n
end

function Lib.FormatMoney(copper, colored)
    local n = Lib.SafeNumber(copper) or 0
    local neg = n < 0
    n = math.floor(math.abs(n) + 0.5)
    local g = math.floor(n / 10000)
    local s = math.floor((n % 10000) / 100)
    local c = n % 100
    local sign = neg and "-" or ""
    if colored then
        if g > 0 then
            return ("%s|cffffd100%dg|r |cffc7c7cf%ds|r |cffeda55f%dc|r"):format(sign, g, s, c)
        elseif s > 0 then
            return ("%s|cffc7c7cf%ds|r |cffeda55f%dc|r"):format(sign, s, c)
        end
        return ("%s|cffeda55f%dc|r"):format(sign, c)
    end
    if g > 0 then
        return ("%s%dg %ds %dc"):format(sign, g, s, c)
    elseif s > 0 then
        return ("%s%ds %dc"):format(sign, s, c)
    end
    return ("%s%dc"):format(sign, c)
end

function Lib.FormatCompact(n)
    local v = Lib.SafeNumber(n) or 0
    local a = math.abs(v)
    if a >= 1000000 then
        return ("%.1fM"):format(v / 1000000)
    elseif a >= 1000 then
        return ("%.1fk"):format(v / 1000)
    end
    return tostring(math.floor(v + 0.5))
end

function Lib.RegisterSettings(panel, name)
    if not panel then return nil end
    local title = name or panel.name
    if Settings and Settings.RegisterCanvasLayoutCategory and Settings.RegisterAddOnCategory then
        local ok, cat = pcall(Settings.RegisterCanvasLayoutCategory, panel, title)
        if ok and cat then
            pcall(Settings.RegisterAddOnCategory, cat)
            return cat
        end
    elseif InterfaceOptions_AddCategory then
        pcall(InterfaceOptions_AddCategory, panel)
    end
    return nil
end

function Lib.SaveFramePosition(frame, store)
    if not (frame and type(store) == "table" and frame.GetPoint) then return end
    local point, _, relPoint, x, y = frame:GetPoint(1)
    if point then
        store.point = { point, relPoint or point, math.floor((x or 0) + 0.5), math.floor((y or 0) + 0.5) }
    end
end

function Lib.RestoreFramePosition(frame, store, defaultPoint)
    if not (frame and frame.ClearAllPoints and frame.SetPoint) then return end
    frame:ClearAllPoints()
    local p = type(store) == "table" and store.point
    if type(p) == "table" and type(p[1]) == "string" and tonumber(p[3]) and tonumber(p[4]) then
        frame:SetPoint(p[1], UIParent, type(p[2]) == "string" and p[2] or p[1], tonumber(p[3]), tonumber(p[4]))
    else
        local dp = defaultPoint or { "CENTER", "CENTER", 0, 0 }
        frame:SetPoint(dp[1], UIParent, dp[2] or dp[1], dp[3] or 0, dp[4] or 0)
    end
end

function Lib.RegisterLDB(name, opts)
    if not (LibStub and name and type(opts) == "table") then return nil end
    local ldb = LibStub:GetLibrary("LibDataBroker-1.1", true)
    if not (ldb and ldb.NewDataObject) then return nil end
    return ldb:NewDataObject(name, opts)
end

-- Lightweight draggable minimap button without external LibDBIcon dependency.
function Lib.CreateMinimapButton(opts)
    assert(type(opts) == "table" and opts.name, "CreateMinimapButton requires opts.name")
    local btn = CreateFrame("Button", opts.name, Minimap or UIParent)
    btn:SetSize(31, 31)
    btn:SetFrameStrata("MEDIUM")
    if btn.RegisterForClicks then btn:RegisterForClicks("LeftButtonUp", "RightButtonUp") end
    btn:RegisterForDrag("LeftButton")

    local icon = btn:CreateTexture(nil, "ARTWORK")
    icon:SetSize(20, 20)
    icon:SetPoint("CENTER", btn, "CENTER", 0, 1)
    icon:SetTexture(opts.icon or "Interface\\Icons\\INV_Misc_QuestionMark")
    btn.icon = icon

    local radius = opts.radius or 80
    local function place(angle)
        local rad = math.rad(angle or 220)
        btn:ClearAllPoints()
        btn:SetPoint("CENTER", Minimap or UIParent, "CENTER", math.cos(rad) * radius, math.sin(rad) * radius)
    end
    btn.Place = place
    place(opts.getAngle and opts.getAngle() or 220)

    btn:SetScript("OnClick", function(self, button)
        if opts.onClick then opts.onClick(self, button) end
    end)
    btn:SetScript("OnEnter", function(self)
        if opts.onTooltip and GameTooltip then
            GameTooltip:SetOwner(self, "ANCHOR_LEFT")
            opts.onTooltip(GameTooltip)
            GameTooltip:Show()
        end
    end)
    btn:SetScript("OnLeave", function(self)
        if GameTooltip and GameTooltip.IsOwned and GameTooltip:IsOwned(self) then
            GameTooltip:Hide()
        end
    end)
    btn:SetScript("OnDragStart", function(self)
        self._dragging = true
        self:SetScript("OnUpdate", function()
            if not (Minimap and Minimap.GetCenter and GetCursorPosition) then return end
            local mx, my = Minimap:GetCenter()
            local cx, cy = GetCursorPosition()
            local scale = (Minimap.GetEffectiveScale and Minimap:GetEffectiveScale()) or 1
            local angle = math.deg(math.atan2(cy / scale - my, cx / scale - mx))
            if opts.setAngle then opts.setAngle(angle) end
            place(angle)
        end)
    end)
    local function stopDrag(self)
        if self._dragging then
            self._dragging = false
            self:SetScript("OnUpdate", nil)
        end
    end
    btn:SetScript("OnDragStop", stopDrag)
    btn:SetScript("OnHide", stopDrag)
    return btn
end
