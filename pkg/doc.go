// Package pkg is the root of this repository's reusable libraries: storage,
// eventbus, configschema, mediamime, imghash, videoframe and vlm. Packages
// under pkg/ must not import anything under internal/, so they stay usable
// outside tag_file. layering_test.go enforces that rule.
package pkg
