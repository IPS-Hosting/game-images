-- Helper addon of IPS Hosting (MIT license)
-- Source: https://github.com/IPS-Hosting/game-images/blob/main/games/gmod/files/ips_helper.lua
--
-- Adds server console commands: ips_status shows the measured tick rate and the mounted Workshop addons. ips_kick,
-- ips_ban, ips_unban and ips_rank do what they say through the admin mod of the server (ULX or SAM), so that its ban
-- list, its log and other addons know about it, and with the game itself when there is none.
-- Writes small files to garrysmod/data/ips_helper: status.json (tick rate and players, every 10 seconds while players
-- are online), workshop.json (the Workshop addons, once per map), commands.json (the names of the console commands)
-- and moderation.json (the bans and ranks of ULX, the bans of VyHub).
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
local writeStatus, writeModeration
-- Set by the hooks of the admin mod. Many bans at once, e.g. from a sync, are written together.
local moderationChanged = false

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
    if moderationChanged then writeModeration() end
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

local written = {}

-- Writes a file only when it changed.
local function writeFile(name, content)
    local json = util.TableToJSON(content)
    if written[name] == json then return end
    file.CreateDir("ips_helper")
    file.Write("ips_helper/" .. name, json)
    written[name] = json
end

local function plain(text)
    return (string.gsub(tostring(text), "%c", " "))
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

local MAX_COMMANDS = 1500

