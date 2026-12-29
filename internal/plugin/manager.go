// Package plugin 安装并运行插件，把它们的能力接入对话。
//
// 插件是独立进程，崩溃不会影响 MofuBot。但它与 MofuBot 使用同一个系统用户运行，
// 不是安全沙箱：安装插件等于信任它的作者，因此只有后台管理员可以安装。
package plugin

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/knowledge"
	"github.com/VOD-Studio/mofubot/internal/llm"
	"github.com/VOD-Studio/mofubot/internal/logs"
	"github.com/VOD-Studio/mofubot/internal/models"
	"github.com/VOD-Studio/mofubot/internal/mood"
	"github.com/VOD-Studio/mofubot/internal/persona"
	"github.com/VOD-Studio/mofubot/internal/pluginstore"
	"github.com/VOD-Studio/mofubot/internal/rpc"
	"github.com/VOD-Studio/mofubot/internal/secret"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

// MaxArchive 是安装包的大小上限。
const MaxArchive = 128 << 20

// ErrInvalid 表示插件包或设置不合法。
var ErrInvalid = errors.New("插件无效")

// refusal 是说给看界面的人的原因，归在 ErrInvalid 里，但不带“插件无效”：这时不对的是他填的内容。
type refusal string

func (r refusal) Error() string        { return string(r) }
func (r refusal) Is(target error) bool { return target == ErrInvalid }

// 插件状态。
const (
	StateStopped  = "stopped"
	StateStarting = "starting"
	StateRunning  = "running"
	StateFailed   = "failed"
)

// maxFailures 是连续启动失败的次数上限，之后需要在后台手动重启。
const maxFailures = 5

// Settings 是插件在后台的设置。
type Settings struct {
	Enabled bool `json:"enabled"`
	assistant.Audience
	// Config 是配置项的值。secret 读取时不返回；写入空字符串表示不修改，"-" 表示清除。
	Config map[string]any `json:"config"`
	// AutoUpdate 有新版时自己更新，换回旧版后关闭。Beta 表示更新和版本列表里包括测试版。
	AutoUpdate bool `json:"auto_update"`
	Beta       bool `json:"beta"`
	// Granted 是管理员给了的可选权限，保存时为空表示不改。
	Granted []string `json:"granted"`
}

// View 是后台看到的插件。
type View struct {
	Manifest plugin.Manifest `json:"manifest"`
	// Source 是安装来源：Bundled、Uploaded 或目录地址，空表示不知道。
	Source       string              `json:"source"`
	Settings     Settings            `json:"settings"`
	State        string              `json:"state"`
	Error        string              `json:"error,omitempty"`
	Secrets      []string            `json:"secrets"`
	Capabilities plugin.Capabilities `json:"capabilities"`
	// Setback 是上一次升级没有成功的原因，没有时为空。
	Setback *Setback `json:"setback,omitempty"`
}

type instance struct {
	manifest *plugin.Manifest
	source   string
	settings Settings
	logs     *logs.Buffer
	// caps 是上次启动时提供的能力，没有启动过时取安装包里写的，停用后也能查看用法。
	caps plugin.Capabilities

	state   string
	err     string
	process *process
	// cancel 停止守护循环，stopped 在循环完全退出后关闭。
	cancel  context.CancelFunc
	stopped chan struct{}
	// first 在第一次尝试启动有了结果后关闭，之后 firstErr 才能读，成功时为空。
	first    chan struct{}
	firstErr error
	// migrating 表示插件正在更新数据格式。
	migrating bool
	setback   *Setback
	restarts  int
	latencies []int64
}

