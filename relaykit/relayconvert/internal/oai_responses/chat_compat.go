package oairesponses

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/relayconvert/convmeta"
	kitutil "github.com/QuantumNous/new-api/relaykit/relayconvert/kitutil"
)

// Codex sends hosted and freeform tools that plain Chat Completions upstreams
// reject. The helpers below rewrite them into ordinary function tools (and the
// reverse direction in the response converter) instead of failing the request.
//
// The names and wording mirror what CC Switch's local proxy does for the same
// client, so switching the forwarding layer does not change what the model
// sees.
const (
	chatCustomToolInputField       = "input"
	chatCustomToolInputDescription = "Raw string input for the original custom tool. Preserve formatting exactly and follow the original tool definition embedded in the description."
	chatCustomToolMetadataHeading  = "Original tool definition:"
	chatToolSearchName             = "tool_search"
	chatToolSearchDescription      = "Search and load Codex tools, plugins, connectors, and MCP namespaces for the current task."
	chatToolNameMaxLen             = 64

	commandSessionsOpenTag  = "<command_sessions>"
	commandSessionsCloseTag = "</command_sessions>"

	orphanToolOutputMarker = "[tool_result without a matching tool_call]"

	// chatToolMediaMarker replaces inline media inside a chat tool result.
	// Images/files cannot live in a chat "tool" message, so they are moved to
	// a following user message whose content carries the native media parts.
	chatToolMediaMarker = "[tool result media moved to the following message]"

	chatOpaqueCompactionNote = "[earlier conversation was compacted; the summary is stored in a format this model cannot read]"

	chatCompactionSummaryPrefix = "Another language model started to solve this problem and produced a summary of its thinking process. You also have access to the state of the tools that were used by that language model. Use this to build on the work that has already been done and avoid duplicating work. Here is the summary produced by the other language model, use the information in this summary to assist with your own analysis:"
	chatCompactionPrompt        = "You are performing a CONTEXT CHECKPOINT COMPACTION. Create a handoff summary for another LLM that will resume the task.\n\nInclude:\n- Current progress and key decisions made\n- Important context, constraints, or user preferences\n- What remains to be done (clear next steps)\n- Any critical data, examples, or references needed to continue\n\nBe concise, structured, and focused on helping the next LLM seamlessly continue the work.\n"
)

// BuildChatToolPlan derives the tool mapping produced by
// ResponsesRequestToChatCompletionsRequest for the same request.
func BuildChatToolPlan(req *dto.OpenAIResponsesRequest) convmeta.ResponsesChatToolPlan {
	decls := collectChatToolDecls(req)
	_, plan := buildChatTools(decls)
	return plan
}

// ChatToolsForRequest returns the chat-completions tool list and the mapping
// needed by the reverse conversion.
func ChatToolsForRequest(req *dto.OpenAIResponsesRequest) ([]dto.ToolCallRequest, convmeta.ResponsesChatToolPlan) {
	return buildChatTools(collectChatToolDecls(req))
}

type chatToolDecl struct {
	original  string
	chatName  string
	kind      string
	namespace string
	raw       map[string]any
}

func buildChatTools(decls []chatToolDecl) ([]dto.ToolCallRequest, convmeta.ResponsesChatToolPlan) {
	plan := convmeta.ResponsesChatToolPlan{
		ChatNames:           make(map[string]string, len(decls)),
		OriginalNames:       make(map[string]string, len(decls)),
		CustomTools:         make(map[string]string),
		NamespacedNames:     make(map[string]convmeta.ResponsesNamespacedTool),
		NamespacedChatNames: make(map[string]string),
	}
	tools := make([]dto.ToolCallRequest, 0, len(decls))
	for _, decl := range decls {
		var fn dto.FunctionRequest
		switch decl.kind {
		case "custom":
			fn = dto.FunctionRequest{
				Name:        decl.chatName,
				Description: customToolDescription(decl.raw),
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						chatCustomToolInputField: map[string]any{
							"type":        "string",
							"description": chatCustomToolInputDescription,
						},
					},
					"required": []any{chatCustomToolInputField},
				},
			}
			plan.CustomTools[decl.chatName] = decl.original
		case "tool_search":
			fn = dto.FunctionRequest{
				Name:        decl.chatName,
				Description: chatToolSearchDescription,
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"query": map[string]any{
							"type":        "string",
							"description": "Search query for tools or connectors to load.",
						},
						"limit": map[string]any{
							"type":        "integer",
							"description": "Maximum number of tool groups to return.",
						},
					},
					"required": []any{"query"},
				},
			}
			plan.ToolSearchName = decl.chatName
		default:
			fn = dto.FunctionRequest{
				Name:        decl.chatName,
				Description: toolDescription(decl.raw),
				Parameters:  normalizeFunctionParameters(toolParameters(decl.raw)),
			}
		}
		tools = append(tools, dto.ToolCallRequest{Type: "function", Function: fn})
		if decl.original != "" && decl.namespace == "" {
			plan.ChatNames[decl.original] = decl.chatName
		}
		if decl.namespace != "" {
			plan.NamespacedNames[decl.chatName] = convmeta.ResponsesNamespacedTool{
				Namespace: decl.namespace,
				Name:      decl.original,
			}
			plan.NamespacedChatNames[convmeta.NamespaceKey(decl.namespace, decl.original)] = decl.chatName
		}
		plan.OriginalNames[decl.chatName] = decl.original
	}
	return tools, plan
}

