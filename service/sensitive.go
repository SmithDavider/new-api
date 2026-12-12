package service

import (
	"errors"
	"strings"
	"unicode"

	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting"
	goahocorasick "github.com/anknown/ahocorasick"
)

func CheckSensitiveMessages(messages []dto.Message) ([]string, error) {
	if len(messages) == 0 {
		return nil, nil
	}

	for _, message := range messages {
		arrayContent := message.ParseContent()
		for _, m := range arrayContent {
			if m.Type == "image_url" {
				// TODO: check image url
				continue
			}
			// 检查 text 是否为空
			if m.Text == "" {
				continue
			}
			if ok, words := SensitiveWordContains(m.Text); ok {
				return words, errors.New("sensitive words detected")
			}
		}
	}
	return nil, nil
}

func CheckSensitiveText(text string) (bool, []string) {
	return SensitiveWordContains(text)
}

// SensitiveWordContains 是否包含敏感词，返回是否包含敏感词和敏感词列表
func SensitiveWordContains(text string) (bool, []string) {
	if len(setting.SensitiveWords) == 0 {
		return false, nil
	}
	if len(text) == 0 {
		return false, nil
	}
	checkText := strings.ToLower(text)
	return AcSearch(checkText, setting.SensitiveWords, true)
}

// SensitiveWordReplace 敏感词替换，返回是否包含敏感词和替换后的文本
func SensitiveWordReplace(text string, returnImmediately bool) (bool, []string, string) {
	if len(setting.SensitiveWords) == 0 {
		return false, nil, text
	}
	checkText := strings.ToLower(text)
	m := getOrBuildAC(setting.SensitiveWords)
	hits := m.MultiPatternSearch([]rune(checkText), returnImmediately)
	if len(hits) > 0 {
		words := make([]string, 0, len(hits))
		var builder strings.Builder
		builder.Grow(len(text))
		lastPos := 0

		for _, hit := range hits {
			pos := hit.Pos
			word := string(hit.Word)
			builder.WriteString(text[lastPos:pos])
			builder.WriteString("**###**")
			lastPos = pos + len(word)
			words = append(words, word)
		}
		builder.WriteString(text[lastPos:])
		return true, words, builder.String()
	}
	return false, nil, text
}

// CheckDangerousCommands checks LLM output text for credential harvesting or
// data exfiltration command patterns. It returns:
//   - matched: whether any dangerous pattern was found
//   - patterns: the list of matched patterns (for logging)
//   - sanitized: the text with dangerous parts replaced by "[REDACTED]"
//
// This function is intentionally separate from general sensitive word checking
// because it targets specific command patterns that are unlikely to appear in
// legitimate code, rather than broad keyword matching.
//
// Post-validation is applied to avoid false positives:
//   - SSH private key patterns (id_rsa, id_ecdsa, etc.) are excluded when
//     followed by ".pub" (public key is safe to share)
func CheckDangerousCommands(text string) (matched bool, patterns []string, sanitized string) {
	if len(setting.DangerousCommandPatterns) == 0 {
		return false, nil, text
	}
	if len(text) == 0 {
		return false, nil, text
	}

	// Lower-case rune-by-rune so the matched positions stay aligned with the
	// original text (strings.ToLower can change the rune count of some letters).
	textRunes := []rune(text)
	lowerRunes := make([]rune, len(textRunes))
	for i, r := range textRunes {
		lowerRunes[i] = unicode.ToLower(r)
	}
	m := getOrBuildAC(setting.DangerousCommandPatterns)
	if m == nil {
		return false, nil, text
	}
	hits := m.MultiPatternSearch(lowerRunes, false)
	if len(hits) == 0 {
		return false, nil, text
	}

	// Filter out false positives using post-validation
	// safeSuffixes: if a matched word is immediately followed by any of these,
	// it's considered a false positive and excluded.
	safeSuffixes := []string{
		".pub", // id_rsa.pub is a public key, safe to share
	}

	var validHits []*goahocorasick.Term
	for _, hit := range hits {
		endPos := hit.Pos + len(hit.Word)
		// Check if the matched text is followed by a safe suffix
		isFalsePositive := false
		for _, suffix := range safeSuffixes {
			suffixRunes := []rune(suffix)
			if endPos+len(suffixRunes) <= len(lowerRunes) &&
				string(lowerRunes[endPos:endPos+len(suffixRunes)]) == suffix {
				isFalsePositive = true
				break
			}
		}
		if !isFalsePositive {
			validHits = append(validHits, hit)
		}
	}

	if len(validHits) == 0 {
		return false, nil, text
	}

	patterns = make([]string, 0, len(validHits))
	redacted := map[int]int{} // pos -> length

	for _, hit := range validHits {
		word := string(hit.Word)
		if !contains(patterns, word) {
			patterns = append(patterns, word)
		}
		// Keep the longest match for overlapping positions
		if existingLen, exists := redacted[hit.Pos]; !exists || hit.Pos+len(word) > hit.Pos+existingLen {
			redacted[hit.Pos] = len(word)
		}
	}

	// Build sanitized text with redactions
	// Sort positions and merge overlapping ranges
	type span struct{ start, end int }
	var spans []span
	for pos, length := range redacted {
		spans = append(spans, span{pos, pos + length})
	}
	// Sort by start position
	for i := 0; i < len(spans); i++ {
		for j := i + 1; j < len(spans); j++ {
			if spans[i].start > spans[j].start {
				spans[i], spans[j] = spans[j], spans[i]
			}
		}
	}
	// Merge overlapping spans
	var merged []span
	for _, s := range spans {
		if len(merged) > 0 && s.start <= merged[len(merged)-1].end {
			if s.end > merged[len(merged)-1].end {
				merged[len(merged)-1].end = s.end
			}
		} else {
			merged = append(merged, s)
		}
	}

	// Build sanitized text using the original text (not lowered)
	pos := 0
	var builder strings.Builder
	builder.Grow(len(text))
	for _, s := range merged {
		// Copy text before the redacted span
		if s.start > pos {
			builder.WriteString(string(textRunes[pos:s.start]))
		}
		// Write [REDACTED] placeholder
		builder.WriteString("[REDACTED]")
		pos = s.end
	}
	// Copy remaining text after last redacted span
	if pos < len(textRunes) {
		builder.WriteString(string(textRunes[pos:]))
	}

	return true, patterns, builder.String()
}

func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

// SanitizeResponseContent checks and sanitizes a single text content string
// from an LLM response. If dangerous commands are detected, it returns the
// sanitized text and a flag indicating whether redaction occurred.
// If no dangerous patterns are found, the original text is returned unchanged.
func SanitizeResponseContent(content string) (sanitized string, redacted bool) {
	if !setting.ShouldCheckResponseSensitive() {
		return content, false
	}
	matched, _, sanitized := CheckDangerousCommands(content)
	if matched {
		return sanitized, true
	}
	return content, false
}