// Manager 管理全部插件。
type Manager struct {
	Models    *models.Service
	Knowledge *knowledge.Index
	Moods     *mood.Service
	Personas  *persona.Service
	Version   string
	// Bundle 是自带插件所在的文件夹，可以为空。
	Bundle string
	// TrustedCatalogs 供测试补充视为官方目录的地址，默认已包含 OfficialCatalog。
	TrustedCatalogs []string
	// MarketAge 是插件目录读到以后保留多久，免得每次打开后台都去读。
	MarketAge time.Duration
	// Render 把 HTML 渲染成 JPEG。
	Render func(ctx context.Context, html string, width int) ([]byte, error)
	// Link 给出能打开应用的网址，没有时插件要不到。
	Link func(ctx context.Context, id string, u plugin.UIInfo, to plugin.Route, who plugin.Scope) (string, error)
	// Memory 是一个插件最多占用的内存，单位 MB，0 表示不限。
	Memory int
	// Rooms 是聊天平台上的聊天室，History 读取聊过的话，没有接入时为空。
	Rooms   Rooms
	History History
	// Data 保存插件的数据。
	Data *pluginstore.Store

	db   *store.DB
	box  *secret.Box
	dir  string
	data string
	// logs 是各个插件的日志所在的文件夹。
	logs string

	// change 让安装、设置与停止依次执行；mu 只保护内存状态。
	change  sync.Mutex
	mu      sync.Mutex
	items   map[string]*instance
	streams map[string]func(llm.Delta)
	calls   map[string]activeCall
	// held 是插件延长了的调用，值用来收回它。
	held    map[string]func()
	screens map[string]*screen
	// asking 是插件和每个人没做完的界面请求数。
	asking  map[string]int
	next    int
	indexes map[string]index
	// off 是各个渠道关掉的插件，见 TurnAt。
	off map[string]map[string]bool
	// platforms 缓存平台账号对应的种类（如 telegram、qq 等），由 platformsMu 保护。
	platformsMu sync.RWMutex
	platforms   map[string]string
	// shelf 是插件带来的界面怎么摆，见 Arrange。
	shelf Shelf
	media *media
	// fetched 是刚看过的安装包，见 Inspect。
	fetched map[string]fetched
	// states 保存各插件命名空间下的活跃角色状态缓存；breakers 记录快路径钩子熔断状态。
	states   map[stateKey]cachedState
	breakers map[string]breaker
	// Delivery 负责将插件主动通知送达聊天室或窗口。
	Delivery Delivery
	// Now 供测试固定时钟，留空时使用 time.Now。
	Now func() time.Time
	// MinScheduleInterval 限制 interval 定时任务的最小间隔，0 表示默认 60 秒。
	MinScheduleInterval time.Duration
	// NotifyPerTargetLimit、NotifyTargetTotalLimit、NotifyPluginLimit 分别是主动通知每日配额，0 使用默认值。
	NotifyPerTargetLimit   int
	NotifyTargetTotalLimit int
	NotifyPluginLimit      int

	eventCh   chan queuedEvent
	eventStop chan struct{}
	eventDone chan struct{}
	eventOnce sync.Once
}

// NewManager 创建插件管理器，插件程序与数据都放在 dataDir 下。
func NewManager(db *store.DB, box *secret.Box, dataDir string, m *models.Service, k *knowledge.Index) (*Manager, error) {
	base, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, err
	}
	mgr := &Manager{Models: m, Knowledge: k, db: db, box: box, dir: filepath.Join(base, "plugins"), data: filepath.Join(base, "plugin-data"), logs: filepath.Join(base, "plugin-logs"), Data: pluginstore.New(filepath.Join(base, "plugin-store")), calls: map[string]activeCall{}, held: map[string]func(){}, screens: map[string]*screen{}, asking: map[string]int{},
		MarketAge: 5 * time.Minute, items: map[string]*instance{}, streams: map[string]func(llm.Delta){}, indexes: map[string]index{}, off: map[string]map[string]bool{}, platforms: map[string]string{}, media: newMedia(filepath.Join(base, "plugin-media")), fetched: map[string]fetched{}, states: map[stateKey]cachedState{}, breakers: map[string]breaker{}}
	mgr.startEvents()
	return mgr, nil
}

// Open 读取已安装的插件并在后台启动已启用的。单个插件损坏不影响其他插件。
func (m *Manager) Open(ctx context.Context) error {
	m.change.Lock()
	defer m.change.Unlock()
	if err := errors.Join(m.readOff(ctx), m.readShelf(ctx), m.readPlatforms(ctx)); err != nil {
		return err
	}
	entries, err := os.ReadDir(m.dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() || !idPattern.MatchString(e.Name()) {
			continue
		}
		manifest, err := readManifest(filepath.Join(m.dir, e.Name()))
		if err != nil || manifest.ID != e.Name() {
			slog.Error("插件无法读取", "plugin", e.Name(), "error", err)
			continue
		}
		s, source, err := m.load(ctx, manifest.ID)
		if err != nil {
			return err
		}
		m.add(manifest, source, s, true)
	}
	return nil
}

// Close 停止全部插件。
func (m *Manager) Close() {
	m.stopEvents()
	m.change.Lock()
	defer m.change.Unlock()
	m.mu.Lock()
	items := slices.Collect(maps.Values(m.items))
	m.mu.Unlock()
	var wg sync.WaitGroup
	for _, i := range items {
		wg.Go(func() { m.stop(i) })
	}
	wg.Wait()
	if err := m.Data.Close(); err != nil {
		slog.Error("关闭插件的数据失败", "error", err)
	}
}