func collectChatToolDecls(req *dto.OpenAIResponsesRequest) []chatToolDecl {
	if req == nil {
		return nil
	}
	rawTools := parseToolArray(req.Tools)
	// Codex can declare extra tools inline through `additional_tools` carriers.
	// They participate in the same request, so expose them the same way.
	for _, item := range parseInputItems(req.Input) {
		if strings.TrimSpace(kitutil.Interface2String(item["type"])) != "additional_tools" {
			continue
		}
		rawTools = append(rawTools, parseToolArray(item["tools"])...)
	}
	used := make(map[string]int, len(rawTools))
	seen := make(map[string]bool, len(rawTools))
	decls := make([]chatToolDecl, 0, len(rawTools))
	for _, tool := range rawTools {
		kind := strings.TrimSpace(kitutil.Interface2String(tool["type"]))
		if kind == "namespace" {
			// Codex declares plugin/MCP tools as {"type":"namespace","name":"mcp__x",
			// "tools":[...]}. Chat upstreams only understand flat function tools,
			// so lift every child out with a "<namespace>__<name>" function name.
			namespace := strings.TrimSpace(toolName(tool))
			if namespace == "" {
				continue
			}
			for _, child := range parseToolArray(tool["tools"]) {
				childKind := strings.TrimSpace(kitutil.Interface2String(child["type"]))
				if childKind != "function" && childKind != "custom" {
					continue
				}
				childName := strings.TrimSpace(toolName(child))
				if childName == "" {
					continue
				}
				dedupeKey := "namespace\x00" + namespace + "\x00" + childKind + "\x00" + childName
				if seen[dedupeKey] {
					continue
				}
				seen[dedupeKey] = true
				chatName := dedupeChatToolName(sanitizeChatToolName(namespace+"__"+childName), used)
				if chatName == "" {
					continue
				}
				decls = append(decls, chatToolDecl{
					original:  childName,
					chatName:  chatName,
					kind:      childKind,
					namespace: namespace,
					raw:       child,
				})
			}
			continue
		}
		original := strings.TrimSpace(toolName(tool))
		switch kind {
		case "function", "custom", "tool_search":
		default:
			// Hosted tools without a chat equivalent (web_search, local_shell,
			// image_generation, ...) are dropped: forwarding them verbatim makes
			// strict upstreams reject the whole request.
			continue
		}
		if kind != "tool_search" && original == "" {
			continue
		}
		dedupeKey := kind + "\x00" + original
		if seen[dedupeKey] {
			continue
		}
		seen[dedupeKey] = true
		base := original
		if kind == "tool_search" {
			base = chatToolSearchName
		}
		chatName := dedupeChatToolName(sanitizeChatToolName(base), used)
		if chatName == "" {
			continue
		}
		decls = append(decls, chatToolDecl{original: original, chatName: chatName, kind: kind, raw: tool})
	}
	return decls
}

func parseToolArray(raw any) []map[string]any {
	if raw == nil {
		return nil
	}
	switch value := raw.(type) {
	case json.RawMessage:
		return parseToolArrayJSON(value)
	case []byte:
		return parseToolArrayJSON(value)
	case []any:
		out := make([]map[string]any, 0, len(value))
		for _, item := range value {
			if tool, ok := item.(map[string]any); ok {
				out = append(out, tool)
			}
		}
		return out
	case []map[string]any:
		return value
	default:
		encoded, err := kitutil.Marshal(raw)
		if err != nil {
			return nil
		}
		return parseToolArrayJSON(encoded)
	}
}

