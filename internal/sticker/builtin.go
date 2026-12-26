package sticker

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"slices"
)

// 随程序附带的表情，每个来源自成一组，与目录同名。
const (
	SourceBuiltin = "builtin"
	// SourceMofu 是默认人设的贴纸，人设里按这个名字绑定。
	SourceMofu = "mofu"
)

// bundled 是全部随程序附带的来源。
var bundled = []string{SourceBuiltin, SourceMofu}

const builtinKey = "sticker_builtin"

//go:embed builtin mofu
var builtin embed.FS

// InstallBuiltin 把还没有装过的内置表情加入表情库，直接可用。
// 装过的文件名会记下来，管理员删除或修改后重启不会恢复。
func (s *Service) InstallBuiltin(ctx context.Context) error {
	var installed []string
	if err := s.db.Setting(ctx, builtinKey, &installed); err != nil {
		return err
	}
	for _, source := range bundled {
		if err := s.installBundled(ctx, source, &installed); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) installBundled(ctx context.Context, source string, installed *[]string) error {
	raw, err := builtin.ReadFile(source + "/index.json")
	if err != nil {
		return err
	}
	var list []struct {
		File        string   `json:"file"`
		Description string   `json:"description"`
		Emotions    []string `json:"emotions"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return err
	}
	for _, item := range list {
		// 最早只有一组，记下的文件名不带目录。
		name := item.File
		if source != SourceBuiltin {
			name = source + "/" + item.File
		}
		if slices.Contains(*installed, name) {
			continue
		}
		data, err := builtin.ReadFile(source + "/" + item.File)
		if err != nil {
			return err
		}
		if _, err := s.install(ctx, data, source, Sticker{Description: item.Description, Emotions: item.Emotions, Status: StatusApproved}); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		*installed = append(*installed, name)
		if err := s.db.SetSetting(ctx, builtinKey, *installed); err != nil {
			return err
		}
	}
	return nil
}
