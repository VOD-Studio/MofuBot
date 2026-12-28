package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/VOD-Studio/mofubot/internal/rpc"
)

// Tool 是交给模型使用的工具。
type Tool struct {
	ToolInfo
	Run func(ctx context.Context, args json.RawMessage, s Scope) (Result, error)
}

// Command 是用户直接输入的命令。
type Command struct {
	CommandInfo
	Run func(ctx context.Context, args string, s Scope) (Result, error)
}

// Model 是一种模型来源。Embed 为空表示不支持文本向量。
type Model struct {
	ModelInfo
	Generate func(ctx context.Context, p ProviderConfig, r Request, emit func(Delta)) (*Response, error)
	Embed    func(ctx context.Context, p ProviderConfig, model string, inputs []string) ([][]float32, error)
}

// PageHandler 提供一个后台页面，ID 与 plugin.json 里的相同。
type PageHandler struct {
	ID   string
	Open func(ctx context.Context, p PageParams) (Page, error)
	// Act 执行按钮，返回执行后的页面。
	Act func(ctx context.Context, p PageParams) (Page, error)
}

// Plugin 汇总插件提供的能力，不需要的字段留空。
type Plugin struct {
	// Migrate 把存储里的数据从 from 版改成清单里的 data_version，在 Init 之前执行。from 为 0 表示还没有用过存储，
	// 可以在这时把 DataDir 里的旧文件搬进来。返回错误时存储恢复原样，正在升级的话会换回旧版。
	Migrate func(ctx context.Context, h *Host, from int, p InitializeParams) error
	// Init 在其他能力可用之前执行，返回错误会使启动失败并显示在后台。
	Init     func(ctx context.Context, h *Host, p InitializeParams) error
	Tools    []Tool
	Commands []Command
	Models   []Model
	Pages    []PageHandler
	UI       []UIHandler
	Before   func(ctx context.Context, s Scope) (BeforeResult, error)
	Context  func(ctx context.Context, s Scope) (string, error)
	After    func(ctx context.Context, s Scope, reply string) error
	// State 按需返回角色状态快照，宿主按 ValidUntil 缓存；适合无定时器的惰性计算插件。
	State func(ctx context.Context, p StateParams) (StateSnapshot, error)
	// Decide 在宿主决定是否参与聊天前返回行为建议，仅需要检查当前消息时实现。
	Decide func(ctx context.Context, p DecideParams) (BehaviorAdvice, error)
	// Voice 在语音合成前返回供应商无关的演绎建议，需要声明 voice.direct 权限。
	Voice func(ctx context.Context, p VoiceParams) (VoiceAdvice, error)
	// Message 在 MofuBot 理会聊天室里的一条消息之前先看到它，改过的消息也会来。最长 2 秒，慢的事放进 Host.Background。
	// 需要 chat.read 权限。
	Message func(ctx context.Context, p MessageParams) (MessageResult, error)
	// Member 收到群成员的变化，MofuBot 是群管理员时才有。需要 chat.read 权限。
	Member func(ctx context.Context, p MemberParams) error
	// Press 在有人点了 Host.ChatSend 发出的按钮后执行，按钮不会自己消失。需要 chat.send 权限。
	Press func(ctx context.Context, p PressParams) (PressResult, error)
	// Events 声明插件订阅的异步事件名或前缀（如 "character.woken"、"plugin.rhythm.*"）。
	Events []string
	// OnEvent 处理宿主投递的异步事件。
	OnEvent func(ctx context.Context, e Event) error
	// OnSchedule 处理宿主持久化定时任务触发。
	OnSchedule func(ctx context.Context, p ScheduleFireParams) error
	// Services 声明公开给其他已授权插件调用的服务方法。
	Services []Service
	// Health 检查依赖的数据来源，启动后和之后每 10 分钟执行一次，最长 1 分钟。
	Health func(ctx context.Context) []Health
}

