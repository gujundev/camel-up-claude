# 计划 C —— Godot 阶段一客户端 实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 用 Godot 4.x 实现阶段一客户端——纯按钮 + 文本界面，通过 WebSocket 与服务端通信，验证核心游戏功能端到端闭环。客户端不含任何规则逻辑，只发送意图 → 接收快照+事件 → 渲染文本。

**Architecture:** 单场景架构，三个 UI 面板（连接/大厅/游戏）通过显示隐藏切换。一个 WebSocket 自动重连管理器 (`ws_client.gd`) 负责连接与消息分发；一个全局状态 (`game_state.gd`) 持有最新快照；UI 脚本监听信号刷新显示。

**Tech Stack:** Godot 4.x，GDScript，内置 `WebSocketPeer`，导出 HTML5/Web。

## Global Constraints

- 项目目录：`godot-client/`（与 Go 服务端同仓库）。
- 所有 UI 文本、日志、按钮标签使用**中文**。
- **不含任何游戏规则逻辑**——客户端只做：发意图 JSON → 收快照/事件 → 渲染。
- 通信协议与服务端完全一致（JSON，`type` 字段分发）。
- 服务端地址默认 `ws://localhost:8080/ws`，可在连接界面修改。
- GDScript 使用静态类型标注（`: String`, `: Dictionary` 等）。
- 场景文件用 `.tscn`，脚本 `.gd`，一个脚本一个职责。
- 每个任务结束后 `git commit`。

---

### Task 1: 项目脚手架与 WebSocket 客户端

**Files:**
- Create: `godot-client/project.godot`
- Create: `godot-client/scripts/ws_client.gd`（Autoload 单例）
- Create: `godot-client/scripts/game_state.gd`（Autoload 单例）

**Interfaces:**
- Consumes: 服务端 WebSocket (`ws://host:port/ws`)
- Produces:
  - `WsClient` autoload：`connect_to_server(url)`, `send_msg(dict)`, `disconnect_from_server()`；信号 `connected`, `disconnected`, `message_received(dict)`
  - `GameState` autoload：`var snapshot: Dictionary`, `var events: Array`, `var token: String`, `var seat_idx: int`, `var player_list: Array`；信号 `state_updated`, `lobby_updated`, `error_received(msg)`

- [ ] **Step 1: 创建 Godot 项目**

创建 `godot-client/project.godot`：

```ini
; Engine configuration file.
; It's best edited using the editor UI and not directly,
; but it can also be edited via text.

config_version=5

[application]

config/name="Camel Up"
config/features=PackedStringArray("4.0")
run/main_scene="res://scenes/main.tscn"

[autoload]

WsClient="*res://scripts/ws_client.gd"
GameState="*res://scripts/game_state.gd"

[rendering]

renderer/rendering_method="gl_compatibility"
```

- [ ] **Step 2: 实现 WebSocket 客户端 `ws_client.gd`**

```gdscript
extends Node

signal connected
signal disconnected
signal message_received(msg: Dictionary)

var _peer: WebSocketPeer = WebSocketPeer.new()
var _connected: bool = false
var _url: String = ""

func connect_to_server(url: String) -> void:
	_url = url
	var err := _peer.connect_to_url(url)
	if err != OK:
		push_error("WebSocket 连接失败: " + str(err))

func send_msg(msg: Dictionary) -> void:
	if _connected:
		var json_str := JSON.stringify(msg)
		_peer.send_text(json_str)
		print("[发送] ", json_str)

func disconnect_from_server() -> void:
	_peer.close()
	_connected = false

func _process(_delta: float) -> void:
	_peer.poll()
	var state := _peer.get_ready_state()

	if state == WebSocketPeer.STATE_OPEN:
		if not _connected:
			_connected = true
			print("[WS] 已连接到 ", _url)
			connected.emit()
		while _peer.get_available_packet_count() > 0:
			var pkt := _peer.get_packet()
			var text := pkt.get_string_from_utf8()
			print("[收到] ", text)
			var json := JSON.new()
			var parse_err := json.parse(text)
			if parse_err == OK:
				var data: Dictionary = json.data
				message_received.emit(data)
			else:
				push_error("JSON 解析失败: " + text)
	elif state == WebSocketPeer.STATE_CLOSING:
		pass
	elif state == WebSocketPeer.STATE_CLOSED:
		if _connected:
			_connected = false
			var code := _peer.get_close_code()
			print("[WS] 连接关闭, code=", code)
			disconnected.emit()
```

