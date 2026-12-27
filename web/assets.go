package web

import "embed"

//go:embed index.html app.js environments.js style.css environments.css wiki-reader.js wiki-reader.css
var Assets embed.FS
