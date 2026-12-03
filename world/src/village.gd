extends Node3D
## Presentation of the Go runtime. Demo motion never leaves this process.

const Art = preload("res://src/art.gd")
const Companion = preload("res://src/companion.gd")
const RuntimeLink = preload("res://src/runtime_link.gd")
const Fixture = preload("res://src/fixture.gd")
const HUD = preload("res://src/hud.gd")

var village: Node3D
var interior: Node3D
var architecture: Node3D
var room_furniture: Node3D
var room_companions: Node3D
var sun: DirectionalLight3D
var fill: DirectionalLight3D
var camera: Camera3D
var scene_environment: Environment
var hud: CanvasLayer
var link: Node
var entities: Dictionary = {}
var actors: Dictionary = {}
var room_actors: Dictionary = {}
var nameplates: Dictionary = {}
var selected := ""
var room_key := ""
var room: Dictionary = {}
var room_poll := 0.0
var result_line := ""
var sample := true
var live := false
var paused := false
var motion_clock := 0.0
var demo_reaction_until := 0.0
var yaw := deg_to_rad(20)
var tilt := deg_to_rad(50)
var zoom := 22.0
var pivot := Vector3.ZERO
var camera_target := Vector3.ZERO
var village_pose := Vector3.ZERO
var village_pivot := Vector3.ZERO
var quality := 0
var avatar: Node3D
var avatar_profile: Dictionary = {}
var walking := false
var dragging := false
var panning := false
var avatar_pos := Vector3(2.2, 0.05, 2.5)
var highlight: MeshInstance3D
var hud_signature := ""
var auto_launch := true

func _ready() -> void:
	village = Art.point(self)
	interior = Art.point(self)
	interior.hide()
	Art.island(village)
	setup_lighting()
	camera = Camera3D.new()
	camera.projection = Camera3D.PROJECTION_ORTHOGONAL
	camera.size = zoom
	camera.far = 140
	add_child(camera)
	camera.make_current()
	highlight = MeshInstance3D.new()
	var halo := TorusMesh.new()
	halo.inner_radius = 0.63
	halo.outer_radius = 0.67
	halo.rings = 36
	halo.ring_segments = 8
	highlight.mesh = halo
	var shine := StandardMaterial3D.new()
	shine.albedo_color = Color("#eed394")
	shine.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
	highlight.material_override = shine
	add_child(highlight)

	link = RuntimeLink.new()
	add_child(link)
	link.snapshot.connect(receive_snapshot)
	link.status_changed.connect(connection_status)
	link.reply_received.connect(receive_reply)
	hud = HUD.new()
	add_child(hud)
	hud.selected.connect(select)
	hud.action_requested.connect(action)
	hud.connection_picked.connect(connect_live)
	hud.go_demo.connect(load_sample)
	hud.avatar_changed.connect(set_avatar)
	hud.avatar_toggled.connect(toggle_avatar)
	hud.quality_changed.connect(set_quality)
	load_sample()
	_apply_camera(1)
	if auto_launch:
		var arguments := OS.get_cmdline_user_args()
		for argument in arguments:
			if argument.begins_with("--capture="):
				# Reproducible captures use only the synthetic sample village.
				capture(argument.trim_prefix("--capture="))
				return
		for argument in arguments:
			if argument.begins_with("--endpoint="):
				connect_live(argument.trim_prefix("--endpoint="))
				return

func setup_lighting() -> void:
	scene_environment = Environment.new()
	scene_environment.background_mode = Environment.BG_COLOR
	scene_environment.background_color = Color("#688f8b")
	scene_environment.ambient_light_source = Environment.AMBIENT_SOURCE_COLOR
	scene_environment.ambient_light_color = Color("#cad8c0")
	scene_environment.ambient_light_energy = 0.34
	var environment_node := WorldEnvironment.new()
	environment_node.environment = scene_environment
	add_child(environment_node)
	sun = DirectionalLight3D.new()
	sun.rotation_degrees = Vector3(-54, -32, 0)
	sun.light_color = Color("#ffe4b2")
	sun.light_energy = 0.68
	sun.shadow_blur = 1.45
	sun.shadow_enabled = true
	sun.directional_shadow_max_distance = 42
	sun.directional_shadow_blend_splits = true
	add_child(sun)
	fill = DirectionalLight3D.new()
	fill.rotation_degrees = Vector3(-38, 139, 0)
	fill.light_color = Color("#c2e0d9")
	fill.light_energy = 0.17
	add_child(fill)

