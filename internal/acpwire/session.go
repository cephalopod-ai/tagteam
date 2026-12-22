package acpwire

import (
	"encoding/json"
	"strings"
)

type SessionUpdate struct {
	SessionID string `json:"sessionId"`
	Update    struct {
		Kind    string          `json:"sessionUpdate"`
		Content json.RawMessage `json:"content"`
		Text    json.RawMessage `json:"text"`
	} `json:"update"`
}

// NewSessionResult includes the session configuration advertised by current
// Vibe ACP builds. Model selection is a regular session config option rather
// than a dedicated session/set_model method.
type NewSessionResult struct {
	SessionID     string         `json:"sessionId"`
	ConfigOptions []ConfigOption `json:"configOptions"`
}

type ConfigOption struct {
	ID           string         `json:"id"`
	CurrentValue string         `json:"currentValue"`
	Options      []ConfigChoice `json:"options"`
}

type ConfigChoice struct {
	Value string `json:"value"`
	Name  string `json:"name"`
}

// ModelConfig returns the advertised values. Each host decides how to handle absent options.
func ModelConfig(options []ConfigOption) (string, []string) {
	for _, option := range options {
		if option.ID != "model" {
			continue
		}
		models := make([]string, 0, len(option.Options))
		for _, choice := range option.Options {
			if value := strings.TrimSpace(choice.Value); value != "" {
				models = append(models, value)
			}
		}
		return strings.TrimSpace(option.CurrentValue), models
	}
	return "", nil
}

// MessageChunkText ignores non-assistant updates, including tool output.
func MessageChunkText(u SessionUpdate) string {
	if u.Update.Kind != "agent_message_chunk" && u.Update.Kind != "agent_message_text" {
		return ""
	}
	if text := contentText(u.Update.Content); text != "" {
		return text
	}
	return contentText(u.Update.Text)
}

// contentText reads a ContentBlock's text whether it arrives as a bare
// JSON string or as {"type":"text","text":"..."}.
func contentText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var block struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &block); err == nil {
		return block.Text
	}
	return ""
}