- [ ] **Step 3: 实现游戏状态管理 `game_state.gd`**

```gdscript
extends Node

signal state_updated
signal lobby_updated
signal error_received(msg: String)

var snapshot: Dictionary = {}
var events: Array = []
var token: String = ""
var seat_idx: int = -1
var player_list: Array = []

func _ready() -> void:
	WsClient.message_received.connect(_on_message)

func _on_message(msg: Dictionary) -> void:
	var msg_type: String = msg.get("type", "")
	match msg_type:
		"快照":
			snapshot = msg.get("快照", {})
			events = msg.get("事件", [])
			print("[状态] 阶段=", snapshot.get("阶段", "?"),
				" 腿=", snapshot.get("腿", 0),
				" 当前玩家=", snapshot.get("当前玩家", -1),
				" 金字塔剩余=", snapshot.get("金字塔剩余", 0))
			state_updated.emit()
		"大厅":
			player_list = msg.get("玩家列表", [])
			print("[大厅] 玩家: ", player_list)
			lobby_updated.emit()
		"token":
			token = msg.get("错误", "")
			print("[Token] ", token)
		"错误":
			var err_msg: String = msg.get("错误", "未知错误")
			print("[错误] ", err_msg)
			error_received.emit(err_msg)
		_:
			print("[未知消息] ", msg)
```

- [ ] **Step 4: 提交**

```bash
git add godot-client/
git commit -m "feat(client): Godot 项目脚手架与 WebSocket/状态管理"
```

---

### Task 2: 连接与大厅界面

**Files:**
- Create: `godot-client/scenes/main.tscn`
- Create: `godot-client/scripts/main.gd`

**Interfaces:**
- Consumes: `WsClient` (connect, send_msg, signals), `GameState` (lobby_updated, player_list)
- Produces: 主场景，含三个面板（连接/大厅/游戏），初始显示连接面板

- [ ] **Step 1: 创建主场景与脚本**

场景结构（`main.tscn`）：
```
Main (Control) [anchors: full rect]
├── ConnectPanel (VBoxContainer) [visible=true]
│   ├── Title (Label) text="骆驼快跑 - 联机"
│   ├── ServerInput (LineEdit) text="ws://localhost:8080/ws" placeholder="服务器地址"
│   ├── NameInput (LineEdit) placeholder="输入昵称"
│   └── ConnectBtn (Button) text="连接并加入"
├── LobbyPanel (VBoxContainer) [visible=false]
│   ├── LobbyTitle (Label) text="等待中..."
│   ├── PlayerListLabel (Label) text="玩家列表:"
│   └── StartBtn (Button) text="开始游戏"
└── GamePanel (VBoxContainer) [visible=false]
    ├── (Task 3 构建)
```

`main.gd`：

