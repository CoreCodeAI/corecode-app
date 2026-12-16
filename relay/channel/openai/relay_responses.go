package openai

import (
	"fmt"
	"io"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"

	"github.com/MoeForge/moego/ojson"
	"github.com/gin-gonic/gin"
)

func OaiResponsesHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)

	// read response body
	var responsesResponse dto.OpenAIResponsesResponse
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}
	err = common.Unmarshal(responseBody, &responsesResponse)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	if oaiError := responsesResponse.GetOpenAIError(); oaiError != nil && oaiError.Type != "" {
		return nil, types.WithOpenAIError(*oaiError, resp.StatusCode)
	}

	info.ObserveResponseModel(responsesResponse.Model)
	responseBody = rewriteSGLangResponsesCreatedAt(info, responseBody, "created_at", responsesResponse.CreatedAt)

	// 写入新的 response body
	service.IOCopyBytesGracefully(c, resp, responseBody)

	// compute usage
	usage := &dto.Usage{}
	service.ApplyResponsesUsage(usage, responsesResponse.Usage)
	// Count actual tool invocations from Output (not tool declarations).
	for i := range responsesResponse.Output {
		service.CountResponsesBillableToolCall(info, &responsesResponse.Output[i])
	}
	info.ApplyVendorToolUsage(responseBody)

	imageCounter := &relaycommon.ImageGenerationCallCounter{}
	for i := range responsesResponse.Output {
		imageCounter.Observe(&responsesResponse.Output[i], &i)
	}
	imageCounter.Commit(info)

	return usage, nil
}

func OaiResponsesStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		logger.LogError(c, common.LogText("invalid response or response body"))
		return nil, types.NewError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse)
	}

	defer service.CloseResponseBodyGracefully(resp)

	accumulator := service.NewResponsesUsageAccumulator(info)
	metadataOnly := info.IsStream && info.RelayFormat == types.RelayFormatOpenAIResponses &&
		c.Request != nil && c.Request.URL != nil && c.Request.URL.Path == "/v1/responses"

	helper.StreamScannerHandler(c, resp, info, func(data string, sr *helper.StreamResult) {

		// 检查当前数据是否包含 completed 状态和 usage 信息
		var streamResponse dto.ResponsesStreamResponse
		if err := common.UnmarshalJsonStr(data, &streamResponse); err != nil {
			logger.LogError(c, common.LogText("failed to unmarshal stream response: %s", err.Error()))
			sr.Error(err)
			return
		}
		if streamResponse.Response != nil {
			data = string(rewriteSGLangResponsesCreatedAt(info, []byte(data), "response.created_at", streamResponse.Response.CreatedAt))
		}
		metadataOnly = metadataOnly && responsesMetadataOnly(&streamResponse, data)
		accumulator.Observe(&streamResponse, common.StringToByteSlice(data))
		if err := helper.ResponseChunkData(c, streamResponse, data); err != nil {
			sr.Stop(err)
			return
		}
		if (streamResponse.Type == "response.completed" || streamResponse.Type == "response.done") &&
			streamResponse.Response != nil && info.StreamStatus.ResponseOutcome() == string(relaycommon.ResponseOutcomeCompleted) {
			sr.Done()
		}
	})

	common.SetContextKey(c, constant.ContextKeyResponseStreamStatus, info.StreamStatus)
	info.StreamStatus.RequireTerminal()
	usage := accumulator.Finish()
	status := info.StreamStatus
	status.EmptyResponsesPromptShadow = metadataOnly && status.EndReason == relaycommon.StreamEndReasonDone &&
		status.ResponseOutcome() == "" && !status.HasErrors() && c.Request.Context().Err() == nil &&
		usage.PromptTokens > 0 && usage.CompletionTokens == 0
	return usage, nil
}

// Only recognize startup metadata and untyped error envelopes. A tool, image,
// or unrecognized payload can be billable even if no text delta was counted.
func responsesMetadataOnly(event *dto.ResponsesStreamResponse, data string) bool {
	switch event.Type {
	case "response.created", "response.queued", "response.in_progress":
		if event.Response == nil || event.Response.Usage != nil || len(event.Response.Output) != 0 {
			return false
		}
	case "":
		if event.Response != nil || !ojson.Get(data, "error").IsObject() {
			return false
		}
	default:
		return false
	}
	for key, value := range ojson.Parse(data).All() {
		switch key.Str {
		case "type", "sequence_number", "error", "obfuscation":
		case "response":
			// The wire format can carry vendor tool counts and other output
			// outside the fields decoded by ResponsesStreamResponse.
			for field := range value.Keys() {
				switch field.Str {
				case "id", "object", "created_at", "status", "error", "incomplete_details", "model", "output", "usage",
					"instructions", "max_output_tokens", "max_tool_calls", "parallel_tool_calls", "previous_response_id",
					"reasoning", "store", "temperature", "text", "tool_choice", "tools", "top_p", "truncation", "metadata",
					"user", "background", "service_tier", "prompt_cache_key", "prompt_cache_retention", "safety_identifier", "top_logprobs":
				default:
					return false
				}
			}
		default:
			return false
		}
	}
	return true
}

func rewriteSGLangResponsesCreatedAt(info *relaycommon.RelayInfo, payload []byte, path string, createdAt dto.IntValue) []byte {
	if info.GetChannelType() != constant.ChannelTypeSGLang {
		return payload
	}
	if !ojson.GetBytes(payload, path).Exists() {
		return payload
	}
	patched, err := ojson.SetBytes(payload, path, int(createdAt))
	if err != nil {
		return payload
	}
	return patched
}
