// Package static embeds the compiled CSS and vendored JS so the server ships
// as a single binary.
package static

import "embed"

//go:embed css/app.css js/htmx.min.js
var FS embed.FS