```gdscript
extends Control

@onready var connect_panel: VBoxContainer = $ConnectPanel
@onready var lobby_panel: VBoxContainer = $LobbyPanel
@onready var game_panel: VBoxContainer = $GamePanel
@onready var server_input: LineEdit = $ConnectPanel/ServerInput
@onready var name_input: LineEdit = $ConnectPanel/NameInput
@onready var connect_btn: Button = $ConnectPanel/ConnectBtn
@onready var player_list_label: Label = $LobbyPanel/PlayerListLabel
@onready var start_btn: Button = $LobbyPanel/StartBtn
@onready var lobby_title: Label = $LobbyPanel/LobbyTitle

func _ready() -> void:
	connect_btn.pressed.connect(_on_connect)
	start_btn.pressed.connect(_on_start)
	WsClient.connected.connect(_on_ws_connected)
	WsClient.disconnected.connect(_on_ws_disconnected)
	GameState.lobby_updated.connect(_on_lobby_updated)
	GameState.state_updated.connect(_on_state_updated)

func _on_connect() -> void:
	var url: String = server_input.text.strip_edges()
	var nick: String = name_input.text.strip_edges()
	if nick.is_empty():
		name_input.placeholder_text = "请输入昵称！"
		return
	WsClient.connect_to_server(url)
	# 等连接成功后发加入
	await WsClient.connected
	WsClient.send_msg({"type": "加入房间", "昵称": nick})

func _on_ws_connected() -> void:
	pass

func _on_ws_disconnected() -> void:
	_show_panel("connect")
	lobby_title.text = "连接断开，请重连"

func _on_start() -> void:
	WsClient.send_msg({"type": "开始游戏"})

func _on_lobby_updated() -> void:
	_show_panel("lobby")
	var names: String = ""
	for i in range(GameState.player_list.size()):
		names += str(i + 1) + ". " + str(GameState.player_list[i]) + "\n"
	player_list_label.text = "玩家列表:\n" + names
	lobby_title.text = "等待中... (" + str(GameState.player_list.size()) + "/8人)"

func _on_state_updated() -> void:
	if GameState.snapshot.get("阶段", "") == "进行中" or GameState.snapshot.get("阶段", "") == "已结束":
		_show_panel("game")

func _show_panel(panel_name: String) -> void:
	connect_panel.visible = (panel_name == "connect")
	lobby_panel.visible = (panel_name == "lobby")
	game_panel.visible = (panel_name == "game")
```

- [ ] **Step 2: 用 Godot 编辑器构建 .tscn 文件（或手写）**

手写 `main.tscn`：

```
[gd_scene load_steps=2 format=3]

[ext_resource type="Script" path="res://scripts/main.gd" id="1"]

[node name="Main" type="Control"]
layout_mode = 3
anchors_preset = 15
anchor_right = 1.0
anchor_bottom = 1.0
script = ExtResource("1")

[node name="ConnectPanel" type="VBoxContainer" parent="."]
layout_mode = 1
anchors_preset = 8
anchor_left = 0.5
anchor_top = 0.5
anchor_right = 0.5
anchor_bottom = 0.5
offset_left = -150.0
offset_top = -100.0
offset_right = 150.0
offset_bottom = 100.0

[node name="Title" type="Label" parent="ConnectPanel"]
layout_mode = 2
text = "骆驼快跑 - 联机"
horizontal_alignment = 1

[node name="ServerInput" type="LineEdit" parent="ConnectPanel"]
layout_mode = 2
text = "ws://localhost:8080/ws"
placeholder_text = "服务器地址"

[node name="NameInput" type="LineEdit" parent="ConnectPanel"]
layout_mode = 2
placeholder_text = "输入昵称"

[node name="ConnectBtn" type="Button" parent="ConnectPanel"]
layout_mode = 2
text = "连接并加入"

[node name="LobbyPanel" type="VBoxContainer" parent="."]
visible = false
layout_mode = 1
anchors_preset = 8
anchor_left = 0.5
anchor_top = 0.5
anchor_right = 0.5
anchor_bottom = 0.5
offset_left = -150.0
offset_top = -100.0
offset_right = 150.0
offset_bottom = 100.0

[node name="LobbyTitle" type="Label" parent="LobbyPanel"]
layout_mode = 2
text = "等待中..."
horizontal_alignment = 1

[node name="PlayerListLabel" type="Label" parent="LobbyPanel"]
layout_mode = 2
text = "玩家列表:"

[node name="StartBtn" type="Button" parent="LobbyPanel"]
layout_mode = 2
text = "开始游戏"

[node name="GamePanel" type="VBoxContainer" parent="."]
visible = false
layout_mode = 1
anchors_preset = 15
anchor_right = 1.0
anchor_bottom = 1.0
offset_left = 10.0
offset_top = 10.0
offset_right = -10.0
offset_bottom = -10.0
```

- [ ] **Step 3: 提交**

```bash
git add godot-client/
git commit -m "feat(client): 连接与大厅界面"
```

---

### Task 3: 游戏界面——状态显示与动作按钮

**Files:**
- Modify: `godot-client/scenes/main.tscn`（GamePanel 内容）
- Create: `godot-client/scripts/game_panel.gd`

