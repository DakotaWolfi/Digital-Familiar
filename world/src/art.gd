extends RefCounted
## Original procedural meshes. Positions are presentation only.

static var materials: Dictionary = {}
static var meshes: Dictionary = {}

static func pigment(hex: String, glow: bool = false) -> StandardMaterial3D:
	var key := hex + str(glow)
	if not materials.has(key):
		var mat := StandardMaterial3D.new()
		mat.albedo_color = Color.html(hex)
		mat.roughness = 0.84
		if glow:
			mat.emission_enabled = true
			mat.emission = mat.albedo_color
			mat.emission_energy_multiplier = 0.25
		materials[key] = mat
	return materials[key]

static func point(parent: Node3D, at: Vector3 = Vector3.ZERO) -> Node3D:
	var node := Node3D.new()
	node.position = at
	parent.add_child(node)
	return node

static func mesh_for(form: String) -> PrimitiveMesh:
	if not meshes.has(form):
		var geometry: PrimitiveMesh
		match form:
			"orb":
				var round_mesh := SphereMesh.new()
				round_mesh.radius = 0.5
				round_mesh.height = 1.0
				round_mesh.radial_segments = 20
				round_mesh.rings = 10
				geometry = round_mesh
			"box":
				geometry = BoxMesh.new()
			_:
				var cylinder := CylinderMesh.new()
				cylinder.radial_segments = 8 if form in ["rock", "crystal"] else 18
				cylinder.height = 1.0
				cylinder.bottom_radius = 0.5
				cylinder.top_radius = 0.0 if form in ["cone", "crystal"] else (0.32 if form == "rock" else 0.5)
				geometry = cylinder
		meshes[form] = geometry
	return meshes[form]

static func shape(parent: Node3D, form: String, at: Vector3, size: Vector3, color: String, turn: Vector3 = Vector3.ZERO, glow: bool = false) -> MeshInstance3D:
	var piece := MeshInstance3D.new()
	piece.mesh = mesh_for(form)
	piece.material_override = pigment(color, glow)
	piece.position = at
	piece.scale = size
	piece.rotation = turn
	parent.add_child(piece)
	return piece

static func cube(parent: Node3D, at: Vector3, size: Vector3, color: String) -> MeshInstance3D:
	return shape(parent, "box", at, size, color)

static func beam(parent: Node3D, a: Vector3, b: Vector3, width: float, color: String, round_beam: bool = false) -> MeshInstance3D:
	var direction := b - a
	var span := shape(parent, "cylinder" if round_beam else "box", (a + b) / 2.0, Vector3(width, direction.length(), width), color)
	span.quaternion = Quaternion(Vector3.UP, direction.normalized())
	return span

static func ellipse(parent: Node3D, a: Vector3, b: Vector3, width: float, color: String) -> MeshInstance3D:
	var direction := b - a
	var piece := shape(parent, "orb", (a + b) / 2.0, Vector3(width, direction.length() + width * 0.55, width), color)
	piece.quaternion = Quaternion(Vector3.UP, direction.normalized())
	return piece

static func water(parent: Node3D) -> void:
	var plane := PlaneMesh.new()
	plane.size = Vector2(110, 110)
	var surface := MeshInstance3D.new()
	surface.mesh = plane
	var shader := Shader.new()
	shader.code = """
shader_type spatial;
render_mode unshaded;
varying vec2 world_point;
void vertex() { world_point = (MODEL_MATRIX * vec4(VERTEX, 1.0)).xz; }
void fragment() {
	vec2 p = world_point;
	float ripple = sin(p.y * 5.0 + sin(p.x * 2.8) * 0.7 + TIME * 0.45);
	float bars = smoothstep(0.82, 0.96, ripple) * smoothstep(0.32, 0.9, sin(p.x * 3.8 + p.y * 2.6));
	float coast = length(p / vec2(15.3, 10.1));
	float shallow = 1.0 - smoothstep(0.9, 1.33, coast);
	vec3 ocean = mix(vec3(0.20, 0.36, 0.38), vec3(0.30, 0.55, 0.51), shallow);
	float edge = smoothstep(0.98, 1.012, coast) * (1.0-smoothstep(1.014, 1.035, coast));
	ALBEDO = ocean + vec3(0.09, 0.13, 0.11) * bars + vec3(0.10, 0.13, 0.10) * edge;
}
"""
	var mat := ShaderMaterial.new()
	mat.shader = shader
	surface.material_override = mat
	surface.position.y = -0.75
	parent.add_child(surface)

