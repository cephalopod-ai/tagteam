package tagteam

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"

	"github.com/cephalopod-ai/tagteam/internal/acpwire"
	"github.com/cephalopod-ai/tagteam/internal/sharedcatalog"
)

// ModelCatalogEntry describes the models a configured adapter exposes. Live
// provider discovery is preferred; maintained or configured entries remain
// visible with an explicit warning when discovery is unavailable.
type ModelCatalogEntry struct {
	Adapter string   `json:"adapter"`
	Source  string   `json:"source"`
	Default string   `json:"default,omitempty"`
	Models  []string `json:"models,omitempty"`
	Error   string   `json:"error,omitempty"`
}

type modelDiscovery struct {
	Source  string
	Default string
	Models  []string
}

type modelDiscoverer interface {
	DiscoverModels(ctx context.Context, workdir string) (modelDiscovery, error)
}

// DiscoverModelCatalogs inspects every configured adapter. Providers with a
// native model-list surface are queried concurrently so one slow provider does
// not serially delay the entire catalog.
func DiscoverModelCatalogs(ctx context.Context, cfg Config, workdir string) []ModelCatalogEntry {
	entries := []ModelCatalogEntry{
		fallbackModelCatalog("codex", cfg.Adapters.Codex.DefaultModel),
		fallbackModelCatalog("codex-oss", cfg.Adapters.CodexOSS.DefaultModel),
		fallbackModelCatalog("claude", cfg.Adapters.Claude.DefaultModel),
		fallbackModelCatalog("agy", cfg.Adapters.Agy.DefaultModel),
		fallbackModelCatalog("gosling", cfg.Adapters.Gosling.DefaultModel),
		fallbackModelCatalog("grok", cfg.Adapters.Grok.DefaultModel),
		fallbackModelCatalog("openai-compatible", cfg.Adapters.OpenAICompatible.DefaultModel),
		fallbackModelCatalog("mistral-acp", cfg.Adapters.MistralAcp.DefaultModel),
	}
	discoverers := map[string]modelDiscoverer{
		"agy":  &AgyAdapter{DefaultModel: cfg.Adapters.Agy.DefaultModel, EnvOverlay: cfg.EnvOverlay},
		"grok": &GrokAdapter{DefaultModel: cfg.Adapters.Grok.DefaultModel, EnvOverlay: cfg.EnvOverlay},
		"mistral-acp": &MistralAcpAdapter{
			Binary:       cfg.Adapters.MistralAcp.Binary,
			SessionMode:  cfg.Adapters.MistralAcp.SessionMode,
			DefaultModel: cfg.Adapters.MistralAcp.DefaultModel,
			ExtraArgs:    cfg.Adapters.MistralAcp.ExtraArgs,
			EnvOverlay:   cfg.EnvOverlay,
		},
	}

	var wg sync.WaitGroup
	for index := range entries {
		discoverer, ok := discoverers[entries[index].Adapter]
		if !ok {
			continue
		}
		wg.Add(1)
		go func(index int, discoverer modelDiscoverer) {
			defer wg.Done()
			live, err := discoverer.DiscoverModels(ctx, workdir)
			if err != nil {
				entries[index].Error = redactSecretsWithOverlay(err.Error(), cfg.EnvOverlay)
				return
			}
			entries[index].Source = live.Source
			entries[index].Default = live.Default
			entries[index].Models = sharedcatalog.UniqueModels(live.Models, live.Default)
		}(index, discoverer)
	}
	wg.Wait()
	return entries
}

func fallbackModelCatalog(adapter, configuredDefault string) ModelCatalogEntry {
	models := sharedcatalog.MaintainedModelsFor(adapter)
	source := "maintained"
	if len(models) == 0 {
		source = "config"
	}
	return ModelCatalogEntry{
		Adapter: adapter,
		Source:  source,
		Default: strings.TrimSpace(configuredDefault),
		Models:  sharedcatalog.UniqueModels(models, configuredDefault),
	}
}

