local mp = require "mp"

if mp.get_property("platform") ~= "darwin" then
    return
end

-- Hide from inside mpv so macOS chooses the next foreground application.
-- AppKit requires the main thread, while mpv runs Lua on a script thread.
local function hide_player()
    local ffi = require "ffi"
    ffi.cdef[[
        extern void *NSApp;
        void *sel_registerName(const char *);
        void objc_msgSend(void *, void *, void *, void *, signed char);
    ]]
    local objc = ffi.C
    objc.objc_msgSend(objc.NSApp, objc.sel_registerName("performSelectorOnMainThread:withObject:waitUntilDone:"),
        objc.sel_registerName("hide:"), nil, 0)
end

local function hide_when_idle(_, idle)
    if not idle then return end
    mp.unobserve_property(hide_when_idle)
    local ok, err = pcall(hide_player)
    if not ok then
        mp.msg.warn("Cannot hide mpv, minimizing instead: " .. tostring(err))
        mp.set_property_native("window-minimized", true)
    end
end

-- Wait until stop finishes. A new load supersedes a pending hide.
mp.register_event("start-file", function()
    mp.unobserve_property(hide_when_idle)
end)

mp.register_script_message("hide-player", function()
    mp.observe_property("idle-active", "bool", hide_when_idle)
end)

local geometry = mp.get_property("geometry", "")
local size = geometry:match("^(%d+%%?x%d+%%?)[+-]")
if not size then
    return
end

local function release_initial_position(_, dimensions)
    if not dimensions or not dimensions.w or not dimensions.h
        or dimensions.w <= 0 or dimensions.h <= 0 then
        return
    end
    mp.unobserve_property(release_initial_position)
    if mp.get_property("geometry") ~= geometry then
        return
    end
    -- macOS reapplies explicit coordinates on every video reconfiguration,
    -- bypassing auto-window-resize=no. Drop them once the first window exists.
    mp.set_property("geometry", size)
end

mp.observe_property("osd-dimensions", "native", release_initial_position)