func _process(delta: float) -> void:
	motion_clock += delta
	if sample and demo_reaction_until > 0.0 and motion_clock >= demo_reaction_until:
		demo_reaction_until = 0.0
		for key in actors:
			if actors[key] is Companion:
				actors[key].apply_entity(entities[key])
	if sample and quality < 2:
		var tansy = actors.get("familiar:tansy")
		if is_instance_valid(tansy) and room_key.is_empty():
			var step := sin(motion_clock * 0.66) * 0.82
			tansy.goal = map_point([603, 548]) + Vector3(step, 0, cos(motion_clock * 0.66) * 0.34)
	if not room_key.is_empty() and not sample and live:
		room_poll -= delta
		if room_poll <= 0.0:
			link.submit("inspect", String(entities[room_key].id))
			room_poll = 4.0
	_move_controls(delta)
	_apply_camera(delta)
	update_highlight()

func _move_controls(delta: float) -> void:
	if not get_viewport().gui_get_focus_owner() is LineEdit and not hud.file_dialog.visible and not hud.avatar_panel.visible:
		var direction := Vector2.ZERO
		direction.x = float(Input.is_physical_key_pressed(KEY_D) or Input.is_physical_key_pressed(KEY_RIGHT)) - float(Input.is_physical_key_pressed(KEY_A) or Input.is_physical_key_pressed(KEY_LEFT))
		direction.y = float(Input.is_physical_key_pressed(KEY_S) or Input.is_physical_key_pressed(KEY_DOWN)) - float(Input.is_physical_key_pressed(KEY_W) or Input.is_physical_key_pressed(KEY_UP))
		if walking and is_instance_valid(avatar) and room_key.is_empty():
			var displacement := Vector3(direction.x, 0, direction.y).rotated(Vector3.UP, yaw)
			var point := avatar_pos + displacement.normalized() * minf(displacement.length(), 1) * delta * 4.05
			var clamped := Vector2(point.x / 13.2, point.z / 8.7).limit_length()
			var proposed := Vector3(clamped.x * 13.2, 0.053, clamped.y * 8.7)
			if walkable(Vector3(proposed.x, proposed.y, avatar_pos.z)):
				avatar_pos.x = proposed.x
			if walkable(Vector3(avatar_pos.x, proposed.y, proposed.z)):
				avatar_pos.z = proposed.z
			avatar.goal = avatar_pos
			if displacement.length_squared() > 0.01:
				camera_target = avatar_pos * 0.72
		else:
			camera_target += Vector3(direction.x, 0, direction.y).rotated(Vector3.UP, yaw) * delta * zoom * 0.5
		yaw += (float(Input.is_physical_key_pressed(KEY_Q)) - float(Input.is_physical_key_pressed(KEY_E))) * delta
	var limit := Vector2(11.0, 7.0) if room_key.is_empty() else Vector2(4, 3)
	camera_target.x = clampf(camera_target.x, -limit.x, limit.x)
	camera_target.z = clampf(camera_target.z, -limit.y, limit.y)

func walkable(proposed: Vector3) -> bool:
	for key in actors:
		if entities[key].type != "building":
			continue
		var building: Node3D = actors[key]
		var offset := building.transform.inverse() * proposed
		var width := 1.98 if String(entities[key].kind).begins_with("community") else 1.61
		if absf(offset.x) < width and absf(offset.z) < 1.57:
			return false
	return proposed.distance_squared_to(Vector3(0.55, 0.053, 1.15)) > 0.51

func _apply_camera(delta: float) -> void:
	pivot = pivot.lerp(camera_target, minf(delta * 8.0, 1))
	var offset := Vector3(sin(yaw) * cos(tilt), sin(tilt), cos(yaw) * cos(tilt)) * 29.0
	camera.position = pivot + offset
	camera.look_at(pivot)
	camera.size = lerpf(camera.size, zoom, minf(delta * 8.0, 1))

func _input(event: InputEvent) -> void:
	# Release camera gestures even when the pointer leaves the viewport over UI.
	if event is InputEventMouseButton and not event.pressed:
		if event.button_index == MOUSE_BUTTON_RIGHT:
			dragging = false
		elif event.button_index == MOUSE_BUTTON_MIDDLE:
			panning = false

