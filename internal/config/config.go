// Package config 读取启动配置。
//
// 这里只放启动前必须确定的内容；模型、人设等运行期设置保存在数据库，由后台修改。
package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/VOD-Studio/mofubot/internal/logs"
)

// defaultPriceTable 是社区维护的公开价目表，按美元标价。
const defaultPriceTable = "https://raw.githubusercontent.com/BerriAI/litellm/main/model_prices_and_context_window.json"

// defaultReleasesURL 是官方发布接口地址，用于检查新版本。
const defaultReleasesURL = "https://api.github.com/repos/VOD-Studio/MofuBot/releases?per_page=20"

// defaultPluginMemory 要足够大：以前没有限制，正常的插件不能因为升级而停下。
const defaultPluginMemory = 1024

// Config 是启动配置。
type Config struct {
	Addr    string
	DataDir string
	// AdminToken 是后台登录凭据。
	AdminToken string
	// SecretKey 用于加密保存在数据库中的第三方密钥。
	SecretKey []byte
	// Sites 是预先约定密钥的站点，键为名称。
	Sites map[string]string
	// TrustProxy 表示服务只能通过可信的反向代理访问。
	TrustProxy bool
	// StickerKit 是默认使用的在线表情套组，管理员可以在后台更换。
	StickerKit string
	// CoverURL 是和 MofuBot 一起部署的翻唱服务的地址，第一次连上时自动添加，之后由后台管理。
	CoverURL string
	// PublicURL 是别人打开 MofuBot 用的网址，不以 / 结尾。机器人在聊天平台上用它给出应用的链接。
	PublicURL string
	// PluginBundle 是自带插件所在的文件夹，由镜像设置。
	PluginBundle string
	// PluginMemory 是一个插件最多占用的内存，单位 MB，0 表示不限。
	PluginMemory int
	// PriceTable 是公开价目表的地址，为空时不查模型价格。
	PriceTable string
	// ReleasesURL 是检查新版本的发布列表地址，为空时不检查更新。
	ReleasesURL string
	// UpdaterURL 是可选的外部更新器地址，不以 / 结尾；留空时后台只提示更新，不直接触发升级。
	UpdaterURL string
	// UpdaterToken 是访问外部更新器时携带的 Bearer 凭据。
	UpdaterToken string
	// Version 由主程序填写，插件可以据此判断兼容性。
	Version string
	// Build 是构建时的提交，本地构建时为空。
	Build string
	// Logs 保存运行日志。
	Logs *logs.Keeper
}

// Load 从环境变量读取配置。getenv 便于测试替换。
func Load(getenv func(string) string) (*Config, error) {
	c := &Config{Addr: getenv("MOFUBOT_ADDR"), DataDir: getenv("MOFUBOT_DATA_DIR"), Sites: map[string]string{}, StickerKit: getenv("MOFUBOT_STICKER_KIT"), CoverURL: getenv("MOFUBOT_COVER_URL"), PluginBundle: getenv("MOFUBOT_PLUGIN_BUNDLE"), TrustProxy: getenv("MOFUBOT_TRUST_PROXY") == "1", UpdaterToken: strings.TrimSpace(getenv("MOFUBOT_UPDATER_TOKEN"))}
	if c.PublicURL = strings.TrimRight(getenv("MOFUBOT_PUBLIC_URL"), "/"); c.PublicURL != "" {
		if u, err := url.Parse(c.PublicURL); err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" || u.RawQuery+u.Fragment != "" {
			return nil, errors.New("MOFUBOT_PUBLIC_URL 要写成 https://mofu.example.com 这样的网址")
		}
	}
	c.PluginMemory = defaultPluginMemory
	if v := getenv("MOFUBOT_PLUGIN_MEMORY"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 0 && n < 64 {
			return nil, errors.New("MOFUBOT_PLUGIN_MEMORY 是以 MB 为单位的整数，最少 64，0 表示不限")
		}
		c.PluginMemory = n
	}
	switch table := getenv("MOFUBOT_PRICE_TABLE"); table {
	case "":
		c.PriceTable = defaultPriceTable
	case "off":
	default:
		c.PriceTable = table
	}
	switch feed := strings.TrimSpace(getenv("MOFUBOT_RELEASES_URL")); feed {
	case "":
		c.ReleasesURL = defaultReleasesURL
	case "off":
	default:
		if u, err := url.Parse(feed); err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
			return nil, errors.New("MOFUBOT_RELEASES_URL 要写成有效的 http 或 https 地址，或设为 off")
		}
		c.ReleasesURL = feed
	}
	if c.UpdaterURL = strings.TrimRight(strings.TrimSpace(getenv("MOFUBOT_UPDATER_URL")), "/"); c.UpdaterURL != "" {
		if u, err := url.Parse(c.UpdaterURL); err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" || u.RawQuery+u.Fragment != "" {
			return nil, errors.New("MOFUBOT_UPDATER_URL 要写成 http://mofubot-updater:8791 这样的网址")
		}
	}
	if c.Addr == "" {
		c.Addr = ":8787"
	}
	if c.DataDir == "" {
		c.DataDir = "data"
	}
	if err := os.MkdirAll(c.DataDir, 0o700); err != nil {
		return nil, fmt.Errorf("创建数据目录: %w", err)
	}
	c.Logs = &logs.Keeper{Dir: filepath.Join(c.DataDir, "logs")}
	var err error
	if c.AdminToken, err = secret(getenv("MOFUBOT_ADMIN_TOKEN"), c.DataDir, "admin-token"); err != nil {
		return nil, err
	}
	if len(c.AdminToken) < 16 {
		return nil, errors.New("MOFUBOT_ADMIN_TOKEN 至少 16 个字符")
	}
	key, err := secret(getenv("MOFUBOT_SECRET_KEY"), c.DataDir, "secret-key")
	if err != nil {
		return nil, err
	}
	if c.SecretKey, err = hex.DecodeString(key); err != nil || len(c.SecretKey) != 32 {
		return nil, errors.New("MOFUBOT_SECRET_KEY 必须是 64 位十六进制字符")
	}
	for item := range strings.SplitSeq(getenv("MOFUBOT_SITES"), ",") {
		if item = strings.TrimSpace(item); item == "" {
			continue
		}
		name, siteKey, ok := strings.Cut(item, "=")
		if !ok || strings.TrimSpace(name) == "" {
			return nil, errors.New("MOFUBOT_SITES 格式应为 名称=密钥，多个站点用逗号分隔")
		}
		c.Sites[strings.TrimSpace(name)] = strings.TrimSpace(siteKey)
	}
	return c, nil
}

// secret 优先使用环境变量，其次读取数据目录中的文件，都没有时生成并保存。
func secret(value, dir, name string) (string, error) {
	if value != "" {
		return value, nil
	}
	path := filepath.Join(dir, name)
	raw, err := os.ReadFile(path)
	if err == nil {
		return strings.TrimSpace(string(raw)), nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	value = hex.EncodeToString(b)
	return value, os.WriteFile(path, []byte(value+"\n"), 0o600)
}
