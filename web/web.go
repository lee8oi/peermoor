// Package web embeds the browser client's static files (design
// master-design.md §6.1, §6.7): one go:embed of the three web/ files,
// no runtime filesystem reads. The transport's plain-HTTP handler
// serves them alongside GET /ws.
package web

import "embed"

// FS holds index.html, app.js and style.css — the complete slice
// file list of §6.7. Nothing else lives in this package.
//
//go:embed index.html app.js style.css
var FS embed.FS
