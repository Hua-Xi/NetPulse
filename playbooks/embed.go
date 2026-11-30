// Package playbooks contains the offline community examples shipped with NetPulse.
package playbooks

import "embed"

//go:embed *.netpulse-playbook.json
var Examples embed.FS
