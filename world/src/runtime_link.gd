extends Node

signal snapshot(data: Dictionary)
signal reply_received(op: String, id: String, payload: Variant)
signal status_changed(kind: String, message: String)

const VERSION := 1
const POLL_SECONDS := 0.8
const RETRY_SECONDS := 2.0

var descriptor := ""
var host := ""
var capabilities: Array = []
var known: Dictionary = {}
var available := false
var state := "demo"
var http: HTTPRequest
var pending: Dictionary = {}
var active: Dictionary = {}
var next_poll := 0.0

func _ready() -> void:
	http = HTTPRequest.new()
	http.timeout = 3.0
	http.max_redirects = 0
	http.body_size_limit = 8 * 1024 * 1024
	http.accept_gzip = false
	http.request_completed.connect(_completed)
	add_child(http)

func open(path: String) -> void:
	if path.is_empty():
		return
	http.cancel_request()
	active.clear()
	pending.clear()
	known.clear()
	capabilities.clear()
	host = ""
	available = false
	descriptor = path
	next_poll = 0.0
	_report("connecting", "Opening the local runtime…")

func demo() -> void:
	http.cancel_request()
	active.clear()
	pending.clear()
	descriptor = ""
	host = ""
	known.clear()
	capabilities.clear()
	available = false
	_report("demo", "Sample village")

func supports(feature: String) -> bool:
	return available and feature in capabilities

func submit(op: String, id: String, verb: String = "") -> bool:
	var cap := "building.inspect" if op == "inspect" else "resident." + verb
	if not supports(cap) or not pending.is_empty():
		return false
	pending = {"version": VERSION, "op": op, "host": host, "id": id, "verb": verb}
	return true

func _process(delta: float) -> void:
	if descriptor.is_empty() or not active.is_empty():
		return
	next_poll -= delta
	if not pending.is_empty():
		var action := pending
		pending = {}
		_request(action)
	elif next_poll <= 0.0:
		_request({"version": VERSION, "op": "snapshot", "host": host, "known": known})

func _request(payload: Dictionary) -> void:
	active = payload
	var file := FileAccess.open(descriptor, FileAccess.READ)
	if file == null or file.get_length() > 4096:
		_unavailable("Runtime connection file is unavailable.")
		return
	var parsed = JSON.parse_string(file.get_as_text())
	if not parsed is Dictionary:
		_unavailable("Select a valid control.json file from your running runtime.")
		return
	var url := String(parsed.get("URL", ""))
	var token := String(parsed.get("Token", ""))
	if not local_origin(url) or token.length() != 64 or not token.is_valid_hex_number(false):
		_unavailable("The connection file must contain a numeric loopback URL and a local owner credential.")
		return
	var error := http.request(url + "/world/v1", ["Content-Type: application/json", "Authorization: Bearer " + token],
		HTTPClient.METHOD_POST, JSON.stringify(payload))
	if error != OK:
		_unavailable("Could not reach the local runtime.")

static func local_origin(url: String) -> bool:
	var regex := RegEx.create_from_string("^http://(127\\.0\\.0\\.1|\\[::1\\]):([0-9]{1,5})$")
	var matched := regex.search(url)
	if matched == null:
		return false
	var port := int(matched.get_string(2))
	return port > 0 and port <= 65535

func _report(kind: String, message: String) -> void:
	state = kind
	status_changed.emit(kind, message)

func _unavailable(message: String, kind: String = "offline") -> void:
	available = false
	next_poll = RETRY_SECONDS
	var intent := String(active.get("op", ""))
	if intent in ["inspect", "interact"]:
		reply_received.emit(intent, String(active.get("id", "")), {"error": message})
	active.clear()
	pending.clear()
	_report(kind, message)

func _completed(result: int, code: int, _headers: PackedStringArray, body: PackedByteArray) -> void:
	if active.is_empty():
		return
	var op := String(active.get("op", ""))
	var id := String(active.get("id", ""))
	if result != HTTPRequest.RESULT_SUCCESS:
		_unavailable("Runtime unavailable. Reconnecting automatically.")
		return
	if code == 403:
		_unavailable("Owner authentication failed. Reopen this runtime’s control.json.", "auth")
		return
	if code == 404:
		_unavailable("This runtime has no World API v1. Use the runtime built from this branch.", "incompatible")
		return
	var envelope = JSON.parse_string(body.get_string_from_utf8())
	if not envelope is Dictionary:
		_unavailable("Unrecognised World API response.", "incompatible")
		return
	active = {}
	if code != 200 or not String(envelope.get("Error", "")).is_empty():
		var detail := String(envelope.get("Error", "The runtime refused this request."))
		if op == "snapshot":
			_unavailable(detail, "incompatible")
		else:
			reply_received.emit(op, id, {"error": detail})
		return
	var data = envelope.get("Data")
	if op != "snapshot":
		reply_received.emit(op, id, data)
		next_poll = 0.0
		return
	if not data is Dictionary or data.get("version") != VERSION or not data.get("capabilities") is Array:
		_unavailable("The runtime and viewer need a compatible World API.", "incompatible")
		return
	if data.get("reset", false):
		known.clear()
	for item in data.get("removed", []):
		known.erase(item)
	for change in data.get("changes", []):
		known[change.key] = change.stamp
	host = String(data.get("host", ""))
	capabilities = data.capabilities
	available = true
	next_poll = POLL_SECONDS
	_report("live", String(data.get("name", "Local runtime")) + " · v" + String(data.get("runtime", "")))
	snapshot.emit(data)
