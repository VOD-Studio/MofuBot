package protocol

import "time"

// LinksRequest 询问一个网站用户能在哪些平台绑定账号。
type LinksRequest struct {
	// UserID 与身份令牌的 sub 相同，由网站按登录状态填写，不要使用页面传来的编号。
	UserID string `json:"user_id"`
}

// LinkChannels 是 LinksRequest 的结果。
type LinkChannels struct {
	Channels []LinkChannel `json:"channels"`
}

// LinkChannel 是其他聊天平台上的一个机器人。
type LinkChannel struct {
	ID string `json:"id"`
	// Kind 例如 telegram、qq，Platform 是给人看的名称。
	Kind     string `json:"kind"`
	Platform string `json:"platform"`
	// Name 和 Avatar 是在那里接待的机器人，各个平台可能不同。Avatar 是 data URL 或 https 地址，可能为空。
	Name   string `json:"name"`
	Avatar string `json:"avatar,omitempty"`
	// Available 表示现在能绑定。没有连上或不回复私聊时为假。
	Available bool `json:"available"`
	// Links 是这个用户在这里已经绑定的账号。
	Links []LinkedAccount `json:"links"`
}

// LinkedAccount 是绑定到网站用户的一个平台账号。
type LinkedAccount struct {
	// Person 是平台上的编号，解除绑定时使用。
	Person string `json:"person"`
	Name   string `json:"name"`
	// Handle 是平台上的用户名，不含 @，可能为空。
	Handle    string    `json:"handle,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// StartLink 为网站用户开始一次绑定。
type StartLink struct {
	UserID string `json:"user_id"`
	// UserName 会在平台上显示给用户核对。
	UserName string `json:"user_name"`
	// Channel 是 LinkChannel 的 ID。
	Channel string `json:"channel"`
}

// LinkStarted 是 StartLink 的结果。用户在平台上确认以后才算绑好。
type LinkStarted struct {
	// URL 打开平台上和机器人的私聊，不支持的平台为空，这时请用户复制 Text，私聊发给机器人。
	URL string `json:"url,omitempty"`
	// Text 只能使用一次，不要显示给其他人。
	Text      string    `json:"text"`
	ExpiresAt time.Time `json:"expires_at"`
}

// RemoveLink 解除网站用户的一个绑定。
type RemoveLink struct {
	UserID  string `json:"user_id"`
	Channel string `json:"channel"`
	Person  string `json:"person"`
}
