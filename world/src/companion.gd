extends Node3D

const Art = preload("res://src/art.gd")
const COATS = {
	"wolf": ["7b8892", "d7c6a9", "465b66", "ba8c80", "373e48", "d5b879", "ab9d87"],
	"cat": ["d8a777", "f4ddba", "97644d", "db9384", "443b39", "689b76", "ac7855"],
	"fox": ["c78050", "f2d5a5", "894c3d", "de9c88", "513e3c", "a7ac74", "a95f44"],
	"dog": ["c19a74", "e5cead", "84624f", "c7877c", "4b3b38", "bb985d", "a77759"],
	"dragon": ["70a491", "c9cb9a", "426c68", "aa7c81", "354e53", "e1b877", "81b7a3"],
	"panther": ["675c76", "a299ae", "413b54", "947786", "302d3d", "c6bb7c", "5a506c"],
	"snow-leopard": ["afb9b5", "e4d9c1", "79868a", "b8948b", "434f53", "7babb2", "889397"],
	"sabertooth": ["bb9167", "efd4a8", "78594e", "b88078", "574741", "c19a52", "a87c59"],
	"cheetah": ["d6ac6c", "efdbac", "7e6952", "c48c78", "50433c", "a39963", "a98151"],
}

var head: Node3D
var torso: Node3D
var left_ear: Node3D
var right_ear: Node3D
var tail: Node3D
var legs: Array[Node3D] = []
var eyes: Array[MeshInstance3D] = []
var data: Dictionary
var goal := Vector3.ZERO
var carried: Node3D
var motion_time := 0.0
var frozen := false
var avatar := false
var profile: Dictionary = {}
var carry_id := ""
var elapsed := 0.0