// Host 用于在插件中使用 MofuBot 的能力。
type Host struct{ conn *rpc.Conn }

// Generate 用后台配置的模型完成一次调用。
func (h *Host) Generate(ctx context.Context, p HostGenerateParams) (string, error) {
	var out Result
	err := h.chat(ctx, MethodHostGenerate, p, &out)
	return out.Text, err
}

// Search 检索网站的公开内容。
func (h *Host) Search(ctx context.Context, p HostSearchParams) ([]Hit, error) {
	var out []Hit
	err := h.conn.Call(ctx, MethodHostSearch, p, &out)
	return out, err
}

// Render 把 HTML 渲染成图片，结果的 Image 可以直接作为工具或命令的结果。
//
// 后台没有配置浏览器时返回错误。网页里的图片等资源只能来自公开网站，或写成 data URL。
func (h *Host) Render(ctx context.Context, p HostRenderParams) (Result, error) {
	var out Result
	err := h.conn.Call(ctx, MethodHostRender, p, &out)
	return out, err
}

// Serve 运行插件，直到 MofuBot 关闭标准输入。
//
// 标准输出用于通信，插件不能向其中打印内容；日志写到标准错误，可以在后台查看。
func (p *Plugin) Serve() {
	out := os.Stdout
	// 防止依赖库误用标准输出破坏通信。
	os.Stdout = os.Stderr
	if err := p.ServeIO(context.Background(), os.Stdin, out); err != nil {
		fmt.Fprintln(os.Stderr, "插件退出:", err)
		os.Exit(1)
	}
}

// ServeIO 在指定的输入输出上运行，便于测试。
func (p *Plugin) ServeIO(ctx context.Context, r io.Reader, w io.Writer) error {
	h := &Host{}
	h.conn = rpc.New(r, w, func(ctx context.Context, method string, params json.RawMessage) (any, error) {
		return p.handle(ctx, h, method, params)
	})
	return h.conn.Run(ctx)
}

func (p *Plugin) capabilities() Capabilities {
	var c Capabilities
	for _, t := range p.Tools {
		c.Tools = append(c.Tools, t.ToolInfo)
	}
	for _, v := range p.Commands {
		c.Commands = append(c.Commands, v.CommandInfo)
	}
	for _, m := range p.Models {
		c.Models = append(c.Models, m.ModelInfo)
	}
	if p.Before != nil {
		c.Hooks = append(c.Hooks, HookBefore)
	}
	if p.Context != nil {
		c.Hooks = append(c.Hooks, HookContext)
	}
	if p.After != nil {
		c.Hooks = append(c.Hooks, HookAfter)
	}
	if p.State != nil {
		c.Hooks = append(c.Hooks, HookState)
	}
	if p.Decide != nil {
		c.Hooks = append(c.Hooks, HookDecide)
	}
	if p.Voice != nil {
		c.Hooks = append(c.Hooks, HookVoice)
	}
	if p.Message != nil {
		c.Hooks = append(c.Hooks, HookMessage)
	}
	if p.Member != nil {
		c.Hooks = append(c.Hooks, HookMember)
	}
	if p.Press != nil {
		c.Hooks = append(c.Hooks, HookPress)
	}
	if p.OnEvent != nil && len(p.Events) > 0 {
		c.Events = append([]string{}, p.Events...)
	}
	for _, s := range p.Services {
		c.Services = append(c.Services, s.ServiceInfo)
	}
	c.Health = p.Health != nil
	return c
}

func decode[T any](raw json.RawMessage) (v T, err error) {
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, &rpc.Error{Code: rpc.CodeInvalidParams, Message: err.Error()}
	}
	return v, nil
}

func notFound(what, name string) error {
	return &rpc.Error{Code: rpc.CodeMethodNotFound, Message: fmt.Sprintf("%s %q 不存在", what, name)}
}

