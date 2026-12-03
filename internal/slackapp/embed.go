//go:build embedslack

package slackapp

import (
	"embed"
	"io/fs"
)

// dist is apps/slack/dist, copied here by the release build.
//
//go:embed dist/main.mjs
var dist embed.FS

func init() {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	embedded = sub
}