func (m *Manager) load(ctx context.Context, id string) (s Settings, source string, err error) {
	s = Settings{Audience: assistant.Audience{Access: assistant.AccessAll, Sites: []string{}, People: []string{}}, Config: map[string]any{}, Granted: []string{}}
	var sites, people, rooms, config, optional string
	err = m.db.Read.QueryRowContext(ctx, `SELECT enabled, access, sites, people, rooms, config, source, auto_update, beta, granted FROM plugins WHERE id = ?`, id).
		Scan(&s.Enabled, &s.Access, &sites, &people, &rooms, &config, &source, &s.AutoUpdate, &s.Beta, &optional)
	if errors.Is(err, sql.ErrNoRows) {
		return s, "", nil
	}
	if err != nil {
		return s, source, err
	}
	if config, err = m.box.Open(config); err != nil {
		return s, source, fmt.Errorf("读取插件 %s 的配置: %w", id, err)
	}
	if err := errors.Join(json.Unmarshal([]byte(sites), &s.Sites), json.Unmarshal([]byte(people), &s.People), json.Unmarshal([]byte(rooms), &s.Rooms), json.Unmarshal([]byte(optional), &s.Granted)); err != nil {
		return s, source, err
	}
	if config != "" {
		err = json.Unmarshal([]byte(config), &s.Config)
	}
	return s, source, err
}

func (m *Manager) store(ctx context.Context, id, source string, s Settings) error {
	sites, err1 := json.Marshal(s.Sites)
	people, err2 := json.Marshal(s.People)
	rooms, err3 := json.Marshal(s.Rooms)
	optional, err4 := json.Marshal(append([]string{}, s.Granted...))
	config, err := json.Marshal(s.Config)
	if err = errors.Join(err, err1, err2, err3, err4); err != nil {
		return err
	}
	_, err = m.db.Write.ExecContext(ctx, `INSERT INTO plugins (id, enabled, access, sites, people, rooms, config, source, auto_update, beta, granted, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET enabled = excluded.enabled, access = excluded.access, sites = excluded.sites, people = excluded.people, rooms = excluded.rooms, config = excluded.config, source = excluded.source,
			auto_update = excluded.auto_update, beta = excluded.beta, granted = excluded.granted`,
		id, s.Enabled, s.Access, string(sites), string(people), string(rooms), m.box.Seal(string(config)), source, s.AutoUpdate, s.Beta, string(optional), time.Now().Unix())
	return err
}

// add 登记插件，start 为假时先不启动。
func (m *Manager) add(manifest *plugin.Manifest, source string, s Settings, start bool) *instance {
	i := &instance{manifest: manifest, source: source, settings: s, logs: &logs.Buffer{Limit: logLines, Stamp: true, File: filepath.Join(m.logs, manifest.ID+".log")}, state: StateStopped, caps: declared(filepath.Join(m.dir, manifest.ID))}
	m.mu.Lock()
	m.items[manifest.ID] = i
	m.mu.Unlock()
	if s.Enabled && start {
		m.start(i)
	}
	return i
}

func (m *Manager) get(id string) (*instance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if i := m.items[id]; i != nil {
		return i, nil
	}
	return nil, store.ErrNotFound
}

func (m *Manager) set(i *instance, state, message string, p *process) {
	m.mu.Lock()
	i.state, i.err, i.process = state, message, p
	if p != nil {
		i.caps = p.caps
	}
	m.mu.Unlock()
}

// start 启动守护循环。调用方持有 change。
func (m *Manager) start(i *instance) {
	ctx, cancel := context.WithCancel(context.Background())
	i.cancel, i.stopped, i.first = cancel, make(chan struct{}), make(chan struct{})
	m.set(i, StateStarting, "", nil)
	go func() {
		defer close(i.stopped)
		m.supervise(ctx, i)
	}()
}

func (m *Manager) stop(i *instance) {
	if i.cancel == nil {
		m.clearStates(i.manifest.ID)
		return
	}
	i.cancel()
	<-i.stopped
	i.cancel = nil
	m.clearStates(i.manifest.ID)
	m.set(i, StateStopped, "", nil)
}

