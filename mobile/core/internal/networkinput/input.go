// SPDX-License-Identifier: GPL-3.0-only

// Package networkinput converts fullwidth characters in user-entered network fields.
package networkinput

import "strings"

func Normalize(value string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '　':
			return ' '
		case r == '。':
			return '.'
		case r >= '！' && r <= '～':
			return r - 0xFEE0
		default:
			return r
		}
	}, value)
}