func parseToolArrayJSON(raw json.RawMessage) []map[string]any {
	if !rawJSONPresent(raw) {
		return nil
	}
	var tools []map[string]any
	if err := kitutil.Unmarshal(raw, &tools); err != nil {
		return nil
	}
	return tools
}

func toolEnvelope(tool map[string]any) map[string]any {
	if fn, ok := tool["function"].(map[string]any); ok {
		return fn
	}
	return tool
}

func toolName(tool map[string]any) string {
	return kitutil.Interface2String(toolEnvelope(tool)["name"])
}

func toolDescription(tool map[string]any) string {
	return kitutil.Interface2String(toolEnvelope(tool)["description"])
}

func toolParameters(tool map[string]any) any {
	return toolEnvelope(tool)["parameters"]
}

func customToolDescription(tool map[string]any) string {
	return chatCustomToolMetadataHeading + "\n```json\n" + canonicalJSONString(tool) + "\n```"
}

func normalizeFunctionParameters(params any) any {
	object, ok := params.(map[string]any)
	if !ok || object == nil {
		return map[string]any{"type": "object", "properties": map[string]any{}}
	}
	normalized := make(map[string]any, len(object))
	for key, value := range object {
		normalized[key] = value
	}
	if normalized["type"] == nil {
		normalized["type"] = "object"
	}
	if _, ok := normalized["properties"]; !ok {
		normalized["properties"] = map[string]any{}
	}
	// `required: null` is rejected by strict gateways.
	if required, exists := normalized["required"]; exists && required == nil {
		delete(normalized, "required")
	}
	return normalized
}

func sanitizeChatToolName(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var builder strings.Builder
	builder.Grow(len(raw))
	for _, r := range raw {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
			builder.WriteRune(r)
		default:
			builder.WriteByte('_')
		}
	}
	name := strings.Trim(builder.String(), "_")
	if len(name) > chatToolNameMaxLen {
		name = name[:chatToolNameMaxLen]
	}
	if name == "" {
		return "tool"
	}
	return name
}

func dedupeChatToolName(base string, used map[string]int) string {
	if base == "" {
		return ""
	}
	count := used[base]
	used[base] = count + 1
	if count == 0 {
		return base
	}
	suffix := fmt.Sprintf("_%d", count+1)
	prefix := base
	if len(prefix)+len(suffix) > chatToolNameMaxLen {
		prefix = prefix[:chatToolNameMaxLen-len(suffix)]
	}
	return prefix + suffix
}

func canonicalJSONString(value any) string {
	if value == nil {
		return "null"
	}
	encoded, err := kitutil.Marshal(value)
	if err != nil {
		return kitutil.Interface2String(value)
	}
	var buffer bytes.Buffer
	if err := json.Compact(&buffer, encoded); err != nil {
		return string(encoded)
	}
	return buffer.String()
}

// buildChatMessages converts a Responses input into chat messages, repairing
// the shapes that strict chat-completions upstreams reject: empty user
// messages, orphaned tool results, mid-conversation system messages, replayed
// reasoning items and custom tool history items.
func buildChatMessages(req *dto.OpenAIResponsesRequest) ([]dto.Message, error) {
	builder := &chatMessageBuilder{
		knownCallIDs: make(map[string]bool),
		plan:         BuildChatToolPlan(req),
	}
	if instructions, err := responsesJSONString(req.Instructions); err == nil {
		if text := strings.TrimSpace(instructions); text != "" {
			builder.systemChunks = append(builder.systemChunks, text)
		}
	}

	if !rawJSONPresent(req.Input) {
		return builder.finish(), nil
	}
	switch kitutil.GetJsonType(req.Input) {
	case "string":
		input, err := responsesJSONString(req.Input)
		if err != nil {
			return nil, fmt.Errorf("invalid input string: %w", err)
		}
		builder.addUserContent(input)
		return builder.finish(), nil
	case "array":
		items := parseInputItems(req.Input)
		followedByUser := followedByUserFlags(items)
		for index, item := range items {
			if err := builder.consumeInputItem(item, followedByUser[index]); err != nil {
				return nil, err
			}
		}
		return builder.finish(), nil
	default:
		return nil, fmt.Errorf("unsupported responses input type %q", kitutil.GetJsonType(req.Input))
	}
}