static func island(parent: Node3D) -> void:
	water(parent)
	shape(parent, "cylinder", Vector3(0, -0.58, 0), Vector3(30.8, 0.45, 20.5), "b9986d")
	shape(parent, "cylinder", Vector3(0, -0.28, 0), Vector3(30.2, 0.44, 20.0), "778954")
	shape(parent, "cylinder", Vector3(0, -0.13, 0), Vector3(29.6, 0.34, 19.5), "a1ae6d")
	# Flat, winding gravel inlay and a circular meeting place.
	var trail := [Vector2(-12, 4), Vector2(-9, 2), Vector2(-6, 2.3), Vector2(-3, 0.9), Vector2(0, 0.7),
		Vector2(2.7, 0.6), Vector2(6.6, -0.9), Vector2(8.7, -2.6), Vector2(11.6, -2.9)]
	path(parent, trail, 0.92)
	path(parent, [Vector2(-1, 0.8), Vector2(-0.15, -1.5), Vector2(0.1, -3.4), Vector2(1.0, -5.0)], 0.68)
	path(parent, [Vector2(1.7, 0.8), Vector2(2.5, 2.7), Vector2(4.5, 5.0), Vector2(7.5, 6.4)], 0.56)
	shape(parent, "cylinder", Vector3(0, 0.057, 0.8), Vector3(4.2, 0.028, 3.1), "d9bb8a")
	var random := RandomNumberGenerator.new()
	random.seed = 5031
	for i in range(66):
		var az := random.randf() * TAU
		var distance := random.randf_range(0.78, 0.99)
		var at := Vector3(cos(az) * 14.5 * distance, 0.03, sin(az) * 9.5 * distance)
		if i % 4 == 0:
			tree(parent, at, random.randf_range(0.75, 1.32), i % 12 == 0)
		else:
			var size := random.randf_range(0.22, 0.75)
			shape(parent, "rock", at, Vector3(size, size * 0.58, size * 0.81), ["7d8970", "939782", "b6ad91"][i % 3],
				Vector3(0.0, az, 0.3))
	for i in range(42):
		var x := random.randf_range(-12.0, 12.0)
		var z := random.randf_range(-7.3, 7.3)
		if absf(z) < 1.9 or (Vector2(x / 14.0, z / 9.4).length() > 0.94):
			continue
		var at := Vector3(x, 0, z)
		for j in range(3):
			var base := at + Vector3(j * 0.12, 0, (j % 2) * 0.11)
			var tip := base + Vector3(0.12 * (j - 1), 0.16 + j * 0.05, 0.0)
			beam(parent, base, tip, 0.025, "61784b")
			if i % 3 == 0:
				shape(parent, "orb", tip, Vector3(0.09, 0.065, 0.09), "ecd490" if i % 2 == 0 else "ece2b5")
	# A small jetty and shoreline marker are decorative landscape, not possessions.
	for i in range(9):
		cube(parent, Vector3(-11.15 - i * 0.31, -0.10, 4.37 + i * 0.07), Vector3(0.30, 0.12, 1.04), "a07e5d" if i % 2 == 0 else "b2916c")
	for i in range(4):
		shape(parent, "cylinder", Vector3(-11.4 - i * 0.72, -0.14, 4.86 + i * 0.17), Vector3(0.17, 0.66, 0.17), "705b46")
	fountain(parent, Vector3(0.55, 0, 1.15))
	for at in [Vector3(-8.1, 0, 0.36), Vector3(-3.2, 0, 2.35), Vector3(4.8, 0, -2.45), Vector3(2.8, 0, 3.0)]:
		lantern(parent, at)

