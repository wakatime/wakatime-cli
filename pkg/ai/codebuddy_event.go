package ai

import "strings"

type codeBuddyResponse struct {
	session, request, message string
	step                      int64
}

// Read only the envelope and usage blocks. Tool arguments, outputs and
// pasted JSON can be large and can contain unrelated usage or file fields.
func codeBuddyCodeEvent(value any, seen map[codeBuddyResponse]bool) genericAIEvent {
	event := genericAIEvent{timestamp: genericAITime(codeBuddyCodeTopLevelValue(value, "timestamp"))}
	if event.timestamp.IsZero() {
		for _, key := range genericAITimestampKeys() {
			event.timestamp = genericAITime(codeBuddyCodeTopLevelValue(value, key))
			if !event.timestamp.IsZero() {
				break
			}
		}
	}

	if codeBuddyCodeIsExternalPrompt(value) {
		event.prompt = codeBuddyPromptText(value)
	}

	codeBuddyCodeNormalizeUsage(value, &event)

	if !event.timestamp.IsZero() && (event.input > 0 || event.cachedInput > 0 || event.output > 0) {
		codeBuddyCountResponse(value, codeBuddyCodeTopLevelObject(value, "providerData"), seen, &event)
	}

	return event
}

func codeBuddyPromptText(value any) string {
	object, _ := value.(map[string]any)

	text := genericAIContentText(object["content"])
	if text == "" {
		text = genericAITopLevelString(object, "prompt", "text", "message")
	}

	if strings.HasPrefix(text, "<teammate-message") || strings.HasPrefix(text, "<task-notification>") {
		return ""
	}

	return text
}

func codeBuddyTokenCount(raw, norm map[string]any, rawKey, key string) int64 {
	for _, source := range []map[string]any{raw, norm} {
		for _, name := range []string{rawKey, key} {
			if n, ok := genericAIInt64Value(codeBuddyCodeTopLevelValue(source, name)); ok {
				return max(n, 0)
			}
		}
	}

	return 0
}

func codeBuddyCacheRead(usage map[string]any) int64 {
	for _, key := range []string{"cache_read_input_tokens", "cached_input_tokens", "cached_tokens"} {
		if n := genericAIInt64(codeBuddyCodeTopLevelValue(usage, key)); n > 0 {
			return n
		}
	}

	details, _ := codeBuddyCodeTopLevelValue(usage, "inputTokensDetails").([]any)

	var cached int64
	for _, detail := range details {
		cached += max(genericAIInt64(codeBuddyCodeTopLevelValue(detail, "cached_tokens")), 0)
	}

	if cached > 0 {
		return cached
	}

	if n := genericAIInt64(codeBuddyCodeTopLevelValue(usage["prompt_tokens_details"], "cached_tokens")); n > 0 {
		return n
	}

	return max(genericAIInt64(codeBuddyCodeTopLevelValue(usage, "prompt_cache_hit_tokens")), 0)
}

// A single billed step can repeat on reasoning, text and parallel tool calls.
// A missing request or message ID is not evidence of a duplicate.
func codeBuddyCountResponse(value any, data map[string]any, seen map[codeBuddyResponse]bool, event *genericAIEvent) {
	key := codeBuddyResponse{
		session: codeBuddyCodeSessionID(value, ""),
		request: firstNonEmptyString(codeBuddyCodeObjectString(data, "conversationRequestId"),
			codeBuddyCodeObjectString(data, "rootRequestId")),
		message: codeBuddyCodeObjectString(data, "messageId"),
		step:    genericAIInt64(codeBuddyCodeTopLevelValue(data, "stepSeq")),
	}
	if key.request == "" || key.message == "" {
		return
	}

	if seen[key] {
		event.input, event.cachedInput, event.output = 0, 0, 0
		return
	}

	seen[key] = true
}