func _unhandled_input(event: InputEvent) -> void:
	if event is InputEventMouseButton:
		if event.pressed:
			match event.button_index:
				MOUSE_BUTTON_RIGHT: dragging = true
				MOUSE_BUTTON_MIDDLE: panning = true
				MOUSE_BUTTON_WHEEL_UP: zoom = clampf(zoom - 1.1, 5.0, 32)
				MOUSE_BUTTON_WHEEL_DOWN: zoom = clampf(zoom + 1.1, 5.0, 32)
				MOUSE_BUTTON_LEFT: pick(event.position)
		return
	if event is InputEventMouseMotion:
		if dragging:
			yaw -= event.relative.x * 0.007
			tilt = clampf(tilt + event.relative.y * 0.006, deg_to_rad(28), deg_to_rad(79))
		elif panning:
			camera_target += Vector3(-event.relative.x, 0, -event.relative.y).rotated(Vector3.UP, yaw) * zoom / 870.0
	if event is InputEventKey and event.pressed and not event.echo:
		match event.physical_keycode:
			KEY_F: focus_selection()
			KEY_V: toggle_avatar()
			KEY_ESCAPE:
				if not room_key.is_empty():
					exit_room()
				else:
					hud.avatar_panel.hide()

func map_point(coordinates: Array) -> Vector3:
	var x := clampf(float(coordinates[0]) / 500.0 - 1, -1.0, 1.0)
	var z := clampf(float(coordinates[1]) / 500.0 - 1, -1.0, 1.0)
	# Square-to-ellipse projection keeps the corners of the habitat on land.
	return Vector3(x * sqrt(1 - z * z * 0.5) * 13.25, 0.048, z * sqrt(1 - x * x * 0.5) * 8.15)

func point_for(entity: Dictionary) -> Vector3:
	var coordinate = entity.get("point", [])
	if coordinate is Array and coordinate.size() == 2:
		return map_point(coordinate)
	var seed := posmod(String(entity.id).hash(), 29)
	return Vector3(-1.6 + (seed % 7) * 0.54, 0.048, 2.1 + (seed / 7) * 0.62)

func pick(at: Vector2) -> void:
	var closest := ""
	var best_distance := INF
	var nodes := actors if room_key.is_empty() else room_actors
	for key in nodes:
		var node: Node3D = nodes[key]
		if not node.is_visible_in_tree() or node == avatar:
			continue
		var ent: Dictionary = entities[key]
		var offset := 1.48 if ent.type == "building" else 0.73 if ent.type == "familiar" else 0.18
		var p := node.global_position + Vector3.UP * offset
		if camera.is_position_behind(p):
			continue
		var dist := camera.unproject_position(p).distance_to(at)
		var radius := 85.0 if ent.type == "building" else 45.0 if ent.type == "familiar" else 27.0
		if dist < radius and dist < best_distance:
			closest = key
			best_distance = dist
	if not closest.is_empty():
		select(closest)

func focus_selection() -> void:
	var nodes := actors if room_key.is_empty() else room_actors
	var node = nodes.get(selected)
	if is_instance_valid(node) and node.is_visible_in_tree():
		camera_target = node.position
		zoom = minf(zoom, 13.0)

func select(key: String) -> void:
	if not entities.has(key):
		return
	if not room_key.is_empty() and entities[key].type == "building" and room_key != key:
		exit_room()
	selected = key
	result_line = ""
	if room_key.is_empty() and live and entities[key].type == "familiar" and not String(entities[key].get("inside", "")).is_empty():
		result_line = "Inside a building. Open that building to visit."
	refresh_hud(true)

func update_highlight() -> void:
	var nodes := actors if room_key.is_empty() else room_actors
	var node = nodes.get(selected)
	highlight.visible = is_instance_valid(node) and node.is_visible_in_tree()
	if highlight.visible:
		highlight.position = node.global_position + Vector3.UP * 0.048
		var scale_factor := 2.8 if entities[selected].type == "building" else 1.1
		highlight.scale = Vector3(scale_factor, 1, scale_factor)

