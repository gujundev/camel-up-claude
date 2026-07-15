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
	GameState.my_name = nick
	WsClient.connect_to_server(url)
	# 等连接成功后发加入
	await WsClient.connected
	var join_msg: Dictionary = {"type": "加入房间", "昵称": nick}
	if GameState.token != "":
		join_msg["token"] = GameState.token
	WsClient.send_msg(join_msg)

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
