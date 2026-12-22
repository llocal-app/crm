package web

import "embed"

//go:embed *.ts */*
var Files embed.FS
