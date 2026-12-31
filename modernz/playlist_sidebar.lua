local mp = require "mp"
local options = require "mp.options"
local utils = require "mp.utils"

local opts = {
    enabled = true,
    playlist_width = 240,
    screenshot_width = 360,
    single_screenshot_width = 320,
    min_width = 180,
    max_width_ratio = 0.58,
    resize_handle_width = 10,
    header_height = 38,
    footer_height = 34,
    row_height = 35,
    font_size = 18,
    font = "auto",
    scroll_rows = 3,
    auto_hide_single = true,
    hide_fullscreen = true,
    title = "播放列表",
}

options.read_options(opts, "playlist_sidebar")

local function resolve_font()
    if opts.font and opts.font ~= "" and opts.font ~= "auto" then
        return opts.font
    end
    local platform = mp.get_property("platform") or ""
    if platform == "windows" then
        return "Microsoft YaHei UI"
    elseif platform == "darwin" then
        return "PingFang SC"
    end
    return "Noto Sans CJK SC"
end

local sidebar_font = resolve_font():gsub("[\\{}]", "")

local sections = {playlist = "javboss-playlist-sidebar", shots = "javboss-screenshot-sidebar"}
local base_margin_left = mp.get_property_number("video-margin-ratio-left", 0) or 0
local overlay = mp.create_osd_overlay("ass-events")
local base_margin_right = mp.get_property_number("video-margin-ratio-right", 0) or 0
local visible_start = 1
local visible_rows = 0
local last_playlist_pos = -1
local render_pending = false
local sidebar_visible = false
local state_path = os.getenv("JAVBOSS_MPV_SIDEBAR")
local prefs = {}
if state_path then
    local file = io.open(state_path, "r")
    if file then
        local saved = utils.parse_json(file:read("*a"))
        file:close()
        if type(saved) == "table" then prefs = saved end
    end
end
local list_width = math.max(opts.min_width, tonumber(prefs.playlist_width) or opts.playlist_width)
local shot_width = tonumber(prefs.screenshot_width)
if shot_width then shot_width = math.max(opts.min_width, shot_width) end

local function save_layout()
    if not state_path then return end
    prefs.playlist_width, prefs.screenshot_width = list_width, shot_width
    local file, err = io.open(state_path, "w")
    if not file then
        mp.msg.warn("Cannot save sidebar layout: " .. tostring(err))
        return
    end
    file:write(utils.format_json(prefs))
    file:close()
end
local list_right, shots_left = 0, 0
local window_width = 0
local window_height = 0
local scale_x = 1
local scale_y = 1
local dragging = false
local click_armed = false
local handle_hovered = false
local handle_mouse_y = nil

local function clamp(value, minimum, maximum)
    return math.max(minimum, math.min(maximum, value))
end

local function get_mouse_position()
    local x, y = mp.get_mouse_pos()
    return x and math.floor(x / scale_x), y and math.floor(y / scale_y)
end

local function ass_escape(value)
    local text = tostring(value or "")
    text = text:gsub("\\", "\\\\")
    text = text:gsub("{", "\\{")
    text = text:gsub("}", "\\}")
    text = text:gsub("[\r\n]+", " ")
    return text
end