func build(entity: Dictionary, is_avatar: bool = false) -> void:
	data = entity
	avatar = is_avatar
	var kind := String(entity.get("kind", "wolf"))
	var colors: Array = COATS.get(kind, COATS.wolf).duplicate()
	var palette = entity.get("palette", [])
	if palette is Array:
		for i in range(mini(7, palette.size())):
			if palette[i] is String and Color.html_is_valid(palette[i]):
				colors[i] = palette[i]
	var base: String = colors[0]
	var light: String = colors[1]
	var shade: String = colors[2]
	var ear: String = colors[3]
	var nose: String = colors[4]
	var iris: String = colors[5]
	var mark: String = colors[6]
	var cat := kind in ["cat", "panther", "snow-leopard", "sabertooth", "cheetah"]
	var fox := kind == "fox"
	var dragon := kind == "dragon"
	torso = Art.point(self)
	Art.shape(torso, "orb", Vector3(0, 0.61, -0.04), Vector3(0.64, 0.59, 1.08), base)
	Art.shape(torso, "orb", Vector3(0, 0.49, 0.16), Vector3(0.53, 0.43, 0.77), light)
	Art.shape(torso, "orb", Vector3(0, 0.69, 0.34), Vector3(0.60, 0.67, 0.54), base)
	Art.shape(torso, "orb", Vector3(0, 0.65, 0.49), Vector3(0.47, 0.53, 0.33), light)
	for z in [-0.33, 0.31]:
		for direction in [-1.0, 1.0]:
			var leg := Art.point(torso, Vector3(direction * 0.23, 0.48, z))
			Art.ellipse(leg, Vector3.ZERO, Vector3(direction * 0.022, -0.36, 0.027), 0.192, base)
			Art.shape(leg, "orb", Vector3(0, -0.411, 0.079), Vector3(0.222, 0.135, 0.275), light if cat else shade)
			legs.append(leg)
	head = Art.point(torso, Vector3(0, 0.94, 0.43))
	Art.shape(head, "orb", Vector3(0, 0.11, 0.11), Vector3(0.70, 0.61, 0.65), base)
	for direction in [-1.0, 1.0]:
		var cheek := Art.shape(head, "orb", Vector3(direction * 0.23, 0.015, 0.28), Vector3(0.37, 0.32, 0.42), light)
		cheek.rotation.z = direction * 0.25
		var eye_z := 0.405
		var black := Art.shape(head, "orb", Vector3(direction * 0.195, 0.161, eye_z), Vector3(0.14, 0.166, 0.084), shade)
		black.rotation.y = direction * 0.23
		var pupil := Art.shape(head, "orb", Vector3(direction * 0.189, 0.159, eye_z + 0.035), Vector3(0.101, 0.125, 0.061), iris)
		eyes.append(pupil)
		eyes.append(Art.shape(head, "orb", Vector3(direction * 0.188, 0.161, eye_z + 0.059), Vector3(0.047, 0.089, 0.035), nose))
		eyes.append(Art.shape(head, "orb", Vector3(direction * 0.176, 0.183, eye_z + 0.073), Vector3.ONE * 0.029, "fff0cf", Vector3.ZERO, true))
		eyes.append(black)
		Art.ellipse(head, Vector3(direction * 0.13, 0.278, 0.391), Vector3(direction * 0.248, 0.26, 0.373), 0.049, mark)
		var pin := make_ear(direction, shade, ear, kind)
		if direction < 0:
			left_ear = pin
		else:
			right_ear = pin
	var muzzle_z := 0.47 if cat else (0.55 if fox else 0.58)
	Art.shape(head, "orb", Vector3(0, -0.014, muzzle_z), Vector3(0.34, 0.22, 0.30), light)
	Art.shape(head, "orb", Vector3(0, 0.039, muzzle_z + 0.128), Vector3(0.18, 0.103, 0.07), nose)
	Art.ellipse(head, Vector3(-0.12, -0.063, muzzle_z + 0.106), Vector3(0, -0.096, muzzle_z + 0.128), 0.017, shade)
	Art.ellipse(head, Vector3(0.12, -0.063, muzzle_z + 0.106), Vector3(0, -0.096, muzzle_z + 0.128), 0.017, shade)
	if cat:
		for direction in [-1.0, 1.0]:
			for i in range(3):
				var root := Vector3(direction * 0.12, -0.021 - i * 0.037, muzzle_z + 0.08)
				var tip := root + Vector3(direction * (0.24 + i * 0.023), 0.045 - 0.033 * i, -0.118)
				Art.beam(head, root, tip, 0.010, "e8cfaa", true)
	if kind == "sabertooth":
		for x in [-0.10, 0.10]:
			Art.shape(head, "cone", Vector3(x, -0.14, muzzle_z + 0.05), Vector3(0.07, 0.20, 0.08), "efe3c4", Vector3(0, 0, PI))
	if kind in ["cat", "cheetah", "snow-leopard"]:
		for i in range(8):
			var side := -1.0 if i < 4 else 1.0
			Art.shape(torso, "orb", Vector3(side * (0.25 + 0.019 * (i % 4)), 0.69 - (i % 2) * 0.10, -0.37 + (i % 4) * 0.20),
				Vector3(0.051, 0.087 if kind != "cat" else 0.149, 0.098 if kind != "cat" else 0.045), mark)
	if dragon:
		for side in [-1.0, 1.0]:
			var wing := Art.shape(torso, "orb", Vector3(side * 0.36, 0.78, -0.12), Vector3(0.12, 0.55, 0.49), shade)
			wing.rotation.z = side * 0.60
		for i in range(3):
			Art.shape(torso, "cone", Vector3(0, 0.94, 0.02 - i * 0.18), Vector3(0.13, 0.22, 0.15), mark)
	make_tail(kind, base, light, shade)
	var collar = entity.get("collar", {})
	if collar is Dictionary and not String(collar.get("Style", "")).is_empty():
		make_collar(collar)
	apply_entity(entity)

func make_ear(direction: float, shade: String, inner: String, kind: String) -> Node3D:
	var pin := Art.point(head, Vector3(direction * 0.224, 0.302, 0.042))
	pin.rotation.z = direction * -0.17
	var round_ear := kind in ["panther", "cheetah", "snow-leopard", "sabertooth", "dog"]
	var ear_height := 0.47 if kind == "fox" else (0.24 if round_ear else 0.36)
	var form := "orb" if round_ear else "cone"
	Art.shape(pin, form, Vector3(0, ear_height * 0.26, 0), Vector3(0.24, ear_height, 0.185), shade)
	Art.shape(pin, form, Vector3(0, ear_height * 0.27, 0.066), Vector3(0.145, ear_height * 0.72, 0.075), inner)
	return pin