func add_record(key: String, data: Dictionary) -> void:
	var prior: Dictionary = entities.get(key, {})
	entities[key] = data
	var node = actors.get(key)
	var visual_changed: bool = prior.get("kind") != data.get("kind") or prior.get("palette") != data.get("palette") or prior.get("collar") != data.get("collar")
	visual_changed = visual_changed or prior.get("variant") != data.get("variant")
	visual_changed = visual_changed or ((prior.get("progress", 0) >= 100) != (data.get("progress", 0) >= 100))
	var at := point_for(data)
	if not is_instance_valid(node) or visual_changed:
		var prior_position: Vector3 = node.position if is_instance_valid(node) else at
		if is_instance_valid(node):
			node.hide()
			node.queue_free()
		match String(data.get("type")):
			"familiar":
				node = Companion.new()
				village.add_child(node)
				node.position = prior_position
				node.goal = at
				node.rotation.y = 0.28 if data.get("kind") != "fox" else -0.65
				node.build(data)
			"building":
				node = Art.cabin(village, data)
				node.rotation.y = 0.12 if data.get("kind") == "den" else -0.17
			_:
				node = Art.possession(village, data.get("carrying", data), 1.25)
		actors[key] = node
		if data.get("type") == "building":
			nameplates[key] = nameplate(node, String(data.name), 3.19 if int(data.get("progress", 0)) >= 100 else 1.5)
	if data.get("type") == "familiar":
		node.goal = at
		if paused:
			node.position = at
		node.apply_entity(data)
		node.frozen = not sample and (not live or paused)
		node.visible = String(data.get("inside", "")).is_empty()
	else:
		node.position = at
		if nameplates.has(key):
			nameplates[key].text = String(data.name)

func nameplate(parent: Node3D, text: String, y: float) -> Label3D:
	var plate := Label3D.new()
	plate.text = text
	plate.position.y = y
	plate.billboard = BaseMaterial3D.BILLBOARD_ENABLED
	plate.font_size = 30
	plate.pixel_size = 0.009
	plate.outline_size = 10
	plate.modulate = Color("#fff0cc")
	plate.outline_modulate = Color("#24332c")
	parent.add_child(plate)
	return plate

func remove_record(key: String) -> void:
	var node = actors.get(key)
	if is_instance_valid(node):
		node.hide()
		node.queue_free()
	actors.erase(key)
	entities.erase(key)
	nameplates.erase(key)
	if key == room_key:
		exit_room()
	if key == selected:
		selected = ""
		result_line = ""

func clear_records() -> void:
	exit_room()
	for key in actors.keys():
		remove_record(key)
	entities.clear()
	selected = ""
	result_line = ""

func load_sample() -> void:
	link.demo()
	clear_records()
	sample = true
	live = false
	paused = false
	yaw = deg_to_rad(20)
	tilt = deg_to_rad(51)
	zoom = 20.5
	camera_target = Vector3(-1.39, 0.24, 0.0)
	hud.village_title.text = "Thistlebrook"
	for record in Fixture.village():
		add_record(record.type + ":" + record.id, record)
	select("familiar:fern")
	hud.status("demo", "Illustrated sample household", false)

func connect_live(path: String) -> void:
	clear_records()
	sample = false
	live = false
	hud.village_title.text = "Local household"
	refresh_hud(true)
	link.open(path)

func connection_status(kind: String, message: String) -> void:
	live = kind == "live"
	hud.status(kind, message, not entities.is_empty() and not sample)
	if not live and not sample:
		for node in actors.values() + room_actors.values():
			if node is Companion:
				node.frozen = true
		if hud != null:
			refresh_hud()

func receive_snapshot(data: Dictionary) -> void:
	if data.get("reset", false):
		clear_records()
	sample = false
	live = true
	paused = bool(data.get("paused", false))
	hud.village_title.text = String(data.get("name", "Local household"))
	for key in data.get("removed", []):
		remove_record(key)
	for change in data.get("changes", []):
		add_record(String(change.key), change.value)
	for node in actors.values() + room_actors.values():
		if node is Companion:
			node.frozen = paused
	update_room_companions()
	refresh_hud()

