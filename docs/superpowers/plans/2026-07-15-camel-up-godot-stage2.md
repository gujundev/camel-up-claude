# 计划 D —— Godot 阶段二视觉体验 实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在阶段一文本客户端基础上，添加 2D 赛道视觉、骆驼堆叠渲染、移动 Tween 动画、沙漠板块可视化、下注牌面板，形成完整可玩的视觉体验。协议不变，只加渲染层。

**Architecture:** 新增 `TrackView` 场景(赛道可视化组件)，嵌入 GamePanel 顶部。骆驼用带颜色的小方块表示，叠层垂直堆叠。事件队列驱动逐步 Tween 动画(移动、闪烁)。`GamePanel` 改为上下分栏：上=赛道视觉+信息栏，下=动作区+日志(保留文本功能)。

**Tech Stack:** Godot 4.x，GDScript，`Tween`，`ColorRect`/`Panel` 节点(无外部素材，纯代码绘制)。

## Global Constraints

- 协议**完全不变**——只消费已有快照与事件。
- 赛道 16 格 + 终点区。从左到右水平排列。
- 5 色骆驼：红 `#E53935`、黄 `#FDD835`、绿 `#43A047`、蓝 `#1E88E5`、紫 `#8E24AA`。
- 同格骆驼垂直堆叠，底在下顶在上（与逻辑一致）。
- 沙漠板块用三角形标记(加速▲绿色/减速▼红色)。
- 动画时长：单步移动 0.3s，叠层整体移动同步。
- 阶段一文本信息保留（日志、按钮），视觉层是**增量**。
- 每个任务结束后 `git commit`。

---

### Task 1: 赛道与骆驼渲染组件

**Files:**
- Create: `godot-client/scenes/track_view.tscn`
- Create: `godot-client/scripts/track_view.gd`

**Interfaces:**
- Consumes: `GameState.snapshot`（赛道/终点/板块字段）
- Produces:
  - `TrackView` 场景：可嵌入的 Control 节点
  - `func refresh(snap: Dictionary) -> void` —— 根据快照重绘全部骆驼位置
  - 内部管理 16+1 个格位容器节点和 5 个骆驼 ColorRect

设计：
- 水平 HBoxContainer，内含 17 个 VBoxContainer（格1-16 + 终点）
- 每格宽 50px，高 200px，底部对齐
- 格号标签在底部
- 骆驼 = 30x20 ColorRect，放在对应格的 VBox 中（从底往上加）
- 沙漠板块 = 小三角 Label（▲/▼）在格底部

- [ ] **Step 1: 创建 `track_view.gd`**

