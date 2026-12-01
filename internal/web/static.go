package web

import "embed"

// staticFS holds the embedded UI assets.
//
//go:embed static/*
var staticFS embed.FS
