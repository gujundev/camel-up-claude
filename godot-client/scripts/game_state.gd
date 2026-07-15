extends Node

signal state_updated
signal lobby_updated
signal error_received(msg: String)

var snapshot: Dictionary = {}
var events: Array = []
var token: String = ""
var seat_idx: int = -1
var player_list: Array = []
var my_name: String = ""

func _ready() -> void:
	WsClient.message_received.connect(_on_message)

func _on_message(msg: Dictionary) -> void:
	var msg_type: String = msg.get("type", "")
	match msg_type:
		"快照":
			var snap_val = msg.get("快照", {})
			snapshot = snap_val if snap_val != null else {}
			var ev_val = msg.get("事件", [])
			events = ev_val if ev_val != null else []
			print("[状态] 阶段=", snapshot.get("阶段", "?"),
				" 腿=", snapshot.get("腿", 0),
				" 当前玩家=", snapshot.get("当前玩家", -1),
				" 金字塔剩余=", snapshot.get("金字塔剩余", 0))
			state_updated.emit()
		"大厅":
			var pl_val = msg.get("玩家列表", [])
			player_list = pl_val if pl_val != null else []
			print("[大厅] 玩家: ", player_list)
			for i in range(player_list.size()):
				if player_list[i] == my_name:
					seat_idx = i
					break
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
