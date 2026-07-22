// Package account 实现多账号管理器。
//
// 负责账号 CRUD、Cookie 解析(Header String / JSON)、持久化到 accounts.json,
// 以及创建 HME 客户端和邮件客户端。对应原 Python 项目 account_manager.py。
package account

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"icloud-hme/internal/hme"
	"icloud-hme/internal/mail"
)

// Account 描述一个 iCloud 账号。
type Account struct {
	ID            string               `json:"id"`
	Name          string               `json:"name"`
	RealEmail     string               `json:"real_email"`
	ICloudEmail   string               `json:"icloud_email"`
	Cookies       map[string]string    `json:"cookies"`
	Host          string               `json:"host"`
	Proxy         string               `json:"proxy,omitempty"` // HTTP/SOCKS5 代理
	AppPassword   string               `json:"app_password,omitempty"`
	Status        string               `json:"status"` // active / error
	AliasTotal    int                  `json:"alias_total"`
	AliasActive   int                  `json:"alias_active"`
	AliasMeta     map[string]AliasMeta `json:"alias_meta,omitempty"` // key: alias email
	LastValidated string               `json:"last_validated"`
	LastError     string               `json:"last_error,omitempty"`
	CreatedAt     string               `json:"created_at"`
}

// AliasMeta 是本地持久化的别名标记和备注。
type AliasMeta struct {
	Used      bool   `json:"used"`
	IsPlus    bool   `json:"is_plus"`
	Note      string `json:"note"`
	UpdatedAt string `json:"updated_at"`
}

// Manager 管理多个 iCloud 账号,线程安全。
type Manager struct {
	mu       sync.Mutex
	accounts map[string]*Account
	dataDir  string
	dataFile string
}

// NewManager 创建管理器。dataDir 用于存放 accounts.json。
func NewManager(dataDir string) (*Manager, error) {
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, err
	}
	m := &Manager{
		accounts: make(map[string]*Account),
		dataDir:  dataDir,
		dataFile: filepath.Join(dataDir, "accounts.json"),
	}
	if err := m.load(); err != nil {
		return nil, err
	}
	return m, nil
}

// Reload 重新加载 accounts.json 配置文件。
func (m *Manager) Reload() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.load()
}

