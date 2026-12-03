//go:build embedconsole

package console

import (
	"embed"
	"io/fs"
)

// dist is apps/console/dist, copied here by the release build.
//
//go:embed all:dist
var dist embed.FS

func init() {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	embedded = sub
}