**Interfaces:**
- Consumes: `GameState` (snapshot, state_updated, error_received), `WsClient` (send_msg)
- Produces: 游戏面板，上半部分显示快照状态（排名/金币/金字塔），下半部分为动作按钮行+事件日志

GamePanel 布局：
```
GamePanel (VBoxContainer)
├── StatusSection (VBoxContainer)
│   ├── PhaseLabel    "阶段: 进行中 | 第X腿 | 当前: 玩家X"
│   ├── RankLabel     "排名: 红 > 绿 > 黄 > 蓝 > 紫"
│   ├── CoinsLabel    "金币: 甲=3 乙=1 ..."
│   ├── PyramidLabel  "金字塔剩余: 3"
│   └── LegBetsLabel  "腿部牌: 红(剩2,顶3) 绿(剩4,顶5) ..."
├── HSeparator
├── ActionSection (HBoxContainer)
│   ├── RollBtn       "掷骰子"
│   ├── ColorOption   (OptionButton: 红/黄/绿/蓝/紫)
│   ├── LegBetBtn    "腿部下注"
│   ├── WinnerBtn    "冠军下注"
│   ├── LoserBtn     "垫底下注"
│   ├── TilePosInput (SpinBox: 2-16)
│   ├── TileTypeOption (OptionButton: 加速/减速)
│   └── PlaceTileBtn "放置板块"
├── HSeparator
└── EventLog (RichTextLabel) [scroll_following=true]
```

- [ ] **Step 1: 写 `game_panel.gd`**

```gdscript
extends VBoxContainer

@onready var phase_label: Label = $StatusSection/PhaseLabel
@onready var rank_label: Label = $StatusSection/RankLabel
@onready var coins_label: Label = $StatusSection/CoinsLabel
@onready var pyramid_label: Label = $StatusSection/PyramidLabel
@onready var leg_bets_label: Label = $StatusSection/LegBetsLabel
@onready var roll_btn: Button = $ActionSection/RollBtn
@onready var color_option: OptionButton = $ActionSection/ColorOption
@onready var leg_bet_btn: Button = $ActionSection/LegBetBtn
@onready var winner_btn: Button = $ActionSection/WinnerBtn
@onready var loser_btn: Button = $ActionSection/LoserBtn
@onready var tile_pos_input: SpinBox = $ActionSection/TilePosInput
@onready var tile_type_option: OptionButton = $ActionSection/TileTypeOption
@onready var place_tile_btn: Button = $ActionSection/PlaceTileBtn
@onready var event_log: RichTextLabel = $EventLog

var _colors: Array = ["红", "黄", "绿", "蓝", "紫"]

func _ready() -> void:
	# 颜色选项
	for c in _colors:
		color_option.add_item(c)
	# 板块类型
	tile_type_option.add_item("加速")
	tile_type_option.add_item("减速")
	# 板块位置
	tile_pos_input.min_value = 2
	tile_pos_input.max_value = 16
	tile_pos_input.value = 2
	# 按钮信号
	roll_btn.pressed.connect(_on_roll)
	leg_bet_btn.pressed.connect(_on_leg_bet)
	winner_btn.pressed.connect(_on_winner_bet)
	loser_btn.pressed.connect(_on_loser_bet)
	place_tile_btn.pressed.connect(_on_place_tile)
	# 状态信号
	GameState.state_updated.connect(_refresh)
	GameState.error_received.connect(_on_error)

func _on_roll() -> void:
	WsClient.send_msg({"type": "掷骰子"})

func _on_leg_bet() -> void:
	var c: String = _colors[color_option.selected]
	WsClient.send_msg({"type": "腿部下注", "颜色": c})

func _on_winner_bet() -> void:
	var c: String = _colors[color_option.selected]
	WsClient.send_msg({"type": "冠军下注", "颜色": c})

func _on_loser_bet() -> void:
	var c: String = _colors[color_option.selected]
	WsClient.send_msg({"type": "垫底下注", "颜色": c})

func _on_place_tile() -> void:
	var pos: int = int(tile_pos_input.value)
	var tile_type: String = "加速" if tile_type_option.selected == 0 else "减速"
	WsClient.send_msg({"type": "放置板块", "颜色": "", "位置": pos, "板块类型": tile_type})

func _refresh() -> void:
	var snap: Dictionary = GameState.snapshot
	if snap.is_empty():
		return
	# 阶段行
	var cur_idx: int = snap.get("当前玩家", 0)
	var players: Array = snap.get("玩家", [])
	var cur_name: String = ""
	if cur_idx < players.size():
		cur_name = players[cur_idx].get("名字", "?")
	phase_label.text = "阶段: %s | 第%d腿 | 当前: %s" % [
		snap.get("阶段", "?"), snap.get("腿", 0) + 1, cur_name]
	# 排名
	var ranking: Array = snap.get("排名", [])
	rank_label.text = "排名: " + " > ".join(ranking)
	# 金币
	var coins_parts: Array = []
	for p in players:
		coins_parts.append("%s=%d" % [p.get("名字", "?"), p.get("金币", 0)])
	coins_label.text = "金币: " + " | ".join(coins_parts)
	# 金字塔
	pyramid_label.text = "金字塔剩余: %d" % snap.get("金字塔剩余", 0)
	# 腿部下注牌
	var leg_parts: Array = []
	var leg_bets: Array = snap.get("腿部下注牌", [])
	for lb in leg_bets:
		leg_parts.append("%s(剩%d,顶%d)" % [lb.get("颜色", "?"), lb.get("剩余", 0), lb.get("顶牌面值", 0)])
	leg_bets_label.text = "腿部牌: " + " ".join(leg_parts)
	# 事件日志
	var new_events: Array = GameState.events
	for ev in new_events:
		_append_log(ev.get("描述", str(ev)))
	# 按钮状态
	var is_my_turn: bool = (cur_idx == GameState.seat_idx)
	var playing: bool = (snap.get("阶段", "") == "进行中")
	roll_btn.disabled = not (is_my_turn and playing)
	leg_bet_btn.disabled = not (is_my_turn and playing)
	winner_btn.disabled = not (is_my_turn and playing)
	loser_btn.disabled = not (is_my_turn and playing)
	place_tile_btn.disabled = not (is_my_turn and playing)

func _on_error(msg: String) -> void:
	_append_log("[错误] " + msg)

func _append_log(text: String) -> void:
	event_log.append_text(text + "\n")
```