func (p *Plugin) handle(ctx context.Context, h *Host, method string, raw json.RawMessage) (any, error) {
	switch method {
	case MethodInitialize:
		in, err := decode[InitializeParams](raw)
		if err != nil {
			return nil, err
		}
		if in.MigrateFrom != nil {
			if p.Migrate == nil {
				return nil, errors.New("插件没有说明怎么更新保存的数据")
			}
			if err := p.Migrate(ctx, h, *in.MigrateFrom, in); err != nil {
				return nil, fmt.Errorf("更新保存的数据: %w", err)
			}
		}
		if p.Init != nil {
			if err := p.Init(ctx, h, in); err != nil {
				return nil, err
			}
		}
		return p.capabilities(), nil
	case MethodTool:
		in, err := decode[ToolParams](raw)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(p.Tools, func(t Tool) bool { return t.Name == in.Name })
		if i < 0 {
			return nil, notFound("工具", in.Name)
		}
		return p.Tools[i].Run(during(ctx, in.Scope), in.Arguments, in.Scope)
	case MethodCommand:
		in, err := decode[CommandParams](raw)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(p.Commands, func(c Command) bool { return c.Name == in.Name })
		if i < 0 {
			return nil, notFound("命令", in.Name)
		}
		return p.Commands[i].Run(during(ctx, in.Scope), in.Args, in.Scope)
	case MethodBefore, MethodContext, MethodAfter:
		in, err := decode[HookParams](raw)
		if err != nil {
			return nil, err
		}
		ctx = during(ctx, in.Scope)
		switch {
		case method == MethodBefore && p.Before != nil:
			return p.Before(ctx, in.Scope)
		case method == MethodContext && p.Context != nil:
			text, err := p.Context(ctx, in.Scope)
			return Result{Text: text}, err
		case method == MethodAfter && p.After != nil:
			return struct{}{}, p.After(ctx, in.Scope, in.Reply)
		}
	case MethodState:
		if p.State == nil {
			return nil, notFound("钩子", HookState)
		}
		in, err := decode[StateParams](raw)
		if err != nil {
			return nil, err
		}
		return p.State(during(ctx, in.Scope), in)
	case MethodDecide:
		if p.Decide == nil {
			return nil, notFound("钩子", HookDecide)
		}
		in, err := decode[DecideParams](raw)
		if err != nil {
			return nil, err
		}
		return p.Decide(during(ctx, in.Scope), in)
	case MethodVoice:
		if p.Voice == nil {
			return nil, notFound("钩子", HookVoice)
		}
		in, err := decode[VoiceParams](raw)
		if err != nil {
			return nil, err
		}
		return p.Voice(during(ctx, in.Scope), in)
	case MethodMessage:
		if p.Message == nil {
			return nil, notFound("钩子", HookMessage)
		}
		in, err := decode[MessageParams](raw)
		if err != nil {
			return nil, err
		}
		return p.Message(during(ctx, in.Scope), in)
	case MethodMember:
		if p.Member == nil {
			return nil, notFound("钩子", HookMember)
		}
		in, err := decode[MemberParams](raw)
		if err != nil {
			return nil, err
		}
		return struct{}{}, p.Member(during(ctx, in.Scope), in)
	case MethodPress:
		if p.Press == nil {
			return nil, notFound("钩子", HookPress)
		}
		in, err := decode[PressParams](raw)
		if err != nil {
			return nil, err
		}
		return p.Press(during(ctx, in.Scope), in)
	case MethodEventDeliver:
		if p.OnEvent == nil {
			return nil, notFound("方法", MethodEventDeliver)
		}
		in, err := decode[Event](raw)
		if err != nil {
			return nil, err
		}
		return struct{}{}, p.OnEvent(during(ctx, in.Scope), in)
	case MethodScheduleFire:
		if p.OnSchedule == nil {
			return nil, notFound("方法", MethodScheduleFire)
		}
		in, err := decode[ScheduleFireParams](raw)
		if err != nil {
			return nil, err
		}
		return struct{}{}, p.OnSchedule(during(ctx, in.Scope), in)
	case MethodServiceCall:
		in, err := decode[ServiceCallParams](raw)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(p.Services, func(s Service) bool { return s.Name == in.Method })
		if i < 0 || p.Services[i].Run == nil {
			return nil, &rpc.Error{Code: CodeServiceUnavailable, Message: fmt.Sprintf("服务方法 %q 不存在", in.Method)}
		}
		res, err := p.Services[i].Run(during(ctx, in.Scope), in.Caller, in.Params, in.Scope)
		if err != nil {
			return nil, err
		}
		data, err := json.Marshal(res)
		if err != nil {
			return nil, err
		}
		return HostServiceCallResult{Result: data}, nil
	case MethodHealth:
		if p.Health == nil {
			return nil, notFound("方法", MethodHealth)
		}
		return p.Health(ctx), nil
	case MethodGenerate:
		in, err := decode[GenerateParams](raw)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(p.Models, func(m Model) bool { return m.ID == in.Kind })
		if i < 0 {
			return nil, notFound("模型来源", in.Kind)
		}
		return p.Models[i].Generate(ctx, in.Provider, in.Request, func(d Delta) {
			_ = h.conn.Notify(MethodDelta, DeltaParams{Stream: in.Stream, Delta: d})
		})
	case MethodEmbed:
		in, err := decode[EmbedParams](raw)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(p.Models, func(m Model) bool { return m.ID == in.Kind })
		if i < 0 {
			return nil, notFound("模型来源", in.Kind)
		}
		if p.Models[i].Embed == nil {
			return nil, errors.New("该来源不支持文本向量")
		}
		return p.Models[i].Embed(ctx, in.Provider, in.Model, in.Inputs)
	case MethodPage, MethodAct:
		in, err := decode[PageParams](raw)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(p.Pages, func(v PageHandler) bool { return v.ID == in.Page })
		if i < 0 {
			return nil, notFound("页面", in.Page)
		}
		run := p.Pages[i].Open
		if method == MethodAct {
			run = p.Pages[i].Act
		}
		if run == nil {
			return nil, errors.New("这个页面没有按钮可以执行")
		}
		return run(ctx, in)
	}
	return p.handleUI(ctx, method, raw)
}

