package convmeta

// ResponsesChatToolPlan records how an OpenAI Responses request's tools were
// exposed to a chat-completions upstream.
//
// Responses has hosted and freeform tool types that chat completions does not
// understand (custom/freeform tools such as Codex's apply_patch, tool_search,
// web_search, ...). When converting a request for a chat-only upstream those
// tools are rewritten as ordinary function tools; this plan remembers the
// mapping so the reverse conversion can restore the original item types
// (custom_tool_call, tool_search_call) instead of reporting function_call.
//
// The plan is carried from request conversion to response conversion through
// the request context.
// ResponsesNamespacedTool identifies one tool declared inside a Codex
// `{"type":"namespace"}` container.
type ResponsesNamespacedTool struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
}

// NamespaceKey builds the lookup key for a namespace-qualified tool name.
func NamespaceKey(namespace string, name string) string {
	return namespace + "\x00" + name
}

type ResponsesChatToolPlan struct {
	// ChatNames maps an original Responses tool name to the chat function name.
	ChatNames map[string]string `json:"chat_names,omitempty"`
	// OriginalNames maps a chat function name back to the original tool name.
	OriginalNames map[string]string `json:"original_names,omitempty"`
	// CustomTools maps a chat function name to the original freeform tool name.
	CustomTools map[string]string `json:"custom_tools,omitempty"`
	// ToolSearchName is the chat function name used for the hosted tool_search
	// tool, empty when the request declared no tool_search tool.
	ToolSearchName string `json:"tool_search_name,omitempty"`
	// NamespacedNames maps a flattened chat function name back to the namespace
	// container and bare tool name it came from.
	NamespacedNames map[string]ResponsesNamespacedTool `json:"namespaced_names,omitempty"`
	// NamespacedChatNames maps a namespace-qualified tool back to its flattened
	// chat function name.
	NamespacedChatNames map[string]string `json:"namespaced_chat_names,omitempty"`
}

// OriginalName returns the Responses tool name for a chat function name.
func (p ResponsesChatToolPlan) OriginalName(chatName string) string {
	if name, ok := p.OriginalNames[chatName]; ok && name != "" {
		return name
	}
	return chatName
}

// IsCustom reports whether the chat function corresponds to a freeform custom
// tool, returning the original tool name when it does.
func (p ResponsesChatToolPlan) IsCustom(chatName string) (string, bool) {
	name, ok := p.CustomTools[chatName]
	return name, ok
}

// IsToolSearch reports whether the chat function corresponds to a hosted
// tool_search tool.
func (p ResponsesChatToolPlan) IsToolSearch(chatName string) bool {
	return p.ToolSearchName != "" && p.ToolSearchName == chatName
}

// ChatName returns the chat function name used for an original tool, if the
// tool survived conversion.
func (p ResponsesChatToolPlan) ChatName(originalName string) (string, bool) {
	name, ok := p.ChatNames[originalName]
	return name, ok && name != ""
}

// Namespaced reports whether a chat function came from a namespace container,
// returning the namespace and the bare Responses tool name when it did.
func (p ResponsesChatToolPlan) Namespaced(chatName string) (ResponsesNamespacedTool, bool) {
	entry, ok := p.NamespacedNames[chatName]
	return entry, ok && entry.Name != ""
}

// ChatNameForNamespaced resolves a namespace-qualified Responses tool name to
// the flattened chat function name.
func (p ResponsesChatToolPlan) ChatNameForNamespaced(namespace string, name string) (string, bool) {
	chatName, ok := p.NamespacedChatNames[NamespaceKey(namespace, name)]
	return chatName, ok && chatName != ""
}

// ToolNameAndNamespace returns the Responses tool name and namespace qualifier
// for a chat function name.
func (p ResponsesChatToolPlan) ToolNameAndNamespace(chatName string) (string, string) {
	if entry, ok := p.Namespaced(chatName); ok {
		return entry.Name, entry.Namespace
	}
	return p.OriginalName(chatName), ""
}
