// Package data embeds the offline service dictionary shared by both programs.
package data

import _ "embed"

//go:embed ports_zh.json
var Ports []byte

//go:embed cctv_bugs_zh.json
var CCTV []byte

//go:embed glossary_zh.json
var Glossary []byte

//go:embed switch_manual_zh.json
var SwitchManual []byte

//go:embed switch_syslog_zh.json
var SwitchSyslog []byte

//go:embed printer_guide_zh.json
var PrinterGuide []byte
