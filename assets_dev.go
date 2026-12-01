//go:build windows && !production

package main

import "embed"

//go:embed frontend/index.html
var assets embed.FS