func parseInputItems(raw any) []map[string]any {
	if raw == nil {
		return nil
	}
	switch value := raw.(type) {
	case json.RawMessage:
		return parseInputItemsJSON(value)
	case []byte:
		return parseInputItemsJSON(value)
	case []any:
		out := make([]map[string]any, 0, len(value))
		for _, item := range value {
			if entry, ok := item.(map[string]any); ok {
				out = append(out, entry)
			}
		}
		return out
	case []map[string]any:
		return value
	default:
		encoded, err := kitutil.Marshal(raw)
		if err != nil {
			return nil
		}
		return parseInputItemsJSON(encoded)
	}
}

func parseInputItemsJSON(raw json.RawMessage) []map[string]any {
	if !rawJSONPresent(raw) || kitutil.GetJsonType(raw) != "array" {
		return nil
	}
	var items []map[string]any
	if err := kitutil.Unmarshal(raw, &items); err != nil {
		return nil
	}
	return items
}

func isSystemLikeItem(item map[string]any) bool {
	role := strings.TrimSpace(kitutil.Interface2String(item["role"]))
	return role == "system" || role == "developer"
}

// followedByUserFlags mirrors the proxy rule used to decide whether a system
// message that appears mid-conversation can be hoisted: only when the next
// non-system entry is not a user message.
func followedByUserFlags(items []map[string]any) []bool {
	flags := make([]bool, len(items))
	nextIsUser := false
	for index := len(items) - 1; index >= 0; index-- {
		flags[index] = nextIsUser
		if !isSystemLikeItem(items[index]) {
			nextIsUser = strings.TrimSpace(kitutil.Interface2String(items[index]["role"])) == "user"
		}
	}
	return flags
}

type chatOrphanToolOutput struct {
	callID  string
	content any
}

type chatMessageBuilder struct {
	messages         []dto.Message
	systemChunks     []string
	pendingReasoning string
	pendingOrphans   []chatOrphanToolOutput
	pendingMedia     []any
	knownCallIDs     map[string]bool
	plan             convmeta.ResponsesChatToolPlan
	seenNonSystem    bool
}

func (b *chatMessageBuilder) finish() []dto.Message {
	b.flushOrphans()
	b.flushMedia()
	if len(b.systemChunks) > 0 {
		system := dto.Message{Role: "system", Content: strings.Join(b.systemChunks, "\n\n")}
		b.messages = append([]dto.Message{system}, b.messages...)
	}
	if b.messages == nil {
		return []dto.Message{}
	}
	return b.messages
}

func (b *chatMessageBuilder) consumeInputItem(item map[string]any, followedByUser bool) error {
	itemType := strings.TrimSpace(kitutil.Interface2String(item["type"]))
	switch itemType {
	case responsesInputTypeFunctionCall:
		b.addItemReasoning(item)
		b.addToolCall(functionCallItemToToolCall(item, b.plan))
	case responsesInputTypeCustomToolCall:
		b.addItemReasoning(item)
		b.addToolCall(customToolCallItemToToolCall(item, b.plan))
	case "tool_search_call":
		b.addItemReasoning(item)
		b.addToolCall(toolSearchCallItemToToolCall(item, b.plan))
	case responsesInputTypeFunctionCallOutput:
		b.addToolOutput(responsesCallID(item), item["output"])
	case responsesInputTypeCustomToolOutput, "tool_search_output":
		b.addToolOutput(responsesCallID(item), customToolOutputRaw(item))
	case "reasoning":
		b.addReasoning(responsesReasoningItemText(item))
	case "compaction_trigger":
		b.addUserContent(chatCompactionPrompt)
	case "compaction", "compaction_summary", "context_compaction":
		if text := compactionItemReplayText(item); text != "" {
			b.addUserContent(text)
		}
	case "additional_tools":
		// Tool declarations only; they were lifted into the tool list.
	case "":
		if role := strings.TrimSpace(kitutil.Interface2String(item["role"])); role != "" {
			b.addMessage(role, item["content"], followedByUser)
		}
	default:
		if role := strings.TrimSpace(kitutil.Interface2String(item["role"])); role != "" {
			b.addMessage(role, item["content"], followedByUser)
		}
	}
	return nil
}

func (b *chatMessageBuilder) addToolCall(call dto.ToolCallRequest) {
	if strings.TrimSpace(call.Function.Name) == "" {
		return
	}
	if call.ID != "" {
		b.knownCallIDs[call.ID] = true
	}
	if last := len(b.messages) - 1; last >= 0 && b.messages[last].Role == "assistant" {
		calls := b.messages[last].ParseToolCalls()
		calls = append(calls, call)
		b.messages[last].SetToolCalls(calls)
		b.attachPendingReasoning(last)
		return
	}
	b.flushOrphans()
	b.flushMedia()
	b.messages = append(b.messages, dto.Message{Role: "assistant"})
	b.messages[len(b.messages)-1].SetToolCalls([]dto.ToolCallRequest{call})
	b.attachPendingReasoning(len(b.messages) - 1)
}

