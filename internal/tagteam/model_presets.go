package tagteam

import "github.com/cephalopod-ai/tagteam/internal/sharedcatalog"

// The model IDs below are the compile-time names the run loop, config
// defaults, and roster refer to. They must exist in the vendored shared
// catalog (internal/sharedcatalog), which is the fleet-wide roster Tribunal
// and control-hooks read from the same canonical source;
// TestModelPresetConstantsExistInSharedCatalog enforces that.
const (
	openAIGPT6Astra       = "gpt-6-astra"
	openAIGPT6Sol         = "gpt-6-sol"
	openAIGPT61Sol        = "gpt-6.1-sol"
	claudeFable52         = "claude-fable-5-2"
	claudeOpus55          = "claude-opus-5-5"
	claudeSonnet55        = "claude-sonnet-5-5"
	claudeHaiku55         = "claude-haiku-5-5"
	grok47                = "grok-4.7"
	agyGeminiCarbonLow    = "gemini-4-carbon-low"
	agyGeminiCarbonMedium = "gemini-4-carbon-medium"
	agyGeminiCarbonHigh   = "gemini-4-carbon-high"

	defaultSupervisorTarget   = "claude:" + claudeOpus55
	defaultSupervisorFallback = "codex:" + openAIGPT6Sol
	defaultWorkerTarget       = "codex:" + openAIGPT61Sol
	// Keep automatic implementation fallback on a model permitted to edit.
	// Gemini is reserved for the scout role in the maintained operator roster.
	defaultWorkerFallback         = "codex:" + openAIGPT6Sol
	defaultRelayCoderTarget       = defaultWorkerTarget
	defaultRelayScoutTarget       = "openai-compatible:gemma4:latest"
	defaultAdversarialCoderTarget = "codex:" + openAIGPT61Sol
	defaultAdversaryTarget        = defaultSupervisorTarget
)

// MaintainedModelTargets returns current first-party picker choices plus the
// pinned compatibility models Tagteam ships by default, read from the shared
// fleet roster so Tagteam, Tribunal, and control-hooks cannot disagree about
// which models exist. Provider model-list commands remain the source of truth
// when live discovery is available.
func MaintainedModelTargets() []string {
	return sharedcatalog.MaintainedTargets(":")
}

// AgyGeminiCarbonModelChoices returns the Agy Gemini 4 Carbon tiers that
// Tagteam exposes in interactive model selection, ordered weakest effort
// first by the shared roster. Target parsing remains open-ended so
// user-configured or newer Agy models continue to work.
func AgyGeminiCarbonModelChoices() []string {
	return sharedcatalog.SeriesModels("gemini-4-carbon")
}

type modeRoleTargets struct {
	Editor   string
	Reviewer string
	Scout    string
}

func mergeContextBudget(dstMax, dstReserved **int, srcMax, srcReserved *int) {
	if srcMax != nil {
		*dstMax = cloneIntPtr(srcMax)
	}
	if srcReserved != nil {
		*dstReserved = cloneIntPtr(srcReserved)
	}
}

func configuredTargetsForMode(defaults DefaultsConfig, mode Mode) modeRoleTargets {
	switch mode {
	case ModeSolo:
		return modeRoleTargets{Editor: defaults.Worker}
	case ModeAdversarial:
		return modeRoleTargets{Editor: defaults.Coder, Reviewer: defaults.Adversary}
	case ModeSupervisor:
		return modeRoleTargets{Editor: defaults.Worker, Reviewer: defaults.Supervisor}
	case ModeRelay:
		editor := defaults.RelayCoder
		if editor == "" {
			// Preserve configurations written before relay_coder existed.
			editor = defaults.Coder
		}
		return modeRoleTargets{Editor: editor, Reviewer: defaults.Supervisor, Scout: defaults.Scout}
	default:
		return modeRoleTargets{}
	}
}
