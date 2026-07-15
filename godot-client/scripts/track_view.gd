extends Control

signal animation_finished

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
var _animating: bool = false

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

func is_animating() -> bool:
	return _animating

# 移动反馈：在移动骆驼当前所在格位上闪烁一次（放大再恢复），用于提示"这些骆驼即将移动"。
# 调用时机在 refresh() 之前，此时视图仍显示旧快照，被移动的骆驼还停留在 from_space，
# 因此在源格闪烁；闪烁结束后由调用方触发 refresh() 把骆驼放到新位置。
# 采用 flash 而非跨容器 Tween，避免节点重新挂靠带来的复杂性和潜在崩溃。
func animate_move(from_space: int, to_space: int, camel_names: Array) -> void:
	_animating = true
	var from_idx: int
	if from_space > 16 or from_space < 1:
		from_idx = 16  # 终点（理论上骆驼不会从终点出发，兜底处理）
	else:
		from_idx = from_space - 1

	if from_idx < 0 or from_idx >= _spaces.size():
		_animating = false
		animation_finished.emit()
		return

	var from_container: VBoxContainer = _spaces[from_idx]
	var flashed: Array = []
	for child in from_container.get_children():
		if child.get_child_count() > 0:
			var lbl = child.get_child(0)
			if lbl is Label and lbl.text in camel_names:
				flashed.append(child)

	if flashed.is_empty():
		_animating = false
		animation_finished.emit()
		return

	for node in flashed:
		node.pivot_offset = node.size / 2.0
		var t := create_tween()
		t.tween_property(node, "scale", Vector2(1.3, 1.3), 0.15)
		t.tween_property(node, "scale", Vector2(1.0, 1.0), 0.15)

	# 所有闪烁 tween 时长一致（同一帧启动），统一等待即可
	await get_tree().create_timer(0.3).timeout
	_animating = false
	animation_finished.emit()

func _safe_array(val) -> Array:
	if val == null:
		return []
	return val
