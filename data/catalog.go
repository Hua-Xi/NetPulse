// Package data embeds the offline service dictionary shared by both programs.
package data

import _ "embed"

//go:embed ports_zh.json
var Ports []byte