func (b *chatMessageBuilder) addToolOutput(callID string, output any) {
	content, media := splitToolOutputMedia(output)
	if len(media) > 0 {
		b.pendingMedia = append(b.pendingMedia, media...)
	}
	if callID == "" || !b.knownCallIDs[callID] {
		b.pendingOrphans = append(b.pendingOrphans, chatOrphanToolOutput{callID: callID, content: content})
		return
	}
	b.messages = append(b.messages, dto.Message{Role: "tool", ToolCallId: callID, Content: content})
	b.seenNonSystem = true
}

// splitToolOutputMedia separates media parts from a tool result. Chat tool
// messages cannot carry images, so media is detached here and re-attached as a
// following user message; the tool content keeps a text marker instead.
func splitToolOutputMedia(output any) (any, []any) {
	parts, ok := output.([]any)
	if !ok {
		return toolOutputContent(output), nil
	}
	media := make([]any, 0, len(parts))
	texts := make([]string, 0, len(parts))
	hasMedia := false
	for _, rawPart := range parts {
		part, ok := rawPart.(map[string]any)
		if !ok {
			continue
		}
		switch strings.TrimSpace(kitutil.Interface2String(part["type"])) {
		case "input_image":
			media = append(media, map[string]any{"type": "image_url", "image_url": chatImagePayload(part)})
			hasMedia = true
		case "input_file":
			media = append(media, map[string]any{"type": "file", "file": responsesFilePartToChatFile(part)})
			hasMedia = true
		case "input_audio":
			media = append(media, map[string]any{"type": "input_audio", "input_audio": responsesPartPayload(part, "input_audio")})
			hasMedia = true
		case "input_text", "output_text", "text":
			texts = append(texts, kitutil.Interface2String(part["text"]))
		}
	}
	if !hasMedia {
		return toolOutputContent(output), nil
	}
	text := chatToolMediaMarker
	if joined := strings.TrimSpace(strings.Join(texts, "\n")); joined != "" {
		text += "\n" + joined
	}
	return text, media
}

// chatImagePayload normalises a Responses input_image part into the chat
// image_url payload ({url, detail}).
func chatImagePayload(part map[string]any) any {
	if raw, ok := part["image_url"]; ok {
		if url, ok := raw.(string); ok && url != "" {
			payload := map[string]any{"url": url}
			if detail := strings.TrimSpace(kitutil.Interface2String(part["detail"])); detail != "" {
				payload["detail"] = detail
			}
			return payload
		}
		if object, ok := raw.(map[string]any); ok {
			return object
		}
	}
	payload := map[string]any{}
	if url := strings.TrimSpace(kitutil.Interface2String(part["url"])); url != "" {
		payload["url"] = url
	}
	if detail := strings.TrimSpace(kitutil.Interface2String(part["detail"])); detail != "" {
		payload["detail"] = detail
	}
	if len(payload) == 0 {
		return part
	}
	return payload
}

func (b *chatMessageBuilder) flushMedia() {
	if len(b.pendingMedia) == 0 {
		return
	}
	parts := b.pendingMedia
	b.pendingMedia = nil
	b.messages = append(b.messages, dto.Message{Role: "user", Content: parts})
	b.seenNonSystem = true
}

func (b *chatMessageBuilder) flushOrphans() {
	if len(b.pendingOrphans) == 0 {
		return
	}
	orphans := b.pendingOrphans
	b.pendingOrphans = nil
	for _, orphan := range orphans {
		marker := orphanToolOutputMarker
		if orphan.callID != "" {
			marker = fmt.Sprintf("%s (call_id: %s)", orphanToolOutputMarker, orphan.callID)
		}
		text := marker
		if body := chatContentText(orphan.content); strings.TrimSpace(body) != "" {
			text += "\n" + body
		}
		b.messages = append(b.messages, dto.Message{Role: "user", Content: text})
		b.seenNonSystem = true
	}
}

// addItemReasoning replays the item-level reasoning echo Codex can carry on a
// tool call item when the upstream reported thinking alongside the call.
func (b *chatMessageBuilder) addItemReasoning(item map[string]any) {
	if text := strings.TrimSpace(kitutil.Interface2String(item["reasoning_content"])); text != "" {
		b.addReasoning(text)
	}
}

