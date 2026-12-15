package simpleai

import _ "embed"

// Doc is this service's README, embedded so the binary can print its own
// documentation (`--docs`, `sakumock docs simpleai`).
//
//go:embed README.md
var Doc string
