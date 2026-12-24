package service

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/stretchr/testify/require"
)

// The hint reaches the customer in both formats, no other 400 gains it, and an
// upstream 400 keeps its own error.type instead of "<nil>".
func TestRelayErrorHandlerHintsInvalidThinkingSignature(t *testing.T) {
	require.NoError(t, i18n.Init())
	t.Cleanup(func() { common.DefaultLanguage = "" })
	common.DefaultLanguage = ""
	const rejected = "Claude upstream request failed with status 400: messages.17.content.0: Invalid `signature` in `thinking` block"
	hint := i18n.Translate(i18n.LangEn, i18n.MsgRelayThinkingSignatureHint)
	for _, test := range []struct {
		name, body, wantType string
		hinted               bool
	}{
		{name: "thinking", body: `{"type":"error","error":{"type":"invalid_request_error","message":"` + rejected + `"}}`, hinted: true, wantType: "invalid_request_error"},
		{name: "redacted thinking", body: `{"type":"error","error":{"type":"invalid_request_error","message":"messages.3.content.0: Invalid ` + "`signature`" + ` in ` + "`redacted_thinking`" + ` block"}}`, hinted: true, wantType: "invalid_request_error"},
		{name: "plain message", body: `{"error":"` + rejected + `"}`, hinted: true, wantType: "bad_response_status_code"},
		{name: "other 400", body: `{"type":"error","error":{"type":"invalid_request_error","message":"max_tokens: must be at least 1"}}`, wantType: "invalid_request_error"},
		{name: "missing type", body: `{"error":{"message":"max_tokens: must be at least 1"}}`, wantType: "invalid_request_error"},
	} {
		t.Run(test.name, func(t *testing.T) {
			resp := &http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(strings.NewReader(test.body))}
			apiErr := RelayErrorHandler(relayErrorContext("en"), resp, false)
			claudeErr := apiErr.ToClaudeError()
			require.Equal(t, test.wantType, claudeErr.Type)
			require.NotEqual(t, "<nil>", claudeErr.Type)
			for _, message := range []string{claudeErr.Message, apiErr.ToOpenAIError().Message} {
				require.Equal(t, test.hinted, strings.Contains(message, hint), message)
				require.LessOrEqual(t, strings.Count(message, hint), 1, message)
			}
		})
	}
}

// A reader who states a language reads the hint in it. A reader who states
// none reads the Chinese text with the English gloss, so a non-Chinese reader
// can still act on it.
func TestThinkingSignatureHintFollowsTheReaderLanguage(t *testing.T) {
	require.NoError(t, i18n.Init())
	t.Cleanup(func() { common.DefaultLanguage = "" })
	common.DefaultLanguage = ""
	const message = "messages.1.content.0: Invalid `signature` in `thinking` block"
	chinese := i18n.Translate(i18n.LangZhCN, i18n.MsgRelayThinkingSignatureHint)
	english := i18n.Translate(i18n.LangEn, i18n.MsgRelayThinkingSignatureHint)
	russian := i18n.Translate(i18n.LangRu, i18n.MsgRelayThinkingSignatureHint)
	gloss := i18n.Translate(i18n.LangEn, i18n.MsgRelayThinkingSignatureHintGloss)

	for _, tc := range []struct {
		name, language, want, notWant string
	}{
		{name: "English", language: "en-US", want: english, notWant: chinese},
		{name: "Chinese", language: "zh-CN", want: chinese, notWant: english},
		{name: "Russian", language: "ru-RU", want: russian, notWant: english},
		{name: "another language reads English", language: "fr-FR", want: english, notWant: chinese},
		{name: "no language is bilingual", want: chinese + "（" + gloss + "）"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hinted := withThinkingSignatureHint(relayErrorContext(tc.language), message)
			require.Contains(t, hinted, tc.want)
			if tc.notWant != "" {
				require.NotContains(t, hinted, tc.notWant)
			}
		})
	}
}

func TestWithThinkingSignatureHintAppendsOnce(t *testing.T) {
	require.NoError(t, i18n.Init())
	hinted := withThinkingSignatureHint(relayErrorContext("en"), "messages.1.content.0: Invalid `signature` in `thinking` block")
	require.Contains(t, hinted, "CoreCode notice:")
	require.Equal(t, hinted, withThinkingSignatureHint(relayErrorContext("zh-CN"), hinted))
}