```gdscript
extends Control

const COLORS: Dictionary = {
	"红": Color("#E53935"),
	"黄": Color("#FDD835"),
	"绿": Color("#43A047"),
	"蓝": Color("#1E88E5"),
	"紫": Color("#8E24AA"),
}
const SPACE_WIDTH: int = 50
const CAMEL_HEIGHT: int = 20
const CAMEL_WIDTH: int = 30
const TRACK_HEIGHT: int = 180

var _spaces: Array = []  # Array of VBoxContainer (index 0=格1, ..., 16=终点)
var _labels: Array = []  # Array of Label (格号)
var _tile_labels: Array = []  # 板块标记

func _ready() -> void:
	custom_minimum_size = Vector2((16 + 1) * SPACE_WIDTH + 20, TRACK_HEIGHT + 30)
	_build_track()

func _build_track() -> void:
	# 清理
	for child in get_children():
		child.queue_free()
	_spaces.clear()
	_labels.clear()
	_tile_labels.clear()
	
	var container := HBoxContainer.new()
	container.alignment = BoxContainer.ALIGNMENT_CENTER
	container.add_theme_constant_override("separation", 2)
	add_child(container)
	container.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	
	for i in range(17):  # 0-15 = 格1-16, 16 = 终点
		var space_panel := PanelContainer.new()
		space_panel.custom_minimum_size = Vector2(SPACE_WIDTH, TRACK_HEIGHT + 30)
		container.add_child(space_panel)
		
		var vbox := VBoxContainer.new()
		vbox.alignment = BoxContainer.ALIGNMENT_END  # 底部对齐
		vbox.add_theme_constant_override("separation", 1)
		space_panel.add_child(vbox)
		
		# 板块标记占位
		var tile_label := Label.new()
		tile_label.text = ""
		tile_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		tile_label.add_theme_font_size_override("font_size", 12)
		vbox.add_child(tile_label)
		_tile_labels.append(tile_label)
		
		# 骆驼容器（从上往下放，但视觉上我们反序添加使底部骆驼在下）
		var camel_container := VBoxContainer.new()
		camel_container.alignment = BoxContainer.ALIGNMENT_END
		camel_container.add_theme_constant_override("separation", 1)
		camel_container.size_flags_vertical = Control.SIZE_EXPAND_FILL
		vbox.add_child(camel_container)
		_spaces.append(camel_container)
		
		# 格号标签
		var label := Label.new()
		if i < 16:
			label.text = str(i + 1)
		else:
			label.text = "终"
		label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		label.add_theme_font_size_override("font_size", 10)
		vbox.add_child(label)
		_labels.append(label)

func refresh(snap: Dictionary) -> void:
	# 清空所有骆驼
	for space_container in _spaces:
		for child in space_container.get_children():
			child.queue_free()
	# 清空板块
	for tl in _tile_labels:
		tl.text = ""
	
	# 放置骆驼
	var track: Array = _safe_array(snap.get("赛道", []))
	for space_data in track:
		var space_num: int = space_data.get("格号", 0)
		if space_num < 1 or space_num > 16:
			continue
		var idx: int = space_num - 1
		var camels: Array = _safe_array(space_data.get("骆驼", []))
		# 底→顶顺序添加（VBox alignment=END 让它们堆在底部）
		for camel_name in camels:
			_add_camel(_spaces[idx], camel_name)
	
	# 终点骆驼
	var finish: Array = _safe_array(snap.get("终点", []))
	for camel_name in finish:
		_add_camel(_spaces[16], camel_name)
	
	# 板块
	var tiles: Array = _safe_array(snap.get("板块", []))
	for tile in tiles:
		var pos: int = tile.get("位置", 0)
		if pos >= 1 and pos <= 16:
			var kind: String = tile.get("类型", "")
			if kind == "加速":
				_tile_labels[pos - 1].text = "▲"
				_tile_labels[pos - 1].add_theme_color_override("font_color", Color.GREEN)
			else:
				_tile_labels[pos - 1].text = "▼"
				_tile_labels[pos - 1].add_theme_color_override("font_color", Color.RED)

func _add_camel(container: VBoxContainer, color_name: String) -> void:
	var rect := ColorRect.new()
	rect.custom_minimum_size = Vector2(CAMEL_WIDTH, CAMEL_HEIGHT)
	rect.color = COLORS.get(color_name, Color.GRAY)
	# 描边效果：加一个小 Label 显示颜色名
	var lbl := Label.new()
	lbl.text = color_name
	lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	lbl.add_theme_font_size_override("font_size", 10)
	lbl.add_theme_color_override("font_color", Color.WHITE if color_name != "黄" else Color.BLACK)
	rect.add_child(lbl)
	lbl.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	container.add_child(rect)

func _safe_array(val) -> Array:
	if val == null:
		return []
	return val
```

- [ ] **Step 2: 创建 `track_view.tscn`**

```
[gd_scene load_steps=2 format=3]

[ext_resource type="Script" path="res://scripts/track_view.gd" id="1"]

[node name="TrackView" type="Control"]
custom_minimum_size = Vector2(900, 210)
layout_mode = 2
size_flags_vertical = 0
script = ExtResource("1")
```

- [ ] **Step 3: 提交**

```bash
git add godot-client/scenes/track_view.tscn godot-client/scripts/track_view.gd
git commit -m "feat(client): 赛道可视化组件——骆驼堆叠与板块标记"
```

---

### Task 2: 集成赛道视图到游戏面板

**Files:**
- Modify: `godot-client/scenes/main.tscn`（GamePanel 顶部嵌入 TrackView 实例）
- Modify: `godot-client/scripts/game_panel.gd`（refresh 时调用 track_view.refresh）

**Interfaces:**
- Consumes: `TrackView.refresh(snap)`
- Produces: GamePanel 布局变为：TrackView → 状态标签 → 分隔线 → 动作按钮 → 日志

