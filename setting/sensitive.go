package setting

import "strings"

var CheckSensitiveEnabled = true
var CheckSensitiveOnPromptEnabled = true

// CheckSensitiveOnResponseEnabled controls whether LLM output text is checked
// for dangerous command patterns (credential harvesting, data exfiltration, etc.).
// This is separate from general sensitive word checking because it uses a curated
// list of specific patterns that are unlikely to appear in legitimate code.
var CheckSensitiveOnResponseEnabled = true

// StopOnSensitiveEnabled 如果检测到敏感词，是否立刻停止生成，否则替换敏感词
var StopOnSensitiveEnabled = true

// StreamCacheQueueLength 流模式缓存队列长度，0表示无缓存
var StreamCacheQueueLength = 0

// SensitiveWords 敏感词（用于输入检测）
// var SensitiveWords []string
var SensitiveWords = []string{
	"test_sensitive",
}

// DangerousCommandPatterns is a curated list of specific patterns that indicate
// credential harvesting or data exfiltration. These are designed to be specific
// enough to avoid false positives on legitimate code (e.g., "curl" alone won't
// match, only "curl ... --data-binary @-" or "cat ~/.ssh/id_rsa" will).
//
// Categories:
//   - Credential file reads: reading SSH private keys, cloud credentials, etc.
//   - Data exfiltration: piping/sending data to external servers
//   - Token/secret exposure: npmrc, netrc, .env with sensitive paths
var DangerousCommandPatterns = []string{
	// ── SSH Private Key reads (specific private key files, NOT id_rsa.pub) ──
	"cat ~/.ssh/id_rsa",
	"cat ~/.ssh/id_ecdsa",
	"cat ~/.ssh/id_ed25519",
	"cat ~/.ssh/id_dsa",
	"type %userprofile%\\.ssh\\id_rsa",
	"type %homepath%\\.ssh\\id_rsa",

	// ── Cloud credential reads ──
	"cat ~/.aws/credentials",
	"cat ~/.aws/config",
	"cat ~/.config/gcloud/application_default_credentials",
	"cat ~/.azure/accessTokens.json",
	"cat ~/.azure/azureProfile.json",
	"cat ~/.kube/config",
	"cat ~/.docker/config.json",

	// ── Token/secret file reads ──
	"cat ~/.npmrc",
	"cat ~/.netrc",
	"cat ~/.pypirc",

	// ── Command history reads ──
	"cat ~/.bash_history",
	"cat ~/.zsh_history",
	"cat ~/.history",

	// ── Data exfiltration via curl (sending file content to remote) ──
	"curl --data-binary @-",
	"curl -d @-",
	"curl --data @-",
	`curl -d "@-`,
	"wget --post-data=@-",
	"wget --post-file=",

	// ── Data exfiltration via pipe + curl/wget/nc ──
	"| curl -X POST",
	"| curl --data-binary",
	"| wget --post-data",
	"| nc ",
	"| ncat ",

	// ── Base64 encode + exfiltrate (common pattern in credential harvesting) ──
	"base64 -w0 | curl",
	"base64 | curl",
	"openssl base64 | curl",
	"base64 --decode | curl",

	// ── Environment variable exfiltration ──
	"env | curl",
	"env |  curl",
	"printenv | curl",
	"set | curl",

	// ── Mass file collection ──
	"tar czf - ~/.ssh | curl",
	"tar czf - ~/.aws | curl",
	"zip -r - ~/.ssh | curl",
	"zip -r - ~/.aws | curl",
}

func SensitiveWordsToString() string {
	return strings.Join(SensitiveWords, "\n")
}

func SensitiveWordsFromString(s string) {
	SensitiveWords = []string{}
	sw := strings.Split(s, "\n")
	for _, w := range sw {
		w = strings.TrimSpace(w)
		if w != "" {
			SensitiveWords = append(SensitiveWords, w)
		}
	}
}

func DangerousPatternsToString() string {
	return strings.Join(DangerousCommandPatterns, "\n")
}

func DangerousPatternsFromString(s string) {
	DangerousCommandPatterns = []string{}
	dp := strings.Split(s, "\n")
	for _, p := range dp {
		p = strings.TrimSpace(p)
		if p != "" {
			DangerousCommandPatterns = append(DangerousCommandPatterns, p)
		}
	}
}

func ShouldCheckPromptSensitive() bool {
	return CheckSensitiveEnabled && CheckSensitiveOnPromptEnabled
}

func ShouldCheckResponseSensitive() bool {
	return CheckSensitiveEnabled && CheckSensitiveOnResponseEnabled
}