func make_tail(kind: String, base: String, light: String, shade: String) -> void:
	tail = Art.point(torso, Vector3(0, 0.64, -0.48))
	var feline := kind in ["cat", "panther", "snow-leopard", "cheetah"]
	var end := Vector3(0.15, 0.34, -0.72) if feline else Vector3(0.14, -0.07, -0.82)
	if kind == "sabertooth":
		end = Vector3(0.05, -0.02, -0.39)
	var bend := Vector3(0.06, 0.07, end.z * 0.55)
	var width := 0.16 if feline else (0.36 if kind == "fox" else 0.28)
	Art.ellipse(tail, Vector3.ZERO, bend, width * 0.76, base)
	Art.ellipse(tail, bend, end, width, base)
	Art.shape(tail, "orb", end + Vector3(0, 0.015, -0.032), Vector3(width * 0.70, width * 0.73, width * 1.16), shade if feline else light)

func make_collar(collar: Dictionary) -> void:
	var cloth := String(collar.get("Primary", "416f71"))
	var buckle := String(collar.get("Buckle", "deb773"))
	Art.shape(torso, "orb", Vector3(0, 0.79, 0.51), Vector3(0.481, 0.14, 0.423), cloth)
	Art.cube(torso, Vector3(0, 0.788, 0.723), Vector3(0.15, 0.115, 0.035), buckle)
	var tag := Art.shape(torso, "orb", Vector3(0, 0.664, 0.713), Vector3(0.13, 0.14, 0.039), buckle)
	if collar.get("Tag", "") == "diamond":
		tag.hide()
		Art.shape(torso, "box", tag.position, Vector3(0.092, 0.092, 0.044), buckle, Vector3(0, 0, PI / 4.0))

func apply_entity(entity: Dictionary) -> void:
	data = entity
	var prop: Dictionary = entity.get("carrying", {})
	var id := String(prop.get("ID", ""))
	if id != carry_id:
		if is_instance_valid(carried):
			carried.queue_free()
		carry_id = id
		if not id.is_empty():
			carried = Art.possession(head, prop, 0.60)
			carried.position = Vector3(0, -0.15, 0.65)

func _process(delta: float) -> void:
	if not is_instance_valid(torso) or frozen:
		return
	elapsed += delta
	var diff := goal - position
	var walking := diff.length_squared() > 0.016
	if walking:
		position = position.move_toward(goal, delta * (4.6 if avatar else 1.95))
		rotation.y = lerp_angle(rotation.y, atan2(diff.x, diff.z), minf(delta * 8, 1.0))
	var activity := String(data.get("activity", "standing"))
	var resting := activity in ["lying down", "sleep", "sleeping", "resting", "settling", "sitting"]
	var sleeping := activity in ["sleep", "sleeping", "lying down"]
	var excited := activity in ["greeting", "being petted", "happy", "playing", "play", "excited"]
	var curious := activity in ["inspecting object", "thinking", "looking around"]
	motion_time += delta * (13.0 if walking else 4.5)
	var gait := sin(motion_time) if walking else 0.0
	for i in range(legs.size()):
		legs[i].rotation.x = lerpf(legs[i].rotation.x, (0.36 if i % 3 == 0 else -0.36) * gait, minf(delta * 12.0, 1))
	torso.position.y = lerpf(torso.position.y, (-0.30 if sleeping else (-0.13 if resting else 0.0)) + sin(motion_time * 2.0) * (0.043 if walking else 0.011), minf(delta * 6.0, 1))
	head.rotation.x = lerpf(head.rotation.x, 0.39 if sleeping else (0.19 if curious else -0.09 if excited else 0.0), minf(delta * 5.0, 1))
	head.rotation.y = sin(elapsed * (2.2 if curious else 0.9)) * (0.22 if curious else 0.10)
	tail.rotation.y = sin(elapsed * (8.5 if excited else (5.9 if walking else 2.5))) * (0.61 if excited else 0.30)
	tail.rotation.x = lerpf(tail.rotation.x, -0.22 if excited else 0.12 if resting else 0.0, minf(delta * 6.0, 1))
	left_ear.rotation.x = pow(maxf(sin(elapsed * 1.12), 0), 16) * 0.2
	right_ear.rotation.x = pow(maxf(sin(elapsed * 0.78), 0), 16) * 0.18
	var opened := 0.18 if sleeping or fmod(elapsed, 4.7) > 4.56 else 1.0
	for eye in eyes:
		var original = eye.get_meta("open", eye.scale.y)
		eye.set_meta("open", original)
		eye.scale.y = original * opened
