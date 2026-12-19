local real_mp = require "mp"
local real_options = require "mp.options"
local real_utils = require "mp.utils"
local sidebar_path = real_mp.get_opt("sidebar-script")

local function near(actual, expected)
    assert(math.abs(actual - expected) < 0.001, string.format("got %s, expected %s", actual, expected))
end

local function harness(scale, width, height, position)
    local state = {
        width = width or 1000 * scale,
        height = height or 600 * scale,
        properties = {
            ["display-hidpi-scale"] = scale,
            ["playlist-pos"] = position or 0,
            ["video-margin-ratio-right"] = 0,
            playlist = {},
        },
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
        set_property_number = function(name, value) state.properties[name] = value end,
        create_osd_overlay = function() return overlay end,
        get_osd_size = function() return state.width, state.height end,
        get_mouse_pos = function() return state.mouse_x, state.mouse_y end,
        set_mouse_area = function(x1, y1, x2, y2) state.area = {x1, y1, x2, y2} end,
        enable_key_bindings = function() state.enabled = true end,
        disable_key_bindings = function() state.enabled = false end,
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
    function state:change(name, value)
        self.properties[name] = value
        assert(self.observers[name], "missing observer: " .. name)(name, value)
        self:flush()
    end
    state:flush()
    return state
end

local function check_layout(state, logical_width, logical_height, pane_width)
    assert(state.overlay.visible and state.enabled)
    near(state.overlay.res_x, logical_width)
    near(state.overlay.res_y, logical_height)
    local pixel_pane_width = pane_width * state.width / logical_width
    near(state.properties["user-data/javboss/playlist-sidebar-width"], pixel_pane_width)
    near(state.properties["video-margin-ratio-right"], pixel_pane_width / state.width)
    near(state.area[3], state.width)
    near(state.area[4], state.height)
    assert(state.overlay.data:find("\\fs18", 1, true), "logical font size changed")
    assert(state.overlay.data:find("\\pos(" .. (logical_width - pane_width + 52) .. ",75)", 1, true))
end

local function run_tests()
    for _, scale in ipairs({1, 1.25, 1.5, 2}) do
        local state = harness(scale)
        check_layout(state, 1000, 600, 320)
        near(state.area[1], math.floor(675 * scale))
        state:click(900, 58 + 35 + 17)
        assert(state.commands[1][1] == "playlist-play-index")
        assert(state.commands[1][2] == 1, "click selected the wrong row")
        state:click(100, 110)
        assert(#state.commands == 1, "video click selected a playlist row")

        state:mouse(680, 200)
        state.bindings.mouse_move[2]()
        state:flush()
        near(state.area[1], 0)
        state.bindings.mbtn_left[3]()
        state:mouse(600, 200)
        state.bindings.mouse_move[2]()
        state.bindings.mbtn_left[2]()
        state:flush()
        near(state.properties["user-data/javboss/playlist-sidebar-width"], 400 * scale)
        near(state.properties["video-margin-ratio-right"], 0.4)
        assert(#state.commands == 1, "resize played an entry")
        state.bindings.mouse_leave[2]()
        state:flush()
        near(state.area[1], math.floor(595 * scale))
        state.bindings.wheel_down[2]()
        state:flush()
        state:click(900, 75)
        assert(state.commands[2][2] == 3, "scrolled row click is misaligned")

        state:change("fullscreen", true)
        assert(not state.overlay.visible and not state.enabled)
        near(state.properties["user-data/javboss/playlist-sidebar-width"], 0)
        near(state.properties["video-margin-ratio-right"], 0)
    end

    for _, scale in ipairs({1, 1.5, 2}) do
        local panel = harness(scale)
        panel:change("playlist", {{id = 1}})
        assert(not panel.overlay.visible)
        local list = panel.messages["javboss-shots"]
        local thumbs = panel.messages["javboss-thumbs"]
        local data = '[{"time":1,"label":"first"},{"time":3.25,"label":"second"},{"time":5,"label":"third"}]'
        list("1", "v1", data)
        panel:flush()
        assert(panel.overlay.visible and panel.overlay.data:find("second"))
        local range = panel.commands[1]
        assert(range[2] == "javboss-screenshot-range" and range[4] == 1 and range[5] == 2)
        thumbs("1", "v1:1:2:1", '{"1":"one.bgra","2":"two.bgra"}')
        panel:flush()
        local add = panel.commands[2]
        assert(add[1] == "overlay-add" and add[5] == "one.bgra")
        near(add[3], math.floor(694 * scale + 0.5))
        panel:click(900, 320)
        local seek = panel.commands[#panel.commands]
        assert(seek[1] == "seek" and seek[2] == 3.25 and seek[3] == "absolute+exact")
        panel:change("time-pos", 5)
        assert(panel.overlay.data:find("third") and not panel.overlay.data:find("first"))
        panel.bindings.wheel_up[2]()
        panel:flush()
        assert(panel.overlay.data:find("first"))
        panel:change("time-pos", 5.1)
        assert(panel.overlay.data:find("first"))
        panel.resume_follow()
        panel:flush()
        assert(panel.overlay.data:find("third"))
        panel:click(750, 30)
        assert(panel.overlay.data:find("01"))
        panel:click(920, 30)
        panel:change("fullscreen", true)
        assert(not panel.overlay.visible)
        panel.keys["toggle-screenshots"]()
        panel:flush()
        assert(panel.overlay.visible and panel.overlay.data:find("third"))
        panel.events["start-file"]()
        panel:change("playlist", {{id = 2}})
        list("1", "v2", data)
        thumbs("1", "v1:1:2:1", '{"1":"stale.bgra"}')
        panel:flush()
        assert(not panel.overlay.data:find("third"))
        panel.keys["toggle-screenshots"]()
        panel:flush()
        assert(not panel.overlay.visible)
    end

    for _, scale in ipairs({1, 1.25, 1.5, 2}) do
        local grid = harness(scale)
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
        resize(320, 400)
        check_range(1, 6, 2)
        grid.bindings.wheel_down[2]()
        grid:flush()
        check_range(3, 8, 2)
        grid.bindings.wheel_down[2]()
        grid:flush()
        check_range(5, 10, 2)
        resize(400, 540)
        check_range(4, 11, 3)
        grid.messages["javboss-thumbs"]("1", "v2:4:11:3", '{"4":"a","5":"b","7":"c"}')
        grid:flush()
        local n = #grid.commands
        local a, b, c = grid.commands[n-2], grid.commands[n-1], grid.commands[n]
        assert(a[4] == b[4] and a[3] == c[3])
        near(b[3], math.floor(648 * scale + 0.5))
        near(c[4], math.floor(197 * scale + 0.5))
        grid:click(710, 210)
        assert(grid.commands[#grid.commands][2] == 8)
        local before = #grid.commands
        grid:click(643, 120) -- column gap
        grid:click(910, 360) -- empty cell in final row
        assert(#grid.commands == before)
        grid:change("time-pos", 11)
        resize(540, 320)
        assert(grid.overlay.data:find("shot%-11"))
    end

    local fractional = harness(1.5, 1501, 901)
    check_layout(fractional, 1001, 601, 320)
    fractional:click(900, 110)
    assert(fractional.commands[1][2] == 1)
    near(fractional.area[1], math.floor(676 * 1501 / 1001))

    check_layout(harness(nil, 1000, 600), 1000, 600, 320)
    for _, scale in ipairs({0, -1, math.huge, 0 / 0}) do
        local state = harness(scale, 1000, 600)
        check_layout(state, 1000, 600, 320)
    end

    local state = harness(1)
    state:mouse(680, 200)
    state.bindings.mbtn_left[3]()
    state:mouse(600, 200)
    state.bindings.mouse_move[2]()
    state:flush()
    state.width, state.height = 2000, 1200
    state:change("display-hidpi-scale", 2)
    check_layout(state, 1000, 600, 400)
    state.bindings.mbtn_left[2]()
    assert(#state.commands == 0, "DPI change retained a stale click")
    state:click(900, 110)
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
