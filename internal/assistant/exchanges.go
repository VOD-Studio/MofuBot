package assistant

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/VOD-Studio/mofubot/internal/knowledge"
)

// Exchanges 只看同一人和当前角色在可见上下文中的完整往返。提示里只给位置，
// 不把对话内容拼进规则，也不把相似度或聊天次数当作亲密程度。
type Exchanges struct {
	Current            string
	turns              int
	lastAsk, lastReply string
	query, echo        []string
	best, related      int // related 为聊天记录行号；无行号的窗口用负数表示倒数第几轮。
	lookedBack         bool
}

// 限于短句，各处的聊天记录都能显示全文。长文仍留在对话中供正常追问或复述。
const exchangeLimit = 256

func exchangeTerms(text, previous string) []string {
	if utf8.RuneCountInString(text) > exchangeLimit {
		return nil
	}
	return slices.DeleteFunc(knowledge.Terms(text), func(s string) bool {
		return utf8.RuneCountInString(s) < 2 || strings.Contains(previous, s)
	})
}

// 相邻双字能接成同一段原话（如「白鹡」「鹡鸰」），比两处零散的重合更可信。
func overlapScore(text string, terms []string) int {
	score, end := 0, 0
	for _, term := range terms {
		start := strings.Index(text, term)
		if start < 0 {
			continue
		}
		score++
		if start < end && start+len(term) > end {
			score++
		}
		end = start + len(term)
	}
	return score
}

// Add 由近到远加入一轮。line 是对方发言的序号，没有序号时传 0。
func (e *Exchanges) Add(line int, ask, reply string) {
	e.turns++
	if e.turns == 1 {
		e.lastAsk, e.lastReply = ask, reply
		return
	}
	if e.lookedBack {
		return
	}
	if e.turns == 2 {
		// 上一问已经提到的词属于自然接话，不据此找旧事或判定主动回忆。
		previous := strings.ToLower(e.lastAsk)
		e.query = exchangeTerms(e.Current, previous)
		e.echo = exchangeTerms(e.lastReply, previous)
	}
	if utf8.RuneCountInString(ask) > exchangeLimit {
		return
	}
	ask = strings.ToLower(ask)
	if overlapScore(ask, e.echo) >= 3 {
		// 不能仅因两个零散短词相同，就把确认办事结果当成主动翻旧事。
		e.lookedBack, e.related = true, 0
		return
	}
	if hits := overlapScore(ask, e.query); hits > e.best {
		e.best, e.related = hits, line
		if line == 0 {
			e.related = -e.turns
		}
	} else if hits == e.best {
		e.related = 0
	}
}

// Note 只影响主动闲聊，不能阻止本人追问旧事或要求复述。
func (e *Exchanges) Note() string {
	switch {
	case e.turns == 0:
		return "这里还没有能确认的往返。除本人明确的约定外，别套用熟人之间的称呼、玩笑或往事。"
	case e.turns <= 2:
		return "才聊了几句，顺着眼前这件事说，不要急着串起每个话题或套近乎。"
	case e.lookedBack:
		return "上句可能带过前文。除非对方主动问起或正事需要，这次只说眼前的新鲜处，不再回顾或对比。"
	case e.related == 0:
		return "聊过几回了。熟悉可以是少点客套，换话题别硬找旧事。对照你上次遇到同类话时的反应，换个落点。"
	}
	var where string
	if e.related > 0 {
		where = fmt.Sprintf("第 %d 条", e.related)
	} else {
		where = fmt.Sprintf("倒数第 %d 轮", -e.related)
	}
	return where + "用词有点像，不一定相关。若是同件事有后续或同一种意外又发生，闲聊时顺口捎上一个那次的细节，让对方听出来就好，不复述两次经过。若只是同类反应，就换种接法。无关、私密、已更正或叫停的内容不提，正事照要求办。"
}
