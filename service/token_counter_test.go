package service

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/tokenkit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func estimateTestContext(t *testing.T, model string) *gin.Context {
	t.Helper()
	previous := constant.CountToken
	constant.CountToken = true
	t.Cleanup(func() { constant.CountToken = previous })
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(c, constant.ContextKeyOriginalModel, model)
	return c
}

// Russian text is where the weighted estimate and tiktoken differ most, about
// 20%, so a charge that used the estimate would show.
var longRussianPrompt = strings.Repeat("Проверь журнал запросов и объясни, почему ответ пришёл с задержкой. ", 600)

func TestEstimateRequestTokenChargesLongGPTPromptsOnTheExactCount(t *testing.T) {
	const model = "gpt-6.3-astra"
	require.Greater(t, len(longRussianPrompt), backgroundCountMinBytes)
	c := estimateTestContext(t, model)
	meta := &types.TokenCountMeta{CombineText: longRussianPrompt, ToolsCount: 3, MessagesCount: 5, NameCount: 1}
	info := &relaycommon.RelayInfo{RelayFormat: types.RelayFormatOpenAI}

	exact, err := CountRequestToken(c, meta, info)
	require.NoError(t, err)
	reserved, err := EstimateRequestToken(c, meta, info)
	require.NoError(t, err)
	info.SetEstimatePromptTokens(reserved)

	overhead := 3*8 + 5*3 + 1*3 + 3
	assert.Equal(t, tokenkit.Estimate(model, longRussianPrompt)+overhead, reserved, "the reservation uses the quick estimate")
	require.NotEqual(t, exact, reserved)
	assert.Equal(t, exact, info.GetEstimatePromptTokens(), "a charge uses the exact count")
	assert.Equal(t, exact, info.GetEstimatePromptTokens(), "reading it twice corrects it once")
}

func TestEstimateRequestTokenCountsInlineWhenItIsCheap(t *testing.T) {
	for name, test := range map[string]struct{ model, text string }{
		"short GPT prompt":   {"gpt-6.3-astra", "Объясни, почему ответ пришёл с задержкой."},
		"GPT at the limit":   {"gpt-6.3-astra", strings.Repeat("word ", backgroundCountMinBytes)[:backgroundCountMinBytes]},
		"long Claude prompt": {"claude-opus-5-5", longRussianPrompt},
	} {
		t.Run(name, func(t *testing.T) {
			c := estimateTestContext(t, test.model)
			info := &relaycommon.RelayInfo{RelayFormat: types.RelayFormatOpenAIResponses}
			tokens, err := EstimateRequestToken(c, &types.TokenCountMeta{CombineText: test.text}, info)
			require.NoError(t, err)
			info.SetEstimatePromptTokens(tokens)
			assert.Equal(t, tokenkit.Count(test.model, test.text), tokens)
			assert.Equal(t, tokens, info.GetEstimatePromptTokens())
		})
	}
}

func TestInBackgroundReturnsBeforeTheResultAndWaitsForIt(t *testing.T) {
	release := make(chan struct{})
	result := inBackground(func() int { <-release; return 7 })

	read := make(chan int, 2)
	for range 2 {
		go func() { read <- result() }()
	}
	select {
	case <-read:
		t.Fatal("the result was read before it was ready")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	assert.Equal(t, 7, <-read)
	assert.Equal(t, 7, <-read)
}

func TestInBackgroundKeepsTheEstimateWhenTheCountPanics(t *testing.T) {
	assert.Zero(t, inBackground(func() int { panic("count failed") })())
}

func BenchmarkEstimateRequestToken(b *testing.B) {
	previous := constant.CountToken
	constant.CountToken = true
	defer func() { constant.CountToken = previous }()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(c, constant.ContextKeyOriginalModel, "gpt-6.3-astra")
	meta := &types.TokenCountMeta{CombineText: strings.Repeat("func main() { fmt.Println(\"hello\", 42) }\n", 1<<20/42)}
	info := &relaycommon.RelayInfo{RelayFormat: types.RelayFormatOpenAIResponses}
	for name, count := range map[string]func() (int, error){
		"reserve": func() (int, error) { return EstimateRequestToken(c, meta, info) },
		"exact":   func() (int, error) { return CountRequestToken(c, meta, info) },
	} {
		b.Run(name, func(b *testing.B) {
			for range b.N {
				if _, err := count(); err != nil {
					b.Fatal(err)
				}
				b.StopTimer()
				info.GetEstimatePromptTokens()
				b.StartTimer()
			}
		})
	}
}