func (m *Manager) load() error {
	raw, err := os.ReadFile(m.dataFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var wrapper struct {
		Accounts map[string]*Account `json:"accounts"`
	}
	if err := json.Unmarshal(raw, &wrapper); err != nil {
		return err
	}
	m.accounts = wrapper.Accounts
	if m.accounts == nil {
		m.accounts = make(map[string]*Account)
	}
	return nil
}

func (m *Manager) save() error {
	wrapper := struct {
		Accounts  map[string]*Account `json:"accounts"`
		UpdatedAt string              `json:"updated_at"`
	}{
		Accounts:  m.accounts,
		UpdatedAt: time.Now().Format(time.RFC3339),
	}
	raw, err := json.MarshalIndent(wrapper, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(m.dataFile, raw, 0600)
}

// ParseCookieInput 解析 Cookie 输入,支持两种格式:
//   - Header String: "name1=value1; name2=value2; ..."
//   - JSON: {"name1":"value1","name2":"value2"}
//
// 空输入返回错误。
func ParseCookieInput(raw string) (map[string]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("空白输入 — 请粘贴 Cookie Header String 或 JSON")
	}

	// JSON 格式
	if strings.HasPrefix(raw, "{") {
		var cookies map[string]string
		if err := json.Unmarshal([]byte(raw), &cookies); err == nil && cookies != nil {
			out := make(map[string]string, len(cookies))
			for k, v := range cookies {
				if v != "" {
					out[k] = v
				}
			}
			if len(out) > 0 {
				return out, nil
			}
		}
	}

	// Header String 格式
	cookies := make(map[string]string)
	for _, part := range strings.Split(raw, ";") {
		part = strings.TrimSpace(part)
		idx := strings.Index(part, "=")
		if idx <= 0 {
			continue
		}
		name := strings.TrimSpace(part[:idx])
		value := strings.TrimSpace(part[idx+1:])
		if name != "" {
			cookies[name] = value
		}
	}
	if len(cookies) == 0 {
		return nil, fmt.Errorf("无法解析 Cookie 输入,请提供 Header String 或 JSON 格式")
	}
	return cookies, nil
}

// SyncCookieOptions 描述从 chatgpt-auto-register 同步 iCloud Cookie 的输入。
type SyncCookieOptions struct {
	SourceRoot    string `json:"source_root"`
	CookiesPath   string `json:"cookies_path"`
	ConfigPath    string `json:"config_path"`
	AccountID     string `json:"account_id"`
	Name          string `json:"name"`
	NoAppPassword bool   `json:"no_app_password"`
}

// SyncCookieResult 是 Cookie 同步结果。不会返回 Cookie/App Password 等敏感值。
type SyncCookieResult struct {
	AccountID      string `json:"account_id"`
	CookiesCount   int    `json:"cookies_count"`
	DataFile       string `json:"data_file"`
	Host           string `json:"host"`
	HasICloudEmail bool   `json:"has_icloud_email"`
	HasAppPassword bool   `json:"has_app_password"`
	UpdatedAt      string `json:"updated_at"`
}

const DefaultChatGPTAutoRegisterRoot = "/Users/joe/Documents/Work/Github/chatgpt-auto-register"
const DefaultSyncedAccountID = "acc_chatgpt_auto_register"

// SyncFromChatGPTAutoRegister 从 chatgpt-auto-register 的 icloud_cookies.json/config.json
// 同步 Cookie 到本服务的 data/accounts.json。它兼容浏览器导出的 Cookie 对象数组，
// 也兼容简单的 {name:value} JSON 对象。
func (m *Manager) SyncFromChatGPTAutoRegister(opts SyncCookieOptions) (*SyncCookieResult, error) {
	sourceRoot := strings.TrimSpace(opts.SourceRoot)
	if sourceRoot == "" {
		sourceRoot = DefaultChatGPTAutoRegisterRoot
	}
	cookiesPath := strings.TrimSpace(opts.CookiesPath)
	if cookiesPath == "" {
		cookiesPath = filepath.Join(sourceRoot, "icloud_cookies.json")
	}
	configPath := strings.TrimSpace(opts.ConfigPath)
	if configPath == "" {
		configPath = filepath.Join(sourceRoot, "config.json")
	}
	accountID := strings.TrimSpace(opts.AccountID)
	if accountID == "" {
		accountID = DefaultSyncedAccountID
	}
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = "chatgpt-auto-register iCloud"
	}

	rawCookies, err := os.ReadFile(cookiesPath)
	if err != nil {
		return nil, fmt.Errorf("读取 cookies 失败: %w", err)
	}
	var cookieValue any
	if err := json.Unmarshal(rawCookies, &cookieValue); err != nil {
		return nil, fmt.Errorf("解析 cookies JSON 失败: %w", err)
	}
	cookies, err := cookieMapFromJSON(cookieValue)
	if err != nil {
		return nil, err
	}
	if len(cookies) == 0 {
		return nil, fmt.Errorf("未解析到 iCloud cookies")
	}

	var cfg map[string]any
	if rawCfg, err := os.ReadFile(configPath); err == nil {
		_ = json.Unmarshal(rawCfg, &cfg)
	}
	icloudCfg, _ := cfg["icloud"].(map[string]any)
	userEmail := cfgString(icloudCfg, "user")
	host := normalizeICloudHost(cfgString(icloudCfg, "host"))
	cfgAppPassword := cfgString(icloudCfg, "pass")

	now := time.Now().Format(time.RFC3339)

	m.mu.Lock()
	defer m.mu.Unlock()
	existing := m.accounts[accountID]
	if existing == nil {
		existing = &Account{ID: accountID, CreatedAt: now}
	}
	appPassword := existing.AppPassword
	if !opts.NoAppPassword && cfgAppPassword != "" {
		appPassword = cfgAppPassword
	}
	realEmail := existing.RealEmail
	icloudEmail := existing.ICloudEmail
	if isICloudDomain(userEmail) {
		icloudEmail = userEmail
	} else if userEmail != "" {
		realEmail = userEmail
	}

	acc := &Account{
		ID:            accountID,
		Name:          firstNonEmpty(existing.Name, name),
		RealEmail:     realEmail,
		ICloudEmail:   icloudEmail,
		Cookies:       cookies,
		Host:          host,
		Proxy:         existing.Proxy,
		AppPassword:   appPassword,
		Status:        "active",
		AliasTotal:    existing.AliasTotal,
		AliasActive:   existing.AliasActive,
		AliasMeta:     existing.AliasMeta,
		LastValidated: existing.LastValidated,
		LastError:     "",
		CreatedAt:     firstNonEmpty(existing.CreatedAt, now),
	}
	m.accounts[accountID] = acc
	if err := m.save(); err != nil {
		return nil, err
	}
	return &SyncCookieResult{
		AccountID:      accountID,
		CookiesCount:   len(cookies),
		DataFile:       m.dataFile,
		Host:           host,
		HasICloudEmail: icloudEmail != "",
		HasAppPassword: appPassword != "",
		UpdatedAt:      now,
	}, nil
}