// supervise 运行插件并在意外退出后重启，间隔逐次加倍。
func (m *Manager) supervise(ctx context.Context, i *instance) {
	id := i.manifest.ID
	defer m.unregister(id)
	defer m.closeScreens(id)
	defer m.clearStates(id)
	failures := 0
	for ctx.Err() == nil {
		m.set(i, StateStarting, "", nil)
		started := time.Now()
		p, err := m.launch(ctx, i)
		if err == nil {
			m.set(i, StateRunning, "", p)
			report(i, nil)
			m.register(i.manifest, p.caps.Models)
			m.emitPluginStarted(id, i.manifest.Version)
			i.logs.Note("已启动，版本 %s", i.manifest.Version)
			watching, rest := context.WithCancel(ctx)
			var wg sync.WaitGroup
			if p.caps.Health {
				wg.Go(func() { m.watchHealth(watching, i, p) })
			}
			select {
			case <-ctx.Done():
				p.stop()
			case <-p.done:
			}
			rest()
			wg.Wait()
			m.releaseAll(id)
			if ctx.Err() != nil {
				m.emitPluginStopped(id, "stopped")
				i.logs.Note("已停止")
				return
			}
			m.clearStates(id)
			m.emitPluginStopped(id, "crashed")
			if err = p.err; err == nil {
				err = errors.New("插件自行退出")
			}
			err = fmt.Errorf("运行中断: %w", err)
		}
		if ctx.Err() != nil {
			return
		}
		if time.Since(started) > time.Minute {
			failures = 0
		}
		failures++
		i.logs.Note("%s", err)
		m.recordError(id, err.Error())
		slog.Warn("插件异常", "plugin", id, "failures", failures, "error", err)
		m.set(i, StateFailed, err.Error(), nil)
		report(i, err)
		if failures >= maxFailures {
			i.logs.Note("连续 %d 次失败，不再自动重启", failures)
			return
		}
		m.mu.Lock()
		i.restarts++
		m.mu.Unlock()
		select {
		case <-ctx.Done():
		case <-time.After(time.Second << (failures - 1)):
		}
	}
}

// report 记下第一次启动的结果，以后的不再管。只在守护循环里调用。
func report(i *instance, err error) {
	select {
	case <-i.first:
	default:
		i.firstErr = err
		close(i.first)
	}
}

// settled 等第一次启动有结果，没有启动成功时返回原因。调用方持有 change，且插件已启用。
func (i *instance) settled() error {
	<-i.first
	return i.firstErr
}

// launch 启动插件。保存的数据格式比清单里的旧时，先留底再让插件更新，没有成功就恢复原样。
func (m *Manager) launch(ctx context.Context, i *instance) (*process, error) {
	id := i.manifest.ID
	params := plugin.InitializeParams{
		Protocol: plugin.ProtocolVersion, Host: "mofubot/" + m.Version, Config: withDefaults(i.manifest, i.settings.Config), DataDir: filepath.Join(m.data, id),
		Features: features, Granted: granted(i.manifest, i.settings.Granted),
	}
	serve := func(ctx context.Context, method string, raw json.RawMessage) (any, error) {
		return m.serve(ctx, i, method, raw)
	}
	run := func(timeout time.Duration) (*process, error) {
		return launch(ctx, filepath.Join(m.dir, id), i.manifest, params, timeout, m.Memory, i.logs, serve)
	}
	from, err := m.Data.Version(ctx, id)
	if err != nil {
		return nil, err
	}
	switch want := i.manifest.DataVersion; {
	case from == want:
		return run(initTimeout)
	case from > want:
		return nil, errors.New("保存的数据是更新的版本留下的，这个版本读不了")
	}
	saved, err := m.Data.Snapshot(ctx, id)
	if err != nil {
		return nil, err
	}
	params.MigrateFrom = &from
	m.migrating(i, true)
	p, err := run(migrateTimeout)
	m.migrating(i, false)
	if err == nil {
		if err = m.Data.SetVersion(ctx, id, i.manifest.DataVersion); err == nil {
			i.logs.Note("数据格式已从版本 %d 更新到 %d", from, i.manifest.DataVersion)
			return p, nil
		}
		p.stop()
	}
	return nil, errors.Join(err, m.Data.Undo(id, saved))
}

func (m *Manager) migrating(i *instance, v bool) {
	m.mu.Lock()
	i.migrating = v
	m.mu.Unlock()
}

func withDefaults(manifest *plugin.Manifest, values map[string]any) map[string]any {
	out := map[string]any{}
	for _, f := range manifest.Config {
		if v, ok := values[f.Key]; ok {
			out[f.Key] = v
		} else if f.Default != nil {
			out[f.Key] = f.Default
		}
	}
	return out
}

