local mp = require "mp"
local options = require "mp.options"
local utils = require "mp.utils"

local opts = {
    enabled = true,
    width = 320,
    min_width = 240,
    max_width_ratio = 0.58,
    resize_handle_width = 10,
    header_height = 58,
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

local section = "javboss-playlist-sidebar"
local width_property = "user-data/javboss/playlist-sidebar-width"
local overlay = mp.create_osd_overlay("ass-events")
local base_margin_right = mp.get_property_number("video-margin-ratio-right", 0) or 0
local visible_start = 1
local visible_rows = 0
local last_playlist_pos = -1
local render_pending = false
local sidebar_visible = false
local current_width = opts.width
local pane_left = 0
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

local function set_margin(value)
    local current = mp.get_property_number("video-margin-ratio-right", base_margin_right) or base_margin_right
    if math.abs(current - value) > 0.0001 then
        mp.set_property_number("video-margin-ratio-right", value)
    end
end

local function publish_width(value)
    local current = mp.get_property_number(width_property, 0) or 0
    if math.abs(current - value) > 0.5 then
        mp.set_property_number(width_property, value)
    end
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

local min_thumb_width, padding, gap = 160, 14, 10
local columns, grid_left, cell_width = 1, 0, 0
local shots, thumbnails, drawn = {}, {}, {}
local revision, requested, preferred_tab, override, defer_open
local shots_tab, following = false, true
local first, active, rows, row_height = 1, 0, 0, 1
local hovered_shot, follow_timer
local request_render

local function remove_images(keep)
    for slot in pairs(drawn) do
        if slot > keep then
            mp.commandv("overlay-remove", overlay_id(slot))
            drawn[slot] = nil
        end
    end
end

local function sync_time(time)
    local lo, hi = 0, #shots
    while lo < hi do
        local mid = math.ceil((lo + hi) / 2)
        if shots[mid].time <= time then lo = mid else hi = mid - 1 end
    end
    if active ~= lo then
        active = lo
        if shots_tab and sidebar_visible then request_render() end
    end
end

local function shot_at(x, y)
    if not x or not y or rows == 0 or x < grid_left or y < opts.header_height then return end
    local dx, dy = x - grid_left, y - opts.header_height
    local col = math.floor(dx / (cell_width + gap))
    local row = math.floor(dy / row_height)
    if col >= columns or row >= rows or dx % (cell_width + gap) >= cell_width
        or dy % row_height < 7 then return end
    local index = first + row * columns + col
    if shots[index] then return index end
end

local function caption(parts, x, y, label, color, size)
    parts[#parts + 1] = string.format(
        "{\\an5\\pos(%d,%d)\\bord0\\shad0\\fs%d\\fn%s\\1c&H%s&}%s",
        x, y, size, sidebar_font, color, ass_escape(label))
end

local function draw_shots(parts, height, pane_width)
    local available = height - opts.header_height - opts.footer_height
    local inner = pane_width - 2 * padding
    columns = clamp(math.floor((inner + gap) / (min_thumb_width + gap)), 1, max_slots)
    cell_width = math.min(math.floor((inner + gap) / columns) - gap, math.floor((available - 38) * 16 / 9))
    grid_left = pane_left + math.floor((pane_width - columns * (cell_width + gap) + gap) / 2)
    local center = pane_left + math.floor(pane_width / 2)
    rows = 0
    if cell_width < 16 or #shots == 0 then
        remove_images(0)
        if cell_width >= 16 then
            local hint = "使用截图快捷键添加"
            for _, binding in ipairs(mp.get_property_native("input-bindings", {})) do
                if binding.cmd == "screenshot" and not binding.is_default then
                    hint = "按 " .. binding.key .. " 键截图"
                    break
                end
            end
            caption(parts, center, math.floor(height / 2), "暂无截图 · " .. hint, "AAAEB8", 15)
        end
        return
    end
    local image_height = math.floor(cell_width * 9 / 16)
    row_height = image_height + 38
    rows = math.min(math.floor(max_slots / columns), math.floor(available / row_height))
    -- Reflow around the previous first item, always starting on a whole row.
    local start_row = math.floor((first - 1) / columns)
    if following then
        local current_row = math.floor((math.max(1, active) - 1) / columns)
        start_row = clamp(start_row, current_row - rows + 1, current_row)
    end
    start_row = clamp(start_row, 0, math.max(0, math.ceil(#shots / columns) - rows))
    first = start_row * columns + 1
    hovered_shot = shot_at(get_mouse_position())
    local last = math.min(#shots, first + rows * columns - 1)
    local range = table.concat({revision, first, last, columns}, ":")
    if requested ~= range then
        requested = range
        mp.commandv("script-message", "javboss-screenshot-range", revision, first, last, columns)
    end
    local w, h = math.floor(cell_width * scale_x + 0.5), math.floor(image_height * scale_y + 0.5)
    for index = first, last do
        local slot = index - first + 1
        local left = grid_left + (slot - 1) % columns * (cell_width + gap)
        local x = math.floor(left * scale_x + 0.5)
        local top = opts.header_height + math.floor((slot - 1) / columns) * row_height + 9
        local y = math.floor(top * scale_y + 0.5)
        local color = index == active and "F0A34A" or index == hovered_shot and "FFFFFF" or "AAAEB8"
        append_rect(parts, left - 2, top - 2, left + cell_width + 2, top + image_height + 2,
            (index == active or index == hovered_shot) and color or "30333A", "00")
        caption(parts, left + math.floor(cell_width / 2), top + image_height + 15, shots[index].label, color, 16)
        local path = thumbnails[tostring(index)]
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
    remove_images(last - first + 1)
end

local function hide_sidebar()
    remove_images(0)
    dragging, click_armed, hovered_shot = false, false, nil
    if sidebar_visible then
        overlay:remove()
        mp.disable_key_bindings(section)
        mp.set_mouse_area(0, 0, 0, 0, section)
        sidebar_visible = false
    end
    handle_hovered = false
    handle_mouse_y = nil
    publish_width(0)
    set_margin(base_margin_right)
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

local function panel_width(window_width)
    local maximum = math.max(1, math.floor(window_width * opts.max_width_ratio))
    return math.max(1, math.min(current_width, maximum))
end

local function update_interaction_area(width, height, expanded)
    local pixel_width = math.floor(width * scale_x + 0.5)
    local pixel_height = math.floor(height * scale_y + 0.5)
    if expanded then
        mp.set_mouse_area(0, 0, pixel_width, pixel_height, section)
    else
        local left = math.max(0, pane_left - math.floor(opts.resize_handle_width / 2))
        mp.set_mouse_area(math.floor(left * scale_x), 0, pixel_width, pixel_height, section)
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

local function render()
    render_pending = false
    if not opts.enabled then
        hide_sidebar()
        return
    end

    local playlist = mp.get_property_native("playlist", {}) or {}
    local count = #playlist
    local fullscreen = mp.get_property_native("fullscreen", false)
    shots_tab = preferred_tab == "shots" or (not preferred_tab and count == 1)
    local hidden = (opts.auto_hide_single and count <= 1 and (#shots == 0 or defer_open))
        or (opts.hide_fullscreen and fullscreen)
    local pixel_width, pixel_height = mp.get_osd_size()
    if not pixel_width or not pixel_height or pixel_width < 1 or pixel_height < 1
        or count == 0 or override == false or (override == nil and hidden) then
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
    local pane_width = panel_width(width)
    pane_left = width - pane_width
    window_width = width
    window_height = height
    local previous_visible_rows = visible_rows
    visible_rows = math.max(1, math.floor((height - opts.header_height - opts.footer_height) / opts.row_height))
    local current = playlist_position(playlist)
    if current ~= last_playlist_pos or visible_rows ~= previous_visible_rows then
        ensure_current_visible(current, count)
        last_playlist_pos = current
    else
        visible_start = clamp(visible_start, 1, math.max(1, count - visible_rows + 1))
    end

    set_margin(math.min(0.9, base_margin_right + pane_width / width))
    publish_width(pane_width * scale_x)

    local parts = {}
    append_rect(parts, pane_left, 0, width, height, "17191F", "08")
    append_rect(parts, pane_left, opts.header_height - 1, width, opts.header_height, "424650", "00")
    local mid = pane_left + math.floor(pane_width / 2)
    local tab_y = math.floor(opts.header_height / 2)
    local font_size = math.min(18, math.max(12, math.floor(pane_width / 16)))
    caption(parts, pane_left + math.floor(pane_width / 4), tab_y,
        opts.title .. " " .. current .. "/" .. count, shots_tab and "AAAEB8" or "FFFFFF", font_size)
    caption(parts, mid + math.floor(pane_width / 4), tab_y,
        "视频截图 " .. #shots, shots_tab and "FFFFFF" or "AAAEB8", font_size)
    append_rect(parts, shots_tab and mid or pane_left, opts.header_height - 3,
        shots_tab and width or mid, opts.header_height, "F0A34A", "00")

    if shots_tab then
        draw_shots(parts, height, pane_width)
    else
        remove_images(0)
        local last_visible = math.min(count, visible_start + visible_rows - 1)
        for index = visible_start, last_visible do
            local entry = playlist[index]
            local row = index - visible_start
            local top = opts.header_height + row * opts.row_height
            local text_y = top + math.floor(opts.row_height / 2)
            local is_current = index == current
            if is_current then
                append_rect(parts, pane_left + 8, top + 2, width - 8, top + opts.row_height - 2, "49331E", "00")
                append_rect(parts, pane_left + 8, top + 2, pane_left + 12, top + opts.row_height - 2, "F0A34A", "00")
            elseif row % 2 == 1 then
                append_rect(parts, pane_left + 8, top + 2, width - 8, top + opts.row_height - 2, "20232A", "30")
            end
            parts[#parts + 1] = string.format(
                "{\\an4\\pos(%d,%d)\\bord0\\shad0\\fs15\\b0\\fsp0\\fn%s\\1c&H%s&}%02d",
                pane_left + 18,
                text_y,
                sidebar_font,
                is_current and "F0A34A" or "858A94",
                index
            )
            parts[#parts + 1] = string.format(
                "{\\an4\\pos(%d,%d)\\clip(%d,%d,%d,%d)\\bord0\\shad0\\fs%d\\b%d\\fsp0\\fn%s\\1c&H%s&}%s",
                pane_left + 52,
                text_y,
                pane_left + 14,
                top,
                width - 12,
                top + opts.row_height,
                opts.font_size,
                is_current and 1 or 0,
                sidebar_font,
                is_current and "FFFFFF" or "CDD0D7",
                entry_label(entry)
            )
        end

    end

    append_rect(parts, pane_left, height - opts.footer_height, width, height, "111319", "10")
    local handle_active = dragging or handle_hovered
    append_rect(
        parts,
        pane_left,
        0,
        pane_left + (handle_active and 4 or 2),
        height,
        handle_active and "F0A34A" or "555A65",
        "00"
    )
    if handle_active then
        local handle_y = clamp(handle_mouse_y or math.floor(height / 2), 24, height - 24)
        append_rect(parts, pane_left - 13, handle_y - 20, pane_left + 15, handle_y + 20, "272A32", "00")
        parts[#parts + 1] = string.format(
            "{\\an5\\pos(%d,%d)\\bord0\\shad0\\fs23\\b1\\fn%s\\1c&HF0A34A&}↔",
            pane_left + 1,
            handle_y,
            sidebar_font
        )
    end
    parts[#parts + 1] = string.format(
        "{\\an5\\pos(%d,%d)\\clip(%d,%d,%d,%d)\\bord0\\shad0\\fs14\\b0\\fsp0\\fn%s\\1c&H9297A2&}%s",
        pane_left + math.floor(pane_width / 2),
        height - math.floor(opts.footer_height / 2),
        pane_left + 6,
        height - opts.footer_height,
        width - 6,
        height,
        sidebar_font,
        shots_tab and "滚轮浏览 · 点击跳转 · Ctrl+G 收起" or "拖动左边缘调宽 · 滚轮浏览 · 点击播放"
    )

    overlay.res_x = width
    overlay.res_y = height
    overlay.z = 80
    -- Each positioned element must be its own ASS event. In one event libass
    -- only honors a single position, which collapses the labels and rows.
    overlay.data = table.concat(parts, "\n")
    overlay:update()
    update_interaction_area(width, height, dragging or handle_hovered)
    mp.enable_key_bindings(section, "allow-hide-cursor")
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
    if shots_tab then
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
    local playlist = mp.get_property_native("playlist", {}) or {}
    local max_start = math.max(1, #playlist - visible_rows + 1)
    visible_start = clamp(visible_start + direction * opts.scroll_rows, 1, max_start)
    request_render()
end

local function play_clicked_row()
    if not sidebar_visible then
        return
    end
    local mouse_x, mouse_y = get_mouse_position()
    if not mouse_y or not mouse_x or mouse_x < pane_left then return end
    if mouse_y < opts.header_height then
        preferred_tab = mouse_x >= (pane_left + window_width) / 2 and "shots" or "playlist"
        following = true
        request_render()
        return
    end
    if shots_tab then
        local index = shot_at(mouse_x, mouse_y)
        if index then
            following = true
            mp.commandv("seek", shots[index].time, "absolute+exact")
        end
        return
    end
    local row = math.floor((mouse_y - opts.header_height) / opts.row_height)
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
    if not sidebar_visible then
        return
    end
    local mouse_x, mouse_y = get_mouse_position()
    if mouse_x and math.abs(mouse_x - pane_left) <= opts.resize_handle_width then
        dragging = true
        handle_hovered = true
        handle_mouse_y = mouse_y
        click_armed = false
        update_interaction_area(window_width, window_height, true)
        request_render()
        return
    end
    if not mouse_x or mouse_x < pane_left then
        click_armed = false
        return
    end
    click_armed = true
end

local function end_click()
    if dragging then
        dragging = false
        click_armed = false
        request_render()
        return
    end
    if click_armed then
        click_armed = false
        play_clicked_row()
    end
end

local function resize_from_mouse()
    if not dragging then
        return
    end
    local mouse_x = select(1, get_mouse_position())
    if not mouse_x or window_width <= 0 then
        return
    end
    local maximum = math.max(1, math.floor(window_width * opts.max_width_ratio))
    local minimum = math.min(opts.min_width, maximum)
    local next_width = clamp(window_width - mouse_x, minimum, maximum)
    if math.abs(next_width - current_width) >= 1 then
        current_width = next_width
        request_render()
    end
end

local function cancel_drag()
    local was_active = dragging or handle_hovered or hovered_shot
    hovered_shot = nil
    handle_hovered = false
    handle_mouse_y = nil
    if dragging then
        dragging = false
        click_armed = false
    end
    update_interaction_area(window_width, window_height, false)
    if was_active then
        request_render()
    end
end

local function handle_mouse_move()
    local mouse_x, mouse_y = get_mouse_position()
    if dragging then
        handle_mouse_y = mouse_y
        resize_from_mouse()
        return
    end
    local shot = shots_tab and shot_at(mouse_x, mouse_y) or nil
    if hovered_shot ~= shot then
        hovered_shot = shot
        request_render()
    end
    local hovered = mouse_x ~= nil and math.abs(mouse_x - pane_left) <= opts.resize_handle_width
    local changed = hovered ~= handle_hovered
    local moved = hovered and mouse_y and (not handle_mouse_y or math.abs(mouse_y - handle_mouse_y) >= 2)
    if changed or moved then
        handle_hovered = hovered
        handle_mouse_y = hovered and mouse_y or nil
        if changed then
            update_interaction_area(window_width, window_height, hovered)
        end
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

mp.set_key_bindings({
    {"mbtn_left", end_click, begin_click},
    {"mouse_move", handle_mouse_move},
    {"mouse_leave", cancel_drag},
    {"wheel_up", function() scroll(-1) end},
    {"wheel_down", function() scroll(1) end},
}, section, "force")
mp.disable_key_bindings(section)

local function current_entry()
    local playlist = mp.get_property_native("playlist", {}) or {}
    local entry = playlist[playlist_position(playlist)]
    return entry and tostring(entry.id)
end

mp.register_script_message("javboss-shots", function(id, version, data)
    if id ~= current_entry() then return end
    local next_shots = utils.parse_json(data) or {}
    -- The first capture should not shrink the video during playback.
    if revision and #shots == 0 and #next_shots > 0 and not sidebar_visible
        and mp.get_property_number("playlist-count", 0) == 1 and override == nil then
        defer_open = true
        mp.osd_message("已截图 · Ctrl+G 查看截图")
    end
    revision, requested = version, nil
    shots, thumbnails = next_shots, {}
    sync_time(mp.get_property_number("time-pos", 0))
    request_render()
end)

mp.register_script_message("javboss-thumbs", function(id, version, data)
    if version ~= requested or id ~= current_entry() then return end
    thumbnails = utils.parse_json(data) or {}
    request_render()
end)

mp.register_event("start-file", function()
    shots, thumbnails, revision, requested = {}, {}, nil, nil
    defer_open = false
    first, active, following, hovered_shot = 1, 0, true, nil
    remove_images(0)
    request_render()
end)

mp.observe_property("time-pos", "number", function(_, time)
    if time and #shots > 0 then sync_time(time) end
end)

mp.observe_property("fullscreen", "bool", function()
    override = nil
    request_render()
end)

mp.add_key_binding(nil, "toggle-screenshots", function()
    defer_open = false
    override = not (sidebar_visible and shots_tab)
    preferred_tab = "shots"
    following = true
    request_render()
end)

for _, property in ipairs({"playlist", "playlist-pos", "osd-dimensions", "display-hidpi-scale", "user-data/javboss/playlist-titles"}) do
    mp.observe_property(property, "native", request_render)
end

mp.add_hook("on_unload", 50, save_position_before_unload)
mp.register_event("file-loaded", request_render)
mp.register_event("shutdown", function()
    hide_sidebar()
    overlay:remove()
end)

request_render()