func (b *chatMessageBuilder) addReasoning(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if b.pendingReasoning == "" {
		b.pendingReasoning = text
		return
	}
	b.pendingReasoning += "\n" + text
}

func (b *chatMessageBuilder) attachPendingReasoning(index int) {
	if b.pendingReasoning == "" || index < 0 || index >= len(b.messages) {
		return
	}
	if existing := b.messages[index].ReasoningContent; existing != nil && *existing != "" {
		merged := *existing + "\n" + b.pendingReasoning
		b.messages[index].ReasoningContent = &merged
	} else {
		reasoning := b.pendingReasoning
		b.messages[index].ReasoningContent = &reasoning
	}
	b.pendingReasoning = ""
}

func (b *chatMessageBuilder) addMessage(role string, content any, followedByUser bool) {
	switch role {
	case "system", "developer":
		text := strings.TrimSpace(chatContentText(content))
		if text == "" {
			return
		}
		b.addSystemLike(text, followedByUser)
	case "assistant":
		chatContent, text := chatContentForMessage(content)
		if strings.TrimSpace(text) == "" && !chatContentHasMedia(chatContent) {
			return
		}
		if last := len(b.messages) - 1; last >= 0 && b.messages[last].Role == "assistant" {
			if merged, ok := mergeAssistantContent(b.messages[last].Content, chatContent); ok {
				b.messages[last].Content = merged
				b.attachPendingReasoning(last)
				return
			}
		}
		b.flushOrphans()
		b.flushMedia()
		b.messages = append(b.messages, dto.Message{Role: "assistant", Content: chatContent})
		b.seenNonSystem = true
		b.attachPendingReasoning(len(b.messages) - 1)
	default:
		b.attachPendingReasoningToPrevious()
		b.addUserContent(content)
	}
}

func (b *chatMessageBuilder) attachPendingReasoningToPrevious() {
	for index := len(b.messages) - 1; index >= 0; index-- {
		if b.messages[index].Role == "assistant" {
			b.attachPendingReasoning(index)
			return
		}
	}
	b.pendingReasoning = ""
}

func (b *chatMessageBuilder) addUserContent(content any) {
	chatContent, text := chatContentForMessage(content)
	if strings.TrimSpace(text) == "" && !chatContentHasMedia(chatContent) {
		return
	}
	b.flushOrphans()
	b.flushMedia()
	b.messages = append(b.messages, dto.Message{Role: "user", Content: chatContent})
	b.seenNonSystem = true
}

func (b *chatMessageBuilder) addSystemLike(text string, followedByUser bool) {
	if isCommandSessionsSnapshot(text) {
		b.placeCommandSessionsSnapshot(text)
		return
	}
	if b.seenNonSystem && followedByUser {
		b.flushMedia()
		b.messages = append(b.messages, dto.Message{Role: "user", Content: text})
		b.seenNonSystem = true
		return
	}
	b.systemChunks = append(b.systemChunks, text)
}

func isCommandSessionsSnapshot(text string) bool {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, commandSessionsOpenTag) || !strings.HasSuffix(trimmed, commandSessionsCloseTag) {
		return false
	}
	body := strings.TrimSuffix(strings.TrimPrefix(trimmed, commandSessionsOpenTag), commandSessionsCloseTag)
	return !strings.Contains(body, "command_sessions>")
}

// placeCommandSessionsSnapshot keeps Codex's background-command status
// snapshots at their original position: folding them into the leading system
// message would invalidate the upstream prompt cache for the whole
// conversation on every command update.
func (b *chatMessageBuilder) placeCommandSessionsSnapshot(text string) {
	if len(b.messages) == 0 {
		b.systemChunks = append(b.systemChunks, text)
		return
	}
	last := len(b.messages) - 1
	switch b.messages[last].Role {
	case "tool":
		if existing, ok := b.messages[last].Content.(string); ok {
			b.messages[last].Content = existing + "\n\n" + text
			return
		}
	case "assistant":
		if len(b.messages[last].ParseToolCalls()) > 0 {
			// Inserting a message between a tool call and its result breaks
			// pairing on strict upstreams; drop the snapshot instead.
			return
		}
	}
	b.messages = append(b.messages, dto.Message{Role: "user", Content: text})
	b.seenNonSystem = true
}

