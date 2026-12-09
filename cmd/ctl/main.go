// Command ctl 管理运行时配置（渠道、密钥、工具开关）。
//
// 配置加密后写入数据库，harness 按版本号轮询热加载；本命令是唯一的写入入口，
// 避免有人手写 SQL 把明文密钥塞进库。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"yunyez/internal/config"
	"yunyez/internal/settings"
	"yunyez/internal/store"
	"yunyez/internal/store/postgres"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "ctl: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		cmd       = flag.String("cmd", "list", "list | get | set-live | set-agent | set-tools | delete")
		cfgPath   = flag.String("config", "", "配置文件路径（默认 configs/harness.yaml）")
		dsn       = flag.String("dsn", "", "覆盖 Postgres DSN（默认读配置）")
		section   = flag.String("section", "", "set/delete 的目标段：live|agent|tools")
		baseURL   = flag.String("base-url", "", "渠道端点（live 私有网关可留空）")
		workspace = flag.String("workspace-id", "", "供应商业务空间（Qwen-Audio-Live）")
		region    = flag.String("region", "", "业务空间地域")
		apiKey    = flag.String("api-key", "", "API Key（写入前加密）")
		model     = flag.String("model", "", "模型名")
		voice     = flag.String("voice", "", "音色（仅 live）")
		prompt    = flag.String("instructions", "", "前台提示词（仅 live）")
		enabled   = flag.Bool("enabled", true, "是否启用该段")
		fromJSON  = flag.String("json", "", "直接从 JSON 文件/字符串导入该段（优先级高于其它参数）")
	)
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	if *dsn != "" {
		cfg.Store.PostgresDSN = *dsn
	}
	if cfg.Store.Driver != "postgres" {
		return errors.New("ctl 需要 store.driver=postgres；当前是 memory（进程内，无法共享）")
	}
	if strings.TrimSpace(cfg.Secrets.MasterKey) == "" {
		return errors.New("缺少主密钥：设置 YUNYEZ_SECRETS_MASTER_KEY（base64 32 字节或 64 位 hex）")
	}

	cipher, err := settings.NewCipherFromEnv(cfg.Secrets.MasterKey)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pg, err := postgres.Open(ctx, cfg.Store.PostgresDSN)
	if err != nil {
		return fmt.Errorf("连接数据库: %w", err)
	}
	defer pg.Close()
	if err := pg.Migrate(ctx); err != nil {
		return fmt.Errorf("执行迁移: %w", err)
	}
	repo := pg.Settings()

	r, err := settings.NewResolver(settings.Options{
		Repo:     repo,
		Cipher:   cipher,
		Fallback: settings.Snapshot{},
	})
	if err != nil {
		return err
	}

	switch *cmd {
	case "list":
		return list(ctx, repo, r)
	case "get":
		return get(ctx, repo, r, *section)
	case "set-live":
		return setChannel(ctx, r, settings.SectionLive, channelFromFlags(*baseURL, *workspace, *region, *apiKey, *model, *voice, *prompt, *enabled), *fromJSON)
	case "set-agent":
		return setChannel(ctx, r, settings.SectionAgent, channelFromFlags(*baseURL, "", "", *apiKey, *model, "", "", *enabled), *fromJSON)
	case "set-tools":
		tools := settings.Tools{MarkMoment: true, StopCapture: true, TripStatus: true}
		if *fromJSON != "" {
			raw, err := readJSON(*fromJSON)
			if err != nil {
				return err
			}
			if err := json.Unmarshal(raw, &tools); err != nil {
				return fmt.Errorf("解析 tools JSON: %w", err)
			}
		}
		v, err := r.Put(ctx, settings.SectionTools, settings.Channel{}, settings.Channel{}, tools)
		if err != nil {
			return err
		}
		fmt.Printf("已写入 %s，版本 %d\n", settings.SectionTools, v)
		return nil
	case "delete":
		return errors.New("delete 尚未实现：请直接 UPDATE runtime_settings（见 runbook）")
	default:
		return fmt.Errorf("未知命令 %q", *cmd)
	}
}

func channelFromFlags(baseURL, workspace, region, apiKey, model, voice, prompt string, enabled bool) settings.Channel {
	return settings.Channel{
		BaseURL:      baseURL,
		WorkspaceID:  workspace,
		Region:       region,
		APIKey:       apiKey,
		Model:        model,
		Voice:        voice,
		Instructions: prompt,
		Enabled:      enabled,
	}
}

func setChannel(ctx context.Context, r *settings.Resolver, section string, ch settings.Channel, fromJSON string) error {
	if fromJSON != "" {
		raw, err := readJSON(fromJSON)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &ch); err != nil {
			return fmt.Errorf("解析 %s JSON: %w", section, err)
		}
	}
	if strings.TrimSpace(ch.APIKey) == "" {
		return errors.New("缺少 --api-key（或 JSON 中的 api_key）")
	}
	if err := ch.Validate(section); err != nil {
		return err
	}

	v, err := r.Put(ctx, section, ch, settings.Channel{}, settings.Tools{})
	if err != nil {
		return err
	}
	fmt.Printf("已写入 %s，版本 %d（harness 将在轮询间隔内生效）\n", section, v)
	return nil
}

func list(ctx context.Context, repo store.SettingsRepo, r *settings.Resolver) error {
	entries, err := repo.List(ctx)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		fmt.Println("（数据库中没有运行时配置；harness 将使用引导配置兜底）")
		return nil
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "SECTION\tVERSION\tUPDATED\tSUMMARY")
	for _, e := range entries {
		summary, err := summarize(r, e)
		if err != nil {
			summary = "解密失败: " + err.Error()
		}
		fmt.Fprintf(w, "%s\t%d\t%s\t%s\n", e.Section, e.Version, e.UpdatedAt.Format(time.RFC3339), summary)
	}
	return w.Flush()
}

func get(ctx context.Context, repo store.SettingsRepo, r *settings.Resolver, section string) error {
	if section == "" {
		return errors.New("需要 --section live|agent|tools")
	}
	e, err := repo.Get(ctx, section)
	if err != nil {
		return err
	}
	plain, err := r.DecryptEntry(e)
	if err != nil {
		return err
	}

	var ch settings.Channel
	if json.Unmarshal(plain, &ch) == nil && (ch.APIKey != "" || ch.Model != "") {
		out, _ := json.MarshalIndent(ch.Redacted(), "", "  ")
		fmt.Println(string(out))
		return nil
	}
	var generic map[string]any
	if err := json.Unmarshal(plain, &generic); err != nil {
		fmt.Println(string(plain))
		return nil
	}
	out, _ := json.MarshalIndent(generic, "", "  ")
	fmt.Println(string(out))
	return nil
}

func summarize(r *settings.Resolver, e store.SettingsEntry) (string, error) {
	plain, err := r.DecryptEntry(e)
	if err != nil {
		return "", err
	}
	var ch settings.Channel
	if err := json.Unmarshal(plain, &ch); err == nil && (ch.Model != "" || ch.APIKey != "") {
		ch = ch.Redacted()
		return fmt.Sprintf("enabled=%v model=%s base_url=%s workspace=%s key=%s",
			ch.Enabled, ch.Model, ch.BaseURL, ch.WorkspaceID, ch.APIKey), nil
	}
	return string(plain), nil
}

func readJSON(v string) ([]byte, error) {
	if strings.HasPrefix(strings.TrimSpace(v), "{") {
		return []byte(v), nil
	}
	raw, err := os.ReadFile(v)
	if err != nil {
		return nil, fmt.Errorf("读取 %s: %w", v, err)
	}
	return raw, nil
}
