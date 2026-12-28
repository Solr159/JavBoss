local real_mp = require "mp"
local real_options = require "mp.options"
local real_utils = require "mp.utils"
local sidebar_path = real_mp.get_opt("sidebar-script")

local function near(actual, expected)
    assert(math.abs(actual - expected) < 0.001, string.format("got %s, expected %s", actual, expected))
end

local function harness(scale, width, height, position, display_width, platform)
    local state = {
        width = width or 1000 * scale,
        height = height or 600 * scale,
        properties = {
            ["display-hidpi-scale"] = scale,
            ["display-width"] = display_width,
            platform = platform,
            ["playlist-pos"] = position or 0,
            ["video-margin-ratio-right"] = 0,
            ["video-margin-ratio-left"] = 0,
            playlist = {},
        },
        areas = {},
        enabled = {},
        observers = {},
        messages = {},
        events = {},
        keys = {},
        bindings = {},
        timers = {},
        commands = {},
    }
    for i = 1, 40 do
        state.properties.playlist[i] = {id = i, title = "entry-" .. i}
    end
    local overlay = {}
    function overlay:update()
        self.visible = true
    end
    function overlay:remove()
        self.visible = false
    end
    state.overlay = overlay
    local function property(name, fallback)
        if state.properties[name] == nil then return fallback end
        return state.properties[name]
    end
    package.loaded["mp"] = {
        get_property = property,
        get_property_number = property,
        get_property_native = property,
        set_property = function(name, value)
            assert(name == "geometry")
            state.geometry = value
        end,
        set_property_number = function(name, value) state.properties[name] = value end,
        set_property_native = function(name, value) state.properties[name] = value end,
        create_osd_overlay = function() return overlay end,
        get_osd_size = function() return state.width, state.height end,
        get_mouse_pos = function() return state.mouse_x, state.mouse_y end,
        set_mouse_area = function(x1, y1, x2, y2, name) state.areas[name] = {x1, y1, x2, y2} end,
        enable_key_bindings = function(name) state.enabled[name] = true end,
        disable_key_bindings = function(name) state.enabled[name] = nil end,
        set_key_bindings = function(bindings)
            for _, binding in ipairs(bindings) do state.bindings[binding[1]] = binding end
        end,
        observe_property = function(name, _, callback) state.observers[name] = callback end,
        add_timeout = function(delay, callback)
            if delay == 6 then
                state.resume_follow = callback
                return {kill = function() state.resume_follow = nil end}
            end
            state.timers[#state.timers + 1] = callback
        end,
        command_native = function()
            return {status = 0, stdout = string.format("Absolute upper-left X: %d\nAbsolute upper-left Y: %d", state.x, state.y)}
        end,
        osd_message = function(text) state.notice = text end,
        commandv = function(...) state.commands[#state.commands + 1] = {...} end,
        add_hook = function() end,
        register_event = function(name, cb) state.events[name] = cb end,
        register_script_message = function(name, cb) state.messages[name] = cb end,
        add_key_binding = function(_, name, cb) state.keys[name] = cb end,
    }
    package.loaded["mp.options"] = {read_options = function() end}
    package.loaded["mp.utils"] = real_utils
    dofile(sidebar_path)
    package.loaded["mp"] = real_mp
    package.loaded["mp.options"] = real_options

    function state:flush()
        while #self.timers > 0 do
            local timers = self.timers
            self.timers = {}
            for _, callback in ipairs(timers) do callback() end
        end
    end
    function state:mouse(x, y)
        self.mouse_x = (x + 0.25) * self.width / self.overlay.res_x
        self.mouse_y = (y + 0.25) * self.height / self.overlay.res_y
    end
    function state:click(x, y)
        self:mouse(x, y)
        self.bindings.mbtn_left[3]()
        self.bindings.mbtn_left[2]()
        self:flush()
    end
    function state:resized(width, x, y)
        -- Omitting coordinates lets a manually moved window stay in place.
        local position = x and ("+" .. x .. "+" .. (y or "50%")) or ""
        assert(self.geometry == width .. "x" .. self.height .. position, tostring(self.geometry))
        self.geometry = nil
        self.width = width
        self:change("osd-dimensions", {w = width, h = self.height})
        assert(not self.geometry, "resize triggered another resize")
    end
    function state:change(name, value)
        self.properties[name] = value
        assert(self.observers[name], "missing observer: " .. name)(name, value)
        self:flush()
    end
    state:flush()
    return state
end

local left_area, right_area = "javboss-playlist-sidebar", "javboss-screenshot-sidebar"

local function check_layout(state, logical_width, logical_height, pane_width)
    assert(state.overlay.visible and state.enabled[left_area])
    near(state.overlay.res_x, logical_width)
    near(state.overlay.res_y, logical_height)
    local pixel_pane_width = pane_width * state.width / logical_width
    near(state.properties["user-data/javboss/playlist-sidebar-width"], pixel_pane_width)
    near(state.properties["video-margin-ratio-left"], pixel_pane_width / state.width)
    near(state.properties["video-margin-ratio-right"], 0)
    near(state.areas[left_area][3], math.ceil((pane_width + 5) * state.width / logical_width))
    near(state.areas[left_area][4], state.height)
    assert(state.overlay.data:find("\\fs18", 1, true), "logical font size changed")
    assert(state.overlay.data:find("\\pos(" .. 52 .. ",55)", 1, true))
end

local function run_tests()
    do
        local state = harness(1.5, 1500, 900, 0, 3840, "linux")
        state.properties["window-id"] = 1
        state.properties["display-height"] = 2160
        state.x, state.y = 816, 657 -- Client origin includes the frame.
        state:resized(1860, 810)
        state.x, state.y = 506, 327
        state.keys["toggle-playlist"]()
        state:flush()
        state:resized(1500, 860, 300)
        state.x, state.y = 866, 327
        state.keys["toggle-playlist"]()
        state:flush()
        state:resized(1860, 500, 300)
    end

    do
        local state = harness(1.5, 1500, 900, 0, 3840)
        local function drag(from, to, render_before_release)
            state:mouse(from, 200)
            state.bindings.mbtn_left[3]()
            state:mouse(to, 200)
            state.bindings.mouse_move[2]()
            if render_before_release then state:flush() end
            state.bindings.mbtn_left[2]()
            state:flush()
            assert(not state.geometry, "splitter changed window geometry")
        end
        state:resized(1860, 810)
        state.keys["toggle-screenshots"]()
        state:flush()
        state:resized(2400)
        state.keys["toggle-screenshots"]()
        state:flush()
        state:resized(1860)
        state.keys["toggle-screenshots"]()
        state:flush()
        state:resized(2400)
        drag(240, 320, true)
        near(state.properties["video-margin-ratio-left"], 320 / 1600)
        drag(1240, 1200, false)
        near(state.properties["video-margin-ratio-right"], 400 / 1600)
        near(state.properties["video-margin-ratio-left"], 320 / 1600)
        state.keys["toggle-playlist"]()
        state:flush()
        state:resized(1920, 1290)
        state.keys["toggle-screenshots"]()
        state:flush()
        state:resized(1320)
    end

    do
        local state = harness(1.5, 1500, 900, 0, 3840)
        for _, width in ipairs({1860, 1500, 1860, 1500}) do
            local x = tonumber(state.geometry:match("%+(%d+)%+"))
            state.width = width
            state:change("osd-dimensions", {w = width, h = 900})
            local video_left = x + width * state.properties["video-margin-ratio-left"]
            near(video_left, 1170)
            state.keys["toggle-playlist"]()
            state:flush()
        end
    end

    do
        local state = harness(1.5, 1500, 900, 0, 2160)
        state:resized(1860, -30)
        state.messages["javboss-shots"]("1", "v1", '[{"time":1,"label":"first"}]')
        state:flush()
        state:resized(2400) -- Both panels extend beyond the display.
        state.keys["toggle-playlist"]()
        state:flush()
        state:resized(2040, 330)
        state.keys["toggle-screenshots"]()
        state:flush()
        state:resized(1500)
        state:change("window-maximized", true)
        state.keys["toggle-playlist"]()
        state:flush()
        assert(not state.geometry)
        state:change("window-maximized", false)
        state:resized(1860, -30)
        state:change("fullscreen", true)
        state:change("fullscreen", false)
        assert(not state.geometry)
        state.width = 1710
        state:change("osd-dimensions", {w = 1710, h = 900})
        assert(not state.geometry)
        state.keys["toggle-playlist"]()
        state:flush()
        state:resized(1350, 330)
    end

    for _, scale in ipairs({1, 1.25, 1.5, 2}) do
        local state = harness(scale)
        check_layout(state, 1000, 600, 240)
        near(state.areas[left_area][1], 0)
        state:click(100, 38 + 35 + 17)
        assert(state.commands[1][1] == "playlist-play-index")
        assert(state.commands[1][2] == 1, "click selected the wrong row")
        state:click(550, 110)
        assert(#state.commands == 1, "video click selected a playlist row")

        state:mouse(240, 200)
        state.bindings.mouse_move[2]()
        state:flush()
        near(state.areas[left_area][1], 0)
        state.bindings.mbtn_left[3]()
        state:mouse(400, 200)
        state.bindings.mouse_move[2]()
        state.bindings.mbtn_left[2]()
        state:flush()
        near(state.properties["user-data/javboss/playlist-sidebar-width"], 400 * scale)
        near(state.properties["video-margin-ratio-left"], 0.4)
        assert(#state.commands == 1, "resize played an entry")
        state.bindings.mouse_leave[2]()
        state:flush()
        near(state.areas[left_area][3], math.ceil(405 * scale))
        state:mouse(100, 120)
        state.bindings.wheel_down[2]()
        state:flush()
        state:click(100, 55)
        assert(state.commands[2][2] == 3, "scrolled row click is misaligned")

        state:change("fullscreen", true)
        assert(not state.overlay.visible and not next(state.enabled))
        near(state.properties["user-data/javboss/playlist-sidebar-width"], 0)
        near(state.properties["video-margin-ratio-right"], 0)
    end

    do
        local panel = harness(1, 410, 340)
        panel.events["start-file"]()
        panel:change("playlist", {{id = 1}})
        panel.messages["javboss-shots"]("1", "v1",
            '[{"time":1,"label":"a"},{"time":3.167,"label":"b"},{"time":5,"label":"c"}]')
        panel:flush()
        panel.keys["toggle-screenshots"]()
        panel:flush()
        assert(not panel.enabled[right_area])
        local times = "user-data/javboss/screenshot-times"
        local current = "user-data/javboss/current-screenshot"
        assert(table.concat(panel.properties[times], ",") == "1,3.167,5")
        assert(panel.properties[current] == 0)
        local function jump(time, key, target)
            panel:change("time-pos", time)
            panel.notice = nil
            panel.commands = {}
            panel.keys[key .. "-screenshot"]()
            if target then
                local seek = panel.commands[1]
                assert(seek[1] == "seek" and seek[2] == target and seek[3] == "absolute+exact")
            else
                assert(#panel.commands == 0 and panel.notice)
            end
        end
        jump(1, "previous")
        jump(3.167, "previous", 1)
        jump(3.166667, "next", 5)
        assert(panel.properties[current] == 2)
        jump(3.167333, "previous", 1)
        jump(2, "previous")
        assert(panel.properties[current] == 1)
        jump(4, "previous", 1)
        jump(6, "previous", 3.167)
        jump(4, "next", 5)
        jump(5, "next")
        panel.messages["javboss-shots"]("1", "v2", '[{"time":1,"label":"a"}]')
        assert(#panel.properties[times] == 1 and panel.properties[current] == 1)
        panel.events["start-file"]()
        assert(#panel.properties[times] == 0 and panel.properties[current] == 0)
    end

    for _, scale in ipairs({1, 1.5, 2}) do
        local panel = harness(scale, 410 * scale, 340 * scale)
        panel:change("playlist", {{id = 1}})
        assert(not panel.overlay.visible)
        panel.properties["playlist-count"] = 1
        local list = panel.messages["javboss-shots"]
        list("1", "empty", "[]")
        panel:flush()
        assert(not panel.overlay.visible, "empty video opened screenshot sidebar")
        list("1", "first", '[{"time":1,"label":"first"}]')
        panel:flush()
        assert(panel.overlay.visible and panel.enabled[right_area], "first screenshot did not open sidebar")
        panel.commands = {}
        local thumbs = panel.messages["javboss-thumbs"]
        local data = '[{"time":1,"label":"first"},{"time":3.25,"label":"second"},{"time":5,"label":"third"}]'
        list("1", "v1", data)
        panel:flush()
        assert(panel.overlay.visible and panel.overlay.data:find("second"))
        local range = panel.commands[1]
        assert(range[2] == "javboss-screenshot-range" and range[4] == 1 and range[5] == 3)
        thumbs("1", "v1:1:3:1", '{"1":"one.bgra","2":"two.bgra","3":"three.bgra"}')
        panel:flush()
        local add = panel.commands[2]
        assert(add[1] == "overlay-add" and add[5] == "one.bgra")
        near(add[3], math.floor(181 * scale + 0.5))
        panel:click(181, 200) -- first pixel next to the resize handle
        local seek = panel.commands[#panel.commands]
        assert(seek[1] == "seek" and seek[2] == 3.25 and seek[3] == "absolute+exact")
        local preview = panel.commands[4]
        assert(preview[5] == "three.bgra" and preview[4] + preview[12] > panel.height)
        panel:mouse(380, 330)
        panel.bindings.mbtn_right[2]()
        local deletion = panel.commands[#panel.commands]
        assert(deletion[2] == "javboss-delete-screenshot" and deletion[3] == "v1" and deletion[4] == 3)
        panel:mouse(380, 30)
        panel.bindings.mbtn_right[2]()
        assert(panel.commands[#panel.commands] == deletion, "right click on header deleted a screenshot")
        panel:click(380, 330)
        assert(panel.commands[#panel.commands][2] == 5, "bottom preview click missed")
        panel:change("time-pos", 5)
        local scrolled = panel.commands[#panel.commands - 2]
        assert(scrolled[5] == "two.bgra")
        near(scrolled[4], math.floor(46 * scale + 0.5))
        thumbs("1", "v1:2:3:1", '{}')
        panel:flush()
        assert(panel.overlay.data:find("third"))
        panel.bindings.wheel_up[2]()
        panel:flush()
        assert(panel.overlay.data:find("first"))
        panel:change("time-pos", 5.1)
        assert(panel.overlay.data:find("first"))
        panel.resume_follow()
        panel:flush()
        assert(panel.overlay.data:find("third"))
        panel:click(300, 30)
        assert(panel.overlay.visible, "screenshot header collapsed the panel")
        panel.keys["toggle-screenshots"]()
        panel:flush()
        assert(not panel.overlay.visible)
        panel.keys["toggle-screenshots"]()
        panel:flush()
        assert(panel.overlay.visible and panel.overlay.data:find("third"))
        panel:change("fullscreen", true)
        assert(not panel.overlay.visible)
        panel.keys["toggle-screenshots"]()
        panel:flush()
        assert(panel.overlay.visible and panel.overlay.data:find("third"))
        panel.events["start-file"]()
        panel:change("playlist", {{id = 2}})
        list("1", "v2", data)
        thumbs("1", "v1:1:3:1", '{"1":"stale.bgra"}')
        panel:flush()
        assert(not panel.overlay.data:find("third"))
        panel.keys["toggle-screenshots"]()
        panel:flush()
        assert(not panel.overlay.visible)
    end

    for _, scale in ipairs({1, 1.25, 1.5, 2}) do
        local grid = harness(scale, 1000 * scale, 450 * scale)
        grid:change("playlist", {{id = 1}})
        local items = {}
        for i = 1, 11 do items[i] = {time = i, label = "shot-" .. i} end
        grid.messages["javboss-shots"]("1", "v2", real_utils.format_json(items))
        grid:flush()
        local function resize(from, to)
            grid:mouse(1000 - from, 100)
            grid.bindings.mbtn_left[3]()
            grid:mouse(1000 - to, 100)
            grid.bindings.mouse_move[2]()
            grid.bindings.mbtn_left[2]()
            grid:flush()
        end
        local function check_range(first, last, columns)
            local cmd = grid.commands[#grid.commands]
            assert(cmd[2] == "javboss-screenshot-range")
            assert(cmd[4] == first and cmd[5] == last and cmd[6] == columns, real_utils.format_json(cmd))
        end
        check_range(1, 10, 2)
        local hover = "user-data/javboss/hovered-screenshot"
        grid:mouse(750, 80)
        grid.bindings.mouse_move[2]()
        grid:flush()
        assert(grid.properties[hover] == 1)
        grid.bindings.wheel_down[2]()
        grid:flush()
        assert(grid.properties[hover] == 3, "scroll did not update the hovered marker")
        grid.bindings.mouse_leave[2]()
        grid:flush()
        assert(grid.properties[hover] == 0)
        grid.bindings.wheel_up[2]()
        grid:flush()
        grid.bindings.mouse_move[2]()
        grid:flush()
        assert(grid.properties[hover] == 1)
        grid.keys["toggle-screenshots"]()
        grid:flush()
        assert(grid.properties[hover] == 0, "closed sidebar kept a highlighted marker")
        grid.keys["toggle-screenshots"]()
        grid:flush()
        resize(320, 239)
        check_range(1, 4, 1)
        resize(239, 240)
        check_range(1, 11, 2)
        resize(240, 347)
        check_range(1, 10, 2)
        grid.bindings.wheel_down[2]()
        grid:flush()
        check_range(3, 11, 2)
        grid.bindings.wheel_down[2]()
        grid:flush()
        check_range(5, 11, 2)
        resize(347, 348)
        check_range(1, 11, 3)
        resize(348, 448)
        grid.messages["javboss-thumbs"]("1", "v2:1:11:3", '{"1":"a","2":"b","4":"c","11":"last"}')
        grid:flush()
        local n = #grid.commands
        local a, b, c = grid.commands[n-3], grid.commands[n-2], grid.commands[n-1]
        local last = grid.commands[n]
        assert(last[3] == b[3] and last[11] == b[11] and math.abs(last[12] - b[12]) <= 1, "last row changed size or alignment")
        assert(a[4] == b[4] and a[3] == c[3])
        near(b[3], math.floor(707 * scale + 0.5))
        near(c[4], math.floor(131 * scale + 0.5))
        grid:click(750, 150)
        assert(grid.commands[#grid.commands][2] == 5)
        local before = #grid.commands
        grid:click(720, 43) -- space above first row
        grid:click(703, 80) -- column gap
        grid:click(920, 330) -- empty third column in last row
        grid:click(720, 127) -- row gap
        grid:click(720, 420) -- below the last row
        assert(#grid.commands == before)
        grid:click(720, 330)
        assert(grid.commands[#grid.commands][2] == 11, "final cell click missed")
        grid:change("time-pos", 11)
        resize(448, 320)
        grid:click(740, 330)
        assert(grid.commands[#grid.commands][2] == 11)
    end

    for _, scale in ipairs({1, 1.25, 1.5, 2}) do
        local panel = harness(scale)
        local function has(label)
            return panel.overlay.data:find(label, 1, true) ~= nil
        end
        assert(not has("视频截图") and has("entry-12"))
        local data = '[{"time":1,"label":"first"},{"time":3.25,"label":"second"},{"time":5,"label":"third"}]'
        local items = real_utils.parse_json(data)
        for i = 4, 28 do items[i] = {time = i + 2, label = "item-" .. i} end
        panel.messages["javboss-shots"]("1", "v1", real_utils.format_json(items))
        panel:flush()
        local left_key = "user-data/javboss/playlist-sidebar-width"
        local right_key = "user-data/javboss/screenshot-sidebar-width"
        near(panel.properties[left_key], 232 * scale)
        near(panel.properties[right_key], 348 * scale)
        assert(panel.areas[left_area][3] < panel.areas[right_area][1])
        near(panel.properties["video-margin-ratio-left"], 0.232)
        near(panel.properties["video-margin-ratio-right"], 0.348)
        assert(has("entry-14") and has("first") and has("second") and not has("item-25"))
        panel.messages["javboss-thumbs"]("1", "v1:1:27:3", '{"1":"one.bgra"}')
        panel:flush()
        local add = panel.commands[#panel.commands]
        assert(add[1] == "overlay-add")
        near(add[3], math.floor(661 * scale + 0.5))
        near(add[4], math.floor(46 * scale + 0.5))
        panel.messages["javboss-thumbs"]("1", "v1:1:27:3", "{}")
        panel:mouse(100, 100)
        panel.bindings.wheel_down[2]()
        panel:flush()
        assert(has("entry-4") and not has("entry-1\n") and has("first"))
        panel:mouse(800, 100)
        panel.bindings.wheel_down[2]()
        panel:flush()
        assert(has("item-25") and not has("first") and not has("entry-1\n"))
        panel:click(800, 80)
        assert(panel.commands[#panel.commands][2] == 7)
        panel.bindings.wheel_up[2]()
        panel:flush()
        panel:click(100, 55)
        assert(panel.commands[#panel.commands][2] == 3)
        local before = #panel.commands
        panel:click(520, 120)
        assert(#panel.commands == before)
        local function drag(x, target)
            panel:mouse(x, 220)
            panel.bindings.mbtn_left[3]()
            panel:mouse(target, 220)
            panel.bindings.mouse_move[2]()
            panel.bindings.mbtn_left[2]()
            panel:flush()
        end
        drag(232, 200)
        near(panel.properties[left_key], 200 * scale)
        near(panel.properties[right_key], 348 * scale)
        drag(652, 620)
        near(panel.properties[left_key], 200 * scale)
        near(panel.properties[right_key], 380 * scale)
        assert(has("entry-4") and has("first") and has("third"))
        panel:click(800, 100)
        assert(panel.commands[#panel.commands][2] == 3.25)
        panel:click(800, 30)
        panel:click(100, 30)
        near(panel.properties[right_key], 380 * scale)
        panel.keys["toggle-screenshots"]()
        panel:flush()
        near(panel.properties[left_key], 200 * scale)
        near(panel.properties[right_key], 0)
        assert(has("entry-4") and not has("first"))
        panel:click(160, 30)
        near(panel.properties[right_key], 0)
        panel.keys["toggle-screenshots"]()
        panel:flush()
        near(panel.properties[right_key], 380 * scale)
        assert(has("entry-4") and has("first"))
        panel.keys["toggle-playlist"]()
        panel:flush()
        near(panel.properties[left_key], 0)
        assert(not has("entry-4") and has("second"))
        panel.keys["toggle-screenshots"]()
        panel:flush()
        assert(not panel.overlay.visible and not next(panel.enabled))
        near(panel.properties["video-margin-ratio-left"], 0)
        near(panel.properties["video-margin-ratio-right"], 0)
        panel.keys["toggle-playlist"]()
        panel:flush()
        assert(panel.enabled[left_area] and not panel.enabled[right_area])
        panel.keys["toggle-screenshots"]()
        panel:flush()
        assert(has("entry-1\n") and has("first"))
        panel.keys["toggle-screenshots"]()
        panel:flush()
        assert(has("entry-12") and not has("first"))
        panel.events["start-file"]()
        panel:change("playlist-pos", 1)
        panel.messages["javboss-shots"]("2", "v2", data)
        panel:flush()
        assert(not has("first"), "file change lost manual collapse")
        panel.keys["toggle-screenshots"]()
        panel:flush()
        panel:click(700, 80)
        assert(panel.commands[#panel.commands][2] == 1)
    end

    local single = harness(1)
    single:change("playlist", {{id = 1}})
    local function toggle(name, left, right)
        single.keys[name]()
        single:flush()
        assert((single.enabled[left_area] == true) == left, name .. " changed playlist unexpectedly")
        assert((single.enabled[right_area] == true) == right, name .. " changed screenshots unexpectedly")
    end
    toggle("toggle-playlist", true, false)
    single:change("input-bindings", {
        {key = "s", cmd = "screenshot", is_weak = true},
        {key = "e", cmd = "script-message-to playlist_sidebar take-screenshot", is_weak = false},
    })
    toggle("toggle-screenshots", true, true)
    assert(single.overlay.data:find("按 e 键截图", 1, true))
    single.properties["input-bindings"][2].key = "F8"
    single:change("input-bindings", single.properties["input-bindings"])
    assert(single.overlay.data:find("按 F8 键截图", 1, true))
    toggle("toggle-playlist", false, true)
    toggle("toggle-screenshots", false, false)
    toggle("toggle-playlist", true, false)
    single:change("fullscreen", true)
    toggle("toggle-screenshots", false, true)
    single:change("fullscreen", false)
    assert(single.enabled[left_area] and not single.enabled[right_area], "fullscreen changed windowed panels")

    local small = harness(1, 640, 220)
    small.messages["javboss-shots"]("1", "v1", '[{"time":1,"label":"first"}]')
    small:flush()
    assert(small.overlay.data:find("entry%-1") and small.overlay.data:find("first"))
    small:click(75, 60)
    assert(small.commands[#small.commands][1] == "playlist-play-index")
    small:click(530, 100)
    assert(small.commands[#small.commands][1] == "seek")

    local fractional = harness(1.5, 1501, 901)
    check_layout(fractional, 1001, 601, 240)
    fractional:click(100, 90)
    assert(fractional.commands[1][2] == 1)
    near(fractional.areas[left_area][3], math.ceil(245 * 1501 / 1001))

    check_layout(harness(nil, 1000, 600), 1000, 600, 240)
    for _, scale in ipairs({0, -1, math.huge, 0 / 0}) do
        local state = harness(scale, 1000, 600)
        check_layout(state, 1000, 600, 240)
    end

    local state = harness(1)
    state:mouse(240, 200)
    state.bindings.mbtn_left[3]()
    state:mouse(400, 200)
    state.bindings.mouse_move[2]()
    state:flush()
    state.width, state.height = 2000, 1200
    state:change("display-hidpi-scale", 2)
    check_layout(state, 1000, 600, 400)
    state.bindings.mbtn_left[2]()
    assert(#state.commands == 0, "DPI change retained a stale click")
    state:click(100, 90)
    assert(state.commands[1][2] == 1)
    state.width, state.height = 1000, 600
    state:change("display-hidpi-scale", 1)
    check_layout(state, 1000, 600, 400)

    local current = harness(1, 1000, 1200, 24)
    current:change("display-hidpi-scale", 2)
    assert(current.overlay.data:find("entry-25", 1, true), "DPI change scrolled the current entry out of view")
end

local ok, err = pcall(run_tests)
if ok then
    real_mp.msg.info("SIDEBAR_HIDPI_TESTS_PASSED")
else
    real_mp.msg.error(tostring(err))
end
real_mp.commandv("quit", ok and 0 or 1)