// List 按名称列出插件。
func (m *Manager) List() []View {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]View, 0, len(m.items))
	for _, i := range m.items {
		out = append(out, view(i))
	}
	slices.SortFunc(out, func(a, b View) int {
		return strings.Compare(a.Manifest.Name+a.Manifest.ID, b.Manifest.Name+b.Manifest.ID)
	})
	return out
}

func view(i *instance) View {
	v := View{Manifest: *i.manifest, Source: i.source, Settings: i.settings, State: i.state, Error: i.err, Secrets: []string{}, Capabilities: i.caps, Setback: i.setback}
	v.Settings.Config = map[string]any{}
	for _, f := range i.manifest.Config {
		value, ok := i.settings.Config[f.Key]
		switch {
		case !ok:
		case f.Type == "secret":
			v.Secrets = append(v.Secrets, f.Key)
		default:
			v.Settings.Config[f.Key] = value
		}
	}
	return v
}

// Get 返回一个插件。
func (m *Manager) Get(id string) (View, error) {
	i, err := m.get(id)
	if err != nil {
		return View{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return view(i), nil
}

// Logs 返回插件最近的日志。
func (m *Manager) Logs(id string) ([]string, error) {
	i, err := m.get(id)
	if err != nil {
		return nil, err
	}
	return i.logs.Lines(), nil
}

// Install 安装或升级上传的插件。新插件默认停用，由管理员填写配置后启用；升级保留设置与数据。
//
// 换成读不了现有数据的旧版时，要同意换回升级前留的底才安装。
func (m *Manager) Install(ctx context.Context, archive []byte, c Consent) (View, error) {
	return m.install(ctx, wanted{source: Uploaded, restore: c.Restore, granted: c.Granted}, func(dir string) error { return unpack(archive, dir) })
}

// Consent 是管理员安装时同意了什么。
type Consent struct {
	// Restore 同意换回升级前留的底，丢掉之后的记录。
	Restore bool `json:"restore"`
	// Granted 是给了的可选权限，为空时沿用原来的。
	Granted []string `json:"granted"`
}

// wanted 说明要装的是什么。id 和 version 不为空时，安装包里的必须与它们相同。
type wanted struct {
	source, id, version string
	// auto 表示不是管理员点的，新版本有没填的必填配置时先不换，免得停用正在用的插件。
	auto bool
	// restore 表示旧版读不了现在的数据时，换回升级前留的底，之后的记录会丢掉。
	restore bool
	// granted 是管理员给了哪些可选权限，为空时沿用原来的。
	granted []string
}

// install 安装 fill 放进文件夹里的插件。
//
// 标识相同但来源不同的可能是别人写的另一个插件，不能拿到原来的配置和密钥，也不能直接运行。
// 正在运行的插件换版本后启动不了时，程序、设置和数据都换回原来的。
func (m *Manager) install(ctx context.Context, want wanted, fill func(dir string) error) (View, error) {
	m.change.Lock()
	defer m.change.Unlock()
	if err := os.MkdirAll(m.dir, 0o755); err != nil { // #nosec G301 -- 插件程序不含秘密
		return View{}, err
	}
	// 临时目录与目标同在一个文件系统，才能用重命名原子替换。
	temporary, err := os.MkdirTemp(m.dir, ".install-")
	if err != nil {
		return View{}, err
	}
	defer func() { _ = os.RemoveAll(temporary) }()
	fresh := filepath.Join(temporary, "new")
	if err := os.Mkdir(fresh, 0o755); err != nil { // #nosec G301
		return View{}, err
	}
	if err := fill(fresh); err != nil {
		return View{}, err
	}
	manifest, err := readManifest(fresh)
	if err != nil {
		return View{}, err
	}
	if err := want.matches(manifest); err != nil {
		return View{}, err
	}
	if newer(manifest.MinMofuBot, m.Version) {
		return View{}, fmt.Errorf("%w: 这个版本需要 MofuBot %s 或更新的版本", ErrInvalid, manifest.MinMofuBot)
	}
	if err := prepare(fresh, manifest); err != nil {
		return View{}, err
	}
	s, from, err := m.load(ctx, manifest.ID)
	if err != nil {
		return View{}, err
	}
	old, _ := m.get(manifest.ID)
	if !m.sameOrigin(old, from, want.source, manifest.Author) {
		s.Config, s.Enabled, s.AutoUpdate, s.Beta, s.Granted = map[string]any{}, false, false, false, []string{}
	}
	if old != nil && want.auto {
		if list := more(old.manifest, manifest, s.Granted); len(list) > 0 {
			return View{}, fmt.Errorf("%w: 新版要的更多，需要管理员手动更新：%s", ErrInvalid, strings.Join(list, "、"))
		}
	}
	if want.granted != nil {
		s.Granted = want.granted
	}
	s.Granted = allowOptional(manifest, s.Granted)
	stored, err := m.Data.Version(ctx, manifest.ID)
	if err != nil {
		return View{}, err
	}
	backup := ""
	if stored > manifest.DataVersion {
		if backup, err = m.Data.Readable(manifest.ID, manifest.DataVersion); err != nil {
			return View{}, err
		}
		if backup == "" {
			return View{}, fmt.Errorf("%w: 这个版本读不了现在保存的数据，也没有升级前留的底", ErrInvalid)
		}
		if !want.restore {
			return View{}, fmt.Errorf("%w: 这个版本读不了现在保存的数据，要换的话会恢复到升级前，之后的记录会丢掉", ErrInvalid)
		}
	}
	if old != nil && newer(old.manifest.Version, manifest.Version) {
		// 换回旧版说明新版不合用，不能过一会儿又升上去。
		s.AutoUpdate = false
	}
	if err := required(manifest, s.Config); err != nil {
		if want.auto {
			return View{}, err
		}
		// 新版本增加了必填配置，先停用，等管理员补齐。
		s.Enabled = false
	}
	if old == nil && !m.Data.Exists(manifest.ID) && manifest.DataVersion > 0 {
		// 新装的没有旧数据，不用更新格式。
		if err := m.Data.SetVersion(ctx, manifest.ID, manifest.DataVersion); err != nil {
			return View{}, err
		}
	}
	// 换到一半不能停下来，否则程序、设置和数据会对不上。
	ctx = context.WithoutCancel(ctx)
	if err := m.store(ctx, manifest.ID, want.source, s); err != nil {
		return View{}, err
	}
	worked := false
	if old != nil {
		if old.settings.Enabled && old.settled() == nil {
			m.mu.Lock()
			worked = old.state != StateFailed
			m.mu.Unlock()
		}
		m.stop(old)
	}
	target, previous := filepath.Join(m.dir, manifest.ID), filepath.Join(temporary, "old")
	if err := os.Rename(target, previous); err != nil && !errors.Is(err, os.ErrNotExist) {
		return View{}, err
	}
	if err := os.Rename(fresh, target); err != nil {
		return View{}, errors.Join(err, os.Rename(previous, target))
	}
	latest := ""
	if backup != "" {
		if latest, err = m.Data.Snapshot(ctx, manifest.ID); err == nil {
			err = m.Data.Restore(manifest.ID, backup)
		}
	}
	i := m.add(manifest, want.source, s, err == nil)
	if err == nil && worked && s.Enabled {
		err = i.settled()
	}
	if err != nil && worked {
		m.stop(i)
		if latest != "" {
			err = errors.Join(err, m.Data.Undo(manifest.ID, latest))
		}
		if undo := errors.Join(m.store(ctx, manifest.ID, old.source, old.settings), os.RemoveAll(target), os.Rename(previous, target)); undo != nil {
			return View{}, errors.Join(err, undo)
		}
		back := m.add(old.manifest, old.source, old.settings, true)
		m.mu.Lock()
		back.setback = &Setback{Version: manifest.Version, Reason: cause(err), At: time.Now().Unix()}
		m.mu.Unlock()
		back.logs.Note("版本 %s 没有启动成功，已换回：%s", manifest.Version, err)
		_ = back.settled() // 等它起来再答复，后台才不会显示成停着
		return View{}, fmt.Errorf("%w: 新版没有启动成功，已换回 %s：%w", ErrInvalid, old.manifest.Version, err)
	}
	if err != nil {
		return View{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return view(i), nil
}

// sameOrigin 判断新装的和已有的是不是同一个插件。from 是原来的来源，不知道时只能看作者；
// 官方自带插件迁移到官方插件目录（OfficialCatalog）时视为同源，完整保留配置、权限与数据。
func (m *Manager) sameOrigin(old *instance, from, source, author string) bool {
	if from == source {
		return true
	}
	if from == "" && old != nil && old.manifest.Author == author {
		return true
	}
	return from == Bundled && old != nil && old.manifest.Author == OfficialAuthor && author == OfficialAuthor && m.isOfficialCatalog(source)
}

func required(manifest *plugin.Manifest, values map[string]any) error {
	values = withDefaults(manifest, values)
	for _, f := range manifest.Config {
		if v := values[f.Key]; f.Required && (v == nil || v == "") {
			return fmt.Errorf("%w: 请先填写“%s”", ErrInvalid, f.Label)
		}
	}
	return nil
}

// Save 保存设置。开关和配置改了，或者正停在失败状态时，才重新启动插件。
func (m *Manager) Save(ctx context.Context, id string, s Settings) (View, error) {
	m.change.Lock()
	defer m.change.Unlock()
	i, err := m.get(id)
	if err != nil {
		return View{}, err
	}
	if !s.Valid() {
		return View{}, fmt.Errorf("%w: 使用范围 %q 不支持", ErrInvalid, s.Access)
	}
	s.Normalize()
	if s.Config, err = mergeConfig(i.manifest, i.settings.Config, s.Config); err != nil {
		return View{}, err
	}
	if s.Granted == nil {
		s.Granted = i.settings.Granted
	}
	s.Granted = allowOptional(i.manifest, s.Granted)
	if s.Enabled {
		if err := required(i.manifest, s.Config); err != nil {
			return View{}, err
		}
	}
	if err := m.store(ctx, id, i.source, s); err != nil {
		return View{}, err
	}
	m.mu.Lock()
	restart := s.Enabled != i.settings.Enabled || i.state == StateFailed || !reflect.DeepEqual(s.Config, i.settings.Config) || !slices.Equal(s.Granted, i.settings.Granted)
	m.mu.Unlock()
	if restart {
		m.stop(i)
	}
	m.mu.Lock()
	i.settings = s
	m.recheck()
	m.mu.Unlock()
	if restart && s.Enabled {
		m.start(i)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return view(i), nil
}

// Restart 重新启动已启用的插件，连续失败停下来之后也用它再试。
func (m *Manager) Restart(ctx context.Context, id string) (View, error) {
	m.change.Lock()
	defer m.change.Unlock()
	i, err := m.get(id)
	if err != nil {
		return View{}, err
	}
	if !i.settings.Enabled {
		return View{}, fmt.Errorf("%w: 先启用插件", ErrInvalid)
	}
	m.stop(i)
	m.mu.Lock()
	i.restarts++
	m.mu.Unlock()
	m.start(i)
	m.mu.Lock()
	defer m.mu.Unlock()
	return view(i), nil
}

func mergeConfig(manifest *plugin.Manifest, old, next map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for _, f := range manifest.Config {
		v, ok := next[f.Key]
		if f.Type == "secret" {
			switch v {
			case nil, "":
				if saved, had := old[f.Key]; had {
					out[f.Key] = saved
				}
				continue
			case "-":
				continue
			}
		}
		if !ok || v == nil {
			continue
		}
		valid := false
		switch v := v.(type) {
		case string:
			valid = f.Type == "text" || f.Type == "secret" || (f.Type == "select" && (v == "" || slices.Contains(f.Options, v)))
		case float64:
			valid = f.Type == "number"
		case bool:
			valid = f.Type == "boolean"
		}
		if !valid {
			return nil, fmt.Errorf("%w: “%s”的值不合法", ErrInvalid, f.Label)
		}
		out[f.Key] = v
	}
	return out, nil
}

// Remove 卸载插件，连同它的设置与数据。
func (m *Manager) Remove(ctx context.Context, id string) error {
	m.change.Lock()
	defer m.change.Unlock()
	i, err := m.get(id)
	if err != nil {
		return err
	}
	m.stop(i)
	if _, err := m.db.Write.ExecContext(ctx, `DELETE FROM plugins WHERE id = ?`, id); err != nil {
		return err
	}
	m.mu.Lock()
	delete(m.items, id)
	for _, off := range m.off {
		delete(off, id)
	}
	shelf := m.shelf
	m.mu.Unlock()
	_, err = m.arrange(ctx, shelf)
	return errors.Join(err, m.cleanupAutomation(ctx, id), m.Data.Remove(id), os.RemoveAll(filepath.Join(m.dir, id)), os.RemoveAll(filepath.Join(m.data, id)), i.logs.Remove())
}

// serve 处理插件发来的请求。
func (m *Manager) serve(ctx context.Context, i *instance, method string, raw json.RawMessage) (any, error) {
	if err := m.permitted(i, method); err != nil {
		return nil, err
	}
	invalid := func(err error) error { return &rpc.Error{Code: rpc.CodeInvalidParams, Message: err.Error()} }
	switch method {
	case plugin.MethodDelta:
		var in plugin.DeltaParams
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, invalid(err)
		}
		m.mu.Lock()
		emit := m.streams[i.manifest.ID+"/"+in.Stream]
		m.mu.Unlock()
		if emit != nil {
			emit(in.Delta)
		}
		return nil, nil
	case plugin.MethodHostGenerate:
		var in plugin.HostGenerateParams
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, invalid(err)
		}
		if len(in.Images) > 0 {
			return m.see(ctx, in)
		}
		resp, err := m.Models.Generate(ctx, models.Call{Task: models.TaskLight, SiteID: in.SiteID}, llm.Request{System: in.System, Messages: []llm.Message{llm.UserText(in.Prompt)}}, nil)
		if err != nil {
			return nil, err
		}
		return plugin.Result{Text: resp.Message.Text()}, nil
	case plugin.MethodHostRender:
		var in plugin.HostRenderParams
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, invalid(err)
		}
		if in.Width < 0 || in.Width > 2000 {
			return nil, invalid(errors.New("宽度最大为 2000"))
		}
		picture, err := m.Render(ctx, in.HTML, in.Width)
		if err != nil {
			return nil, err
		}
		return plugin.Result{Image: "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(picture)}, nil
	case plugin.MethodHostSearch:
		var in plugin.HostSearchParams
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, invalid(err)
		}
		hits, err := m.Knowledge.Search(ctx, in.SiteID, knowledge.Query{Text: in.Query, Limit: in.Limit})
		if err != nil {
			return nil, err
		}
		out := make([]plugin.Hit, 0, len(hits))
		for _, h := range hits {
			out = append(out, plugin.Hit{ID: h.ID, Title: h.Title, URL: h.URL, Excerpt: h.Excerpt})
		}
		return out, nil
	case plugin.MethodStorageGet, plugin.MethodStorageList, plugin.MethodStorageWrite:
		return m.storage(ctx, i, method, raw)
	case plugin.MethodHostLink:
		var in plugin.HostLinkParams
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, invalid(err)
		}
		return m.link(ctx, i, in)
	case plugin.MethodHostCallHold, plugin.MethodHostCallRelease:
		var in plugin.CallParams
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, invalid(err)
		}
		if method == plugin.MethodHostCallHold {
			return m.hold(i.manifest.ID, in.Call)
		}
		m.release(i.manifest.ID, in.Call)
		return nil, nil
	case plugin.MethodUIPush:
		return m.pushUI(i.manifest.ID, raw)
	case plugin.MethodHostStatePublish:
		return m.handleStatePublish(i, raw)
	case plugin.MethodHostStateQuery:
		return m.handleStateQuery(ctx, i, raw)
	case plugin.MethodHostMoodGet:
		return m.handleMoodGet(ctx, i, raw)
	case plugin.MethodHostMoodNudge:
		return m.handleMoodNudge(ctx, i, raw)
	case plugin.MethodHostEventEmit:
		return m.handleEventEmit(i, raw)
	case plugin.MethodHostScheduleSet:
		return m.handleScheduleSet(ctx, i, raw)
	case plugin.MethodHostScheduleDelete:
		return m.handleScheduleDelete(ctx, i, raw)
	case plugin.MethodHostScheduleList:
		return m.handleScheduleList(ctx, i, raw)
	case plugin.MethodHostNotifySend:
		return m.handleNotifySend(ctx, i, raw)
	case plugin.MethodHostNotifySubscribe:
		return m.handleNotifySubscribe(ctx, i, raw)
	case plugin.MethodHostNotifyUnsubscribe:
		return m.handleNotifyUnsubscribe(ctx, i, raw)
	case plugin.MethodHostNotifyPublish:
		return m.handleNotifyPublish(ctx, i, raw)
	case plugin.MethodHostNotifyOptOut:
		return m.handleNotifyOptOut(ctx, i, raw)
	case plugin.MethodHostServiceCall:
		return m.handleServiceCall(ctx, i, raw)
	case plugin.MethodHostChatRooms, plugin.MethodHostChatPeople, plugin.MethodHostChatMessages, plugin.MethodHostChatMedia,
		plugin.MethodHostChatSend, plugin.MethodHostChatEdit, plugin.MethodHostChatDelete, plugin.MethodHostChatModerate:
		return m.handleChat(ctx, i, method, raw)
	}
	return nil, &rpc.Error{Code: rpc.CodeMethodNotFound, Message: "不支持的方法 " + method}
}
