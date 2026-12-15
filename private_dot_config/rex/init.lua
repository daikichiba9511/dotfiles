-- Terminal migration: Ghostty takes precedence on shared source keys.
rex.bind("cmd+k", "com.superlogical.terminal.clear")
rex.bind("ctrl+b>w", "session.switch")

-- ~/.tmux.conf:57-73; repeat mode and prefix passthrough.
rex.mode("repeat", { exclusive = true })
rex.bind("ctrl+b>r", "client.mode.enter", { name = "repeat" })
rex.bind("repeat/enter", "client.mode.exit")
rex.bind("repeat/escape", "client.mode.exit")
rex.bind("ctrl+b>shift+\\", "pane.split", { direction = "right" })
rex.bind("ctrl+b>-", "pane.split", { direction = "down" })
rex.bind("ctrl+b>h", "pane.focus", { direction = "left" })
rex.bind("ctrl+b>j", "pane.focus", { direction = "down" })
rex.bind("ctrl+b>k", "pane.focus", { direction = "up" })
rex.bind("ctrl+b>l", "pane.focus", { direction = "right" })
rex.bind("ctrl+b>shift+h", "pane.resize", { amount = 5, direction = "left" })
rex.bind("repeat/shift+h", "pane.resize", { amount = 5, direction = "left" })
rex.bind("ctrl+b>shift+j", "pane.resize", { amount = 5, direction = "down" })
rex.bind("repeat/shift+j", "pane.resize", { amount = 5, direction = "down" })
rex.bind("ctrl+b>shift+k", "pane.resize", { amount = 5, direction = "up" })
rex.bind("repeat/shift+k", "pane.resize", { amount = 5, direction = "up" })
rex.bind("ctrl+b>shift+l", "pane.resize", { amount = 5, direction = "right" })
rex.bind("repeat/shift+l", "pane.resize", { amount = 5, direction = "right" })
rex.bind("ctrl+b>a", "pane.split", { direction = "right" })
rex.bind("ctrl+b>ctrl+b", "pane.send_key", { key = "ctrl+b" })

-- ~/.config/ghostty/config:65-80 (cmd+t already has the Rex default).
rex.bind("shift+cmd+\\", "pane.split", { direction = "right" })
rex.bind("[IntlYen]", "pane.send_key", { key = "shift+\\" })
rex.bind("shift+cmd+[IntlYen]", "pane.split", { direction = "right" })
rex.bind("shift+cmd+-", "pane.split", { direction = "down" })
rex.bind("shift+cmd+w", "pane.close")
rex.bind("shift+cmd+k", "client.tab.new")
rex.bind("shift+cmd+j", "client.tab.close")
rex.bind("shift+cmd+h", "client.tab.previous")
rex.bind("shift+cmd+l", "client.tab.next")
rex.bind("ctrl+shift+h", "pane.focus", { direction = "left" })
rex.bind("ctrl+shift+l", "pane.focus", { direction = "right" })
rex.bind("ctrl+shift+k", "pane.focus", { direction = "up" })
rex.bind("ctrl+shift+j", "pane.focus", { direction = "down" })

-- ~/.config/wezterm/keybinds.lua:40-41
rex.bind("ctrl+alt+h", "client.tab.move", { direction = "backward" })
rex.bind("ctrl+alt+l", "client.tab.move", { direction = "forward" })
-- ~/.config/wezterm/keybinds.lua:75,86,90-91,96,99-100
rex.bind("ctrl+[", "pane.send_key", { key = "esc" })
rex.bind("ctrl+shift+n", "client.window.fullscreen.toggle")
rex.bind("ctrl+=", "client.font.reset")
rex.bind("ctrl+shift+=", "client.font.increase")
rex.bind("alt+z", "client.config.reload")
rex.bind("alt+q", "pane.close")
rex.bind("alt+x", "pane.close")
-- ~/.config/wezterm/keybinds.lua:110-119
rex.bind("resize_pane/left", "pane.resize", { direction = "left", amount = 1 })
rex.bind("resize_pane/h", "pane.resize", { direction = "left", amount = 1 })
rex.bind("resize_pane/right", "pane.resize", { direction = "right", amount = 1 })
rex.bind("resize_pane/l", "pane.resize", { direction = "right", amount = 1 })
rex.bind("resize_pane/up", "pane.resize", { direction = "up", amount = 1 })
rex.bind("resize_pane/k", "pane.resize", { direction = "up", amount = 1 })
rex.bind("resize_pane/down", "pane.resize", { direction = "down", amount = 1 })
rex.bind("resize_pane/j", "pane.resize", { direction = "down", amount = 1 })
rex.bind("resize_pane/esc", "client.mode.exit")

