extends CanvasLayer

signal selected(key: String)
signal action_requested(verb: String)
signal connection_picked(path: String)
signal go_demo
signal quality_changed(value: int)
signal avatar_changed(profile: Dictionary)
signal avatar_toggled

const INK := Color("#f3e8cd")
const MUTED := Color("#a5c1af")
const GOLD := Color("#e8bf83")
const DARK := Color("#213d35")
const DEEP := Color("#152f2b")

var root: Control
var village_title: Label
var connection: Label
var state_dot: Label
var scene_note: Label
var roster: VBoxContainer
var places: VBoxContainer
var detail: VBoxContainer
var inspector: PanelContainer
var title_label: Label
var category_label: Label
var activity_label: Label
var feedback: Label
var item_list: VBoxContainer
var selection_bar: HBoxContainer
var walk_button: Button
var room_button: Button
var pet_button: Button
var greet_button: Button
var play_button: Button
var avatar_panel: PanelContainer
var avatar_name: LineEdit
var body: OptionButton
var coat: ColorPickerButton
var accents: ColorPickerButton
var marking: CheckButton
var accessory: CheckButton
var preset: OptionButton
var selected_key := ""
var list_signature := ""
var file_dialog: FileDialog

func _ready() -> void:
	root = Control.new()
	root.mouse_filter = Control.MOUSE_FILTER_IGNORE
	root.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	add_child(root)
	var header := PanelContainer.new()
	header.add_theme_stylebox_override("panel", style(Color("#17342fec"), 18, true))
	anchor(header, 0, 0, 1, 0, 25, 20, -25, 115)
	var row := HBoxContainer.new()
	row.add_theme_constant_override("separation", 13)
	header.add_child(row)
	var emblem := TextureRect.new()
	emblem.texture = preload("res://scenes/icon.svg")
	emblem.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	emblem.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	emblem.custom_minimum_size = Vector2(49, 47)
	row.add_child(emblem)
	var brand := VBoxContainer.new()
	brand.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	row.add_child(brand)
	brand.add_child(label("DIGITAL FAMILIAR     /     WORLD VIEW", 13, GOLD))
	village_title = label("Thistlebrook", 31)
	brand.add_child(village_title)
	var status := VBoxContainer.new()
	status.custom_minimum_size.x = 246
	status.alignment = BoxContainer.ALIGNMENT_CENTER
	row.add_child(status)
	state_dot = label("●   SAMPLE VILLAGE", 13, GOLD)
	status.add_child(state_dot)
	connection = label("Illustrated sample household", 14, MUTED)
	connection.clip_text = true
	status.add_child(connection)
	var connect_button := button("Connect runtime")
	connect_button.pressed.connect(func(): file_dialog.popup_centered_ratio(0.65))
	row.add_child(connect_button)
	var demo_button := button("Sample")
	demo_button.pressed.connect(func(): go_demo.emit())
	row.add_child(demo_button)

	var sidebar := PanelContainer.new()
	sidebar.add_theme_stylebox_override("panel", style(Color("#17342fe9"), 18, true))
	anchor(sidebar, 0, 0, 0, 1, 25, 132, 288, -104)
	var left := VBoxContainer.new()
	left.add_theme_constant_override("separation", 9)
	sidebar.add_child(left)
	left.add_child(label("THE NEIGHBOURHOOD", 12, GOLD))
	left.add_child(label("Familiars", 24))
	var catalogue := ScrollContainer.new()
	catalogue.horizontal_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
	catalogue.size_flags_vertical = Control.SIZE_EXPAND_FILL
	left.add_child(catalogue)
	var content := VBoxContainer.new()
	content.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	content.add_theme_constant_override("separation", 8)
	catalogue.add_child(content)
	roster = VBoxContainer.new()
	roster.add_theme_constant_override("separation", 5)
	content.add_child(roster)
	var seam := HSeparator.new()
	var thin_line := StyleBoxLine.new()
	thin_line.color = Color("#567060")
	thin_line.thickness = 1
	seam.add_theme_stylebox_override("separator", thin_line)
	content.add_child(seam)
	content.add_child(label("PLACES", 12, GOLD))
	places = VBoxContainer.new()
	content.add_child(places)
	scene_note = label("", 13, MUTED)
	scene_note.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	left.add_child(scene_note)

	inspector = PanelContainer.new()
	inspector.add_theme_stylebox_override("panel", style(Color("#17342feb"), 18, true))
	anchor(inspector, 1, 1, 1, 1, -373, -411, -25, -104)
	detail = VBoxContainer.new()
	detail.add_theme_constant_override("separation", 7)
	inspector.add_child(detail)
	category_label = label("FIELD NOTES", 12, GOLD)
	detail.add_child(category_label)
	title_label = label("Look around", 27)
	title_label.clip_text = true
	detail.add_child(title_label)
	activity_label = label("", 16, MUTED)
	activity_label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	detail.add_child(activity_label)
	selection_bar = HBoxContainer.new()
	selection_bar.add_theme_constant_override("separation", 5)
	detail.add_child(selection_bar)
	pet_button = action("Pet", "pet")
	greet_button = action("Greet", "greet")
	play_button = action("Play", "play")
	room_button = action("Visit interior", "room")
	feedback = label("", 14)
	feedback.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	detail.add_child(feedback)
	var item_scroll := ScrollContainer.new()
	item_scroll.horizontal_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
	item_scroll.size_flags_vertical = Control.SIZE_EXPAND_FILL
	detail.add_child(item_scroll)
	item_list = VBoxContainer.new()
	item_list.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	item_scroll.add_child(item_list)
	show_entity({}, "", false, [], false, {})

	var footer := PanelContainer.new()
	footer.add_theme_stylebox_override("panel", style(Color("#17342fea"), 15, true))
	anchor(footer, 0, 1, 1, 1, 25, -85, -25, -24)
	var footer_row := HBoxContainer.new()
	footer_row.add_theme_constant_override("separation", 11)
	footer.add_child(footer_row)
	var help := label("Drag right  Orbit     ·     Drag middle  Pan     ·     Wheel  Zoom     ·     F  Focus", 14, INK)
	help.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	help.clip_text = true
	footer_row.add_child(help)
	walk_button = button("Spectator")
	walk_button.pressed.connect(func(): avatar_toggled.emit())
	footer_row.add_child(walk_button)
	var customize := button("Avatar studio")
	customize.pressed.connect(func(): avatar_panel.visible = not avatar_panel.visible)
	footer_row.add_child(customize)
	var quality := OptionButton.new()
	quality.add_theme_font_size_override("font_size", 14)
	quality.add_theme_stylebox_override("normal", style(DARK, 8, true))
	quality.add_item("High quality")
	quality.add_item("Balanced")
	quality.add_item("Low power")
	quality.item_selected.connect(func(value): quality_changed.emit(value))
	footer_row.add_child(quality)
	build_avatar_panel()

	file_dialog = FileDialog.new()
	file_dialog.title = "Select the local runtime’s control.json"
	file_dialog.access = FileDialog.ACCESS_FILESYSTEM
	file_dialog.file_mode = FileDialog.FILE_MODE_OPEN_FILE
	file_dialog.filters = PackedStringArray(["*.json ; Runtime connection file"])
	file_dialog.file_selected.connect(func(path): connection_picked.emit(path))
	add_child(file_dialog)

