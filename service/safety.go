package service

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting"
)

type SafetyFinding struct {
	RuleID    string `json:"rule_id"`
	Scope     string `json:"scope"`
	Direction string `json:"direction"`
	Action    string `json:"action"`
	Pattern   string `json:"pattern"`
}

type SafetyDecision struct {
	Matched         bool            `json:"matched"`
	Blocked         bool            `json:"blocked"`
	Action          string          `json:"action"`
	Sanitized       string          `json:"-"`
	Findings        []SafetyFinding `json:"findings,omitempty"`
	MediaUnreviewed int             `json:"media_unreviewed,omitempty"`
	ProviderError   string          `json:"provider_error,omitempty"`
}

func SafetyModeRank(mode string) int {
	switch mode {
	case setting.SafetyModeBlock:
		return 3
	case setting.SafetyModeRedact:
		return 2
	case setting.SafetyModeAudit:
		return 1
	default:
		return 0
	}
}

func strongerSafetyAction(current, candidate string) string {
	if SafetyModeRank(candidate) > SafetyModeRank(current) {
		return candidate
	}
	return current
}

func MergeSafetyDecisions(base SafetyDecision, extra SafetyDecision) SafetyDecision {
	if extra.Matched {
		base.Matched = true
		base.Findings = append(base.Findings, extra.Findings...)
		base.Action = strongerSafetyAction(base.Action, extra.Action)
		if extra.MediaUnreviewed > base.MediaUnreviewed {
			base.MediaUnreviewed = extra.MediaUnreviewed
		}
		if extra.ProviderError != "" {
			base.ProviderError = extra.ProviderError
		}
	}
	if base.Sanitized == "" {
		base.Sanitized = extra.Sanitized
	} else if extra.Sanitized != "" {
		base.Sanitized = extra.Sanitized
	}
	base.Blocked = base.Action == setting.SafetyModeBlock
	return base
}

func safetyRuleMatchesRule(rule setting.SafetyRule, info *relaycommon.RelayInfo, direction string) bool {
	if rule.Direction != setting.SafetyDirectionBoth && rule.Direction != direction {
		return false
	}
	if info == nil {
		return rule.Scope == setting.SafetyScopeGlobal
	}
	switch rule.Scope {
	case setting.SafetyScopeGlobal:
		return true
	case setting.SafetyScopeUser:
		return rule.Value == strconv.Itoa(info.UserId)
	case setting.SafetyScopeToken:
		return rule.Value == strconv.Itoa(info.TokenId)
	case setting.SafetyScopeModel:
		return rule.Value == info.OriginModelName || (info.ChannelMeta != nil && rule.Value == info.UpstreamModelName)
	case setting.SafetyScopeChannel:
		return info.ChannelId > 0 && rule.Value == strconv.Itoa(info.ChannelId)
	default:
		return false
	}
}

func safetyRuleHit(text, pattern string, regex bool) (bool, string) {
	if text == "" || pattern == "" {
		return false, text
	}
	if regex {
		compiled, err := regexp.Compile("(?i)" + pattern)
		if err != nil {
			return false, text
		}
		if !compiled.MatchString(text) {
			return false, text
		}
		return true, compiled.ReplaceAllString(text, "[REDACTED]")
	}
	lowerText := strings.ToLower(text)
	if !strings.Contains(lowerText, strings.ToLower(pattern)) {
		return false, text
	}
	compiled := regexp.MustCompile("(?i)" + regexp.QuoteMeta(pattern))
	return true, compiled.ReplaceAllString(text, "[REDACTED]")
}

