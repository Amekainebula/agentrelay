// Package webassets exposes the same interaction logic to both WebViews.
package webassets

import _ "embed"

//go:embed assets/interaction.js
var InteractionJS string
