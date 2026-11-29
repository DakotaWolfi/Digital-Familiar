// Package legal exposes the license materials shipped with each executable.
package legal

import _ "embed"

//go:embed LICENSE
var License string

//go:embed THIRD_PARTY_NOTICES.txt
var ThirdParty string
