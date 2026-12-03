extends RefCounted
## Synthetic scenery and records, available only in the explicit sample mode.

static func village() -> Array:
	return [
		{"id":"fern", "type":"familiar", "name":"Fern", "kind":"wolf", "point":[462,620], "activity":"looking around",
			"collar":{"Style":"classic","Primary":"#b4674e","Buckle":"#e7c58c","Tag":"diamond"}},
		{"id":"tansy", "type":"familiar", "name":"Tansy", "kind":"fox", "point":[603,548], "activity":"exploring",
			"collar":{"Style":"fabric","Primary":"#56837c","Buckle":"#e6c684","Tag":"circle"}},
		{"id":"moss", "type":"familiar", "name":"Moss", "kind":"cat", "point":[360,525], "activity":"greeting",
			"collar":{"Style":"classic","Primary":"#605c83","Buckle":"#e7cf9f","Tag":"circle"}},
		{"id":"fern-home", "type":"building", "name":"Fern’s Cottage", "kind":"den", "point":[256,405], "progress":100, "tier":2, "variant":1},
		{"id":"lookout", "type":"building", "name":"Lantern Lookout", "kind":"shelter", "point":[475,249], "progress":100, "variant":3},
		{"id":"workshop", "type":"building", "name":"Bramble Workshop", "kind":"community workshop", "point":[741,395], "progress":100, "variant":2},
		{"id":"ball", "type":"object", "name":"Clay ball", "kind":"ball", "point":[626,684]},
		{"id":"chip", "type":"object", "name":"Circuit board", "kind":"board", "point":[760,510]},
		{"id":"quartz", "type":"object", "name":"Quartz", "kind":"crystal", "point":[357,710]},
	]

static func cottage(id: String) -> Dictionary:
	var workshop := id == "workshop"
	var items := [
		{"ID":"carpet", "Name":"Woven rug", "Kind":"carpet", "State":"installed", "Interior":{"Room":"playroom","X":500,"Y":640}},
		{"ID":"hutch", "Name":"Pine shelves", "Kind":"shelf", "State":"installed", "Interior":{"Room":"storage","X":630,"Y":110}},
		{"ID":"chest", "Name":"Travel chest", "Kind":"chest", "State":"installed", "Interior":{"Room":"storage","X":829,"Y":390}},
		{"ID":"crystal", "Name":"Garden crystal", "Kind":"crystal", "State":"stored", "Owner":"Fern"},
		{"ID":"keepsake", "Name":"First circuit", "Kind":"component", "State":"stored", "Owner":"Tansy" if workshop else "Fern"},
	]
	items.append({"ID":"fixture","Name":"Oak workbench" if workshop else "Patchwork bed","Kind":"bench" if workshop else "bed",
		"State":"installed","Interior":{"Room":"workshop" if workshop else "bedroom","X":225,"Y":280}})
	items.append({"ID":"lamp", "Name":"Reading lantern", "Kind":"led", "State":"installed",
		"Interior":{"Room":"bedroom","X":143,"Y":500}})
	return {"items":items, "used":2,"capacity":8,"condition":95,"occupants":[]}