func cookieMapFromJSON(value any) (map[string]string, error) {
	out := make(map[string]string)
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			obj, ok := item.(map[string]any)
			if !ok {
				continue
			}
			name := strings.TrimSpace(fmt.Sprint(obj["name"]))
			val, ok := obj["value"]
			if name != "" && ok && val != nil {
				out[name] = fmt.Sprint(val)
			}
		}
	case map[string]any:
		if nested, ok := v["cookies"]; ok {
			return cookieMapFromJSON(nested)
		}
		for k, val := range v {
			if k == "" || val == nil {
				continue
			}
			if obj, ok := val.(map[string]any); ok {
				if cookieVal, ok := obj["value"]; ok && cookieVal != nil {
					out[k] = fmt.Sprint(cookieVal)
				}
				continue
			}
			out[k] = fmt.Sprint(val)
		}
	default:
		return nil, fmt.Errorf("cookies JSON 必须是对象或数组")
	}
	return out, nil
}

func cfgString(m map[string]any, key string) string {
	if m == nil || m[key] == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(m[key]))
}

func normalizeICloudHost(host string) string {
	h := strings.TrimSpace(strings.ToLower(host))
	if strings.Contains(h, "icloud.com.cn") {
		return "icloud.com.cn"
	}
	return "icloud.com"
}

// AddAccount 添加一个账号。cookieInput 可为空,后续可通过 /login 获取。
//
// cookieInput 支持 Header String 或 JSON。校验失败仍会保存账号(status=error),
// 方便用户后续修正 Cookie 后重新校验。
func (m *Manager) AddAccount(name, cookieInput, host, proxy string) (*Account, error) {
	var cookies map[string]string
	if cookieInput != "" {
		var err error
		cookies, err = ParseCookieInput(cookieInput)
		if err != nil {
			return nil, err
		}
	} else {
		cookies = make(map[string]string)
	}
	if host == "" {
		host = "icloud.com"
	}

	acc := &Account{
		ID:        "acc_" + uuid.New().String()[:8],
		Name:      name,
		Cookies:   cookies,
		Host:      host,
		Proxy:     proxy,
		Status:    "pending", // 无 Cookie 时为 pending
		CreatedAt: time.Now().Format(time.RFC3339),
	}

	// 有 Cookie 才校验会话
	if len(cookies) > 0 {
		client, err := hme.NewClient(cookies, host, proxy, false)
		if err != nil {
			return nil, err
		}
		if err := client.ValidateSession(); err != nil {
			acc.Status = "error"
			acc.LastError = truncate(err.Error(), 300)
		} else {
			acc.Status = "active"
			if info := client.AccountInfo(); info != nil {
				acc.RealEmail = firstNonEmpty(info.AppleID, info.PrimaryEmail)
				acc.ICloudEmail = deriveICloudEmail(info)
			}
			if aliases, err := client.ListAliases(); err == nil {
				acc.AliasTotal = len(aliases)
				for _, a := range aliases {
					if a.Active {
						acc.AliasActive++
					}
				}
			}
			acc.LastValidated = time.Now().Format(time.RFC3339)
		}
	}

	m.mu.Lock()
	m.accounts[acc.ID] = acc
	saveErr := m.save()
	m.mu.Unlock()
	if saveErr != nil {
		return nil, saveErr
	}
	return acc, nil
}

// RemoveAccount 删除账号。
func (m *Manager) RemoveAccount(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.accounts[id]; !ok {
		return false
	}
	delete(m.accounts, id)
	_ = m.save()
	return true
}

// GetAccount 返回账号副本。
func (m *Manager) GetAccount(id string) (*Account, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	acc, ok := m.accounts[id]
	if !ok {
		return nil, false
	}
	cp := *acc
	return &cp, true
}

// ListAccounts 返回所有账号(脱敏,不含 Cookies),按活跃状态排序。
func (m *Manager) ListAccounts() []*Account {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*Account, 0, len(m.accounts))
	for _, acc := range m.accounts {
		cp := *acc
		cp.Cookies = nil
		cp.AppPassword = ""
		cp.AliasMeta = nil
		out = append(out, &cp)
	}
	return out
}