func chatContentForMessage(content any) (any, string) {
	converted, err := responsesInputContentToChatContent(content)
	if err != nil {
		return "", ""
	}
	if text, ok := converted.(string); ok {
		return text, text
	}
	return converted, chatContentText(converted)
}

func chatContentText(content any) string {
	switch value := content.(type) {
	case nil:
		return ""
	case string:
		return value
	case []any:
		var builder strings.Builder
		for _, rawPart := range value {
			part, ok := rawPart.(map[string]any)
			if !ok {
				continue
			}
			switch strings.TrimSpace(kitutil.Interface2String(part["type"])) {
			case "text", "input_text", "output_text":
				builder.WriteString(kitutil.Interface2String(part["text"]))
			}
		}
		return builder.String()
	case map[string]any:
		return kitutil.Interface2String(value["text"])
	default:
		return kitutil.Interface2String(content)
	}
}

func chatContentHasMedia(content any) bool {
	parts, ok := content.([]any)
	if !ok {
		return false
	}
	for _, rawPart := range parts {
		part, ok := rawPart.(map[string]any)
		if !ok {
			continue
		}
		switch strings.TrimSpace(kitutil.Interface2String(part["type"])) {
		case "image_url", "file", "input_audio", "video_url":
			return true
		}
	}
	return false
}

func mergeAssistantContent(existing any, addition any) (any, bool) {
	existingText, existingIsText := existing.(string)
	additionText, additionIsText := addition.(string)
	if existingIsText && additionIsText {
		if existingText == "" {
			return additionText, true
		}
		if additionText == "" {
			return existingText, true
		}
		return existingText + "\n" + additionText, true
	}
	return nil, false
}

func functionCallItemToToolCall(item map[string]any, plan convmeta.ResponsesChatToolPlan) dto.ToolCallRequest {
	chatName := chatNameForCallItem(item, plan)
	return dto.ToolCallRequest{
		ID:   responsesCallID(item),
		Type: "function",
		Function: dto.FunctionRequest{
			Name:      chatName,
			Arguments: responsesArgumentsString(item["arguments"]),
		},
	}
}

// chatNameForCallItem resolves the flattened chat function name for a replayed
// call item, honouring Codex's optional namespace qualifier.
func chatNameForCallItem(item map[string]any, plan convmeta.ResponsesChatToolPlan) string {
	original := strings.TrimSpace(kitutil.Interface2String(item["name"]))
	if namespace := strings.TrimSpace(kitutil.Interface2String(item["namespace"])); namespace != "" {
		if mapped, ok := plan.ChatNameForNamespaced(namespace, original); ok {
			return mapped
		}
	}
	if mapped, ok := plan.ChatName(original); ok {
		return mapped
	}
	return original
}

func customToolCallItemToToolCall(item map[string]any, plan convmeta.ResponsesChatToolPlan) dto.ToolCallRequest {
	chatName := chatNameForCallItem(item, plan)
	input := item["input"]
	if input == nil {
		input = ""
	}
	return dto.ToolCallRequest{
		ID:   responsesCallID(item),
		Type: "function",
		Function: dto.FunctionRequest{
			Name:      chatName,
			Arguments: canonicalJSONString(map[string]any{chatCustomToolInputField: input}),
		},
	}
}

func toolSearchCallItemToToolCall(item map[string]any, plan convmeta.ResponsesChatToolPlan) dto.ToolCallRequest {
	chatName := plan.ToolSearchName
	if chatName == "" {
		chatName = chatToolSearchName
	}
	arguments := "{}"
	if raw, ok := item["arguments"]; ok && raw != nil {
		arguments = canonicalJSONString(raw)
	}
	return dto.ToolCallRequest{
		ID:   responsesCallID(item),
		Type: "function",
		Function: dto.FunctionRequest{
			Name:      chatName,
			Arguments: arguments,
		},
	}
}

func customToolOutputRaw(item map[string]any) any {
	if output, ok := item["output"]; ok && output != nil {
		return output
	}
	return canonicalJSONString(item)
}

func responsesReasoningItemText(item map[string]any) string {
	var builder strings.Builder
	appendParts := func(key string) {
		parts, ok := item[key].([]any)
		if !ok {
			return
		}
		for _, rawPart := range parts {
			part, ok := rawPart.(map[string]any)
			if !ok {
				continue
			}
			if text := kitutil.Interface2String(part["text"]); text != "" {
				builder.WriteString(text)
			}
		}
	}
	appendParts("summary")
	appendParts("content")
	return builder.String()
}

