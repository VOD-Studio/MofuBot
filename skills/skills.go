// Package skills 收录随程序提供的技能，原文件也可以单独使用。
package skills

import _ "embed"

//go:embed mofubot-persona/SKILL.md
var persona string

// Persona 返回后台编写人设和对话中使用的同一份技能。
func Persona() string { return persona }
