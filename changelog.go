// Package mofubot 内嵌随程序发布的更新日志，版本号也以它为准。
package mofubot

import (
	"embed"

	"github.com/VOD-Studio/mofubot/internal/changelog"
)

//go:embed all:changelog
var files embed.FS

// Changelog 是按版本从新到旧合并的更新说明。
var Changelog, version = loadChangelog()

func loadChangelog() (string, string) {
	list, err := changelog.Read(files)
	if err != nil {
		panic(err)
	}
	return changelog.Markdown(list), list[0].Version
}

// Version 返回随本次构建发布的版本号。
func Version() string { return version }
