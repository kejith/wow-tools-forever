# /// script
# requires-python = ">=3.10"
# dependencies = ["lupa"]
# ///
"""Builds a ForeverAuras import string from an aura definition written in Lua.

Usage: uv run build.py <addon folder> <definition.lua> <output.txt>
The addon's own LibDeflate and LibSerialize do the encoding, in Lua 5.1.
"""
import sys
from pathlib import Path

from lupa import lua51

addon, definition, output = (Path(p) for p in sys.argv[1:4])
lua = lua51.LuaRuntime(unpack_returned_tuples=True, encoding=None)

# What the libraries expect from the game client.
lua.execute(b"""
strmatch, strfind, strsub, strbyte, strchar, strlen = string.match, string.find, string.sub, string.byte, string.char, string.len
strlower, strupper, strrep, format, gsub, gmatch = string.lower, string.upper, string.rep, string.format, string.gsub, string.gmatch
tinsert, tremove, tconcat, sort, wipe = table.insert, table.remove, table.concat, table.sort, function(t) for k in pairs(t) do t[k] = nil end return t end
floor, ceil, min, max, abs = math.floor, math.ceil, math.min, math.max, math.abs
function geterrorhandler() return function(e) error(e, 2) end end
""")


def run(path: Path, *args):
    chunk = lua.eval(b"function(src, name) return assert(loadstring(src, name)) end")(
        path.read_bytes(), b"@" + path.name.encode()
    )
    return chunk(*args)


libs = addon / "Libs"
run(libs / "LibStub" / "LibStub.lua")
run(libs / "LibDeflate" / "LibDeflate.lua")
run(libs / "LibSerialize" / "LibSerialize.lua")

version = b"0"
for line in (addon / "ForeverAuras.toc").read_bytes().splitlines():
    if line.startswith(b"## Version:"):
        version = line.split(b":", 1)[1].strip()

lua.globals().AURA = run(definition)
lua.globals().ADDON_VERSION = version

result = lua.eval(b"""
(function()
  local LibDeflate = LibStub("LibDeflate")
  local LibSerialize = LibStub("LibSerialize")
  local aura = AURA

  -- Checks on the structure before it is packed.
  local ids, uids, problems = {}, {}, {}
  local function note(...) problems[#problems + 1] = string.format(...) end
  local all = { aura.d }
  for _, child in ipairs(aura.c) do all[#all + 1] = child end
  for _, data in ipairs(all) do
    if ids[data.id] then note("id twice: %s", data.id) end
    if uids[data.uid] then note("uid twice: %s", data.uid) end
    ids[data.id], uids[data.uid] = data, true
  end
  local position = {}
  for i, data in ipairs(all) do position[data.id] = i end
  for _, data in ipairs(all) do
    if data ~= aura.d then
      local parent = ids[data.parent]
      if not parent then
        note("%s: parent %s is missing", data.id, tostring(data.parent))
      else
        local listed = false
        for _, id in ipairs(parent.controlledChildren or {}) do if id == data.id then listed = true end end
        if not listed then note("%s is not in the children of %s", data.id, parent.id) end
        if position[parent.id] > position[data.id] then note("%s comes before its group", data.id) end
      end
    end
    for _, id in ipairs(data.controlledChildren or {}) do
      if not ids[id] then note("%s lists the unknown child %s", data.id, id)
      elseif ids[id].parent ~= data.id then note("%s lists %s, whose parent is %s", data.id, id, tostring(ids[id].parent)) end
    end
  end

  local nested = false
  for _, child in ipairs(aura.c) do if child.controlledChildren then nested = true end end
  local transmit = { m = "d", d = aura.d, c = aura.c, v = nested and 2000 or 1421, s = ADDON_VERSION }
  local serialized = LibSerialize:SerializeEx({ errorOnUnserializableType = false }, transmit)
  local compressed = LibDeflate:CompressDeflate(serialized, { level = 9 })
  local encoded = "!WA:2!" .. LibDeflate:EncodeForPrint(compressed)

  -- Back the way the addon reads it (StringToTable in Transmission.lua).
  local kind, n, body = encoded:match("^!([FW]A):(%d+)!(.+)$")
  local decoded = LibDeflate:DecodeForPrint(body)
  local inflated = decoded and LibDeflate:DecompressDeflate(decoded)
  local ok, back = false, nil
  if inflated then ok, back = LibSerialize:Deserialize(inflated) end
  if not ok then note("the string does not read back") end

  local function same(a, b, path)
    if type(a) ~= type(b) then note("differs at %s", path) return end
    if type(a) ~= "table" then
      if a ~= b then note("differs at %s", path) end
      return
    end
    for k, v in pairs(a) do same(v, b[k], path .. "." .. tostring(k)) end
    for k in pairs(b) do if a[k] == nil then note("extra at %s.%s", path, tostring(k)) end end
  end
  if ok then same(transmit, back, "root") end

  local lines = {}
  for _, data in ipairs(all) do
    local kinds = {}
    for _, entry in ipairs(data.triggers or {}) do
      kinds[#kinds + 1] = entry.trigger.type .. (entry.trigger.event and entry.trigger.type ~= "secretAura" and (":" .. entry.trigger.event) or "")
    end
    lines[#lines + 1] = string.format("%-24s %-13s parent=%-18s %s", data.id, data.regionType, tostring(data.parent), table.concat(kinds, ", "))
  end
  return encoded, table.concat(problems, "\\n"), table.concat(lines, "\\n"), transmit.v, #serialized
end)()
""")

encoded, problems, listing, transmit_version, raw = result
print(listing.decode())
print(f"transmission version {transmit_version}, addon {version.decode()}, {raw} bytes serialized, {len(encoded)} characters")
if problems:
    print("PROBLEMS:\n" + problems.decode())
    sys.exit(1)
output.write_bytes(encoded + b"\n")
print(f"written to {output}")
