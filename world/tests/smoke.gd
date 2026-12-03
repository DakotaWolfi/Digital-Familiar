extends SceneTree

const Art = preload("res://src/art.gd")
const Village = preload("res://scenes/village.tscn")
const RuntimeLink = preload("res://src/runtime_link.gd")

var village: Node3D
var failures := 0

func _initialize() -> void:
	call_deferred("run")

func check(assertion: bool, message: String) -> void:
	if not assertion:
		printerr("FAIL: " + message)
		failures += 1

func reached(predicate: Callable, seconds: float = 7.0) -> bool:
	var until := Time.get_ticks_msec() + int(seconds * 1000)
	while Time.get_ticks_msec() < until:
		if predicate.call():
			return true
		await create_timer(0.06).timeout
	return false

func mark(file: String) -> void:
	var handle := FileAccess.open(file, FileAccess.WRITE)
	if handle:
		handle.store_string("ok\n")

func run() -> void:
	village = Village.instantiate()
	village.auto_launch = false
	root.add_child(village)
	await process_frame
	check(RuntimeLink.local_origin("http://127.0.0.1:8080"), "numeric loopback is supported")
	check(RuntimeLink.local_origin("http://[::1]:8080"), "IPv6 loopback is supported")
	for invalid in ["https://127.0.0.1:8080", "http://127.0.0.1:80@public.invalid", "http://10.1.1.1:80", "http://127.0.0.1:65536", "http://127.0.0.1:80/path"]:
		check(not RuntimeLink.local_origin(invalid), "credentials cannot leave loopback: " + invalid)
	check(village.sample and village.entities.size() == 9, "standalone sample loads nine synthetic entities")
	check(village.actors.size() == village.entities.size(), "one render node per identity")
	village.select("familiar:fern")
	village.action("pet")
	check(village.result_line.contains("Leans"), "sample interaction acknowledgement")
	var before_yaw: float = village.yaw
	var drag := InputEventMouseButton.new()
	drag.button_index = MOUSE_BUTTON_RIGHT
	drag.pressed = true
	village._unhandled_input(drag)
	var move := InputEventMouseMotion.new()
	move.relative = Vector2(18, 8)
	village._unhandled_input(move)
	check(village.yaw != before_yaw, "camera orbits on right drag")
	village.focus_selection()
	check(village.zoom <= 13.0, "selection focuses camera")
	village.select("building:fern-home")
	village.action("room")
	check(village.interior.visible and village.room_furniture.get_child_count() == 5, "cottage displays its installed furniture")
	village.exit_room()
	village.hud.apply_preset(2)
	village.hud.apply_avatar()
	check(village.walking and village.avatar.data.name == "Copper" and village.avatar.data.kind == "fox", "avatar preset and visibility")
	check(village.entities.size() == 9 and village.actors.size() == 9, "avatar does not enter simulation roster")
	check(not village.walkable(village.actors["building:fern-home"].position), "avatar cannot walk through the cottage")
	village.toggle_avatar()
	check(not village.avatar.visible, "spectator mode hides avatar")
	village.set_quality(2)
	check(not village.sun.shadow_enabled, "low power setting disables dynamic shadows")
	var pixel_surface := Node3D.new()
	Art.pixel_tile(pixel_surface, {"PixelSize": 8, "Pixels": "004080".repeat(63) + "ff00ff"})
	if DisplayServer.get_name() == "headless":
		check(pixel_surface.get_child(0).mesh is QuadMesh, "8×8 fragments use a texture quad")
	else:
		var texture: Texture2D = pixel_surface.get_child(0).material_override.albedo_texture
		var image := texture.get_image() if texture else null
		check(image != null and image.get_size() == Vector2i(8, 8) and image.get_pixel(7, 7).is_equal_approx(Color("ff00ff")), "8×8 fragments preserve original pixels")
	pixel_surface.free()
	var endpoint := ""
	var markers := ""
	for arg in OS.get_cmdline_user_args():
		if arg.begins_with("--endpoint="):
			endpoint = arg.trim_prefix("--endpoint=")
		if arg.begins_with("--markers="):
			markers = arg.trim_prefix("--markers=")
	if not endpoint.is_empty():
		await live_round_trip(endpoint, markers)
	if failures == 0:
		print("Godot world smoke passed.")
	quit(1 if failures else 0)

func live_round_trip(endpoint: String, markers: String) -> void:
	village.connect_live(endpoint)
	if not await reached(func(): return village.live and not village.entities.is_empty()):
		check(false, "viewer connected to real Go runtime")
		return
	var pet := ""
	var building := ""
	for key in village.entities:
		var record: Dictionary = village.entities[key]
		if record.name == "Maple":
			pet = key
		if record.type == "building":
			building = key
	check(not pet.is_empty() and not building.is_empty(), "authoritative IDs are projected into the scene")
	if pet.is_empty() or building.is_empty():
		return
	check(village.entities.size() == 2, "sample entities are removed when live data arrives")
	var pet_node: Node3D = village.actors[pet]
	village.select(pet)
	village.action("pet")
	check(await reached(func(): return village.entities[pet].activity == "being petted"), "viewer dispatched the authoritative pet interaction")
	check(village.actors[pet] == pet_node, "incremental activity update reuses the same node")
	village.select(building)
	village.action("room")
	check(await reached(func(): return village.room_key == building), "viewer fetched live stored and installed records")
	if village.room_key == building:
		check(village.room.items.size() == 2 and village.room_furniture.get_child_count() == 1, "only installed live possessions become furnishings")
		village.exit_room()
	if not markers.is_empty():
		mark(markers.path_join("running"))
		check(await reached(func(): return village.link.state == "offline", 14.0), "viewer detects server loss")
		check(village.entities.has(pet) and not village.link.submit("interact", village.entities[pet].id, "pet"),
			"retained live snapshot refuses offline mutations")
		mark(markers.path_join("offline"))
		check(await reached(func(): return village.live, 18.0), "viewer reconnects after restart")
		check(village.actors.get(pet) == pet_node and village.entities.size() == 2, "reconnect retains identity without creating a duplicate")
		mark(markers.path_join("reconnected"))
