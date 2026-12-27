package app

import (
	"context"
	"errors"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/chat"
	"github.com/VOD-Studio/mofubot/internal/plugin"
	"github.com/VOD-Studio/mofubot/internal/site"
)

// outlet 实现 plugin.Outlet。
type outlet struct {
	assistant *assistant.Assistant
	chat      *chat.Service
	sites     *site.Service
}

func (o outlet) Post(ctx context.Context, siteID, roomID, text string) error {
	current, err := o.sites.Get(ctx, siteID)
	if err != nil {
		return err
	}
	if err = o.chat.Post(ctx, current, roomID, text); errors.Is(err, chat.ErrAway) {
		return plugin.ErrAway
	}
	return err
}

func (o outlet) Write(ctx context.Context, siteID, owner, conversationID, text string) (string, error) {
	if o.assistant.Active(conversationID) != nil {
		return "", plugin.ErrAway
	}
	return o.assistant.Notify(ctx, siteID, owner, conversationID, text)
}