func compactionItemReplayText(item map[string]any) string {
	if text := strings.TrimSpace(kitutil.Interface2String(item["text"])); text != "" {
		return chatCompactionSummaryPrefix + "\n" + text
	}
	if encrypted := strings.TrimSpace(kitutil.Interface2String(item["encrypted_content"])); encrypted != "" {
		return chatOpaqueCompactionNote
	}
	return ""
}

// ToolChoiceForChat rewrites tool_choice so it only references tools that
// survived conversion. Choices that point at dropped hosted tools fall back to
// "auto" instead of failing upstream.
func ToolChoiceForChat(raw json.RawMessage, plan convmeta.ResponsesChatToolPlan) any {
	if !rawJSONPresent(raw) {
		return nil
	}
	if kitutil.GetJsonType(raw) == "string" {
		var choice string
		if err := kitutil.Unmarshal(raw, &choice); err != nil {
			return nil
		}
		return choice
	}
	var choice map[string]any
	if err := kitutil.Unmarshal(raw, &choice); err != nil {
		return nil
	}
	kind := strings.TrimSpace(kitutil.Interface2String(choice["type"]))
	switch kind {
	case "function", "custom":
		name := strings.TrimSpace(kitutil.Interface2String(choice["name"]))
		if namespace := strings.TrimSpace(kitutil.Interface2String(choice["namespace"])); namespace != "" {
			if chatName, ok := plan.ChatNameForNamespaced(namespace, name); ok {
				return map[string]any{"type": "function", "function": map[string]any{"name": chatName}}
			}
			return "auto"
		}
		chatName, ok := plan.ChatName(name)
		if !ok {
			if kind == "custom" {
				// Custom tools keep their name when sanitisation changed nothing.
				chatName = sanitizeChatToolName(name)
				if _, isCustom := plan.CustomTools[chatName]; !isCustom {
					return "auto"
				}
			} else {
				return "auto"
			}
		}
		return map[string]any{"type": "function", "function": map[string]any{"name": chatName}}
	case "tool_search":
		if plan.ToolSearchName == "" {
			return "auto"
		}
		return map[string]any{"type": "function", "function": map[string]any{"name": plan.ToolSearchName}}
	case "namespace":
		// A whole-namespace choice has no chat equivalent; let the model choose.
		return "auto"
	default:
		return "auto"
	}
}

func responsesInputContentToChatContent(content any) (any, error) {
	if content == nil {
		return "", nil
	}
	switch value := content.(type) {
	case string:
		return value, nil
	case []any:
		return responsesContentPartsToChatContent(value)
	case []map[string]any:
		parts := make([]any, 0, len(value))
		for _, part := range value {
			parts = append(parts, part)
		}
		return responsesContentPartsToChatContent(parts)
	default:
		return content, nil
	}
}

func responsesContentPartsToChatContent(parts []any) (any, error) {
	chatParts := make([]any, 0, len(parts))
	var textOnly strings.Builder
	onlyText := true

	for _, rawPart := range parts {
		part, ok := rawPart.(map[string]any)
		if !ok {
			onlyText = false
			chatParts = append(chatParts, rawPart)
			continue
		}

		partType := strings.TrimSpace(kitutil.Interface2String(part["type"]))
		switch partType {
		case "input_text", "output_text", "text":
			text := kitutil.Interface2String(part["text"])
			textOnly.WriteString(text)
			chatParts = append(chatParts, map[string]any{
				"type": dto.ContentTypeText,
				"text": text,
			})
		case "input_image":
			onlyText = false
			chatParts = append(chatParts, map[string]any{
				"type":      dto.ContentTypeImageURL,
				"image_url": responsesImagePartToChatImageURL(part),
			})
		case "input_file":
			onlyText = false
			chatParts = append(chatParts, map[string]any{
				"type": dto.ContentTypeFile,
				"file": responsesFilePartToChatFile(part),
			})
		case "input_audio":
			onlyText = false
			chatParts = append(chatParts, map[string]any{
				"type":        dto.ContentTypeInputAudio,
				"input_audio": responsesPartPayload(part, "input_audio"),
			})
		case "input_video":
			onlyText = false
			chatParts = append(chatParts, map[string]any{
				"type":      dto.ContentTypeVideoUrl,
				"video_url": responsesVideoPartToChatVideoURL(part),
			})
		default:
			onlyText = false
			chatParts = append(chatParts, part)
		}
	}

	if onlyText {
		return textOnly.String(), nil
	}
	return chatParts, nil
}