static func path(parent: Node3D, points: Array, wide: float) -> void:
	for i in range(points.size() - 1):
		var a: Vector2 = points[i]
		var b: Vector2 = points[i + 1]
		var midpoint := (a + b) / 2.0
		shape(parent, "box", Vector3(midpoint.x, 0.05, midpoint.y), Vector3(wide, 0.024, a.distance_to(b)), "ceb17c",
			Vector3(0, atan2(b.x - a.x, b.y - a.y), 0))
	for pos: Vector2 in points:
		shape(parent, "cylinder", Vector3(pos.x, 0.051, pos.y), Vector3(wide, 0.026, wide), "ceb17c")

static func tree(parent: Node3D, at: Vector3, size: float, amber: bool) -> void:
	var trunk := point(parent, at)
	trunk.scale = Vector3.ONE * size
	shape(trunk, "cylinder", Vector3(0, 0.82, 0), Vector3(0.23, 1.65, 0.24), "77604b")
	if amber:
		for i in range(4):
			var angle := i * TAU / 4.0
			shape(trunk, "orb", Vector3(cos(angle) * 0.35, 1.47 + i * 0.12, sin(angle) * 0.35),
				Vector3(1.05, 1.17, 1.08), ["b77543", "d99650", "e1b45e", "c88e54"][i])
	else:
		for i in range(3):
			var diameter := 1.46 - i * 0.30
			shape(trunk, "cone", Vector3(0, 1.30 + i * 0.42, 0), Vector3(diameter, 1.26, diameter),
				["477760", "568965", "6e9a6f"][i])

static func fountain(parent: Node3D, at: Vector3) -> void:
	var well := point(parent, at)
	shape(well, "cylinder", Vector3(0, 0.13, 0), Vector3(1.19, 0.25, 1.19), "b1aa8d")
	shape(well, "cylinder", Vector3(0, 0.28, 0), Vector3(1.03, 0.16, 1.03), "817d69")
	shape(well, "cylinder", Vector3(0, 0.38, 0), Vector3(0.83, 0.058, 0.83), "76aaa3", Vector3.ZERO, true)
	shape(well, "cylinder", Vector3(0, 0.54, 0), Vector3(0.20, 0.33, 0.20), "aaa48d")
	shape(well, "orb", Vector3(0, 0.73, 0), Vector3(0.24, 0.29, 0.24), "b4b1a0")

static func lantern(parent: Node3D, at: Vector3) -> void:
	var post := point(parent, at)
	cube(post, Vector3(0, 0.54, 0), Vector3(0.11, 1.08, 0.11), "5c5446")
	cube(post, Vector3(0.18, 1.00, 0), Vector3(0.48, 0.08, 0.09), "5c5446")
	shape(post, "box", Vector3(0.37, 0.87, 0), Vector3(0.20, 0.24, 0.20), "ffd59c", Vector3.ZERO, true)
	cube(post, Vector3(0.37, 0.72, 0), Vector3(0.25, 0.07, 0.25), "6a5e47")
	cube(post, Vector3(0.37, 1.00, 0), Vector3(0.25, 0.07, 0.25), "6a5e47")

