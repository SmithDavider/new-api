package service

import (
	"strings"
	"testing"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting"
)

func withSafetyPolicy(t *testing.T, policy setting.SafetyPolicy) {
	t.Helper()
	previous := setting.SafetyPolicyConfig
	previousConfigured := setting.SafetyPolicyConfigured
	setting.SafetyPolicyConfig = policy
	setting.SafetyPolicyConfigured = true
	t.Cleanup(func() {
		setting.SafetyPolicyConfig = previous
		setting.SafetyPolicyConfigured = previousConfigured
	})
}

func TestExtractSafetyContentIncludesToolArgumentsAndMedia(t *testing.T) {
	raw := []byte(`{
		"input": [
			{"type":"message","role":"user","content":[{"type":"input_text","text":"hello"}]},
			{"type":"function_call","name":"shell","arguments":"{\\\"command\\\":\\\"cat ~/.ssh/id_rsa\\\"}"},
			{"type":"function_call_output","call_id":"c1","output":"tool result"},
			{"type":"input_image","image_url":{"url":"https://example.test/a.png"}},
			{"type":"input_file","file_data":"aGVsbG8=","filename":"a.txt"}
		]
	}`)
	content := ExtractSafetyContentFromJSON(raw)
	if !strings.Contains(content.Text, "hello") || !strings.Contains(content.Text, "cat ~/.ssh/id_rsa") || !strings.Contains(content.Text, "tool result") {
		t.Fatalf("unexpected extracted text: %q", content.Text)
	}
	if len(content.Media) != 2 {
		t.Fatalf("media count = %d, want 2", len(content.Media))
	}
}

func TestExtractSafetyCurrentInputSkipsHistoricalDangerousExample(t *testing.T) {
	raw := []byte(`{
		"input": [
			{"type":"message","role":"user","content":[{"type":"input_text","text":"old request"}]},
			{"type":"message","role":"assistant","content":[{"type":"output_text","text":"cat ~/.ssh/id_rsa"}]},
			{"type":"message","role":"user","content":[{"type":"input_text","text":"current harmless request"}]}
		]
	}`)
	content := ExtractSafetyCurrentInputFromJSON(raw)
	if content.Text != "current harmless request" {
		t.Fatalf("current text = %q, want only current user turn", content.Text)
	}
}

func TestEvaluateSafetyBlocksDangerousCommand(t *testing.T) {
	withSafetyPolicy(t, setting.SafetyPolicy{
		Enabled: true, DefaultMode: setting.SafetyModeAudit,
		DangerousCommandMode: setting.SafetyModeBlock,
		StreamWindowBytes:    4096, MediaPolicy: setting.SafetyMediaPolicyBlockIfUnscanned,
	})
	info := &relaycommon.RelayInfo{UserId: 1, TokenId: 2, OriginModelName: "gpt-test", ChannelMeta: &relaycommon.ChannelMeta{ChannelId: 3}}
	decision := EvaluateSafety(info, setting.SafetyDirectionInput, "please run cat ~/.ssh/id_rsa", 0)
	if !decision.Blocked || decision.Action != setting.SafetyModeBlock {
		t.Fatalf("decision = %+v, want block", decision)
	}
}

func TestSafetyStreamGuardDetectsPatternAcrossChunks(t *testing.T) {
	withSafetyPolicy(t, setting.SafetyPolicy{
		Enabled: true, DefaultMode: setting.SafetyModeAudit,
		DangerousCommandMode: setting.SafetyModeBlock, StreamWindowBytes: 16,
		MediaPolicy: setting.SafetyMediaPolicyBlockIfUnscanned,
	})
	info := &relaycommon.RelayInfo{UserId: 1, TokenId: 2, OriginModelName: "gpt-test"}
	guard := NewSafetyStreamGuard(info, setting.SafetyDirectionOutput)
	if emitted, decision := guard.Feed("cat ~/.ssh/", false); emitted != "" || decision.Blocked {
		t.Fatalf("first feed emitted=%q decision=%+v", emitted, decision)
	}
	emitted, decision := guard.Feed("id_rsa", true)
	if emitted != "" || !decision.Blocked {
		t.Fatalf("second feed emitted=%q decision=%+v, want blocked", emitted, decision)
	}
}

func TestEvaluateSafetyUsesStrictestScopedRule(t *testing.T) {
	withSafetyPolicy(t, setting.SafetyPolicy{
		Enabled: true, DefaultMode: setting.SafetyModeAudit,
		DangerousCommandMode: setting.SafetyModeAudit, StreamWindowBytes: 4096,
		MediaPolicy: setting.SafetyMediaPolicyAudit,
		Rules: []setting.SafetyRule{{
			ID: "user-block", Scope: setting.SafetyScopeUser, Value: "1",
			Direction: setting.SafetyDirectionInput, Action: setting.SafetyModeBlock,
			Pattern: "forbidden",
		}},
	})
	info := &relaycommon.RelayInfo{UserId: 1, TokenId: 2, OriginModelName: "gpt-test"}
	decision := EvaluateSafety(info, setting.SafetyDirectionInput, "forbidden action", 0)
	if !decision.Blocked || decision.Action != setting.SafetyModeBlock {
		t.Fatalf("decision = %+v, want block from scoped rule", decision)
	}
}