- [ ] **Step 2: 更新 `main.tscn` GamePanel 节点结构**

在 GamePanel 下添加子节点（手写追加到 .tscn），并设置脚本 `res://scripts/game_panel.gd`。

场景追加内容：
```
[ext_resource type="Script" path="res://scripts/game_panel.gd" id="2"]

[node name="GamePanel" ... ]
script = ExtResource("2")

[node name="StatusSection" type="VBoxContainer" parent="GamePanel"]
layout_mode = 2

[node name="PhaseLabel" type="Label" parent="GamePanel/StatusSection"]
layout_mode = 2
text = "阶段: -"

[node name="RankLabel" type="Label" parent="GamePanel/StatusSection"]
layout_mode = 2
text = "排名: -"

[node name="CoinsLabel" type="Label" parent="GamePanel/StatusSection"]
layout_mode = 2
text = "金币: -"

[node name="PyramidLabel" type="Label" parent="GamePanel/StatusSection"]
layout_mode = 2
text = "金字塔剩余: -"

[node name="LegBetsLabel" type="Label" parent="GamePanel/StatusSection"]
layout_mode = 2
text = "腿部牌: -"

[node name="HSeparator" type="HSeparator" parent="GamePanel"]
layout_mode = 2

[node name="ActionSection" type="HFlowContainer" parent="GamePanel"]
layout_mode = 2

[node name="RollBtn" type="Button" parent="GamePanel/ActionSection"]
layout_mode = 2
text = "掷骰子"

[node name="ColorOption" type="OptionButton" parent="GamePanel/ActionSection"]
layout_mode = 2

[node name="LegBetBtn" type="Button" parent="GamePanel/ActionSection"]
layout_mode = 2
text = "腿部下注"

[node name="WinnerBtn" type="Button" parent="GamePanel/ActionSection"]
layout_mode = 2
text = "冠军下注"

[node name="LoserBtn" type="Button" parent="GamePanel/ActionSection"]
layout_mode = 2
text = "垫底下注"

[node name="TilePosInput" type="SpinBox" parent="GamePanel/ActionSection"]
layout_mode = 2

[node name="TileTypeOption" type="OptionButton" parent="GamePanel/ActionSection"]
layout_mode = 2

[node name="PlaceTileBtn" type="Button" parent="GamePanel/ActionSection"]
layout_mode = 2
text = "放置板块"

[node name="HSeparator2" type="HSeparator" parent="GamePanel"]
layout_mode = 2

[node name="EventLog" type="RichTextLabel" parent="GamePanel"]
layout_mode = 2
size_flags_vertical = 3
scroll_following = true
text = ""
```

