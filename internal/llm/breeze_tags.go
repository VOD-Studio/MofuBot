package llm

import (
	"regexp"
	"slices"
	"strings"
)

// breezeTags 收录 Breeze Blue 官方多语言 Audio Tags 映射（按 ISO 639-1 语言分表）。
// 英文使用圆括号 (...)，其他支持语言使用方括号 [...]；未收录语言绝不自行翻译或混用括号。
var breezeTags = map[string]map[string]string{
	"zh": {
		"laugh":        "[笑]",
		"chuckle":      "[轻笑]",
		"giggle":       "[咯咯笑]",
		"sigh":         "[叹气]",
		"whisper":      "[耳语]",
		"pause":        "[停顿]",
		"inhale":       "[吸气]",
		"exhale":       "[呼气]",
		"gasp":         "[惊呼]",
		"cough":        "[咳嗽]",
		"sniff":        "[吸鼻子]",
		"clear_throat": "[清嗓]",
		"yawn":         "[打哈欠]",
		"sneeze":       "[打喷嚏]",
		"snort":        "[哼鼻子]",
		"sing":         "[唱歌]",
		"hum":          "[哼歌]",
	},
	"en": {
		"laugh":        "(laughs)",
		"chuckle":      "(chuckles)",
		"giggle":       "(giggles)",
		"sigh":         "(sighs)",
		"whisper":      "(whispers)",
		"pause":        "(pause)",
		"inhale":       "(inhales)",
		"exhale":       "(exhales)",
		"gasp":         "(gasps)",
		"cough":        "(coughs)",
		"sniff":        "(sniffs)",
		"clear_throat": "(clears throat)",
		"yawn":         "(yawns)",
		"sneeze":       "(sneezes)",
		"snort":        "(snorts)",
		"sing":         "(singing)",
		"hum":          "(humming)",
	},
	"ja": {
		"laugh":        "[笑い]",
		"chuckle":      "[含み笑い]",
		"giggle":       "[くすくす笑い]",
		"sigh":         "[ため息]",
		"whisper":      "[ささやき]",
		"pause":        "[間]",
		"inhale":       "[息を吸う]",
		"exhale":       "[息を吐く]",
		"gasp":         "[息をのむ]",
		"cough":        "[咳]",
		"sniff":        "[鼻をすする]",
		"clear_throat": "[咳払い]",
		"yawn":         "[あくび]",
		"sneeze":       "[くしゃみ]",
		"snort":        "[鼻を鳴らす]",
		"sing":         "[歌う]",
		"hum":          "[鼻歌]",
	},
	"ko": {
		"laugh":        "[웃음]",
		"chuckle":      "[가벼운 웃음]",
		"giggle":       "[킥킥거림]",
		"sigh":         "[한숨]",
		"whisper":      "[속삭임]",
		"pause":        "[일시 정지]",
		"inhale":       "[들숨]",
		"exhale":       "[날숨]",
		"gasp":         "[헉]",
		"cough":        "[기침]",
		"sniff":        "[훌쩍임]",
		"clear_throat": "[헛기침]",
		"yawn":         "[하품]",
		"sneeze":       "[재채기]",
		"snort":        "[코웃음]",
		"sing":         "[노래]",
		"hum":          "[콧노래]",
	},
	"fr": {
		"laugh": "[rire]", "chuckle": "[petit rire]", "giggle": "[gloussement]",
		"sigh": "[soupir]", "whisper": "[chuchotement]", "pause": "[pause]",
		"inhale": "[inspiration]", "exhale": "[expiration]", "gasp": "[inspiration brusque]",
		"cough": "[toux]", "sniff": "[reniflement]", "clear_throat": "[raclement de gorge]",
		"yawn": "[bâillement]", "sneeze": "[éternuement]", "snort": "[reniflement bruyant]",
		"sing": "[chant]", "hum": "[fredonnement]",
	},
	"de": {
		"laugh": "[lacht]", "chuckle": "[lacht leise]", "giggle": "[kichert]",
		"sigh": "[seufzt]", "whisper": "[flüstert]", "pause": "[pausiert]",
		"inhale": "[atmet tief ein]", "exhale": "[atmet aus]", "gasp": "[schnappt nach luft]",
		"cough": "[hustet]", "sniff": "[schnieft]", "clear_throat": "[räuspert sich]",
		"yawn": "[gähnt]", "sneeze": "[niest]", "snort": "[prustet]",
		"sing": "[singt]", "hum": "[summt]",
	},
	"es": {
		"laugh": "[risas]", "chuckle": "[risita]", "giggle": "[risita nerviosa]",
		"sigh": "[suspirando]", "whisper": "[susurra]", "pause": "[pausa]",
		"inhale": "[inspira]", "exhale": "[exhala]", "gasp": "[jadea]",
		"cough": "[tos]", "sniff": "[sorbe por la nariz]", "clear_throat": "[carraspeo]",
		"yawn": "[bosteza]", "sneeze": "[estornuda]", "snort": "[resopla]",
		"sing": "[cantando]", "hum": "[tararea]",
	},
	"it": {
		"laugh": "[ride]", "chuckle": "[ridacchia]", "giggle": "[risatina]",
		"sigh": "[sospira]", "whisper": "[sussurra]", "pause": "[pausa]",
		"inhale": "[prende fiato]", "exhale": "[espira]", "gasp": "[sussulta]",
		"cough": "[tossisce]", "sniff": "[tira su col naso]", "clear_throat": "[schiarisce la voce]",
		"yawn": "[sbadiglia]", "sneeze": "[starnutisce]", "snort": "[sbuffa]",
		"sing": "[canta]", "hum": "[canticchia]",
	},
	"pt": {
		"laugh": "[riso]", "chuckle": "[riso leve]", "giggle": "[risadinha]",
		"sigh": "[suspiro]", "whisper": "[sussurro]", "pause": "[pausa]",
		"inhale": "[inspiração]", "exhale": "[expiração]", "gasp": "[arquejo]",
		"cough": "[tosse]", "sniff": "[fungada]", "clear_throat": "[pigarro]",
		"yawn": "[bocejo]", "sneeze": "[espirro]", "snort": "[bufada]",
		"sing": "[cantando]", "hum": "[cantarolando]",
	},
	"ru": {
		"laugh": "[смеется]", "chuckle": "[смешок]", "giggle": "[хихикает]",
		"sigh": "[вздыхает]", "whisper": "[шепотом]", "pause": "[пауза]",
		"inhale": "[с шумом вдыхает]", "exhale": "[выдыхает]", "gasp": "[ахает]",
		"cough": "[кашляет]", "sniff": "[шмыгает носом]", "clear_throat": "[прочищает горло]",
		"yawn": "[зевает]", "sneeze": "[чихает]", "snort": "[фыркает]",
		"sing": "[поет]", "hum": "[напевает]",
	},
}