// ApplyAliasMeta 给 iCloud 返回的别名列表叠加本地“已用/备注”信息。
func (m *Manager) ApplyAliasMeta(id string, aliases []hme.Alias) []hme.Alias {
	m.mu.Lock()
	defer m.mu.Unlock()
	acc, ok := m.accounts[id]
	if !ok || len(acc.AliasMeta) == 0 {
		return aliases
	}
	for i := range aliases {
		if meta, ok := acc.AliasMeta[normalizeAliasEmail(aliases[i].Email)]; ok {
			aliases[i].Used = meta.Used
			aliases[i].IsPlus = meta.IsPlus
			aliases[i].Note = meta.Note
		}
	}
	return aliases
}

// UpdateAliasMeta 持久化指定别名的已用标识和备注。
func (m *Manager) UpdateAliasMeta(id, email string, used, isPlus bool, note string) (*AliasMeta, error) {
	email = normalizeAliasEmail(email)
	if email == "" || !strings.Contains(email, "@") {
		return nil, fmt.Errorf("邮箱地址无效")
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	acc, ok := m.accounts[id]
	if !ok {
		return nil, fmt.Errorf("账号不存在: %s", id)
	}
	if acc.AliasMeta == nil {
		acc.AliasMeta = make(map[string]AliasMeta)
	}
	meta := AliasMeta{
		Used:      used,
		IsPlus:    isPlus,
		Note:      strings.TrimSpace(note),
		UpdatedAt: time.Now().Format(time.RFC3339),
	}
	acc.AliasMeta[email] = meta
	if err := m.save(); err != nil {
		return nil, err
	}
	return &meta, nil
}

func normalizeAliasEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// HMEClient 为指定账号创建一个新的 HME 客户端。
// 必须有有效的 Cookie 才能使用 HME 功能。
func (m *Manager) HMEClient(id string, verbose bool) (*hme.Client, error) {
	m.mu.Lock()
	acc, ok := m.accounts[id]
	m.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("账号不存在: %s", id)
	}
	if len(acc.Cookies) == 0 {
		return nil, fmt.Errorf("账号未配置 Cookie，无法使用 HME 功能")
	}
	return hme.NewClient(acc.Cookies, acc.Host, acc.Proxy, verbose)
}

// HMEClientWithPassword 为指定账号创建一个新的 HME 客户端,使用账号密码登录。
// 登录成功后会自动获取 Cookie 并保存到账号配置。
func (m *Manager) HMEClientWithPassword(id, password string, otpProvider hme.OTPProvider) (*hme.Client, error) {
	m.mu.Lock()
	acc, ok := m.accounts[id]
	m.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("账号不存在: %s", id)
	}

	email := acc.ICloudEmail
	if email == "" {
		email = acc.RealEmail
	}
	if email == "" {
		return nil, fmt.Errorf("账号未设置邮箱地址")
	}

	client, err := hme.NewClient(nil, acc.Host, acc.Proxy, true)
	if err != nil {
		return nil, err
	}

	if err := client.Login(email, password, otpProvider); err != nil {
		return nil, err
	}

	// 保存登录后的 Cookie 到账号
	m.mu.Lock()
	acc.Cookies = client.Cookies
	m.save()
	m.mu.Unlock()

	return client, nil
}

// MailClient 为指定账号创建 IMAP 邮件客户端。
// 需要事先设置 iCloud 邮箱和 App 专用密码。
func (m *Manager) MailClient(id string) (*mail.Client, error) {
	m.mu.Lock()
	acc, ok := m.accounts[id]
	m.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("账号不存在: %s", id)
	}
	imapEmail := acc.ICloudEmail
	if imapEmail == "" {
		imapEmail = acc.RealEmail
	}
	if !isICloudDomain(imapEmail) {
		return nil, fmt.Errorf("账号未设置 iCloud 邮箱 (当前: %s)", imapEmail)
	}
	if acc.AppPassword == "" {
		return nil, fmt.Errorf("账号未设置 App 专用密码")
	}
	return mail.NewClient(imapEmail, acc.AppPassword), nil
}

// WebMailClient 为指定账号创建 Web 邮件客户端。
// 使用 Cookie 认证，无需 App Password。
func (m *Manager) WebMailClient(id string) (*mail.WebClient, error) {
	m.mu.Lock()
	acc, ok := m.accounts[id]
	m.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("账号不存在: %s", id)
	}
	if len(acc.Cookies) == 0 {
		return nil, fmt.Errorf("账号未配置 Cookie，无法读取邮件")
	}
	// 从 cookies 中获取 dsid
	dsid := ""
	if v, ok := acc.Cookies["X-APPLE-WEBAUTH-USER"]; ok {
		// 解析 "v=1:s=1:d=22789132008" 格式
		parts := strings.Split(v, ":d=")
		if len(parts) == 2 {
			dsid = parts[1]
		}
	}
	return mail.NewWebClient(acc.Cookies, dsid, acc.Host), nil
}