static func gable(parent: Node3D, at: Vector3, width: float, depth: float, rise: float, color: String) -> void:
	var surface := SurfaceTool.new()
	surface.begin(Mesh.PRIMITIVE_TRIANGLES)
	var a := Vector3(-width, 0.0, -depth)
	var b := Vector3(width, 0.0, -depth)
	var c := Vector3(0, rise, -depth)
	var d := Vector3(-width, 0.0, depth)
	var e := Vector3(width, 0.0, depth)
	var f := Vector3(0, rise, depth)
	for v in [b, a, c, d, e, f, a, d, f, a, f, c, e, b, c, e, c, f]:
		surface.add_vertex(v)
	surface.generate_normals()
	var roof_end := MeshInstance3D.new()
	roof_end.position = at
	roof_end.mesh = surface.commit()
	var mat := pigment(color).duplicate() as StandardMaterial3D
	mat.cull_mode = BaseMaterial3D.CULL_DISABLED
	roof_end.material_override = mat
	parent.add_child(roof_end)

static func cabin(parent: Node3D, entity: Dictionary) -> Node3D:
	var house := point(parent)
	var public_building := String(entity.get("kind", "")).begins_with("community")
	var variant := clampi(int(entity.get("variant", 1)), 1, 3) - 1
	var roof: String = ["316b62", "aa654d", "516676"][variant]
	var roof_light: String = ["52897a", "bf7e5d", "6e8390"][variant]
	var wall: String = ["dfc39b", "d8b990", "d8cbb1"][variant]
	var timber := "715240"
	var width := 1.69 if public_building else 1.33
	var depth := 1.29 if public_building else 1.09
	if entity.get("progress", 100) < 100:
		cube(house, Vector3(0, 0.11, 0), Vector3(2.0 * width, 0.22, 2.0 * depth), "ac9c83")
		for x in [-width, width]:
			for z in [-depth, depth]:
				cube(house, Vector3(x, 0.69, z), Vector3(0.14, 1.1, 0.14), timber)
		return house
	cube(house, Vector3(0, 0.10, 0), Vector3(2.12 * width, 0.20, 2.11 * depth), "a39781")
	cube(house, Vector3(0, 0.92, 0), Vector3(2.0 * width, 1.59, 2.0 * depth), wall)
	gable(house, Vector3(0, 1.70, 0), width, depth, 0.89, wall)
	for sign_x in [-1.0, 1.0]:
		var a := Vector3(0, 2.68, 0)
		var b := Vector3(width * sign_x * 1.12, 1.64, 0)
		var slope := b - a
		var plane := point(house, (a + b) / 2.0)
		plane.rotation.z = atan2(slope.y * sign_x, slope.x * sign_x)
		cube(plane, Vector3.ZERO, Vector3(slope.length(), 0.16, depth * 2.28), roof)
		for i in range(4):
			for j in range(7 if public_building else 6):
				var count := 7 if public_building else 6
				var z := (j + 0.5) * (depth * 2.24 / count) - depth * 1.12
				var x := (i - 1.5) * (slope.length() / 4.1)
				cube(plane, Vector3(x, 0.084 + 0.012 * absf(x), z),
					Vector3(slope.length() / 4.0, 0.052, depth * 2.24 / count - 0.027),
					roof_light if (i + j) % 4 == 0 else roof)
		for front in [-1.0, 1.0]:
			beam(house, a + Vector3(0, 0, front * depth * 1.15), b + Vector3(0, 0, front * depth * 1.15), 0.11, timber)
		cube(house, Vector3(sign_x * width * 0.98, 0.94, depth + 0.009), Vector3(0.12, 1.52, 0.10), timber)
		cube(house, Vector3(sign_x * width * 0.98, 0.94, -depth), Vector3(0.13, 1.52, 0.11), timber)
	cube(house, Vector3(0, 1.60, depth + 0.04), Vector3(2.04 * width, 0.11, 0.11), timber)
	cube(house, Vector3(0, 0.24, depth + 0.04), Vector3(2.04 * width, 0.13, 0.09), timber)
	cube(house, Vector3(0, 0.68, depth + 0.055), Vector3(0.72, 1.04, 0.13), timber)
	cube(house, Vector3(0, 0.66, depth + 0.127), Vector3(0.51, 0.89, 0.025), roof)
	for i in range(4):
		cube(house, Vector3(-0.21 + i * 0.14, 0.66, depth + 0.145), Vector3(0.017, 0.86, 0.019), roof_light)
	shape(house, "orb", Vector3(0.15, 0.65, depth + 0.181), Vector3.ONE * 0.068, "d6b77c")
	cube(house, Vector3(0, 0.095, depth + 0.26), Vector3(0.88, 0.19, 0.47), "c1ac89")
	for sign_x in [-1.0, 1.0]:
		var x: float = width * sign_x * 0.62
		window(house, Vector3(x, 1.01, depth + 0.11), Vector2(0.57, 0.67))
		cube(house, Vector3(x, 0.61, depth + 0.18), Vector3(0.65, 0.10, 0.23), timber)
		for i in range(3):
			shape(house, "orb", Vector3(x - 0.21 + i * 0.21, 0.69, depth + 0.22), Vector3(0.20, 0.16, 0.21), "778b55")
			shape(house, "orb", Vector3(x - 0.22 + i * 0.21, 0.77, depth + 0.26), Vector3(0.08, 0.06, 0.08),
				"da8b69" if variant == 0 else "edcc84")
	window(house, Vector3(0, 2.02, depth + 0.045), Vector2(0.37, 0.39))
	cube(house, Vector3(width * 0.60, 2.32, -0.40), Vector3(0.41, 0.98, 0.40), "987963")
	cube(house, Vector3(width * 0.60, 2.84, -0.40), Vector3(0.51, 0.14, 0.48), "765b51")
	window(house, Vector3(width + 0.07, 0.98, 0), Vector2(0.62, 0.67), PI / 2)
	if public_building:
		cube(house, Vector3(0, 1.42, depth + 0.13), Vector3(0.72, 0.16, 0.10), "816349")
		for i in range(4):
			cube(house, Vector3(-0.24 + i * 0.16, 1.42, depth + 0.19), Vector3(0.075, 0.047, 0.013), "dec289")
	return house

