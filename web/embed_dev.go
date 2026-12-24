//go:build !embed

package web

import "io/fs"

func DistFS() fs.FS { return nil }