func (a *AgyAdapter) DiscoverModels(ctx context.Context, workdir string) (modelDiscovery, error) {
	cmd := newModelListCommand(ctx, "agy", workdir, a.EnvOverlay, "models")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return modelDiscovery{}, modelListError("agy", out, err)
	}
	models := sharedcatalog.ParseAgyModelList(out)
	if len(models) == 0 {
		return modelDiscovery{}, fmt.Errorf("agy models returned no parseable model IDs")
	}
	return modelDiscovery{Source: "cli", Default: a.DefaultModel, Models: models}, nil
}

func (a *GrokAdapter) DiscoverModels(ctx context.Context, workdir string) (modelDiscovery, error) {
	cmd := newModelListCommand(ctx, "grok", workdir, a.EnvOverlay, "models")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return modelDiscovery{}, modelListError("grok", out, err)
	}
	models, defaultModel := sharedcatalog.ParseGrokModelList(out)
	if len(models) == 0 {
		return modelDiscovery{}, fmt.Errorf("grok models returned no parseable model IDs")
	}
	if defaultModel == "" {
		defaultModel = a.DefaultModel
	}
	return modelDiscovery{Source: "cli", Default: defaultModel, Models: models}, nil
}

func newModelListCommand(ctx context.Context, binary, workdir string, overlay map[string]string, args ...string) *exec.Cmd {
	cmd := execCommandContext(ctx, binary, args...)
	prepareProcessTree(cmd)
	cmd.Dir = workdir
	cmd.Env = mergeRestrictedCommandEnv(overlay, nil)
	return cmd
}

func modelListError(adapter string, output []byte, err error) error {
	detail := strings.TrimSpace(string(output))
	if len(detail) > 512 {
		detail = detail[:512] + "..."
	}
	if detail == "" {
		return fmt.Errorf("%s model discovery failed: %w", adapter, err)
	}
	return fmt.Errorf("%s model discovery failed: %w: %s", adapter, err, detail)
}

// lockedBuffer is a bytes.Buffer safe for one writer goroutine and a
// concurrent reader. boundedBuffer is not: it is only ever read after the
// process whose output it captured has been waited on.
type lockedBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *lockedBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(data)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

func (a *MistralAcpAdapter) DiscoverModels(ctx context.Context, workdir string) (modelDiscovery, error) {
	procCtx, stopProc := context.WithCancel(ctx)
	defer stopProc()
	argv := append([]string{a.binary()}, a.ExtraArgs...)
	cmd := execCommandContext(procCtx, argv[0], argv[1:]...)
	prepareProcessTree(cmd)
	cmd.Dir = workdir
	cmd.Env = mergeRestrictedCommandEnv(a.EnvOverlay, nil)
	// The diagnostic below is read while the child is still running (the
	// process is only reaped in the deferred cleanup), so os/exec's copy
	// goroutine and this function touch the buffer concurrently.
	stderr := &lockedBuffer{}
	cmd.Stderr = stderr

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return modelDiscovery{}, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return modelDiscovery{}, err
	}
	if err := cmd.Start(); err != nil {
		return modelDiscovery{}, fmt.Errorf("mistral-acp model discovery could not start: %w", err)
	}

	rpc := acpwire.New(stdin)
	serveDone := make(chan error, 1)
	go func() { serveDone <- rpc.Serve(stdout) }()
	var reapOnce sync.Once
	reap := func() {
		reapOnce.Do(func() {
			stopProc()
			_ = stdin.Close()
			<-serveDone
			_ = cmd.Wait()
		})
	}
	defer reap()

	newSession, err := a.newACPSession(procCtx, rpc, workdir, a.EnvOverlay)
	if err != nil {
		return modelDiscovery{}, fmt.Errorf("mistral-acp model discovery %w", err)
	}
	defaultModel, models := acpwire.ModelConfig(newSession.ConfigOptions)
	if len(models) == 0 {
		// Reap the agent before reading its diagnostic: nothing orders the
		// child's stderr write against the session/new reply this function
		// just consumed, so reading the buffer while os/exec's copy goroutine
		// is still draining the pipe can drop the very explanation this error
		// exists to surface. cmd.Wait blocks until that copy has finished.
		reap()
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			return modelDiscovery{}, fmt.Errorf("mistral-acp session advertised no model options: %s", detail)
		}
		return modelDiscovery{}, fmt.Errorf("mistral-acp session advertised no model options")
	}
	return modelDiscovery{Source: "acp", Default: defaultModel, Models: models}, nil
}