-- The console commands for the suggestions of the panel, with the arguments and the help of the ULX commands.
local function writeCommands()
    local commands, known = {}, {}
    local function add(name, args, help)
        name = string.lower(tostring(name))
        -- "+" and "-" are for keys, "_" is for internal commands.
        if known[name] or #commands >= MAX_COMMANDS or not string.match(name, "^[%w]") then return end
        known[name] = true
        commands[#commands + 1] = { name = name, args = args, help = help and plain(help) }
    end

    for name, command in pairs(ULib and ULib.cmds and ULib.cmds.translatedCmds or {}) do
        local ok, usage = pcall(function() return ULib.cmds.TranslateCommand.getUsage(command, NULL) end)
        add(name, ok and usage ~= "" and plain(usage) or nil, command.helpStr)
    end
    for name in pairs(concommand.GetTable()) do add(name) end
    table.sort(commands, function(a, b) return a.name < b.name end)
    writeFile("commands.json", { commands = commands })
end

-- The admin mods. Each function gets a Steam ID (STEAM_0:1:2) and returns an error text when it did not work. They are
-- looked up when they are needed: other addons, e.g. for a shared ban list, replace functions of the admin mod.
local ADMIN = "IPS Hosting"

local function rankExists(rank)
    if not CAMI or not CAMI.GetUsergroups then return true end
    local names = {}
    for name in pairs(CAMI.GetUsergroups()) do
        if name == rank then return true end
        names[#names + 1] = name
    end
    table.sort(names)
    return false, "The rank " .. rank .. " does not exist. Ranks: " .. table.concat(names, ", ")
end

local ulxMod = {
    name = "ULX",
    kick = function(id, reason)
        ULib.kick(player.GetBySteamID(id), reason)
    end,
    ban = function(id, minutes, reason)
        local ply = player.GetBySteamID(id)
        ULib.addBan(id, minutes, reason, ply and ply:Nick() or nil, ADMIN)
    end,
    unban = function(id)
        ULib.unban(id)
    end,
    rank = function(id, rank)
        local user = ULib.ucl.users[id]
        if rank ~= "user" then
            ULib.ucl.addUser(id, user and user.allow, user and user.deny, rank)
        elseif user then
            ULib.ucl.removeUser(id)
        end
    end,
    bans = function()
        local bans, now = {}, os.time()
        for id, ban in pairs(ULib.bans or {}) do
            local ends = tonumber(ban.unban) or 0
            if ends == 0 or ends > now then
                bans[#bans + 1] = {
                    id = id, name = ban.name and plain(ban.name), reason = ban.reason and plain(ban.reason),
                    admin = ban.admin and plain(ban.admin), since = (tonumber(ban.time) or 0) * 1000,
                    ends = ends > 0 and ends * 1000 or nil,
                }
            end
        end
        return bans
    end,
    ranks = function()
        local users = {}
        for id, user in pairs(ULib.ucl.users) do
            -- Users can also be stored by their address: never written.
            if string.match(id, "^STEAM_%d:%d:%d+$") and user.group then
                users[#users + 1] = { id = id, name = user.name and plain(user.name), rank = user.group }
            end
        end
        return users
    end,
}

local samMod = {
    name = "SAM",
    kick = function(id, reason)
        player.GetBySteamID(id):Kick(reason)
    end,
    ban = function(id, minutes, reason)
        sam.player.ban_id(id, minutes, reason)
    end,
    unban = function(id)
        sam.player.unban(id)
        -- The panel lists the bans of the game, which SAM does not lift.
        RunConsoleCommand("removeid", id)
        RunConsoleCommand("writeid")
    end,
    rank = function(id, rank)
        local ply = player.GetBySteamID(id)
        if ply then
            sam.player.set_rank(ply, rank, 0)
        elseif sam.player.set_rank_id then
            sam.player.set_rank_id(id, rank, 0)
        else
            return "The player must be online."
        end
    end,
}

local gameMod = {
    name = "",
    kick = function(id, reason)
        player.GetBySteamID(id):Kick(reason)
    end,
    ban = function(id, minutes, reason)
        local ply = player.GetBySteamID(id)
        -- RunConsoleCommand quotes the Steam ID, and banid refuses a quoted one. writeid keeps only bans without an end.
        game.ConsoleCommand(string.format("banid %d %s\nwriteid\n", minutes, id))
        if ply then ply:Kick(reason or "Banned") end
    end,
    unban = function(id)
        RunConsoleCommand("removeid", id)
        RunConsoleCommand("writeid")
    end,
    rank = function()
        return "Ranks need ULX or SAM."
    end,
}

local function adminMod()
    if ULib and ULib.addBan and ULib.ucl then return ulxMod end
    if istable(sam) and istable(sam.player) and sam.player.ban_id then return samMod end
    return gameMod
end

-- VyHub keeps the bans for all servers of a community.
local function vyHub()
    if istable(VyHub) and VyHub.ready and istable(VyHub.Ban) then return VyHub end
end

-- Whether the bans of this server count for the community. VyHub then replaces the ban functions of the admin mods.
local function sharesBans(vyhub)
    return vyhub ~= nil and not VyHub.Config.ban_disable_sync and vyhub.Server:get_extra("sync_bans") == true
end

local function ban(id, minutes, reason)
    local vyhub = vyHub()
    if sharesBans(vyhub) then return vyhub.Ban:create(util.SteamIDTo64(id), minutes, reason or "Banned") end
    return adminMod().ban(id, minutes, reason)
end

local function unban(id)
    local vyhub, mod = vyHub(), adminMod()
    -- VyHub also keeps out the players of its list when this server does not share its bans.
    if vyhub and (mod == gameMod or not sharesBans(vyhub)) then vyhub.Ban:unban(util.SteamIDTo64(id)) end
    return mod.unban(id)
end

local function newest(list, by)
    table.sort(list, by)
    for i = #list, MAX_WRITTEN + 1, -1 do list[i] = nil end
    return list
end

local function vyHubBans(vyhub)
    local function time(iso)
        local ok, unix = pcall(function() return vyhub.Util:iso_to_unix_timestamp(iso) end)
        return iso and ok and tonumber(unix) and unix * 1000 or nil
    end
    local function name(user) return istable(user) and user.username and plain(user.username) or nil end

    -- A community can have thousands of bans: only the newest are converted. The times are texts that can be sorted.
    local found = {}
    for id64, list in pairs(istable(vyhub.bans) and vyhub.bans or {}) do
        for _, ban in pairs(list) do found[#found + 1] = { id64 = id64, created = tostring(ban.created_on), ban = ban } end
    end
    newest(found, function(a, b)
        if a.created ~= b.created then return a.created > b.created end
        return a.id64 < b.id64
    end)
    local bans = {}
    for i, entry in ipairs(found) do
        local ban = entry.ban
        bans[i] = {
            id = util.SteamIDFrom64(entry.id64), name = name(ban.user), reason = ban.reason and plain(ban.reason),
            admin = name(ban.creator), since = time(ban.created_on) or 0, ends = time(ban.ends_on),
        }
    end
    return bans
end

local function allBans(mod)
    local vyhub = vyHub()
    if not vyhub then return mod.bans and mod.bans() end
    local bans, known = vyHubBans(vyhub), {}
    for _, ban in ipairs(bans) do known[ban.id] = true end
    for _, ban in ipairs(mod.bans and mod.bans() or {}) do
        if not known[ban.id] then bans[#bans + 1] = ban end
    end
    return bans
end

writeModeration = function()
    moderationChanged = false
    local mod = adminMod()
    local bans = allBans(mod)
    writeFile("moderation.json", {
        adminMod = mod.name ~= "" and mod.name or nil,
        vyhub = istable(VyHub) and VyHub.ready and istable(VyHub.server) and plain(VyHub.server.name) or nil,
        bans = bans and newest(bans, function(a, b)
            if a.since ~= b.since then return a.since > b.since end
            return a.id < b.id
        end),
        ranks = mod.ranks and newest(mod.ranks(), function(a, b)
            if a.rank ~= b.rank then return a.rank < b.rank end
            return a.id < b.id
        end),
    })
end

local function moderationHook()
    moderationChanged = true
    -- Nothing ticks on an empty server.
    if GetPlayerCount() == 0 then writeModeration() end
end
for _, name in ipairs({
    "ULibPlayerBanned", "ULibPlayerUnBanned", "ULibUserGroupChange", "ULibUserRemoved", "vyhub_ready", "vyhub_bans_refreshed",
}) do
    hook.Add(name, "ips_helper", moderationHook)
end

hook.Add("InitPostEntity", "ips_helper_moderation", function()
    writeModeration()
    writeCommands()
    -- Addons that load something first add their commands later.
    timer.Create("ips_helper_commands", 60, 5, writeCommands)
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

-- The panel looks for lines with this text. It is longer than the name of a player can be, so that no chat message looks
-- like one ("name: message").
local ANSWER = "[IPS Hosting helper addon, ips_helper.lua] "

-- A text comes in quotes when it can contain //: the console reads that as the start of a comment.
local function unquoted(text)
    return (string.gsub(text, '^"(.*)"$', "%1"))
end

-- Adds a command that only the server console and RCON can use: players can call server commands from their own console.
-- The panel reads its last line. run gets the Steam ID and what follows it, and returns an error text. The game cuts
-- arguments at colons, so the Steam ID is taken from the whole line.
local function addModeration(name, usage, run)
    concommand.Add(name, function(ply, _, _, line)
        if IsValid(ply) then return end
        -- Newer games write the first number as 1, this one always as 0.
        local id
        local odd, half, rest = string.match(line or "", '^%s*"?STEAM_%d:([01]):(%d+)"?%s*(.-)%s*$')
        if not odd then
            -- The same ID in the format of newer games, as the game writes it to its ban list.
            local account
            account, rest = string.match(line or "", '^%s*"?%[U:1:(%d+)%]"?%s*(.-)%s*$')
            account = tonumber(account)
            if account then odd, half = account % 2, math.floor(account / 2) end
        end
        if odd and tonumber(half) < 2 ^ 31 then id = string.format("STEAM_0:%d:%d", tonumber(odd), tonumber(half)) end
        if not id then
            print(ANSWER .. "failed: Usage: " .. name .. " <Steam ID> " .. usage)
            return
        end
        local ok, err = pcall(run, adminMod(), id, unquoted(rest))
        if ok and err == nil then
            local wrote, problem = pcall(writeModeration)
            if not wrote then print("ips_helper: the bans and ranks could not be written: " .. plain(problem)) end
            print(ANSWER .. "done")
        else
            print(ANSWER .. "failed: " .. plain(err))
        end
    end, nil, "Moderation through the admin mod of the server: " .. name .. " <Steam ID> " .. usage)
end

local function orNil(text)
    if text ~= "" then return text end
end

addModeration("ips_kick", "[reason]", function(mod, id, reason)
    if not player.GetBySteamID(id) then return "The player is not online." end
    return mod.kick(id, orNil(reason) or "Kicked")
end)

addModeration("ips_ban", "<minutes, 0 = forever> [reason]", function(_, id, rest)
    local minutes, reason = string.match(rest, "^(%d+)%s*(.*)$")
    if not minutes then return "The minutes are missing." end
    return ban(id, tonumber(minutes), orNil(unquoted(reason)))
end)

addModeration("ips_unban", "", function(_, id)
    return unban(id)
end)

addModeration("ips_rank", "<rank>", function(mod, id, rank)
    if rank == "" then return "The rank is missing." end
    if mod ~= gameMod then
        local exists, err = rankExists(rank)
        if not exists then return err end
    end
    return mod.rank(id, rank)
end)