// EvaluateSafety applies the configured rules to one extracted content block.
// Rules are intentionally evaluated with strictest-action-wins semantics.
func EvaluateSafety(info *relaycommon.RelayInfo, direction string, content string, mediaCount int) SafetyDecision {
	policy := setting.SafetyPolicyConfig
	decision := SafetyDecision{Sanitized: content}
	if !setting.SafetyPolicyActive() {
		return decision
	}

	sanitized := content
	if direction == setting.SafetyDirectionOutput || direction == setting.SafetyDirectionInput || direction == setting.SafetyDirectionBoth {
		matched, patterns, cleaned := CheckDangerousCommands(content)
		if matched {
			decision.Matched = true
			decision.Action = strongerSafetyAction(decision.Action, policy.DangerousCommandMode)
			sanitized = cleaned
			for _, pattern := range patterns {
				decision.Findings = append(decision.Findings, SafetyFinding{
					RuleID: "builtin-dangerous-command", Scope: setting.SafetyScopeGlobal,
					Direction: direction, Action: policy.DangerousCommandMode, Pattern: pattern,
				})
			}
		}
	}

	for _, rule := range policy.Rules {
		if !safetyRuleMatchesRule(rule, info, direction) {
			continue
		}
		matched, cleaned := safetyRuleHit(content, rule.Pattern, rule.Regex)
		if !matched {
			continue
		}
		decision.Matched = true
		decision.Action = strongerSafetyAction(decision.Action, rule.Action)
		sanitized = cleaned
		decision.Findings = append(decision.Findings, SafetyFinding{
			RuleID: rule.ID, Scope: rule.Scope, Direction: direction,
			Action: rule.Action, Pattern: rule.Pattern,
		})
	}

	if mediaCount > 0 && (direction == setting.SafetyDirectionInput || direction == setting.SafetyDirectionBoth) {
		if policy.MediaPolicy == setting.SafetyMediaPolicyBlockIfUnscanned {
			decision.Matched = true
			decision.MediaUnreviewed = mediaCount
			decision.Action = strongerSafetyAction(decision.Action, setting.SafetyModeBlock)
			decision.Findings = append(decision.Findings, SafetyFinding{
				RuleID: "media-unreviewed", Scope: setting.SafetyScopeGlobal,
				Direction: direction, Action: setting.SafetyModeBlock,
				Pattern: "media_without_review_provider",
			})
		} else {
			decision.Matched = true
			decision.MediaUnreviewed = mediaCount
			decision.Action = strongerSafetyAction(decision.Action, setting.SafetyModeAudit)
		}
	}

	if decision.Action == "" {
		decision.Action = setting.SafetyModeAudit
	}
	decision.Sanitized = sanitized
	decision.Blocked = decision.Action == setting.SafetyModeBlock
	return decision
}

// SafetyStreamGuard buffers a small suffix so patterns split across SSE chunks
// are still detected before they reach the client.
type SafetyStreamGuard struct {
	Policy    setting.SafetyPolicy
	Info      *relaycommon.RelayInfo
	Direction string
	Pending   string
	AuditText string
}

func NewSafetyStreamGuard(info *relaycommon.RelayInfo, direction string) *SafetyStreamGuard {
	policy := setting.SafetyPolicyConfig
	if !setting.SafetyPolicyActive() {
		policy.Enabled = false
	}
	return &SafetyStreamGuard{
		Policy: policy, Info: info, Direction: direction,
	}
}

func (g *SafetyStreamGuard) Feed(text string, final bool) (string, SafetyDecision) {
	if g == nil || !g.Policy.Enabled || text == "" && !final {
		return text, SafetyDecision{Sanitized: text}
	}
	window := g.Policy.StreamWindowBytes
	if window <= 0 {
		window = 4096
	}

	combined := g.Pending + text
	if g.Policy.DefaultMode == setting.SafetyModeAudit && g.Policy.DangerousCommandMode == setting.SafetyModeAudit {
		g.AuditText += text
		if len(g.AuditText) > 65536 {
			g.AuditText = g.AuditText[len(g.AuditText)-32768:]
		}
		decision := EvaluateSafety(g.Info, g.Direction, g.AuditText, 0)
		return text, decision
	}

	decision := EvaluateSafety(g.Info, g.Direction, combined, 0)
	if decision.Blocked {
		g.Pending = ""
		return "", decision
	}
	if decision.Matched && decision.Action == setting.SafetyModeRedact {
		combined = decision.Sanitized
	}
	if final {
		g.Pending = ""
		return combined, decision
	}
	if len(combined) <= window {
		g.Pending = combined
		return "", decision
	}

	cut := len(combined) - window
	for cut > 0 && cut < len(combined) && !utf8.RuneStart(combined[cut]) {
		cut--
	}
	if cut <= 0 {
		g.Pending = combined
		return "", decision
	}
	emit := combined[:cut]
	g.Pending = combined[cut:]
	return emit, decision
}

func (g *SafetyStreamGuard) Flush() (string, SafetyDecision) {
	if g == nil {
		return "", SafetyDecision{}
	}
	pending := g.Pending
	g.Pending = ""
	return pending, EvaluateSafety(g.Info, g.Direction, pending, 0)
}

func SafetyBlockedError(decision SafetyDecision) error {
	rule := "policy"
	if len(decision.Findings) > 0 && decision.Findings[0].RuleID != "" {
		rule = decision.Findings[0].RuleID
	}
	return fmt.Errorf("request blocked by safety policy: %s", rule)
}
