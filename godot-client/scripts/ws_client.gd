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