func (p *Plugin) handleUI(ctx context.Context, method string, raw json.RawMessage) (any, error) {
	find := func(id string) (UIHandler, error) {
		i := slices.IndexFunc(p.UI, func(v UIHandler) bool { return v.ID == id })
		if i < 0 {
			return UIHandler{}, notFound("界面", id)
		}
		return p.UI[i], nil
	}
	switch method {
	case MethodUIOpen, MethodUIAct:
		in, err := decode[UIRequest](raw)
		if err != nil {
			return nil, err
		}
		v, err := find(in.UI)
		if err != nil {
			return nil, err
		}
		ctx = during(ctx, Scope{Call: in.Call})
		if method == MethodUIOpen {
			if v.Open == nil {
				return nil, notFound("界面", in.UI)
			}
			return v.Open(ctx, in)
		}
		if v.Act == nil {
			return nil, errors.New("这个界面没有可以执行的操作")
		}
		return v.Act(ctx, in)
	case MethodAppCall:
		in, err := decode[AppRequest](raw)
		if err != nil {
			return nil, err
		}
		v, err := find(in.UI)
		if err != nil {
			return nil, err
		}
		if v.Call == nil {
			return nil, notFound("方法", in.Method)
		}
		return v.Call(during(ctx, Scope{Call: in.Call}), in)
	case MethodUIClose:
		in, err := decode[UICloseParams](raw)
		if err != nil {
			return nil, err
		}
		if v, err := find(in.UI); err == nil && v.Close != nil {
			// 通知在读取循环里处理，不能让它拖住后面的消息。
			go v.Close(in.Instance)
		}
		return nil, nil
	}
	return nil, notFound("方法", method)
}