// BreezeTag 返回规范声音事件在指定语言下的官方 Breeze Blue 标签，不支持时返回空。
func BreezeTag(lang, kind string) string {
	table := breezeTags[NormalizeLang(lang)]
	if table == nil {
		return ""
	}
	return table[strings.ToLower(strings.TrimSpace(kind))]
}

// FormatBreezeTaggedText 仅用于出站 Breeze Blue TTS 请求体，把已校验的声音事件和轻唱/哼歌形态拼入副本。
// 调用方保存进记录和历史的正文始终是 cleanText，绝不回写此结果。
func FormatBreezeTaggedText(cleanText, lang string, events []SpeechEvent, performance string) (string, []string) {
	text := strings.TrimSpace(cleanText)
	if text == "" {
		return "", nil
	}
	lang = NormalizeLang(lang)
	var applied []string

	switch performance {
	case "hum", "short_sing":
		kind := "hum"
		if performance == "short_sing" {
			kind = "sing"
		}
		if tag := BreezeTag(lang, kind); tag != "" {
			return tagLines(lang, tag, text), []string{tag}
		}
		return text, nil
	}

	// 常规对话最多注入 1 个非语音事件，防止过度堆砌。
	for _, ev := range events {
		tag := BreezeTag(lang, ev.Kind)
		if tag == "" {
			continue
		}
		switch ev.Position {
		case "end":
			text = joinTagEnd(lang, text, tag)
		case "before":
			if ev.Anchor != "" && strings.Contains(text, ev.Anchor) {
				if lang == "en" {
					text = strings.Replace(text, ev.Anchor, tag+" "+ev.Anchor, 1)
				} else {
					text = strings.Replace(text, ev.Anchor, tag+ev.Anchor, 1)
				}
			} else {
				text = joinTagStart(lang, tag, text)
			}
		default:
			text = joinTagStart(lang, tag, text)
		}
		applied = append(applied, tag)
		break
	}
	return text, applied
}

