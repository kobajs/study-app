// Package starter bundles the starter catalog that new users can import
// (POST /catalog/starter). starter.json is written by catalog/build.py: the
// interview-prep catalog without links that need a paid account.
package starter

import _ "embed"

//go:embed starter.json
var JSON []byte