func refresh_hud(force: bool = false) -> void:
	hud.update_roster(entities, selected)
	var record: Dictionary = entities.get(selected, {})
	var current := String(record.get("activity", "")).capitalize()
	match String(record.get("type", "")):
		"building":
			var progress := int(record.get("progress", 0))
			current = "Building site · %d%% complete" % progress if progress < 100 else (String(record.kind).capitalize() + " · Level " + str(record.get("tier", 1)))
		"familiar":
			current = String(record.kind).capitalize() + (" · Visiting" if record.get("guest", false) else "") + (" · " + current if not current.is_empty() else "")
		"object":
			current = String(record.kind).capitalize()
	var signature := JSON.stringify([selected, current, sample, live, link.capabilities, room])
	if force or signature != hud_signature:
		hud_signature = signature
		hud.show_entity(record, current, live, link.capabilities, sample, room)
	var speech := String(record.get("speech", ""))
	if not sample and Time.get_unix_time_from_system() - float(record.get("spoken_at", 0)) > 12:
		speech = ""
	hud.set_feedback(result_line if not result_line.is_empty() else speech)

func action(verb: String) -> void:
	if not entities.has(selected):
		return
	var entity: Dictionary = entities[selected]
	if verb == "room":
		if not room_key.is_empty():
			exit_room()
			return
		if sample:
			enter_room(selected, Fixture.cottage(entity.id))
		elif link.submit("inspect", entity.id):
			result_line = "Opening the interior…"
		else:
			result_line = "Building inspection needs a live runtime."
	elif sample and entity.type == "familiar":
		result_line = {"pet":"Leans into your hand.", "greet":"Perks up and greets you.", "play":"Ready to play."}.get(verb, "")
		var preview := entity.duplicate()
		preview.activity = "playing" if verb == "play" else "greeting"
		actors[selected].apply_entity(preview)
		demo_reaction_until = motion_clock + 3.2
	elif entity.type == "familiar" and not entity.get("guest", false):
		result_line = "Waiting for the runtime…" if link.submit("interact", entity.id, verb) else "This interaction needs an available local runtime."
	refresh_hud(true)

func receive_reply(op: String, id: String, payload: Variant) -> void:
	var key := ("building:" if op == "inspect" else "familiar:") + id
	if not entities.has(key) or (key != selected and key != room_key):
		return
	if payload is Dictionary and payload.has("error"):
		result_line = String(payload.error)
	elif op == "interact":
		result_line = String(payload)
	elif op == "inspect" and payload is Dictionary:
		if room_key.is_empty():
			enter_room(key, payload)
		elif room_key == key and room != payload:
			room = payload
			render_room_furniture()
			update_room_companions()
	refresh_hud(true)

func enter_room(key: String, snapshot: Dictionary) -> void:
	room_key = key
	room = snapshot
	room_poll = 4.0
	result_line = ""
	village_pose = Vector3(yaw, tilt, zoom)
	village_pivot = camera_target
	village.hide()
	interior.show()
	var public_building := String(entities[key].kind).begins_with("community")
	architecture = Art.point(interior)
	Art.room(architecture, public_building)
	interior_lights()
	room_companions = Art.point(interior)
	render_room_furniture()
	update_room_companions()
	tilt = deg_to_rad(53)
	yaw = deg_to_rad(28)
	zoom = 12.75
	sun.light_energy = 0.45
	camera_target = Vector3(-0.74, 0.65, 0.1)
	refresh_hud(true)

func interior_lights() -> void:
	var warm := OmniLight3D.new()
	warm.position = Vector3(-1.8, 3.9, 0.8)
	warm.light_color = Color("#ffce93")
	warm.light_energy = 0.75
	warm.omni_range = 9.0
	architecture.add_child(warm)
	var book := OmniLight3D.new()
	book.position = Vector3(3.2, 2.1, -2.0)
	book.light_color = Color("#b3dacc")
	book.light_energy = 0.31
	book.omni_range = 7.0
	architecture.add_child(book)

func room_point(placement: Dictionary, use_sample: bool = false) -> Vector3:
	var x := clampf(float(placement.get("X", 500)) / 500.0 - 1.0, -1.0, 1.0)
	var z := clampf(float(placement.get("Y", 500)) / 500.0 - 1.0, -1.0, 1.0)
	if use_sample:
		return Vector3(x * 4.35, 0.082, z * 3.0)
	var zones := {"bedroom":Vector2(-2.95,-1.7), "workshop":Vector2(0,-1.7), "storage":Vector2(2.96,-1.7),
		"playroom":Vector2(0,1.3), "treasures":Vector2(2.96,1.55), "pantry":Vector2(-2.96,1.55),"gallery":Vector2(0,0.12)}
	var zone: Vector2 = zones.get(String(placement.get("Room", "storage")), Vector2.ZERO)
	return Vector3(zone.x + x * 0.85, 0.082, zone.y + z * 0.66)