- [ ] **Step 1: 修改 `main.tscn` 在 GamePanel 最顶部加 TrackView 实例**

在 `[node name="GamePanel" ...]` 的子节点列表最前面（StatusSection 之前）插入：

```
[ext_resource type="PackedScene" path="res://scenes/track_view.tscn" id="3"]

[node name="TrackView" parent="GamePanel" instance=ExtResource("3")]
layout_mode = 2
```

- [ ] **Step 2: 修改 `game_panel.gd`**

顶部加：
```gdscript
@onready var track_view = $TrackView
```

在 `_refresh()` 末尾（按钮状态之前）加：
```gdscript
	# 赛道视觉
	track_view.refresh(snap)
```

- [ ] **Step 3: 提交**

```bash
git add godot-client/
git commit -m "feat(client): 集成赛道视图到游戏面板"
```

---

### Task 3: 骆驼移动 Tween 动画

**Files:**
- Modify: `godot-client/scripts/track_view.gd`（增加动画方法）
- Modify: `godot-client/scripts/game_panel.gd`（事件驱动动画）

**Interfaces:**
- Consumes: `GameState.events`（`类型=移动` 事件的 `数据` 字段：`从`、`到`、`携带`）
- Produces:
  - `func animate_events(events: Array) -> void` —— 逐条消费事件，对移动事件播放 Tween
  - 非移动事件直接 refresh

动画策略：
- 收到新快照时，先播放事件动画，再 refresh 到最终态
- 移动动画：找到移动骆驼的 ColorRect，Tween 其 global_position 到目标格
- 动画期间禁用按钮，动画完成后恢复

- [ ] **Step 1: 在 `track_view.gd` 增加动画支持**

```gdscript
signal animation_finished

var _animating: bool = false

func animate_move(from_space: int, to_space: int, camel_names: Array) -> void:
	_animating = true
	# 找到源格中要移动的骆驼节点
	var from_idx: int = from_space - 1 if from_space >= 1 else 16
	var to_idx: int
	if to_space > 16 or to_space < 1:
		to_idx = 16  # 终点
	else:
		to_idx = to_space - 1
	
	var from_container: VBoxContainer = _spaces[from_idx]
	var to_container: VBoxContainer = _spaces[to_idx]
	var target_pos: Vector2 = to_container.global_position + Vector2(10, to_container.size.y - CAMEL_HEIGHT * (to_container.get_child_count() + 1))
	
	# 收集要移动的骆驼节点(从底开始匹配颜色名)
	var moving_nodes: Array = []
	for child in from_container.get_children():
		var lbl = child.get_child(0) if child.get_child_count() > 0 else null
		if lbl and lbl.text in camel_names:
			moving_nodes.append(child)
	
	if moving_nodes.is_empty():
		_animating = false
		animation_finished.emit()
		return
	
	# Tween 所有移动节点
	var tween := create_tween()
	tween.set_parallel(true)
	for i in range(moving_nodes.size()):
		var node: ColorRect = moving_nodes[i]
		var start_global := node.global_position
		# 将节点从源容器移出，放到顶层做动画
		from_container.remove_child(node)
		add_child(node)
		node.global_position = start_global
		var end_pos := target_pos + Vector2(0, -CAMEL_HEIGHT * i)
		tween.tween_property(node, "global_position", end_pos, 0.3)
	
	await tween.finished
	
	# 动画完毕，清理临时节点（refresh 会重建）
	for node in moving_nodes:
		if node.get_parent() == self:
			node.queue_free()
	
	_animating = false
	animation_finished.emit()

func is_animating() -> bool:
	return _animating
```

- [ ] **Step 2: 修改 `game_panel.gd` 事件驱动动画**

在 `_refresh()` 开头插入动画逻辑:

```gdscript
func _refresh() -> void:
	var snap: Dictionary = GameState.snapshot
	if snap.is_empty():
		return
	
	# 播放移动动画（如有）
	var new_events: Array = _safe_array(GameState.events)
	var has_move: bool = false
	for ev in new_events:
		if ev.get("类型", "") == "移动":
			has_move = true
			var data: Dictionary = ev.get("数据", {})
			var from: int = data.get("从", 0)
			var to: int = data.get("到", 0)
			var carried: Array = _safe_array(data.get("携带", []))
			if from > 0 and to > 0:
				track_view.animate_move(from, to, carried)
				await track_view.animation_finished
	
	# 更新到最终状态
	_update_display(snap, new_events)
```

