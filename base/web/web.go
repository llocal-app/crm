// Package web holds the shared screens: an app compiles its own copy of them, which base/copies
// writes and holds identical.
package web

import "embed"

//go:embed *.ts */*
var Files embed.FS
