-- Helper addon of IPS Hosting (MIT license)
-- Source: https://github.com/IPS-Hosting/game-images/blob/main/games/gmod/files/ips_helper.lua
--
-- Adds the server console command "ips_status": the measured tick rate and the mounted Workshop addons.
-- Writes two small files: garrysmod/data/ips_helper/status.json (tick rate and players, every 10 seconds while
-- players are online) and workshop.json (the Workshop addons, once per map).
-- It runs only on the server, sends nothing to players, opens no connections and never reads player addresses.
--
-- This file is written again before every start, so changes to it are lost. To remove it, turn off the setting
-- "IPS Hosting helper addon" of the game server.

local SysTime = SysTime
local GetPlayerCount = player.GetCount

local WINDOW = 60 -- seconds
local MAX_LISTED = 10
local WRITE_EVERY = 10 -- seconds
local MAX_WRITTEN = 256

local lastWrite = 0

-- The running and the last complete measurement: { start, last, ticks, longest }, times in seconds.
local current, previous
local writeStatus

-- Only measure while players are online. An empty server hibernates, often without another tick after the last player
-- left, so the disconnect ends the measurement, too; otherwise the hibernation would count as one long pause.
hook.Add("Tick", "ips_helper", function()
    if GetPlayerCount() == 0 then
        current, previous = nil, nil
        return
    end

    local now = SysTime()
    if not current then
        current = { start = now, last = now, ticks = 0, longest = 0 }
        return
    end

    local pause = now - current.last
    if pause > current.longest then current.longest = pause end
    current.last = now
    current.ticks = current.ticks + 1

    if now - current.start >= WINDOW then
        previous = current
        current = { start = now, last = now, ticks = 0, longest = 0 }
    end
    if now - lastWrite >= WRITE_EVERY then writeStatus() end
end)

-- Returns the tick rate, the longest pause in ms and the measured seconds, nil without a measurement.
local function measured()
    local first = previous or current
    if not first or current.last - first.start < 1 then return nil end

    local seconds = current.last - first.start
    local ticks, longest = current.ticks, current.longest
    if previous then
        ticks = ticks + previous.ticks
        longest = math.max(longest, previous.longest)
    end
    return ticks / seconds, math.Round(longest * 1000), math.Round(seconds)
end

local function writeFile(name, content)
    file.CreateDir("ips_helper")
    file.Write("ips_helper/" .. name, util.TableToJSON(content))
end

-- leaving is the player who is just disconnecting: it is still in the list of the game.
writeStatus = function(leaving)
    lastWrite = SysTime()
    local rate, pause = measured()
    local players = {}
    for _, ply in ipairs(player.GetHumans()) do
        if ply ~= leaving and #players < MAX_WRITTEN then
            players[#players + 1] = {
                id = ply:SteamID(), session = ply:UserID(), name = ply:Nick(), ping = ply:Ping(),
                connected = math.Round(ply:TimeConnected()), team = team.GetName(ply:Team()),
                group = ply:GetUserGroup(), kills = ply:Frags(),
            }
        end
    end
    writeFile("status.json", {
        tickRate = rate and math.Round(rate, 1), longestPause = pause, map = game.GetMap(),
        gamemode = GAMEMODE and GAMEMODE.Name, players = players,
    })
end

hook.Add("PlayerDisconnected", "ips_helper", function(ply)
    -- The leaving player still counts.
    if GetPlayerCount() <= 1 then current, previous = nil, nil end
    writeStatus(ply)
end)

hook.Add("InitPostEntity", "ips_helper", function()
    writeStatus()
    local list = {}
    for _, addon in ipairs(engine.GetAddons()) do
        if #list < MAX_WRITTEN then
            list[#list + 1] = {
                id = tostring(addon.wsid), name = string.gsub(tostring(addon.title), "%c", " "), size = addon.size or 0,
                mounted = addon.mounted,
            }
        end
    end
    writeFile("workshop.json", { addons = list })
end)

local function printTickRate()
    local target = 1 / engine.TickInterval()
    local rate, pause, seconds = measured()
    if not rate then
        print(string.format("Tick rate: %.1f configured, measured only while players are online", target))
        return
    end
    print(string.format("Tick rate: %.1f of %.1f, longest pause between two ticks %d ms (last %d seconds)",
        rate, target, pause, seconds))
end

local function printWorkshopAddons()
    local addons = engine.GetAddons()
    local total, notMounted = 0, 0
    for _, addon in ipairs(addons) do
        total = total + (addon.size or 0)
        if not addon.mounted then notMounted = notMounted + 1 end
    end
    print(string.format("Workshop addons: %d (%s), %d not mounted", #addons, string.NiceSize(total), notMounted))

    table.sort(addons, function(a, b) return (a.size or 0) > (b.size or 0) end)
    for i = 1, math.min(#addons, MAX_LISTED) do
        local addon = addons[i]
        local title = string.gsub(tostring(addon.title), "%c", " ")
        print(string.format("  %s  %s  %s%s", tostring(addon.wsid), string.NiceSize(addon.size or 0), title,
            addon.mounted and "" or "  (not mounted)"))
    end
    if #addons > MAX_LISTED then
        print(string.format("  and %d smaller ones", #addons - MAX_LISTED))
    end
end

concommand.Add("ips_status", function(ply)
    -- Players can call server commands from their own console: only answer the server console and RCON.
    if IsValid(ply) then return end
    printTickRate()
    printWorkshopAddons()
end, nil, "Shows the measured tick rate and the mounted Workshop addons.")
