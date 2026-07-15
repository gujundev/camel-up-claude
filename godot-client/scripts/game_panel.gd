extends VBoxContainer

@onready var track_view = $TrackView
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
var _game_over_shown: bool = false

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
	var new_events: Array = _safe_array(GameState.events)

	# 播放移动事件的视觉反馈（在赛道视图仍显示旧局面时，于源格闪烁被移动的骆驼）
	var has_move: bool = false
	for ev in new_events:
		if ev.get("类型", "") == "移动":
			has_move = true
			break
	if has_move:
		_set_actions_disabled(true)
		for ev in new_events:
			if ev.get("类型", "") == "移动":
				var data: Dictionary = ev.get("数据", {})
				var from: int = data.get("从", 0)
				var to: int = data.get("到", 0)
				var carried: Array = _safe_array(data.get("携带", []))
				if from > 0 and to > 0:
					track_view.animate_move(from, to, carried)
					await track_view.animation_finished

	_update_display(snap, new_events)

func _set_actions_disabled(disabled: bool) -> void:
	roll_btn.disabled = disabled
	leg_bet_btn.disabled = disabled
	winner_btn.disabled = disabled
	loser_btn.disabled = disabled
	place_tile_btn.disabled = disabled

func _update_display(snap: Dictionary, new_events: Array) -> void:
	# 阶段行
	var cur_idx: int = snap.get("当前玩家", 0)
	var players: Array = _safe_array(snap.get("玩家", []))
	var cur_name: String = ""
	if cur_idx < players.size():
		cur_name = players[cur_idx].get("名字", "?")
	phase_label.text = "阶段: %s | 第%d腿 | 当前: %s" % [
		snap.get("阶段", "?"), snap.get("腿", 0) + 1, cur_name]
	# 排名
	var ranking: Array = _safe_array(snap.get("排名", []))
	rank_label.text = "排名: " + " > ".join(ranking)
	# 玩家信息（当前回合高亮 >>，自己标记 [我]，附带牌数）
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
	# 金字塔
	pyramid_label.text = "金字塔剩余: %d" % snap.get("金字塔剩余", 0)
	# 腿部下注牌
	var leg_parts: Array = []
	var leg_bets: Array = _safe_array(snap.get("腿部下注牌", []))
	for lb in leg_bets:
		leg_parts.append("%s(剩%d,顶%d)" % [lb.get("颜色", "?"), lb.get("剩余", 0), lb.get("顶牌面值", 0)])
	leg_bets_label.text = "腿部牌: " + " ".join(leg_parts)
	# 赛道详情
	var track: Array = _safe_array(snap.get("赛道", []))
	var track_parts: Array = []
	for space in track:
		var camels: Array = _safe_array(space.get("骆驼", []))
		track_parts.append("第%d格[%s]" % [space.get("格号", 0), "/".join(camels)])
	var finish: Array = _safe_array(snap.get("终点", []))
	var track_text: String = "赛道: " + " | ".join(track_parts)
	if finish.size() > 0:
		track_text += " | 终点[" + "/".join(finish) + "]"
	_append_log("--- 局面 ---")
	_append_log(track_text)
	_append_log("排名: " + " > ".join(ranking))
	_append_log("")
	# 事件日志
	for ev in new_events:
		_append_log(ev.get("描述", str(ev)))
	# 赛道视觉
	track_view.refresh(snap)
	# 按钮状态
	var is_my_turn: bool = (cur_idx == GameState.seat_idx)
	var playing: bool = (snap.get("阶段", "") == "进行中")
	roll_btn.disabled = not (is_my_turn and playing)
	leg_bet_btn.disabled = not (is_my_turn and playing)
	winner_btn.disabled = not (is_my_turn and playing)
	loser_btn.disabled = not (is_my_turn and playing)
	place_tile_btn.disabled = not (is_my_turn and playing)

	# 游戏结束
	if snap.get("阶段", "") == "已结束":
		_set_actions_disabled(true)
		if not _game_over_shown:
			_game_over_shown = true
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

func _on_error(msg: String) -> void:
	_append_log("[错误] " + msg)

func _safe_array(val) -> Array:
	if val == null:
		return []
	return val

func _append_log(text: String) -> void:
	event_log.append_text(text + "\n")