func label(content: String, size: int, color: Color = INK) -> Label:
	var entry := Label.new()
	entry.text = content
	entry.add_theme_font_size_override("font_size", size)
	entry.add_theme_color_override("font_color", color)
	return entry

func style(color: Color, radius: int, border: bool = false) -> StyleBoxFlat:
	var frame := StyleBoxFlat.new()
	frame.bg_color = color
	frame.set_corner_radius_all(radius)
	frame.content_margin_left = 13
	frame.content_margin_right = 13
	frame.content_margin_top = 9
	frame.content_margin_bottom = 9
	if border:
		frame.set_border_width_all(1)
		frame.border_color = Color("#628072a0")
		frame.shadow_color = Color("#142b2777")
		frame.shadow_size = 5
		frame.shadow_offset = Vector2(0, 3)
	return frame

func button(caption: String) -> Button:
	var btn := Button.new()
	btn.text = caption
	btn.custom_minimum_size.y = 37
	btn.add_theme_stylebox_override("normal", style(DARK, 8))
	btn.add_theme_stylebox_override("hover", style(Color("#3a5b4b"), 8, true))
	btn.add_theme_stylebox_override("pressed", style(Color("#4b6952"), 8, true))
	btn.add_theme_stylebox_override("disabled", style(DEEP, 8))
	btn.add_theme_color_override("font_color", INK)
	btn.add_theme_font_size_override("font_size", 14)
	return btn

