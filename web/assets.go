package web

import "embed"

//go:embed index.html app.js environments.js style.css environments.css
var Assets embed.FS