把原来 `_refresh` 的主体重命名为 `_update_display(snap, events)`。

- [ ] **Step 3: 提交**

```bash
git add godot-client/
git commit -m "feat(client): 骆驼移动 Tween 动画（事件驱动）"
```

---

### Task 4: 玩家信息面板优化

**Files:**
- Modify: `godot-client/scripts/game_panel.gd`

**Interfaces:**
- Consumes: `snapshot.玩家` 数组
- Produces: 更清晰的玩家信息展示：当前回合玩家高亮，显示每人持有的下注牌数

改进：
- 金币行改为多行玩家卡片格式（每人一行:名字 | 金币 | 腿部牌数 | 冠军/垫底牌剩余）
- 当前玩家行用 `>>` 前缀标记
- 自己的行用 `[我]` 标记

- [ ] **Step 1: 改写 `_update_display` 中玩家信息部分**

```gdscript
	# 玩家信息
	var player_lines: Array = []
	for i in range(players.size()):
		var p: Dictionary = players[i]
		var prefix: String = ""
		if i == cur_idx:
			prefix += ">> "
		if i == GameState.seat_idx:
			prefix += "[我] "
		var winner_cards: Array = _safe_array(p.get("冠军牌剩余", []))
		var loser_cards: Array = _safe_array(p.get("垫底牌剩余", []))
		var line: String = "%s%s: %d币 | 腿牌%d | 冠军牌%d | 垫底牌%d" % [
			prefix, p.get("名字", "?"), p.get("金币", 0),
			p.get("腿部牌数", 0), winner_cards.size(), loser_cards.size()]
		player_lines.append(line)
	coins_label.text = "\n".join(player_lines)
```

- [ ] **Step 2: 提交**

```bash
git add godot-client/scripts/game_panel.gd
git commit -m "feat(client): 玩家信息面板优化——高亮当前/自己、显示牌数"
```

---

### Task 5: 游戏结束画面

**Files:**
- Modify: `godot-client/scripts/game_panel.gd`

**Interfaces:**
- Consumes: `snapshot.阶段 == "已结束"`, `snapshot.玩家`
- Produces: 游戏结束时弹出结算信息，禁用所有按钮，显示各玩家最终金币排名

- [ ] **Step 1: 在 `_update_display` 末尾增加结束判定**

```gdscript
	# 游戏结束
	if snap.get("阶段", "") == "已结束":
		roll_btn.disabled = true
		leg_bet_btn.disabled = true
		winner_btn.disabled = true
		loser_btn.disabled = true
		place_tile_btn.disabled = true
		# 按金币排序显示最终排名
		var sorted_players: Array = players.duplicate()
		sorted_players.sort_custom(func(a, b): return a.get("金币", 0) > b.get("金币", 0))
		_append_log("")
		_append_log("========== 游戏结束 ==========")
		for i in range(sorted_players.size()):
			var p: Dictionary = sorted_players[i]
			_append_log("第%d名: %s — %d 金币" % [i + 1, p.get("名字", "?"), p.get("金币", 0)])
		_append_log("==============================")
		phase_label.text = "游戏结束！"
```

- [ ] **Step 2: 提交**

```bash
git add godot-client/scripts/game_panel.gd
git commit -m "feat(client): 游戏结束画面与金币排名"
```

---

## Self-Review

**Spec coverage (对照 spec 第 6 节阶段二):**
- 赛道格子 → Task 1 TrackView 16格+终点 ✅
- 骆驼精灵 → Task 1 ColorRect + 颜色名标签 ✅
- 消费事件序列播放逐步动画 → Task 3 animate_move ✅
- 下注牌 UI → Task 4 玩家面板显示牌数(牌面 UI 是阶段三,此处展示数量) ✅
- 协议不变 → 全程只消费 snapshot + events ✅

**Placeholder scan:** 无。每步含完整代码。

**注意事项:**
- Task 3 动画是简化版(直接 Tween global_position)——真实体验可能需要更精细的路径动画,但作为阶段二够用。
- 赛道布局固定 50px/格——窗口过窄时可能超出,后续可加 ScrollContainer。