func action(text: String, verb: String) -> Button:
	var entry := button(text)
	entry.pressed.connect(func(): action_requested.emit(verb))
	selection_bar.add_child(entry)
	return entry

func anchor(ui: Control, a: float, b: float, c: float, d: float, x: float, y: float, q: float, z: float) -> void:
	root.add_child(ui)
	ui.anchor_left = a
	ui.anchor_top = b
	ui.anchor_right = c
	ui.anchor_bottom = d
	ui.offset_left = x
	ui.offset_top = y
	ui.offset_right = q
	ui.offset_bottom = z

func clear(container: Node) -> void:
	for child in container.get_children():
		container.remove_child(child)
		child.queue_free()

func status(kind: String, message: String, has_snapshot: bool) -> void:
	var labels := {"demo":"SAMPLE VILLAGE", "live":"LIVE HOUSEHOLD", "connecting":"CONNECTING", "offline":"OFFLINE", "auth":"AUTHENTICATION", "incompatible":"API VERSION"}
	state_dot.text = "●   " + String(labels.get(kind, kind.to_upper()))
	state_dot.add_theme_color_override("font_color", Color("#b2cc91") if kind == "live" else GOLD)
	connection.text = message
	connection.tooltip_text = message
	scene_note.text = "Sample characters and objects." if kind == "demo" else ("Last received view · read only" if kind != "live" and has_snapshot else "Authoritative local runtime" if kind == "live" else "Start your local runtime to open a live household.")

func update_roster(entities: Dictionary, key: String) -> void:
	selected_key = key
	var residents: Array = []
	var buildings: Array = []
	for entity_key in entities:
		var record: Dictionary = entities[entity_key]
		var desc := {
			"key":entity_key, "name":record.name, "selected":entity_key == key,
			"kind":record.kind, "guest":record.get("guest", false), "progress":record.get("progress", -1)
		}
		if record.type == "familiar":
			residents.append(desc)
		elif record.type == "building":
			buildings.append(desc)
	var sort_names := func(a: Dictionary, b: Dictionary): return String(a.name).naturalnocasecmp_to(String(b.name)) < 0
	residents.sort_custom(sort_names)
	buildings.sort_custom(sort_names)
	var signature := JSON.stringify([residents, buildings])
	if signature == list_signature:
		return
	list_signature = signature
	clear(roster)
	clear(places)
	for record in residents:
		roster.add_child(entry(record, "Guest" if record.guest else String(record.kind).capitalize()))
	for record in buildings:
		var subtitle := "Building site" if record.progress < 100 else ("Communal" if String(record.kind).begins_with("community") else "Home")
		places.add_child(entry(record, subtitle))
	if residents.is_empty():
		roster.add_child(label("No familiars here yet.", 14, MUTED))
	if buildings.is_empty():
		places.add_child(label("No buildings here yet.", 14, MUTED))

func entry(record: Dictionary, subtitle: String) -> Button:
	var item := button(String(record.name) + "\n" + subtitle)
	item.alignment = HORIZONTAL_ALIGNMENT_LEFT
	item.clip_text = true
	item.tooltip_text = String(record.name)
	item.custom_minimum_size.y = 52
	var tint := Color("#415b45") if record.selected else Color("#27473b")
	item.add_theme_stylebox_override("normal", style(tint, 9, bool(record.selected)))
	item.pressed.connect(func(): selected.emit(String(record.key)))
	return item

func show_entity(entity: Dictionary, line: String, live: bool, caps: Array, sample: bool, room: Dictionary) -> void:
	var kind := String(entity.get("type", ""))
	category_label.text = {"familiar":"FAMILIAR", "building":"BUILDING", "object":"WORLD OBJECT"}.get(kind, "FIELD NOTES")
	title_label.text = String(entity.get("name", "Look around"))
	title_label.tooltip_text = title_label.text
	activity_label.text = line if not line.is_empty() else "Choose a familiar or a building from the map."
	var can_touch: bool = kind == "familiar" and not entity.get("guest", false) and (sample or live)
	pet_button.visible = can_touch and (sample or "resident.pet" in caps)
	greet_button.visible = can_touch and (sample or "resident.greet" in caps)
	play_button.visible = can_touch and (sample or "resident.play" in caps)
	room_button.visible = kind == "building" and (not room.is_empty() or (int(entity.get("progress", 0)) >= 100 and (sample or live and "building.inspect" in caps)))
	room_button.text = "Back to village" if not room.is_empty() else "Visit interior"
	inspector.offset_top = -416 if not room.is_empty() else -294
	var items = room.get("items", [])
	clear(item_list)
	if not room.is_empty():
		item_list.add_child(label("STORAGE  %s / %s    ·    CONDITION  %s%%" % [room.get("used", 0), room.get("capacity", 0), room.get("condition", 0)], 12, GOLD))
		for item in items:
			var heading := label(String(item.get("Name", item.get("Kind", "Object"))) + "   ·   " + String(item.get("State", "")).capitalize(), 14)
			heading.clip_text = true
			heading.tooltip_text = heading.text + (" · " + String(item.get("Owner")) if item.has("Owner") else "")
			item_list.add_child(heading)

