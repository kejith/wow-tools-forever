-- Canonical WoW Tools Forever / GoldPerHour dark gold-accent UI theme helper.
-- Copy into a new addon or generate via `scripts/addon_kit/scaffold.py`.
local _, ns = ...

local Theme = {
    BG = { 0.07, 0.08, 0.11, 0.94 },
    HEADER_BG = { 0.11, 0.12, 0.16, 0.96 },
    BORDER = { 0.56, 0.45, 0.24, 0.85 },
    ACCENT = { 0.94, 0.76, 0.34, 1.0 },
    TEXT = { 0.92, 0.92, 0.94, 1.0 },
    MUTED = { 0.62, 0.64, 0.70, 1.0 },
    BACKDROP = {
        bgFile = "Interface\\Buttons\\WHITE8X8",
        edgeFile = "Interface\\Buttons\\WHITE8X8",
        edgeSize = 1,
        insets = { left = 1, right = 1, top = 1, bottom = 1 },
    },
}

function Theme.ApplyWindow(frame, titleText, minW, minH)
    if frame.SetBackdrop then
        frame:SetBackdrop(Theme.BACKDROP)
        frame:SetBackdropColor(unpack(Theme.BG))
        frame:SetBackdropBorderColor(unpack(Theme.BORDER))
    end
    frame:SetMovable(true)
    frame:SetResizable(true)
    frame:SetClampedToScreen(true)
    frame:EnableMouse(true)
    frame:RegisterForDrag("LeftButton")
    if frame.SetResizeBounds then
        frame:SetResizeBounds(minW or 260, minH or 180)
    end
    frame:SetScript("OnDragStart", frame.StartMoving)
    frame:SetScript("OnDragStop", frame.StopMovingOrSizing)

    local header = CreateFrame("Frame", nil, frame, "BackdropTemplate")
    header:SetHeight(26)
    header:SetPoint("TOPLEFT", 1, -1)
    header:SetPoint("TOPRIGHT", -1, -1)
    if header.SetBackdrop then
        header:SetBackdrop(Theme.BACKDROP)
        header:SetBackdropColor(unpack(Theme.HEADER_BG))
        header:SetBackdropBorderColor(0, 0, 0, 0)
    end

    local title = header:CreateFontString(nil, "OVERLAY", "GameFontNormal")
    title:SetPoint("LEFT", 10, 0)
    title:SetTextColor(unpack(Theme.ACCENT))
    title:SetText(titleText or "")

    local close = CreateFrame("Button", nil, header, "UIPanelCloseButton")
    close:SetSize(22, 22)
    close:SetPoint("RIGHT", -2, 0)
    close:SetScript("OnClick", function() frame:Hide() end)

    local grip = CreateFrame("Button", nil, frame)
    grip:SetSize(14, 14)
    grip:SetPoint("BOTTOMRIGHT", -2, 2)
    grip:SetScript("OnMouseDown", function() frame:StartSizing("BOTTOMRIGHT") end)
    grip:SetScript("OnMouseUp", function() frame:StopMovingOrSizing() end)

    frame.header = header
    frame.title = title
    frame.closeButton = close
    frame.resizeGrip = grip
    return frame
end

ns.Theme = Theme