-- iTerm2: identical Keyboard Maps in New Bookmarks[0] and [1].
rex.bind("ctrl+2", "pane.send_key", { key = "ctrl+space" })
rex.bind("ctrl+3", "pane.send_key", { key = "esc" })
rex.bind("ctrl+4", "pane.send_key", { key = "ctrl+\\" })
rex.bind("ctrl+5", "pane.send_key", { key = "ctrl+]" })
rex.bind("ctrl+6", "pane.send_key", { key = "ctrl+shift+6" })
rex.bind("ctrl+7", "pane.send_key", { key = "ctrl+shift+-" })
rex.bind("ctrl+8", "pane.send_key", { key = "backspace" })

-- ~/.config/wezterm/keybinds.lua:92; wins over iTerm2 by source priority.
rex.bind("ctrl+-", "client.font.decrease")

-- Floating window helpers: toggle (create / hide / restore) and kill by label.
local function decode_file_url(url)
  local path = url:match("^file://[^/]*(/.*)$")
  if not path then
    return url
  end
  return (path:gsub("%%(%x%x)", function(hex)
    return string.char(tonumber(hex, 16))
  end))
end

local function current_block_cwd(ctx)
  if not ctx.block_id then
    return nil
  end
  local res = rex.block.call("com.superlogical.terminal", "pwd", {})
  if res and res.pwd and res.pwd ~= "" then
    return decode_file_url(res.pwd)
  end
  return nil
end

local function find_floating_layer(label)
  local view, err = rex.session.view{}
  if err ~= nil then
    error(err, 0)
  end
  for _, win in ipairs(view.windows or {}) do
    if win.window_id == view.active_window_id then
      for _, layer in ipairs(win.layers or {}) do
        if layer.kind == "floating" then
          for _, b in ipairs(layer.blocks or {}) do
            if b.label == label then
              return layer
            end
          end
        end
      end
    end
  end
  return nil
end

rex.action{
  name  = "float_toggle",
  title = "Toggle Floating Window",
  args  = { label = "string", command = "array?", bounds = "array?" },
  run   = function(ctx, args)
    local layer = find_floating_layer(args.label)
    if layer then
      local state = (layer.state == "minimized") and "normal" or "minimized"
      local params = { layer_id = layer.layer_id, state = state }
      if state == "normal" then
        params.focus = true
      end
      local _, err = rex.session.set_layer_state(params)
      if err ~= nil then
        error(err, 0)
      end
      return
    end

    local opts = {}
    local cwd = current_block_cwd(ctx)
    if cwd then
      opts.cwd = cwd
    end
    if args.command then
      opts.command = args.command
      opts.interactive = true
    end

    local _, err = rex.session.new_layer{
      bounds = args.bounds or { 0.05, 0.05, 0.9, 0.9 },
      focus  = true,
      layout = {
        block = {
          flavor  = "com.superlogical.terminal.shell",
          label   = args.label,
          options = opts,
        },
      },
    }
    if err ~= nil then
      error(err, 0)
    end
  end,
}

rex.action{
  name  = "float_kill",
  title = "Kill Floating Window",
  args  = { label = "string" },
  run   = function(ctx, args)
    local layer = find_floating_layer(args.label)
    if not layer then
      return
    end
    local _, err = rex.session.close_layer{ layer_id = layer.layer_id }
    if err ~= nil then
      error(err, 0)
    end
  end,
}