func set_feedback(text: String) -> void:
	feedback.text = text

func build_avatar_panel() -> void:
	avatar_panel = PanelContainer.new()
	avatar_panel.add_theme_stylebox_override("panel", style(Color("#19352ff6"), 18, true))
	anchor(avatar_panel, 1, 0, 1, 0, -367, 132, -25, 0)
	avatar_panel.hide()
	var stack := VBoxContainer.new()
	stack.add_theme_constant_override("separation", 8)
	avatar_panel.add_child(stack)
	stack.add_child(label("AVATAR STUDIO", 12, GOLD))
	stack.add_child(label("A visitor of your own", 24))
	stack.add_child(label("Your avatar is visible only in this viewer.", 13, MUTED))
	preset = OptionButton.new()
	for name in ["Choose a preset", "Juniper", "Copper", "Nightfall"]:
		preset.add_item(name)
	preset.item_selected.connect(apply_preset)
	stack.add_child(preset)
	avatar_name = LineEdit.new()
	avatar_name.placeholder_text = "Avatar name"
	avatar_name.max_length = 24
	avatar_name.text = "Juniper"
	stack.add_child(avatar_name)
	body = OptionButton.new()
	for name in ["Wolf", "Fox", "Cat"]:
		body.add_item(name)
	stack.add_child(body)
	var pigments := HBoxContainer.new()
	pigments.add_child(label("Coat", 14))
	coat = ColorPickerButton.new()
	coat.color = Color("#909c84")
	coat.edit_alpha = false
	coat.custom_minimum_size = Vector2(70, 31)
	pigments.add_child(coat)
	pigments.add_child(label("Chest", 14))
	accents = ColorPickerButton.new()
	accents.color = Color("#d6c6a7")
	accents.edit_alpha = false
	accents.custom_minimum_size = Vector2(70, 31)
	pigments.add_child(accents)
	stack.add_child(pigments)
	marking = CheckButton.new()
	marking.text = "Contrast markings"
	marking.button_pressed = true
	stack.add_child(marking)
	accessory = CheckButton.new()
	accessory.text = "Brass name tag"
	accessory.button_pressed = true
	stack.add_child(accessory)
	var apply := button("Apply avatar")
	apply.pressed.connect(apply_avatar)
	stack.add_child(apply)
	var close := button("Close")
	close.pressed.connect(func(): avatar_panel.hide())
	stack.add_child(close)

func apply_preset(index: int) -> void:
	match index:
		1:
			avatar_name.text = "Juniper"
			body.select(0)
			coat.color = Color("#909c84")
			accents.color = Color("#d6c6a7")
		2:
			avatar_name.text = "Copper"
			body.select(1)
			coat.color = Color("#b87048")
			accents.color = Color("#edd0a3")
		3:
			avatar_name.text = "Nightfall"
			body.select(2)
			coat.color = Color("#676182")
			accents.color = Color("#c1a8ad")

func apply_avatar() -> void:
	var coat_color := coat.color
	var contrast := coat_color.darkened(0.26) if marking.button_pressed else coat_color
	var profile := {"type":"familiar", "name":avatar_name.text.strip_edges(), "kind":["wolf","fox","cat"][body.selected],
		"palette":["#" + coat_color.to_html(false), "#" + accents.color.to_html(false), "#" + contrast.to_html(false),
			"#bc8d82","#494451","#ddbd7c","#" + contrast.to_html(false)]}
	if accessory.button_pressed:
		profile["collar"] = {"Style":"classic","Primary":"#44786f","Buckle":"#e7cb8e","Tag":"diamond"}
	avatar_changed.emit(profile)