// tagLines 在每一行前都放上标签。标签只作用在它所在的位置，只放开头时后面几句会变回朗读。
func tagLines(lang, tag, text string) string {
	var lines []string
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, joinTagStart(lang, tag, line))
		}
	}
	return strings.Join(lines, "\n")
}

func joinTagStart(lang, tag, text string) string {
	if lang == "en" {
		return tag + " " + text
	}
	return tag + text
}

func joinTagEnd(lang, text, tag string) string {
	if lang == "en" {
		return text + " " + tag
	}
	return text + tag
}

// untrustedAudioTagSet 收集所有已知音频控制标签正文，防止用户输入或模型文本注入任意供应商控制标签。
var untrustedAudioTagSet = buildUntrustedTagSet()

func buildUntrustedTagSet() map[string]bool {
	set := map[string]bool{}
	for _, table := range breezeTags {
		for _, raw := range table {
			inner := strings.TrimSpace(strings.Trim(raw, "[]()"))
			if inner != "" {
				set[strings.ToLower(inner)] = true
			}
		}
	}
	// 补充常见非官方变体与 Breeze 全量 34 种英文动作词形。
	extras := []string{
		"清嗓子", "哭", "哭泣", "抽泣", "啜泣", "呜咽", "呻吟", "喘气", "重呼吸",
		"大喊", "呐喊", "尖叫", "口吃", "结巴", "咂嘴", "咂舌", "打嗝", "吞咽", "咽口水",
		"干呕", "咕哝", "嗤笑", "冷笑", "轻咳", "低语", "笑声", "停顿一下",
		"laugh", "laughs", "laughing", "chuckle", "chuckles", "chuckling", "giggle", "giggles",
		"cry", "crying", "sob", "sobs", "whimper", "whimpers", "groan", "groans", "moan", "moans",
		"sigh", "sighs", "sighing", "gasp", "gasps", "inhale", "inhales", "exhale", "exhales",
		"breathe heavily", "breathing heavily", "whisper", "whispers", "whispering",
		"shout", "shouts", "scream", "screams", "sing", "singing", "hum", "humming",
		"stutter", "stutters", "pause", "pauses", "clear throat", "clears throat",
		"cough", "coughs", "coughing", "sniff", "sniffs", "sniffle", "sniffles",
		"lip smack", "smacks lips", "click tongue", "clicks tongue",
		"yawn", "yawns", "yawning", "sneeze", "sneezes", "hiccup", "hiccups",
		"burp", "burps", "gulp", "gulps", "gag", "gags", "grunt", "grunts",
		"scoff", "scoffs", "snort", "snorts",
	}
	for _, e := range extras {
		set[strings.ToLower(e)] = true
	}
	return set
}

var (
	bracketToken = regexp.MustCompile(`[\[\(［（]([^\]\)］）]{1,36})[\]\)］）]`)
	multiSpace   = regexp.MustCompile(`[ \t]{2,}`)
)

// SanitizeSpeechText 剥离文本中可能混入的供应商音频控制标签，同时保留普通括号内容（如“（周五）”“(100元)”）。
func SanitizeSpeechText(text string) string {
	cleaned := bracketToken.ReplaceAllStringFunc(text, func(match string) string {
		sub := bracketToken.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		inner := strings.ToLower(strings.TrimSpace(sub[1]))
		if untrustedAudioTagSet[inner] {
			return " "
		}
		return match
	})
	cleaned = multiSpace.ReplaceAllString(cleaned, " ")
	return strings.TrimSpace(cleaned)
}

// langAllowed 判断目标语言是否在模型声明的支持语言列表中；列表为空表示未限定。
func langAllowed(langs []string, lang string) bool {
	if len(langs) == 0 || lang == "" {
		return true
	}
	target := NormalizeLang(lang)
	return slices.ContainsFunc(langs, func(v string) bool {
		return NormalizeLang(v) == target
	})
}
