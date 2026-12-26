-- rexdiff writes this code under the line that sets BIN, the path of
-- rexdiff.

local PLACEMENTS = { split = true, zoomed = true, tab = true, overlay = true }
local DIRECTIONS = { right = "horizontal", down = "vertical" }
local TERM = "com.superlogical.terminal"

-- A failed Rex call returns nil and an error message.
local function must(res, err)
  if err ~= nil then error(err, 0) end
  return res
end

local function call(method, id)
  return must(rex.block.call(TERM, method, { block_id = id }))
end

-- Rex keeps the status after its program stops. Thus the block counts
-- only while the process that reported the status is in the foreground.
local function runs_rexdiff(id)
  for _, r in ipairs(call("program_status", id).records or {}) do
    if r.app == "rexdiff" and r.owner then
      local fg = call("process", id).foreground
      return fg ~= nil and fg.pid == r.owner.pid
    end
  end
  return false
end

-- A new pane has this label until rexdiff runs and gives it another one.
-- So a second press of the key finds a rexdiff that starts.
local STARTING = "starting rexdiff"

-- reviewers returns the rexdiffs that the key closes in block_id: those in
-- its window, and those alone in a window, as the placement tab opens them.
-- Beside an agent in another window, rexdiff stays.
local function reviewers(block_id)
  local blocks = must(rex.session.list_blocks{}).blocks or {}
  local here, count = nil, {}
  for _, b in ipairs(blocks) do
    local window = b.window_id or "" -- a detached block has none
    count[window] = (count[window] or 0) + 1
    if b.block_id == block_id then here = window end
  end
  local ids = {}
  for _, b in ipairs(blocks) do
    local window = b.window_id or ""
    if b.creator_name == TERM and (window == here or count[window] == 1)
      and (b.label == STARTING or runs_rexdiff(b.block_id)) then
      table.insert(ids, b.block_id)
    end
  end
  return ids
end

-- If rexdiff stops at once in a new pane, the pane closes and the user
-- does not see the error.
local function check(config)
  local r, err = rex.exec({ BIN, "--check", "--config", config })
  if r == nil then error(err, 0) end
  if not r.ok then error((r.stderr:gsub("%s+$", "")), 0) end
end

-- The rex package of rexdiff finds the cwd the same way. The shell flavor
-- gives rexdiff the login environment, such as EDITOR.
local function open_rexdiff(ctx, placement, direction, config)
  local p = call("process", ctx.block_id)
  local cwd = (p.foreground or {}).cwd or (p.child or {}).cwd
  local node = rex.layout.block{
    flavor = TERM .. ".shell",
    label = STARTING,
    options = {
      command = { BIN, "--agent", ctx.block_id, "--config", config },
      cwd = cwd,
    },
  }
  if placement == "tab" then
    return must(rex.session.new_window{ window_label = "rexdiff", layout = node })
  elseif placement == "overlay" then
    return must(rex.session.new_layer{
      bounds = { 0.04, 0.04, 0.92, 0.92 },
      layout = node,
      focus = true,
    })
  end
  local s = must(rex.session.new_split{
    anchor_id = ctx.block_id,
    direction = DIRECTIONS[direction],
    side = "after",
    ratio = 0.45,
    focus = true,
    layout = node,
  })
  if placement == "zoomed" then
    must(rex.session.zoom_block{ block_id = s.block_ids[1], zoom = true })
  end
  return s
end

return function(settings)
  if type(settings) ~= "table" then
    error("config: settings must be a table, as in: local settings = { }", 0)
  end
  local opts = {}
  for k, v in pairs(settings) do opts[k] = v end
  local key = opts.key
  if key == nil then key = "shift+cmd+r" end
  local default_placement = opts.placement or "split"
  local direction = opts.direction or "right"
  if not DIRECTIONS[direction] then
    error("config: unknown direction " .. tostring(direction) .. "; use right or down", 0)
  end
  opts.key, opts.placement, opts.direction = nil, nil, nil
  local config, encode_err = rex.json.encode(opts)

  rex.action{
    name = "rexdiff_toggle",
    title = "Toggle rexdiff",
    description = "Review the agent's changes beside it and send comments back",
    category = "rexdiff",
    keywords = "diff review git comments agent",
    args = { placement = "string?" },
    run = function(ctx, args)
      local placement = args.placement or default_placement
      if not PLACEMENTS[placement] then
        error("unknown placement " .. tostring(placement)
          .. "; use split, zoomed, tab, or overlay", 0)
      end
      local open = reviewers(ctx.block_id)
      if #open == 0 then
        if config == nil then error("config: " .. encode_err, 0) end
        check(config)
        return open_rexdiff(ctx, placement, direction, config)
      end
      for _, id in ipairs(open) do
        must(rex.call("block.close", { session_id = ctx.session_id, block_id = id }))
      end
      return { closed = open }
    end,
  }
  if key then rex.bind(key, "rexdiff_toggle") end
end