static func window(parent: Node3D, at: Vector3, size: Vector2, angle: float = 0.0) -> void:
	var sash := point(parent, at)
	sash.rotation.y = angle
	cube(sash, Vector3.ZERO, Vector3(size.x + 0.10, size.y + 0.10, 0.10), "715644")
	shape(sash, "box", Vector3(0, 0, 0.059), Vector3(size.x, size.y, 0.027), "f0bc80", Vector3.ZERO, true)
	cube(sash, Vector3(0, 0, 0.083), Vector3(0.047, size.y, 0.035), "8d6a53")
	cube(sash, Vector3(0, 0, 0.083), Vector3(size.x, 0.040, 0.035), "8d6a53")

static func room(parent: Node3D, public_building: bool) -> void:
	var floor := point(parent)
	cube(floor, Vector3(0, -0.22, 0), Vector3(10.3, 0.48, 7.7), "57483f")
	for i in range(26):
		var x := -4.98 + i * 0.40
		cube(floor, Vector3(x, 0.03, 0), Vector3(0.393, 0.072, 7.45), ["ba8e64", "cba178", "c59b72", "b58960", "c7a078"][i % 5])
		var z := float((i * 3) % 7) * 0.63 - 1.8
		cube(floor, Vector3(x, 0.067, z), Vector3(0.38, 0.005, 0.020), "a57759")
	for point_at: Vector3 in [Vector3(0, 1.48, -3.76), Vector3(-5.09, 1.48, 0)]:
		var outer := point(floor, point_at)
		if point_at.x < -5.0:
			outer.rotation.y = PI / 2.0
		var length := 10.1 if point_at.x == 0 else 7.6
		cube(outer, Vector3.ZERO, Vector3(length, 2.9, 0.26), "e2c299" if not public_building else "cec4a5")
		cube(outer, Vector3(0, -1.32, 0.17), Vector3(length, 0.20, 0.13), "765641")
		cube(outer, Vector3(0, 1.46, 0), Vector3(length + 0.17, 0.16, 0.34), "725845")
		for i in range(3):
			var x := i * length / 3.65 - length / 3.65
			cube(outer, Vector3(x, 0.01, 0.13), Vector3(0.13, 2.84, 0.13), "8d6a53")
		window(outer, Vector3(-length * 0.35, 0.26, 0.15), Vector2(0.95, 0.96))
		window(outer, Vector3(length * 0.35, 0.26, 0.15), Vector2(0.95, 0.96))
	cube(floor, Vector3(0, 0.11, 3.71), Vector3(10.22, 0.14, 0.17), "725845")
	cube(floor, Vector3(5.04, 0.11, 0), Vector3(0.16, 0.14, 7.45), "725845")
	# Fixtures here are architectural. Movable furniture only comes from items.
	for at: Vector3 in [Vector3(-3.55, 1.02, -3.54), Vector3(3.55, 1.02, -3.54)]:
		shape(floor, "box", at, Vector3(1.34, 0.1, 0.25), "6a7853")
		shape(floor, "box", at + Vector3(0, 0.25, 0.055), Vector3(0.14, 0.27, 0.14), "f6cb90", Vector3.ZERO, true)