func render_room_furniture() -> void:
	if is_instance_valid(room_furniture):
		room_furniture.hide()
		room_furniture.queue_free()
	room_furniture = Art.point(interior)
	for item in room.get("items", []):
		if item.get("State") != "installed" or not item.get("Interior") is Dictionary:
			continue
		var object := Art.furniture(room_furniture, item)
		object.position = room_point(item.Interior, sample)

func update_room_companions() -> void:
	if room_key.is_empty() or not is_instance_valid(room_companions):
		return
	var placements: Dictionary = {}
	var occupants = room.get("occupants", [])
	if occupants is Array:
		for occupant in occupants:
			placements["familiar:" + String(occupant.ID)] = occupant.At
	for key in room_actors.keys():
		if not entities.has(key) or entities[key].get("inside", "") != entities[room_key].id:
			room_actors[key].queue_free()
			room_actors.erase(key)
	for key in entities:
		var resident: Dictionary = entities[key]
		if resident.type != "familiar" or resident.get("inside", "") != entities[room_key].id:
			continue
		var node = room_actors.get(key)
		var at := room_point(placements.get(key, {}))
		if not is_instance_valid(node):
			node = Companion.new()
			room_companions.add_child(node)
			node.position = at
			node.build(resident)
			room_actors[key] = node
		node.goal = at
		node.apply_entity(resident)
		node.frozen = paused or not live

func exit_room() -> void:
	if room_key.is_empty():
		return
	selected = room_key
	room_key = ""
	room.clear()
	room_actors.clear()
	interior.hide()
	for child in interior.get_children():
		interior.remove_child(child)
		child.queue_free()
	village.show()
	sun.light_energy = 0.68
	yaw = village_pose.x
	tilt = village_pose.y
	zoom = village_pose.z
	camera_target = village_pivot
	result_line = ""
	refresh_hud(true)

func set_quality(value: int) -> void:
	quality = value
	sun.shadow_enabled = value < 2
	get_viewport().msaa_3d = Viewport.MSAA_2X if value == 0 else Viewport.MSAA_DISABLED
	fill.visible = value < 2

func toggle_avatar() -> void:
	walking = not walking
	if walking and not is_instance_valid(avatar):
		hud.apply_avatar()
	if is_instance_valid(avatar):
		avatar.visible = walking
	hud.walk_button.text = "Walking · WASD" if walking else "Spectator"

func set_avatar(profile: Dictionary) -> void:
	avatar_profile = profile
	if is_instance_valid(avatar):
		avatar.hide()
		avatar.queue_free()
	avatar = Companion.new()
	village.add_child(avatar)
	avatar.position = avatar_pos
	avatar.goal = avatar_pos
	avatar.rotation.y = 0.43
	avatar.build(avatar_profile, true)
	var at := Color("#d5c998")
	var tag := nameplate(avatar, String(profile.get("name", "Visitor")) + " · You", 1.62)
	tag.modulate = at
	avatar.scale = Vector3.ONE * 0.83
	walking = true
	hud.walk_button.text = "Walking · WASD"

func capture(path: String) -> void:
	await get_tree().create_timer(0.9).timeout
	if not DirAccess.dir_exists_absolute(path):
		DirAccess.make_dir_recursive_absolute(path)
	await RenderingServer.frame_post_draw
	get_viewport().get_texture().get_image().save_png(path.path_join("01-thistlebrook.png"))
	select("building:fern-home")
	action("room")
	await get_tree().create_timer(0.9).timeout
	await RenderingServer.frame_post_draw
	get_viewport().get_texture().get_image().save_png(path.path_join("02-cottage-interior.png"))
	exit_room()
	select("familiar:tansy")
	quality = 2 # Hold the sample’s idle position for a reproducible portrait.
	var tansy: Node3D = actors["familiar:tansy"]
	tansy.goal = tansy.position
	tansy.rotation.y = -0.34
	camera_target = tansy.position + Vector3(-0.2, 0.57, 0.0)
	tilt = deg_to_rad(38)
	zoom = 6.35
	await get_tree().create_timer(1.3).timeout
	await RenderingServer.frame_post_draw
	get_viewport().get_texture().get_image().save_png(path.path_join("03-meet-tansy.png"))
	get_tree().quit()
