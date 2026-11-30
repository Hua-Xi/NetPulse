package ai

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"netpulse/internal/storage"
	"netpulse/internal/vault"
	"regexp"
	"strings"
	"sync"
)

type Preset struct {
	EgressInterface string `json:"egressInterface,omitempty"`
	Voice           string `json:"voice"`
	SystemPrompt    string `json:"systemPrompt"`
	Name            string `json:"name"`
	Protocol        string `json:"protocol"`
	BaseURL         string `json:"baseUrl"`
	Model           string `json:"model"`
	Timeout         int    `json:"timeout"`
	MaxSteps        int    `json:"maxSteps"`
	Cooldown        int    `json:"cooldown"`
	Mask            bool   `json:"mask"`
	HasKey          bool   `json:"hasKey"`
}

type savedPreset struct {
	Config Preset
	Cipher []byte
}
type Presets struct {
	Store *storage.Store
	mu    sync.Mutex
}
type Settings struct {
	Active  string   `json:"active"`
	Presets []Preset `json:"presets"`
}

var modelName = regexp.MustCompile(`^[a-zA-Z0-9_.:/-]{1,160}$`)

func (p *Preset) validate() error {
	p.EgressInterface = strings.TrimSpace(p.EgressInterface)
	if len(p.EgressInterface) > 256 || strings.ContainsAny(p.EgressInterface, "\r\n\x00") {
		return errors.New("AI 出口网卡名称无效")
	}
	if p.Voice == "" {
		p.Voice = "buddy"
	}
	if p.Voice != "buddy" && p.Voice != "report" {
		return errors.New("请选择已支持的话风")
	}
	if len(p.SystemPrompt) > 8192 {
		return errors.New("自定义提示词最多 8192 字节")
	}
	p.Name = strings.TrimSpace(p.Name)
	p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	if p.Name == "" || len(p.Name) > 128 || !modelName.MatchString(p.Model) || strings.Contains(p.Model, "..") {
		return errors.New("请输入有效的预设名和模型标识")
	}
	if p.Protocol != "openai" && p.Protocol != "gemini" {
		return errors.New("未知 API 协议")
	}
	if p.Protocol == "gemini" && strings.ContainsAny(p.Model, "/:") {
		return errors.New("Gemini 模型填写 models/ 后面的名称")
	}
	u, e := url.Parse(p.BaseURL)
	if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || len(p.BaseURL) > 1024 {
		return errors.New("Base URL 须为无凭据、查询串与片段的服务地址")
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return errors.New("Base URL 须使用 HTTP 或 HTTPS")
	}
	if p.Timeout == 0 {
		p.Timeout = 60
	}
	if p.MaxSteps == 0 {
		p.MaxSteps = 8
	}
	if p.Cooldown == 0 {
		p.Cooldown = 300
	}
	if p.Timeout < 1 || p.Timeout > 180 || p.MaxSteps < 1 || p.MaxSteps > 15 || p.Cooldown < 1 || p.Cooldown > 86400 {
		return errors.New("超时须为 1–180 秒，步数 1–15，冷却 1–86400 秒")
	}
	return nil
}
func (s *Presets) Save(ctx context.Context, p Preset, key string, clearExisting bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := p.validate(); err != nil {
		return err
	}
	if len(key) > 4096 || strings.ContainsAny(key, "\r\n\x00") {
		return errors.New("Key 格式无效")
	}
	if key != "" && (strings.Contains(p.BaseURL, key) || strings.Contains(p.Name, key) || strings.Contains(p.Model, key) || strings.Contains(p.SystemPrompt, key) || strings.Contains(p.EgressInterface, key)) {
		return errors.New("请仅在密钥栏输入 Key")
	}
	var rec savedPreset
	if err := s.Store.Document(ctx, "ai-preset", p.Name, &rec); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if len(rec.Cipher) == 0 {
		b, e := slot(p.Name).Cipher(ctx, s.Store)
		if e != nil {
			return e
		}
		rec.Cipher = b
	}
	if len(rec.Cipher) > 0 && p.SystemPrompt != "" {
		old, err := vault.Open(rec.Cipher)
		if err != nil {
			return errors.New("无法核对已有密钥，请重新输入 Key")
		}
		matches := strings.Contains(p.SystemPrompt, string(old))
		clear(old)
		if matches {
			return errors.New("请仅在密钥栏输入 Key")
		}
	}
	if clearExisting {
		rec.Cipher = nil
	}
	if key != "" {
		var err error
		rec.Cipher, err = vault.Seal([]byte(key))
		if err != nil {
			return errors.New("无法使用当前 Windows 用户凭据保护 Key")
		}
	} else if len(rec.Cipher) > 0 && (rec.Config.BaseURL != p.BaseURL || rec.Config.Protocol != p.Protocol) {
		return errors.New("更换服务地址或协议时请重新输入 Key 或清除原 Key")
	}
	p.HasKey = len(rec.Cipher) > 0
	rec.Config = p
	return s.persist(ctx, p.Name, rec)
}
func (s *Presets) Select(ctx context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var rec savedPreset
	if err := s.Store.Document(ctx, "ai-preset", name, &rec); err != nil {
		return err
	}
	return s.Store.PutDocument(ctx, "ai-settings", "active", name)
}
func (s *Presets) Delete(ctx context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slot(name).Commit(ctx, s.Store, nil, storage.DocumentChange{Kind: "ai-preset", Name: name})
}
func (s *Presets) Settings(ctx context.Context) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := Settings{Presets: []Preset{}}
	names, err := s.Store.DocumentNames(ctx, "ai-preset")
	if err != nil {
		return out, err
	}
	var selected string
	if err = s.Store.Document(ctx, "ai-settings", "active", &selected); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	for _, name := range names {
		var rec savedPreset
		if err = s.Store.Document(ctx, "ai-preset", name, &rec); err != nil {
			return out, err
		}
		if len(rec.Cipher) > 0 {
			if e := s.persist(ctx, name, rec); e != nil {
				return out, e
			}
		}
		if rec.Config.Voice == "" {
			rec.Config.Voice = "buddy"
		}
		out.Presets = append(out.Presets, rec.Config)
		if selected == name {
			out.Active = name
		}
	}
	return out, nil
}
func (s *Presets) load(ctx context.Context, name string) (Preset, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var rec savedPreset
	if name == "" {
		if e := s.Store.Document(ctx, "ai-settings", "active", &name); e != nil {
			return Preset{}, "", errors.New("请先选择并启用 AI 预设")
		}
	}
	if e := s.Store.Document(ctx, "ai-preset", name, &rec); e != nil {
		return Preset{}, "", errors.New("找不到该 AI 预设")
	}
	if e := rec.Config.validate(); e != nil {
		return Preset{}, "", e
	}
	if len(rec.Cipher) > 0 {
		if e := s.persist(ctx, name, rec); e != nil {
			return Preset{}, "", e
		}
	} else {
		b, e := slot(name).Cipher(ctx, s.Store)
		if e != nil {
			return Preset{}, "", e
		}
		rec.Cipher = b
	}
	if len(rec.Cipher) == 0 {
		return rec.Config, "", nil
	}
	key, e := vault.Open(rec.Cipher)
	if e != nil {
		return Preset{}, "", errors.New("当前 Windows 用户无法解密此 Key，请重新输入")
	}
	return rec.Config, string(key), nil
}

func slot(name string) vault.Slot { return vault.Slot{Namespace: "ai", Name: name} }
func (s *Presets) persist(ctx context.Context, name string, r savedPreset) error {
	cipher := r.Cipher
	r.Cipher = nil
	return slot(name).Commit(ctx, s.Store, cipher, storage.DocumentChange{Kind: "ai-preset", Name: name, Value: r})
}