rex.bind("ctrl+b>f", "float_toggle", { label = "float-shell" })
rex.bind("ctrl+b>shift+f", "float_kill", { label = "float-shell" })
rex.bind("ctrl+b>v", "float_toggle", { label = "float-nvim", command = { "nvim" } })
rex.bind("ctrl+b>shift+v", "float_kill", { label = "float-nvim" })

-- ~/.config/wezterm/keybinds.lua:93-95,121-; ctrl+alt+k (line 42) is omitted because Option does not reach Rex as alt.
rex.bind("ctrl+shift+x", "pane.copy_mode.enter")
rex.bind("alt+pageup", "client.scroll.page_up")
rex.bind("alt+pagedown", "client.scroll.page_down")

local copy_mode_moves = {
  h = "left", left = "left",
  j = "down", down = "down",
  k = "up", up = "up",
  l = "right", right = "right",
  w = "word_forward", b = "word_backward", e = "word_end",
  ["shift+w"] = "big_word_forward", ["shift+b"] = "big_word_backward", ["shift+e"] = "big_word_end",
  ["0"] = "line_start", ["shift+6"] = "line_first_non_blank", ["shift+4"] = "line_end",
  ["shift+h"] = "screen_top", ["shift+m"] = "screen_middle", ["shift+l"] = "screen_bottom",
  ["ctrl+u"] = "half_page_up", ["ctrl+d"] = "half_page_down",
  pageup = "page_up", pagedown = "page_down",
  ["ctrl+y"] = "scroll_up", ["ctrl+e"] = "scroll_down",
  g = "history_top", ["shift+g"] = "history_bottom",
  ["shift+["] = "paragraph_backward", ["shift+]"] = "paragraph_forward",
}
for key, to in pairs(copy_mode_moves) do
  rex.bind("copy_mode/" .. key, "pane.copy_mode.move", { to = to })
end
-- 0 is line_start, so counts start at 1 as in vim.
for digit = 1, 9 do
  rex.bind("copy_mode/" .. digit, "pane.copy_mode.count", { digit = digit })
end
rex.bind("copy_mode/v", "pane.copy_mode.select", { mode = "char" })
rex.bind("copy_mode/space", "pane.copy_mode.select", { mode = "char" })
rex.bind("copy_mode/shift+v", "pane.copy_mode.select", { mode = "line" })
rex.bind("copy_mode/ctrl+v", "pane.copy_mode.select", { mode = "block" })
rex.bind("copy_mode/o", "pane.copy_mode.swap_ends")
rex.bind("copy_mode/y", "pane.copy_mode.yank")
rex.bind("copy_mode/enter", "pane.copy_mode.yank")
rex.bind("copy_mode/shift+y", "pane.copy_mode.copy_to_line_end")
rex.bind("copy_mode//", "pane.copy_mode.search", { direction = "forward" })
rex.bind("copy_mode/shift+/", "pane.copy_mode.search", { direction = "backward" })
rex.bind("copy_mode/n", "pane.copy_mode.search_again", { direction = "same" })
rex.bind("copy_mode/shift+n", "pane.copy_mode.search_again", { direction = "opposite" })
rex.bind("copy_mode/f", "pane.copy_mode.find", { direction = "forward" })
rex.bind("copy_mode/shift+f", "pane.copy_mode.find", { direction = "backward" })
rex.bind("copy_mode/t", "pane.copy_mode.find", { direction = "forward", till = true })
rex.bind("copy_mode/shift+t", "pane.copy_mode.find", { direction = "backward", till = true })
rex.bind("copy_mode/;", "pane.copy_mode.find_again", { direction = "same" })
rex.bind("copy_mode/,", "pane.copy_mode.find_again", { direction = "opposite" })
rex.bind("copy_mode/escape", "pane.copy_mode.exit")
rex.bind("copy_mode/q", "pane.copy_mode.exit")