local hint_text = os.getenv("JAVBOSS_MPV_HOTKEY_HINT")
if hint_text and hint_text ~= "" then
    local hint = mp.create_osd_overlay("ass-events")
    local visible = os.getenv("JAVBOSS_MPV_SHOW_HINT") ~= "no"
    local lines = {}
    for line in (hint_text .. "\n"):gmatch("(.-)\n") do
        lines[#lines + 1] = line == "" and "\\h" or ass_escape(line)
    end
    local text = table.concat(lines, "\\N")
    local function update_hint()
        local width, height = mp.get_osd_size()
        if not visible or mp.get_property_native("idle-active") or not height or height <= 0 or not width or width <= 0 then
            hint:remove()
            return
        end
        hint.res_y = 720
        hint.res_x = math.floor(width * 720 / height + 0.5)
        local left = mp.get_property_number("video-margin-ratio-left", 0)
        hint.data = string.format("{\\an7\\pos(%d,14)\\fn%s\\fs22\\bord1.5\\shad0\\q2}%s",
            math.floor(left * hint.res_x) + 16, sidebar_font, text)
        hint:update()
    end
    mp.add_key_binding(nil, "toggle-hotkey-hint", function()
        visible = not visible
        update_hint()
    end)
    for _, property in ipairs({"osd-dimensions", "video-margin-ratio-left", "idle-active"}) do
        mp.observe_property(property, "native", update_hint)
    end
end

local function entry_label(entry)
    local titles = mp.get_property_native("user-data/javboss/playlist-titles", {})
    local label = titles[tostring(entry.id)] or entry.title
    if not label or label == "" then
        label = entry.filename or ""
        if not label:find("://", 1, true) then
            local _, filename = utils.split_path(label)
            if filename and filename ~= "" then
                label = filename
            end
        end
    end
    return ass_escape(label)
end

local function publish_panel(side, name, base, size)
    local margin = "video-margin-ratio-" .. side
    local value = math.min(0.9, base + size / math.max(1, window_width))
    if math.abs(mp.get_property_number(margin, base) - value) > 0.0001 then
        mp.set_property_number(margin, value)
    end
    local property = "user-data/javboss/" .. name .. "-sidebar-width"
    local pixels = size * scale_x
    if math.abs(mp.get_property_number(property, 0) - pixels) > 0.5 then
        mp.set_property_number(property, pixels)
    end
end

local function publish_widths(left, right)
    publish_panel("left", "playlist", base_margin_left, left)
    publish_panel("right", "screenshot", base_margin_right, right)
end

local function append_rect(parts, x1, y1, x2, y2, color, alpha)
    parts[#parts + 1] = string.format(
        "{\\an7\\pos(0,0)\\bord0\\shad0\\1c&H%s&\\1a&H%s&\\p1}m %d %d l %d %d %d %d %d %d{\\p0}",
        color,
        alpha,
        x1,
        y1,
        x2,
        y1,
        x2,
        y2,
        x1,
        y2
    )
end

-- mpv overlay IDs are 0..63. Leave 42 to Thumbfast.
local max_slots = 63
local function overlay_id(slot)
    return slot <= 42 and slot - 1 or slot
end

local padding, gap = 8, 8
local two_column_width, column_step = 240, 108
local columns, cells = 1, {}
local shots, thumbnails, drawn = {}, {}, {}
local revision, requested
local following = true
local single_panels = {playlist = false}
local fullscreen_panels
local list_open, shots_open
local grid_top = 0
local header_height, footer_height = opts.header_height, opts.footer_height
local first, active = 1, 0
local hovered_shot, follow_timer
local mouse_in_sidebar = false
local request_render

local function set_hovered_shot(index)
    if hovered_shot == index then return end
    hovered_shot = index
    mp.set_property_number("user-data/javboss/hovered-screenshot", index or 0)
end

local function remove_images(keep)
    for slot in pairs(drawn) do
        if slot > keep then
            mp.commandv("overlay-remove", overlay_id(slot))
            drawn[slot] = nil
        end
    end
end

-- mpv rounds the frame timestamp to milliseconds in %wT filenames.
local function milliseconds(time)
    return math.floor(time * 1000 + 0.5)
end

local function sync_time(time)
    local millis = milliseconds(time)
    local lo, hi = 0, #shots
    while lo < hi do
        local mid = math.ceil((lo + hi) / 2)
        local stamp = milliseconds(shots[mid].time)
        if stamp <= millis then lo = mid else hi = mid - 1 end
    end
    if active ~= lo then
        active = lo
        mp.set_property_number("user-data/javboss/current-screenshot", active)
        if shots_open and sidebar_visible then request_render() end
    end
end

local function jump_screenshot(forward)
    local index = active + (forward and 1 or -1)
    while not forward and index > 0 and milliseconds(shots[index].time) == milliseconds(shots[active].time) do
        index = index - 1
    end
    if not shots[index] then
        mp.osd_message(forward and "没有下一张截图" or "没有上一张截图")
        return
    end
    following = true
    mp.commandv("seek", shots[index].time, "absolute+exact")
    request_render()
end

local function shot_at(x, y)
    if not x or not y or y < grid_top or y >= window_height then return end
    for _, cell in ipairs(cells) do
        if x >= cell.left and x < cell.left + cell.width
            and y >= cell.top and y < cell.top + cell.height then
            return cell.index
        end
    end
end

local function caption(parts, x, y, label, color, size)
    parts[#parts + 1] = string.format(
        "{\\an5\\pos(%d,%d)\\bord0\\shad0\\fs%d\\fn%s\\1c&H%s&}%s",
        x, y, size, sidebar_font, color, ass_escape(label))
end

local function draw_shot(parts, slot, cell)
    local index, left, top = cell.index, cell.left, cell.top
    local bottom = top + cell.height
    local selected = index == active
    local border = selected and "FF801A" or index == hovered_shot and "FFFFFF"
    local stroke = selected and 4 or 2
    append_rect(parts, left - stroke, top - stroke, left + cell.width + stroke, bottom + stroke,
        border or "30333A", "00")
    local path = thumbnails[tostring(index)]
    if not path and bottom <= window_height and cell.height >= 20 then
        caption(parts, left + math.floor(cell.width / 2), top + math.floor(cell.height / 2), shots[index].label, border or "AAAEB8", 15)
    end
    local x = math.floor(left * scale_x + 0.5)
    local y = math.floor(top * scale_y + 0.5)
    local w = math.floor(cell.width * scale_x + 0.5)
    local h = math.max(1, math.floor(bottom * scale_y + 0.5) - y)
    local key = path and table.concat({path, x, y, w, h}, ":")
    if drawn[slot] ~= key then
        if path then
            mp.commandv("overlay-add", overlay_id(slot), x, y, path, 0, "bgra", 480, 270, 1920, w, h)
        else
            mp.commandv("overlay-remove", overlay_id(slot))
        end
        drawn[slot] = key
    end
end

local screenshot_hint = "使用截图快捷键添加"

local function draw_shots(parts, height, pane_width)
    local available = height - grid_top
    local inner = pane_width - 2 * padding
    -- Keep the existing column thresholds so narrower margins enlarge the images.
    columns = clamp(2 + math.floor((pane_width - two_column_width) / column_step), 1, max_slots)
    local cell_width = math.min(math.floor((inner + gap) / columns) - gap, math.floor(available * 16 / 9))
    local center = shots_left + math.floor(pane_width / 2)
    cells = {}
    if cell_width < 16 or #shots == 0 then
        set_hovered_shot(nil)
        remove_images(0)
        if cell_width >= 16 then
            caption(parts, center, grid_top + math.floor(available / 2), "暂无截图 · " .. screenshot_hint, "AAAEB8", 15)
        end
        return
    end
    local image_height = math.floor(cell_width * 9 / 16)
    local row_height = image_height + gap
    local total_rows = math.ceil(#shots / columns)
    local capacity = math.floor(max_slots / columns)
    local rows = math.min(capacity, math.floor((available + gap) / row_height))
    -- Keep the active row fully visible. Only the extra preview row may be clipped.
    local start_row = math.floor((first - 1) / columns)
    if following then
        local current_row = math.floor((math.max(1, active) - 1) / columns)
        start_row = clamp(start_row, current_row - rows + 1, current_row)
    end
    local last_start = math.max(0, total_rows - rows)
    start_row = clamp(start_row, 0, last_start)
    first = start_row * columns + 1
    rows = math.min(capacity, math.ceil(available / row_height))
    local last = math.min(#shots, first + rows * columns - 1)
    local range = table.concat({revision, first, last, columns}, ":")
    if requested ~= range then
        requested = range
        mp.commandv("script-message", "javboss-screenshot-range", revision, first, last, columns)
    end
    -- A partial last row uses the same column positions and size as every other row.
    local left = center - math.floor((columns * (cell_width + gap) - gap) / 2)
    for index = first, last do
        local row = math.floor((index - first) / columns)
        cells[#cells + 1] = {
            index = index,
            left = left + (index - first) % columns * (cell_width + gap),
            top = grid_top + row * row_height,
            width = cell_width,
            height = image_height,
        }
    end
    set_hovered_shot(mouse_in_sidebar and not dragging and shot_at(get_mouse_position()) or nil)
    for slot, cell in ipairs(cells) do
        draw_shot(parts, slot, cell)
    end
    remove_images(#cells)
end

local function hide_sidebar()
    remove_images(0)
    dragging, click_armed = false, false
    set_hovered_shot(nil)
    if sidebar_visible then
        overlay:remove()
        for _, section in pairs(sections) do
            mp.disable_key_bindings(section)
            mp.set_mouse_area(0, 0, 0, 0, section)
        end
        sidebar_visible = false
    end
    handle_hovered = false
    handle_mouse_y = nil
    publish_widths(0, 0)
end

local function playlist_position(playlist)
    local property_pos = mp.get_property_number("playlist-pos", -1) or -1
    if property_pos >= 0 then
        return property_pos + 1
    end
    for index, entry in ipairs(playlist) do
        if entry.playing or entry.current then
            return index
        end
    end
    return 1
end

-- Separate input sections leave the center available to ModernZ and mpv.
local function update_interaction_area()
    local pad = math.floor(opts.resize_handle_width / 2)
    for side, section in pairs(sections) do
        local left, right = 0, window_width
        local open = (side == "playlist" and list_open) or (side == "shots" and shots_open)
        if not open or (dragging and dragging ~= side) then
            mp.disable_key_bindings(section)
            mp.set_mouse_area(0, 0, 0, 0, section)
        else
            if not dragging then
                if side == "playlist" then right = list_right + pad else left = shots_left - pad end
            end
            mp.set_mouse_area(math.floor(left * scale_x), 0, math.ceil(right * scale_x),
                math.floor(window_height * scale_y + 0.5), section)
            mp.enable_key_bindings(section, "allow-hide-cursor")
        end
    end
end

local function ensure_current_visible(current, count)
    local max_start = math.max(1, count - visible_rows + 1)
    visible_start = clamp(visible_start, 1, max_start)
    if current < visible_start then
        visible_start = current
    elseif current >= visible_start + visible_rows then
        visible_start = current - visible_rows + 1
    end
    visible_start = clamp(visible_start, 1, max_start)
end

-- Manual changes in fullscreen or single-file playback stay local to that mode.
local function panel_settings(count)
    if fullscreen_panels then return fullscreen_panels end
    if opts.auto_hide_single and count == 1 then return single_panels end
    return prefs
end

local function x11_position()
    local id = mp.get_property_number("window-id", 0)
    if id <= 0 then return end
    local result = mp.command_native({name = "subprocess", capture_stdout = true, playback_only = false,
        args = {"env", "LC_ALL=C", "xwininfo", "-id", tostring(id)}})
    if not result or result.status ~= 0 then return end
    local x = result.stdout:match("Absolute upper%-left X:%s*(%-?%d+)")
    local y = result.stdout:match("Absolute upper%-left Y:%s*(%-?%d+)")
    return tonumber(x), tonumber(y)
end

-- X11 reports the client origin, while geometry positions the decorated window.
-- Measure the difference once after mpv applies its initial centered geometry.
local frame_x, frame_y, initial_width, initial_x
local function measure_frame(width, height)
    if initial_width and initial_width ~= width then return end
    frame_x = false -- Avoid retrying an unavailable xwininfo on every render.
    local x, y = x11_position()
    local screen_w = mp.get_property_number("display-width", 0)
    local screen_h = mp.get_property_number("display-height", 0)
    if not x or not y or screen_w <= 0 or screen_h <= 0 then return end
    frame_x = x - (initial_x or math.floor((screen_w - width) / 2))
    frame_y = y - math.floor((screen_h - height) / 2)
end

-- Core Graphics reports global points from the top left. mpv geometry uses
-- backing pixels relative to the visible frame of the window's screen.
local function darwin_position(scale)
    local script = [[
        ObjC.import("AppKit")
        ObjC.import("CoreGraphics")
        function run(args) {
            const windows = ObjC.castRefToObject($.CGWindowListCopyWindowInfo(1, 0))
            const screens = $.NSScreen.screens
            const top = screens.firstObject.frame.size.height
            let best = 0, position = ""
            for (let i = 0; i < windows.count; i++) {
                const win = windows.objectAtIndex(i)
                if (win.objectForKey("kCGWindowOwnerPID").intValue !== Number(args[0]) ||
                    win.objectForKey("kCGWindowLayer").intValue !== 0) continue
                const box = ObjC.deepUnwrap(win.objectForKey("kCGWindowBounds"))
                for (let index = 0; index < screens.count; index++) {
                    const frame = screens.objectAtIndex(index).visibleFrame
                    const x = box.X - frame.origin.x
                    const y = box.Y - (top - frame.origin.y - frame.size.height)
                    const width = Math.min(x + box.Width, frame.size.width) - Math.max(x, 0)
                    const height = Math.min(y + box.Height, frame.size.height) - Math.max(y, 0)
                    if (width > 0 && height > 0 && width * height > best) {
                        best = width * height
                        position = x + " " + y
                    }
                }
            }
            return position
        }
    ]]
    local result = mp.command_native({name = "subprocess", capture_stdout = true, playback_only = false,
        args = {"/usr/bin/osascript", "-l", "JavaScript", "-e", script, mp.get_property("pid")}})
    if not result or result.status ~= 0 then return end
    local x, y = result.stdout:match("([%d.-]+) ([%d.-]+)")
    if x and y then return math.floor(x * scale + 0.5), math.floor(y * scale + 0.5) end
end

local function resize_windows(id, dx, dw)
    local ffi = require "ffi"
    ffi.cdef[[
        int GetWindowRect(void *, long *);
        int SetWindowPos(void *, void *, int, int, int, int, unsigned int);
    ]]
    local user32 = ffi.load("user32")
    local handle = ffi.cast("void *", id)
    local rect = ffi.new("long[4]")
    if user32.GetWindowRect(handle, rect) == 0 then return false end
    -- Preserve the current stacking order and focus.
    return user32.SetWindowPos(handle, nil, rect[0] + dx, rect[1],
        rect[2] - rect[0] + dw, rect[3] - rect[1], 0x0004 + 0x0010) ~= 0
end

local panel_pixels, left_pixels, video_x = 0, 0, nil
local function fit_window(pixels, left, width, height, dpi_scale)
    local platform = mp.get_property("platform")
    if pixels == panel_pixels and left == left_pixels then
        if platform == "linux" and frame_x == nil and not mp.get_property_native("fullscreen")
            and not mp.get_property_native("window-maximized") then
            measure_frame(width, height)
        end
        return
    end
    -- Changing geometry during a drag would move the splitter under the mouse.
    if dragging or mp.get_property_native("fullscreen") or mp.get_property_native("window-maximized") then
        return
    end
    if not video_x then
        local screen = mp.get_property_number("display-width", 0)
        if screen <= 0 then return end
        video_x = math.floor((screen - width) / 2)
    end

    -- A splitter changes only the video margins. Remember the new video
    -- position for the next toggle, including when mouse-up precedes render.
    if (left > 0) == (left_pixels > 0) and (pixels > left) == (panel_pixels > left_pixels) then
        video_x = video_x + left - left_pixels
        panel_pixels, left_pixels = pixels, left
        return
    end

    -- Grow outwards from the video, even when a panel extends off screen.
    local previous = math.min(panel_pixels, math.floor(width * opts.max_width_ratio))
    local size = string.format("%dx%d", width + pixels - previous, height)
    local dx = left_pixels - left
    panel_pixels, left_pixels = pixels, left
    local current_x, current_y
    if platform == "darwin" then
        current_x, current_y = darwin_position(dpi_scale)
    end
    if dx == 0 and not current_x then
        mp.set_property("geometry", size)
        return
    end

    -- TODO(native Wayland): Investigate whether the compositor can keep the
    -- right edge fixed when the playlist changes the window width.
    local x, y = video_x - left, "50%"
    if current_x then
        x, y = current_x + dx, current_y
        video_x = x + left
    elseif platform == "linux" then
        if frame_x then
            local current_x, current_y = x11_position()
            if current_x and current_y then
                x, y = current_x - frame_x + dx, current_y - frame_y
                video_x = x + left
            end
        elseif frame_x == nil then
            initial_width, initial_x = width + pixels - previous, x
        end
    elseif platform == "windows" then
        local id = mp.get_property_number("window-id", 0)
        if id > 0 then
            local ok, resized = pcall(resize_windows, id, dx, pixels - previous)
            if ok and resized then return end
        end
    end
    -- Keep the leading + for negative offsets too. A bare - anchors to the right.
    local geometry = string.format("%s+%d+%s", size, x, y)
    mp.set_property("geometry", geometry)
    if platform == "darwin" then
        -- As in window_geometry.lua, release coordinates after Cocoa applies them.
        mp.add_timeout(0.2, function()
            if mp.get_property("geometry") == geometry then mp.set_property("geometry", size) end
        end)
    end
end

-- All layout and hit testing use logical coordinates, including the splitter.
local function layout_sections(count, width, height)
    local panels = panel_settings(count)
    list_open = panels.playlist ~= false
    shots_open = panels.shots == true or (panels.shots == nil and #shots > 0)
    local maximum = math.max(1, math.floor(width * opts.max_width_ratio))
    local left = list_open and list_width or 0
    local default_width = (count == 1 and opts.auto_hide_single) and opts.single_screenshot_width or opts.screenshot_width
    local right = shots_open and (shot_width or default_width) or 0
    local requested_width, requested_left = left + right, left
    if requested_width > maximum then
        left = math.floor(maximum * left / requested_width + 0.5)
        right = maximum - left
    end
    list_right, shots_left = left, width - right
    footer_height = height >= 240 and opts.footer_height or 0
    header_height = clamp(math.floor(height / 5), 28, opts.header_height)
    grid_top = header_height + gap
    visible_rows = list_open and math.max(0, math.floor((height - footer_height - header_height) / opts.row_height)) or 0
    return requested_width, requested_left
end

local function draw_header(parts, left, right, title, count)
    local y = math.floor(header_height / 2)
    local size = clamp(math.floor((right - left) / 9), 12, 18)
    append_rect(parts, left, 0, right, header_height, "23262E", "00")
    parts[#parts + 1] = string.format(
        "{\\an4\\pos(%d,%d)\\bord0\\shad0\\fs%d\\b1\\fn%s\\1c&HFFFFFF&}%s",
        left + 12, y, size, sidebar_font, ass_escape(title))
    if right - left >= 175 then
        parts[#parts + 1] = string.format(
            "{\\an6\\pos(%d,%d)\\bord0\\shad0\\fs15\\fn%s\\1c&HAAAEB8&}%s",
            right - 12, y, sidebar_font, count)
    end
end

local function resize_handle(x)
    if not x then return end
    if list_open and math.abs(x - list_right) <= opts.resize_handle_width then return "playlist" end
    if shots_open and x < shots_left + padding and math.abs(x - shots_left) <= opts.resize_handle_width then
        return "shots"
    end
end

local function draw_edge(parts, side, left, right)
    local edge = side == "playlist" and right or left
    local active_edge = (dragging or handle_hovered) == side
    local color = active_edge and "F0A34A" or "555A65"
    local y = clamp(handle_mouse_y or math.floor(window_height / 2), 24, window_height - 24)
    append_rect(parts, edge - 1, 0, edge + 1, window_height, color, "00")
    if active_edge then
        append_rect(parts, edge - 14, y - 20, edge + 14, y + 20, "272A32", "00")
        caption(parts, edge, y, "↔", "F0A34A", 23)
    end
    if side == "playlist" and footer_height > 0 then
        append_rect(parts, left, window_height - footer_height, right, window_height, "111319", "10")
        local hint = "1 收起列表"
        caption(parts, math.floor((left + right) / 2), window_height - math.floor(footer_height / 2), hint, "9297A2", 14)
    end
end

local function render()
    render_pending = false
    if not opts.enabled then
        hide_sidebar()
        return
    end

    local playlist = mp.get_property_native("playlist", {}) or {}
    local count = #playlist
    local pixel_width, pixel_height = mp.get_osd_size()
    if not pixel_width or not pixel_height or pixel_width < 1 or pixel_height < 1
        or count == 0 then
        hide_sidebar()
        return
    end
    local dpi_scale = mp.get_property_number("display-hidpi-scale", 1)
    if not dpi_scale or dpi_scale ~= dpi_scale or dpi_scale <= 0 or dpi_scale == math.huge then
        dpi_scale = 1
    end
    -- ASS uses logical pixels; mpv mouse areas and the ModernZ width use render pixels.
    -- Derive each axis from the rounded canvas to keep fractional DPI scales aligned.
    local width = math.max(1, math.floor(pixel_width / dpi_scale + 0.5))
    local height = math.max(1, math.floor(pixel_height / dpi_scale + 0.5))
    local next_scale_x, next_scale_y = pixel_width / width, pixel_height / height
    if width ~= window_width or height ~= window_height or next_scale_x ~= scale_x or next_scale_y ~= scale_y then
        dragging = false
        click_armed = false
        handle_hovered = false
        handle_mouse_y = nil
    end
    scale_x, scale_y = next_scale_x, next_scale_y
    window_width = width
    window_height = height
    local previous_visible_rows = visible_rows
    local requested_width, requested_left = layout_sections(count, width, height)
    fit_window(math.floor(requested_width * dpi_scale + 0.5),
        math.floor(requested_left * dpi_scale + 0.5), pixel_width, pixel_height, dpi_scale)
    if not list_open and not shots_open then
        hide_sidebar()
        return
    end
    local current = playlist_position(playlist)
    if current ~= last_playlist_pos or visible_rows ~= previous_visible_rows then
        if visible_rows > 0 then ensure_current_visible(current, count) end
        last_playlist_pos = current
    else
        visible_start = clamp(visible_start, 1, math.max(1, count - visible_rows + 1))
    end

    publish_widths(list_right, width - shots_left)

    local parts = {}
    if list_open then
        append_rect(parts, 0, 0, list_right, height, "17191F", "08")
        draw_header(parts, 0, list_right, opts.title, current .. " / " .. count)
    end
    if visible_rows > 0 then
        local last_visible = math.min(count, visible_start + visible_rows - 1)
        for index = visible_start, last_visible do
            local entry = playlist[index]
            local row = index - visible_start
            local top = header_height + row * opts.row_height
            local text_y = top + math.floor(opts.row_height / 2)
            local is_current = index == current
            if is_current then
                append_rect(parts, 8, top + 2, list_right - 8, top + opts.row_height - 2, "49331E", "00")
                append_rect(parts, 8, top + 2, 12, top + opts.row_height - 2, "F0A34A", "00")
            elseif row % 2 == 1 then
                append_rect(parts, 8, top + 2, list_right - 8, top + opts.row_height - 2, "20232A", "30")
            end
            parts[#parts + 1] = string.format(
                "{\\an4\\pos(%d,%d)\\bord0\\shad0\\fs15\\b0\\fsp0\\fn%s\\1c&H%s&}%02d",
                18,
                text_y,
                sidebar_font,
                is_current and "F0A34A" or "858A94",
                index
            )
            parts[#parts + 1] = string.format(
                "{\\an4\\pos(%d,%d)\\clip(%d,%d,%d,%d)\\bord0\\shad0\\fs%d\\b%d\\fsp0\\fn%s\\1c&H%s&}%s",
                52,
                text_y,
                14,
                top,
                list_right - 12,
                top + opts.row_height,
                opts.font_size,
                is_current and 1 or 0,
                sidebar_font,
                is_current and "FFFFFF" or "CDD0D7",
                entry_label(entry)
            )
        end
    end
    if list_open then draw_edge(parts, "playlist", 0, list_right) end
    if shots_open then
        append_rect(parts, shots_left, 0, width, height, "17191F", "08")
        draw_header(parts, shots_left, width, "视频截图", #shots .. " 张")
        draw_shots(parts, height, width - shots_left)
        draw_edge(parts, "shots", shots_left, width)
    else
        cells = {}
        set_hovered_shot(nil)
        remove_images(0)
    end
    overlay.res_x = width
    overlay.res_y = height
    overlay.z = 80
    -- Each positioned element must be its own ASS event. In one event libass
    -- only honors a single position, which collapses the labels and rows.
    overlay.data = table.concat(parts, "\n")
    overlay:update()
    update_interaction_area()
    sidebar_visible = true
end

request_render = function()
    if render_pending then
        return
    end
    render_pending = true
    mp.add_timeout(0.01, render)
end

local function scroll(direction)
    if not sidebar_visible then
        return
    end
    local x, y = get_mouse_position()
    if not x or not y or y >= window_height then return end
    if shots_open and x >= shots_left and y >= grid_top then
        following = false
        if follow_timer then follow_timer:kill() end
        follow_timer = mp.add_timeout(6, function()
            following = true
            request_render()
        end)
        first = first + direction * columns
        request_render()
        return
    end
    if not list_open or x >= list_right or y < header_height or y >= window_height - footer_height then return end
    local playlist = mp.get_property_native("playlist", {}) or {}
    local max_start = math.max(1, #playlist - visible_rows + 1)
    visible_start = clamp(visible_start + direction * opts.scroll_rows, 1, max_start)
    request_render()
end

local function toggle_section(name)
    local panels = panel_settings(#mp.get_property_native("playlist", {}))
    local open = (name == "playlist" and list_open) or (name == "shots" and shots_open)
    panels[name] = not (sidebar_visible and open)
    if panels == prefs then save_layout() end
    request_render()
end

local function play_clicked_row()
    if not sidebar_visible then
        return
    end
    local mouse_x, mouse_y = get_mouse_position()
    if not mouse_y or not mouse_x or (mouse_x >= list_right and mouse_x < shots_left) then return end
    if mouse_y < header_height then return end
    if mouse_x >= shots_left then
        local index = shot_at(mouse_x, mouse_y)
        if index then
            following = true
            mp.commandv("seek", shots[index].time, "absolute+exact")
        end
        return
    end
    local row = math.floor((mouse_y - header_height) / opts.row_height)
    if row < 0 or row >= visible_rows then
        return
    end
    local index = visible_start + row
    local playlist = mp.get_property_native("playlist", {}) or {}
    if index >= 1 and index <= #playlist then
        mp.commandv("playlist-play-index", index - 1)
    end
end

local function begin_click()
    if not sidebar_visible then return end
    local x, y = get_mouse_position()
    dragging = resize_handle(x)
    click_armed = not dragging and x and (x < list_right or x >= shots_left)
    if dragging then
        handle_mouse_y = y
        update_interaction_area()
        request_render()
    end
end

local function end_click()
    if dragging then
        save_layout()
        dragging = false
        update_interaction_area()
        request_render()
    elseif click_armed then
        click_armed = false
        play_clicked_row()
    end
end

local function resize_from_mouse(x)
    local maximum = math.floor(window_width * opts.max_width_ratio)
    local minimum = math.min(opts.min_width, math.floor(maximum / 2))
    if dragging == "playlist" then
        list_width = clamp(x, minimum, maximum - (window_width - shots_left))
        if shots_open then shot_width = window_width - shots_left end
    else
        shot_width = clamp(window_width - x, minimum, maximum - list_right)
        if list_open then list_width = list_right end
    end
end

local function cancel_drag()
    local was_active = dragging or handle_hovered or hovered_shot
    mouse_in_sidebar = false
    handle_hovered, handle_mouse_y = nil, nil
    dragging, click_armed = false, false
    if sidebar_visible then update_interaction_area() end
    if was_active then request_render() end
end

local function handle_mouse_move()
    mouse_in_sidebar = true
    local x, y = get_mouse_position()
    if dragging and x then
        handle_mouse_y = y
        resize_from_mouse(x)
        request_render()
        return
    end
    local shot = shots_open and shot_at(x, y) or nil
    local handle = resize_handle(x)
    if hovered_shot ~= shot or handle ~= handle_hovered or (handle and handle_mouse_y ~= y) then
        handle_hovered, handle_mouse_y = handle, y
        request_render()
    end
end

-- save-position-on-quit does not persist progress when mpv advances or jumps
-- between playlist entries. Save while the old file is still loaded so the
-- regular resume-playback option can restore it when that entry is opened again.
local function save_position_before_unload()
    if not mp.get_property_native("options/save-position-on-quit", false) then
        return
    end
    if mp.get_property_native("eof-reached", false) then
        return
    end
    if not mp.get_property("path") then
        return
    end
    mp.commandv("write-watch-later-config")
end

local function delete_clicked_shot()
    if dragging or not sidebar_visible or not shots_open then return end
    local index = shot_at(get_mouse_position())
    if not index then return end
    mp.commandv("script-message", "javboss-delete-screenshot", revision, index)
end

for _, section in pairs(sections) do
    local bindings = {
        {"mbtn_left", end_click, begin_click},
        {"mouse_move", handle_mouse_move},
        {"mouse_leave", cancel_drag},
        {"wheel_up", function() scroll(-1) end},
        {"wheel_down", function() scroll(1) end},
    }
    if section == sections.shots then
        bindings[#bindings + 1] = {"mbtn_right", delete_clicked_shot}
    end
    mp.set_key_bindings(bindings, section, "force")
    mp.disable_key_bindings(section)
end

local function current_entry()
    local playlist = mp.get_property_native("playlist", {}) or {}
    local entry = playlist[playlist_position(playlist)]
    return entry and tostring(entry.id)
end

mp.register_script_message("javboss-shots", function(id, version, data)
    if id ~= current_entry() then return end
    cells = {}
    revision, requested = version, nil
    shots, thumbnails = utils.parse_json(data) or {}, {}
    local times = {}
    for index, shot in ipairs(shots) do times[index] = shot.time end
    mp.set_property_native("user-data/javboss/screenshot-times", times)
    sync_time(mp.get_property_number("time-pos", 0))
    request_render()
end)

mp.register_script_message("javboss-shot-deleted", function(id, version, success)
    if version ~= revision or id ~= current_entry() then return end
    mp.osd_message(success == "true" and "截图已删除" or "截图删除失败")
end)

mp.register_script_message("javboss-thumbs", function(id, version, data)
    if version ~= requested or id ~= current_entry() then return end
    thumbnails = utils.parse_json(data) or {}
    request_render()
end)

mp.register_event("start-file", function()
    shots, thumbnails, revision, requested = {}, {}, nil, nil
    cells = {}
    first, active, following = 1, 0, true
    set_hovered_shot(nil)
    mp.set_property_native("user-data/javboss/screenshot-times", {})
    mp.set_property_number("user-data/javboss/current-screenshot", active)
    remove_images(0)
    request_render()
end)

local shot_notice = mp.create_osd_overlay("ass-events")
local shot_notice_timer
mp.register_script_message("take-screenshot", function(mode)
    mp.command_native_async({"no-osd", "screenshot", mode or "subtitles"}, function(success, _, err)
        if not success then
            shot_notice:remove()
            mp.osd_message("截图失败")
            mp.msg.error(err)
            return
        end
        local width, height = mp.get_osd_size()
        if not height or height <= 0 or not width or width <= 0 then return end
        shot_notice.res_y = 720
        shot_notice.res_x = math.floor(width * 720 / height + 0.5)
        local left = mp.get_property_number("video-margin-ratio-left", 0)
        local margins = mp.get_property_native("user-data/osc/margins", {})
        local bottom = math.max(margins.b or 0, mp.get_property_number("video-margin-ratio-bottom", 0))
        shot_notice.data = string.format("{\\an1\\pos(%d,%d)\\fn%s\\fs24\\bord1.5\\shad0}截图成功",
            math.floor(left * shot_notice.res_x) + 16, math.floor((1 - bottom) * 720) - 14, sidebar_font)
        shot_notice:update()
        if shot_notice_timer then shot_notice_timer:kill() end
        shot_notice_timer = mp.add_timeout(mp.get_property_number("osd-duration", 1000) / 1000,
            function() shot_notice:remove() end)
    end)
end)

mp.observe_property("input-bindings", "native", function(_, bindings)
    local hint = "使用截图快捷键添加"
    for _, binding in ipairs(bindings or {}) do
        if binding.cmd == "script-message-to playlist_sidebar take-screenshot" and binding.is_weak == false then
            hint = "按 " .. binding.key .. " 键截图"
            break
        end
    end
    if hint ~= screenshot_hint then
        screenshot_hint = hint
        if shots_open and #shots == 0 then request_render() end
    end
end)

mp.observe_property("time-pos", "number", function(_, time)
    if time and #shots > 0 then sync_time(time) end
end)

mp.observe_property("fullscreen", "bool", function(_, fullscreen)
    fullscreen_panels = opts.hide_fullscreen and fullscreen and {playlist = false, shots = false} or nil
    request_render()
end)

mp.add_key_binding(nil, "toggle-playlist", function() toggle_section("playlist") end)
mp.add_key_binding(nil, "toggle-screenshots", function() toggle_section("shots") end)
mp.add_key_binding(nil, "previous-screenshot", function() jump_screenshot(false) end)
mp.add_key_binding(nil, "next-screenshot", function() jump_screenshot(true) end)

for _, property in ipairs({"playlist", "playlist-pos", "osd-dimensions", "display-hidpi-scale", "window-maximized", "user-data/javboss/playlist-titles"}) do
    mp.observe_property(property, "native", request_render)
end

mp.add_hook("on_unload", 50, save_position_before_unload)
mp.register_event("file-loaded", request_render)
mp.register_event("shutdown", function()
    hide_sidebar()
    overlay:remove()
end)

request_render()