- [ ] **Step 3: 更新 `game_state.gd` 增加 seat_idx 赋值**

在 `_on_message` 的 `"大厅"` 分支中，利用 token 或名字匹配来推断 seat_idx：

```gdscript
# 在 "大厅" case 后追加 seat_idx 推断
# 简化方案：seat_idx 在收到 token 后由 Join 顺序决定（服务端返回的 seat idx 无法直接获取）
# 实际方案：seat_idx = 当前 player_list 中自己的位置
# 由于无法直接知道自己名字，用 Join 时的名字存起来
```

需要在 `game_state.gd` 加一个 `var my_name: String = ""`，在 `main.gd` Join 时设置。然后 lobby_updated 时匹配：

在 `game_state.gd` 追加：
```gdscript
var my_name: String = ""

# 在 "大厅" 分支末尾:
		"大厅":
			player_list = msg.get("玩家列表", [])
			for i in range(player_list.size()):
				if player_list[i] == my_name:
					seat_idx = i
					break
			lobby_updated.emit()
```

在 `main.gd` 的 `_on_connect` 函数中，Join 前设置：
```gdscript
	GameState.my_name = nick
```

- [ ] **Step 4: 提交**

```bash
git add godot-client/
git commit -m "feat(client): 游戏面板——状态显示、动作按钮与事件日志"
```

---

### Task 4: 端到端联调验证

**Files:**
- 无新文件（验证现有代码可运行）

**Interfaces:**
- Consumes: Go 服务端 + Godot 客户端
- Produces: 验证通过的端到端流程记录

- [ ] **Step 1: 启动服务端**

```bash
cd /Users/justin.gu/Workspace/claude/camel-up
go run ./cmd/server/ &
```

- [ ] **Step 2: 用 Godot 打开项目并运行**

```bash
open /Applications/Godot.app --args --path godot-client/
```

在 Godot 编辑器中按 F5 运行。

- [ ] **Step 3: 验证流程**

1. 输入昵称"甲"，点连接 → 看到大厅面板，玩家列表显示"甲"
2. 开第二个浏览器标签（或再运行一个 Godot 实例），加入"乙"
3. 甲点"开始游戏" → 两端切换到游戏面板，显示排名/金币/金字塔=5
4. 当前玩家点"掷骰子" → 金字塔-1，事件日志显示中文描述
5. 尝试"腿部下注" → 金字塔不变，轮转到下一玩家
6. 非当前玩家的按钮应禁用（灰色）

- [ ] **Step 4: 修复发现的问题（如有）**

- [ ] **Step 5: 提交修复（如有）**

```bash
git add -A
git commit -m "fix(client): 联调修复"
```

---

## Self-Review

**Spec coverage:**
- WebSocket 通信 → Task 1 WsClient ✅
- 全量快照+事件渲染 → Task 3 _refresh ✅
- 中文事件日志面板 → Task 3 EventLog ✅
- 按钮对应 C2S 意图（五选一 + 加入/开始）→ Task 2 + Task 3 ✅
- 文本列出快照关键字段（名次/金币/金字塔）→ Task 3 StatusSection ✅
- 先跑通闭环 → Task 4 验证 ✅
- 不含规则逻辑 → 全部逻辑都是发消息+渲染快照 ✅

**Placeholder scan:** Task 4 "修复发现的问题"是联调性质，不可避免留空；但前 3 任务代码完整。

**Type consistency:** C2S JSON key 与服务端 protocol 包一致（type/昵称/颜色/位置/板块类型）。S2C 解析用 Dictionary get。