// SetAppPassword 设置 iCloud 邮箱和 App 专用密码,并测试 IMAP 连接。
func (m *Manager) SetAppPassword(id, icloudEmail, appPassword string) error {
	m.mu.Lock()
	acc, ok := m.accounts[id]
	m.mu.Unlock()
	if !ok {
		return fmt.Errorf("账号不存在: %s", id)
	}
	if icloudEmail == "" {
		return fmt.Errorf("iCloud 邮箱不能为空")
	}
	if appPassword == "" {
		return fmt.Errorf("App 专用密码不能为空")
	}

	// 测试连接
	mc := mail.NewClient(icloudEmail, appPassword)
	if err := mc.Connect(); err != nil {
		return err
	}
	count, err := mc.InboxCount()
	mc.Disconnect()
	if err != nil {
		return err
	}

	m.mu.Lock()
	acc.ICloudEmail = icloudEmail
	acc.AppPassword = appPassword
	err = m.save()
	m.mu.Unlock()
	if err != nil {
		return err
	}
	_ = count
	return nil
}

// SaveCookies 保存指定账号的最新 Cookie（HMEClient 操作后刷新的 token）。
// 用于客户端 validate/操作过程中从 Set-Cookie 获取了新 token 后持久化。
func (m *Manager) SaveCookies(id string, cookies map[string]string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	acc, ok := m.accounts[id]
	if !ok {
		return fmt.Errorf("账号不存在: %s", id)
	}
	acc.Cookies = cookies
	return m.save()
}

// UpdateCookies 更新指定账号的 Cookie,并自动校验会话有效性。
func (m *Manager) UpdateCookies(id string, cookies map[string]string) error {
	if len(cookies) == 0 {
		return fmt.Errorf("cookies 不能为空")
	}
	m.mu.Lock()
	acc, ok := m.accounts[id]
	m.mu.Unlock()
	if !ok {
		return fmt.Errorf("账号不存在: %s", id)
	}

	// 自动校验 Cookie 是否有效
	acc.Cookies = cookies
	if acc.Host == "" {
		acc.Host = "icloud.com"
	}
	client, err := hme.NewClient(cookies, acc.Host, acc.Proxy, false)
	if err != nil {
		m.mu.Lock()
		acc.Status = "error"
		acc.LastError = "创建客户端失败: " + err.Error()
		m.accounts[id] = acc
		_ = m.save()
		m.mu.Unlock()
		return err
	}
	if err := client.ValidateSession(); err != nil {
		acc.Status = "error"
		acc.LastError = "Cookie 校验失败: " + err.Error()
	} else {
		acc.Status = "active"
		acc.LastValidated = time.Now().Format(time.RFC3339)
		acc.LastError = ""
		if info := client.AccountInfo(); info != nil {
			acc.RealEmail = firstNonEmpty(info.AppleID, info.PrimaryEmail)
			if acc.ICloudEmail == "" {
				acc.ICloudEmail = deriveICloudEmail(info)
			}
		}
	}

	m.mu.Lock()
	m.accounts[id] = acc
	saveErr := m.save()
	m.mu.Unlock()
	return saveErr
}

// ---- 辅助函数 ----

// deriveICloudEmail 从账号身份推导 iCloud 邮箱地址(用于 IMAP 登录)。
//
// 规则:
//  1. primaryEmail 是 @icloud.com/@me.com/@mac.com → 直接用
//  2. appleId 是上述域名 → 直接用
//  3. appleId 是第三方邮箱(如 @qq.com) → 取 local part 拼 @icloud.com
func deriveICloudEmail(info *hme.AccountInfo) string {
	primary := strings.TrimSpace(info.PrimaryEmail)
	appleID := strings.TrimSpace(info.AppleID)

	if isICloudDomain(primary) {
		return primary
	}
	if isICloudDomain(appleID) {
		return appleID
	}
	if strings.Contains(appleID, "@") {
		local := strings.SplitN(appleID, "@", 2)[0]
		return local + "@icloud.com"
	}
	return firstNonEmpty(primary, appleID)
}

func isICloudDomain(email string) bool {
	return email != "" && (strings.Contains(email, "@icloud.com") ||
		strings.Contains(email, "@me.com") ||
		strings.Contains(email, "@mac.com"))
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