static func furniture(parent: Node3D, item: Dictionary) -> Node3D:
	var object := point(parent)
	match String(item.get("Kind", item.get("kind", ""))):
		"bed", "nap cushion", "pillow", "cushion", "blanket":
			cube(object, Vector3(0, 0.16, 0), Vector3(1.68, 0.27, 2.0), "775847")
			cube(object, Vector3(0, 0.61, -0.92), Vector3(1.70, 0.83, 0.14), "9b7254")
			cube(object, Vector3(0, 0.35, 0), Vector3(1.56, 0.26, 1.82), "dbbd88")
			cube(object, Vector3(0, 0.49, 0.27), Vector3(1.62, 0.09, 1.20), "638479")
			for i in range(3):
				cube(object, Vector3(0, 0.535, 0.36 + i * 0.18), Vector3(1.57, 0.014, 0.05), "a0b59b")
			shape(object, "orb", Vector3(0, 0.51, -0.55), Vector3(1.33, 0.27, 0.53), "f0ddba")
		"shelf", "shelves":
			for x in [-0.73, 0.73]:
				cube(object, Vector3(x, 0.89, 0), Vector3(0.13, 1.68, 0.53), "775847")
			for y in [0.19, 0.72, 1.24, 1.68]:
				cube(object, Vector3(0, y, 0), Vector3(1.50, 0.10, 0.54), "a77b54")
			cube(object, Vector3(0, 0.86, -0.25), Vector3(1.41, 1.53, 0.047), "946948")
		"chest":
			cube(object, Vector3(0, 0.34, 0), Vector3(1.44, 0.53, 0.77), "a47553")
			cube(object, Vector3(0, 0.66, 0), Vector3(1.47, 0.17, 0.80), "805840")
			for x in [-0.48, 0.48]:
				cube(object, Vector3(x, 0.36, 0.393), Vector3(0.09, 0.56, 0.035), "d0a873")
			cube(object, Vector3(0, 0.52, 0.424), Vector3(0.19, 0.19, 0.06), "d5ae6a")
		"bench", "workbench", "table":
			for x in [-0.69, 0.69]:
				for z in [-0.32, 0.32]:
					cube(object, Vector3(x, 0.42, z), Vector3(0.13, 0.72, 0.13), "785440")
			cube(object, Vector3(0, 0.81, 0), Vector3(1.76, 0.16, 0.83), "ac8056")
		"carpet":
			cube(object, Vector3(0, 0.017, 0), Vector3(2.94, 0.033, 1.82), "8f665b")
			cube(object, Vector3(0, 0.037, 0), Vector3(2.72, 0.017, 1.61), "cb9a78")
			cube(object, Vector3(0, 0.049, 0), Vector3(2.44, 0.014, 1.34), "9a735e")
			for i in range(5):
				shape(object, "box", Vector3((i - 2) * 0.41, 0.063, 0), Vector3(0.26, 0.014, 0.26), "ddac81", Vector3(0, PI / 4.0, 0))
		"led":
			lantern(object, Vector3.ZERO)
		_:
			possession(object, item, 1.3)
	return object

static func possession(parent: Node3D, item: Dictionary, size: float = 1.0) -> Node3D:
	var object := point(parent)
	object.scale = Vector3.ONE * size
	match String(item.get("Kind", item.get("kind", ""))):
		"ball":
			shape(object, "orb", Vector3(0, 0.17, 0), Vector3.ONE * 0.30, "c68058")
			shape(object, "orb", Vector3(0, 0.18, 0), Vector3(0.311, 0.11, 0.311), "e6b874", Vector3(0, 0, PI / 4.0))
		"wood":
			for z in [-0.11, 0.10]:
				beam(object, Vector3(-0.15, 0.095, z), Vector3(0.18, 0.11, z), 0.12, "956e4e", true)
		"crystal":
			for i in range(3):
				shape(object, "crystal", Vector3(-0.11 + 0.105 * i, 0.13 + i * 0.02, 0), Vector3(0.10, 0.24 + i * 0.05, 0.12), ["8b7ab4", "b5a0ca", "7c78ad"][i], Vector3(0, 0.2 * i, 0.25 * (i - 1)))
		"pixel":
			pixel_tile(object, item)
		"component", "board", "sensor", "switch":
			cube(object, Vector3(0, 0.064, 0), Vector3(0.31, 0.07, 0.22), "4d7862")
			cube(object, Vector3(0, 0.112, 0), Vector3(0.13, 0.055, 0.12), "494943")
			for i in range(4):
				cube(object, Vector3(-0.103 + 0.063 * i, 0.11, 0.088), Vector3(0.022, 0.014, 0.065), "ceae74")
		"cookie", "treat", "biscuit", "fruit":
			shape(object, "cylinder", Vector3(0, 0.055, 0), Vector3(0.26, 0.09, 0.26), "be8a58")
			for at in [Vector3(0.07, 0.106, 0.01), Vector3(-0.04, 0.106, -0.06), Vector3(-0.04, 0.106, 0.065)]:
				shape(object, "orb", at, Vector3(0.04, 0.018, 0.036), "694e46")
		_:
			shape(object, "rock", Vector3(0, 0.102, 0), Vector3(0.27, 0.18, 0.22), "9a9b88", Vector3(0, 0.4, 0.1))
	return object

static func pixel_tile(parent: Node3D, item: Dictionary) -> void:
	var count := int(item.get("PixelSize", 0))
	var raw := String(item.get("Pixels", ""))
	if count < 4 or count > 32 or raw.length() != count * count * 6 or not raw.is_valid_hex_number(false):
		cube(parent, Vector3(0, 0.04, 0), Vector3(0.30, 0.06, 0.30), "a89487")
		return
	var picture := Image.create_empty(count, count, false, Image.FORMAT_RGB8)
	for i in range(count * count):
		picture.set_pixel(i % count, i / count, Color.html(raw.substr(i * 6, 6)))
	var tile := QuadMesh.new()
	tile.size = Vector2.ONE * 0.43
	var mat := StandardMaterial3D.new()
	mat.albedo_texture = ImageTexture.create_from_image(picture)
	mat.texture_filter = BaseMaterial3D.TEXTURE_FILTER_NEAREST
	mat.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
	var mesh := MeshInstance3D.new()
	mesh.mesh = tile
	mesh.material_override = mat
	mesh.rotation.x = -PI / 2.0
	mesh.position.y = 0.064
	parent.add_child(mesh)
