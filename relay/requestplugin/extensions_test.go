package requestplugin

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/types"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const extPluginSource = `export const meta = {apiVersion: 1, key: "rp-ext", name: "Extensions", version: "1.0.0", author: {name: "Test"},
  requiredCapabilities: ["request-retry@1", "request-state@1", "relay-complete@1", "resample-choose@1", "reply-usage@1"]};
export function ingress(ctx, req) {
  const c = ctx.config;
  if (c.ingressMode === "state") return {action: "continue", state: c.ingressState};
  if (c.ingressMode === "complete") {
    const out = [];
    for (let i = 0; i < (c.calls || 1); i++) {
      try {
        const r = utils.relay.complete({model: c.model || "gpt", messages: [{role: "user", content: "hi"}]});
        out.push("ok:" + r.text);
      } catch (e) { out.push("err:" + e.message); }
    }
    return {action: "continue", notice: out.join("|").slice(0, 200), findings: [{rule: "complete", count: 1}]};
  }
  return {action: "continue"};
}
export function reply(ctx, res) {
  const c = ctx.config;
  switch (c.mode) {
    case "retry":
      return {action: "retry", code: c.code || "refusal", patch: c.patch, set: c.set, model: c.model, channel: c.channel, state: c.retryState};
    case "retryOnce":
      if (ctx.retry.index === 0) return {action: "retry", code: "once", state: {n: 1}};
      return {action: "continue", findings: [{rule: ctx.retry.index + "/" + ctx.retry.remaining + "/" + ctx.retry.codes.join("+") + "/" + JSON.stringify(ctx.state) + "/" + ctx.attempt, count: res.usage ? res.usage.totalTokens : 0}]};
    case "retryAlways":
      return {action: "retry", code: "always"};
    case "retryOnText":
      if (res.outputs.some((o) => o.text.includes(c.text))) return {action: "retry", code: "late"};
      return {action: "continue", hold: 0};
    case "resample":
      return {action: "resample", samples: c.samples, set: c.set};
    case "usage":
      return {action: "continue", findings: [{rule: (res.finishReason || "none") + ":" + (res.usage ? res.usage.totalTokens : 0), count: 1}]};
    default:
      return {action: "continue"};
  }
}
export function choose(ctx, res) {
  const c = ctx.config;
  if (c.choose === "invalid") return {pick: 99};
  if (c.choose === "throw") throw new Error("choose failed");
  if (c.choose === "retry") return {action: "retry", code: "choose.retry", patch: c.choosePatch, set: c.chooseSet, state: c.chooseState};
  if (c.choose === "mask") {
    const pick = c.pick === undefined ? 1 : c.pick;
    return {pick: pick, mask: [{index: pick, start: 0, end: 2, category: "c"}], findings: [{rule: "choose.finding", count: 1}], notice: "Picked"};
  }
  return {pick: c.pick === undefined ? 0 : c.pick};
}`

const plainRetryPlugin = `export const meta = {apiVersion: 1, key: "rp-plain-retry", name: "Plain retry", version: "1.0.0", author: {name: "Test"}};
export function reply() { return {action: "retry", code: "plain"}; }`

func setupExtension(t *testing.T, instances string) {
	t.Helper()
	require.NoError(t, i18n.Init())
	for _, source := range []string{extPluginSource, plainRetryPlugin} {
		key := "rp-ext"
		if strings.Contains(source, `key: "rp-plain-retry"`) {
			key = "rp-plain-retry"
		}
		_ = jsplugin.DefaultRegistry.Unregister(key)
		plugin, err := jsplugin.DefaultRegistry.Register(source, jsplugin.Options{})
		require.NoError(t, err)
		t.Cleanup(func() { _ = jsplugin.DefaultRegistry.Unregister(plugin.Meta.Key) })
	}
	setInstances(t, instances)
}

func extensionInstance(config string) string {
	return `[{"id":"ext","name":"Extensions","plugin":"rp-ext","enabled":true,"global":true,"config":` + config + `}]`
}

func setClientBody(t *testing.T, c *gin.Context, body string) {
	t.Helper()
	require.NoError(t, replaceStoredBody(c, []byte(body)))
}

func extInfo() *relaycommon.RelayInfo {
	info := replyInfo(types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions)
	info.OriginModelName = "gpt"
	return info
}

func answerWithUsage(content, finish string, prompt, completion int) string {
	encoded, _ := common.Marshal(map[string]any{
		"id": "chatcmpl-1", "object": "chat.completion",
		"choices": []map[string]any{{"index": 0, "message": map[string]any{"role": "assistant", "content": content}, "finish_reason": finish}},
		"usage":   map[string]any{"prompt_tokens": prompt, "completion_tokens": completion, "total_tokens": prompt + completion},
	})
	return string(encoded)
}

func TestReplyRetryAppliesPatchSetAndModel(t *testing.T) {
	setupExtension(t, extensionInstance(`{"mode":"retry","code":"refusal","patch":[{"op":"replace","path":"/messages/0/content","value":"again"}],"set":{"temperature":0.7,"max_tokens":128},"model":"gpt-2","channel":"next","retryState":{"n":1}}`))
	c, recorder := replyContext(t, "/v1/chat/completions", types.RelayFormatOpenAI)
	setClientBody(t, c, `{"model":"gpt","messages":[{"role":"user","content":"hi"}]}`)
	info := extInfo()
	finish := Reply(c, types.RelayFormatOpenAI, info)
	writeAnswer(c, chatAnswer("no"))
	finish()

	retry := TakeRetry(c)
	require.NotNil(t, retry)
	assert.Equal(t, "refusal", retry.Code)
	assert.Equal(t, "next", retry.Channel)
	assert.Equal(t, "gpt-2", retry.Model)
	assert.Empty(t, recorder.Body.String(), "a retry sends nothing to the client")
	storage, err := common.GetBodyStorage(c)
	require.NoError(t, err)
	body, err := storage.Bytes()
	require.NoError(t, err)
	assert.Equal(t, "again", gjson.GetBytes(body, "messages.0.content").Str)
	assert.Equal(t, 0.7, gjson.GetBytes(body, "temperature").Float())
	assert.Equal(t, int64(128), gjson.GetBytes(body, "max_tokens").Int())
	assert.Equal(t, "gpt-2", gjson.GetBytes(body, "model").Str)
	plan := planOf(c)
	assert.JSONEq(t, `{"n":1}`, string(plan.stateOf("ext")))
	require.NotNil(t, info.RequestPluginRuntime)
	require.Len(t, info.RequestPluginRuntime.Retries, 1)
	assert.Equal(t, "ext", info.RequestPluginRuntime.Retries[0].Instance)
	assert.Equal(t, "refusal", info.RequestPluginRuntime.Retries[0].Code)
	assert.Equal(t, "refusal", plan.retryContext().Codes[0])
}

func TestReplyRetryContextAndStateAcrossAttempts(t *testing.T) {
	setupExtension(t, extensionInstance(`{"mode":"retryOnce"}`))
	c, recorder := replyContext(t, "/v1/chat/completions", types.RelayFormatOpenAI)
	info := extInfo()
	finish := Reply(c, types.RelayFormatOpenAI, info)
	writeAnswer(c, chatAnswer("first"))
	finish()
	retry := TakeRetry(c)
	require.NotNil(t, retry)
	assert.Equal(t, "once", retry.Code)
	assert.Empty(t, recorder.Body.String())

	info.RetryIndex = 1
	finish = Reply(c, types.RelayFormatOpenAI, info)
	writeAnswer(c, answerWithUsage("second", "stop", 2, 3))
	finish()
	assert.Nil(t, TakeRetry(c))
	assert.Contains(t, recorder.Body.String(), "second")
	var step relaycommon.RequestPluginStep
	found := false
	for _, candidate := range info.RequestPluginSteps {
		if candidate.Instance == "ext" && candidate.Stage == StageReply {
			step, found = candidate, true
		}
	}
	require.True(t, found)
	require.NotEmpty(t, step.Findings)
	// index/remaining/codes/state/attempt on the second attempt.
	assert.Equal(t, "1/4/once/{\"n\":1}/1", step.Findings[0].Rule)
	assert.Equal(t, 5, step.Findings[0].Count, "reply-usage@1 exposes the answer usage")
	plan := planOf(c)
	assert.Equal(t, 1, plan.retryContext().Index)
	assert.Equal(t, 4, plan.retryContext().Remaining)
}

func TestReplyRetryDeniedWhenExhausted(t *testing.T) {
	setupExtension(t, extensionInstance(`{"mode":"retryAlways"}`))
	t.Setenv("REQUEST_PLUGIN_RETRY_MAX", "1")
	c, recorder := replyContext(t, "/v1/chat/completions", types.RelayFormatOpenAI)
	setClientBody(t, c, `{"model":"gpt"}`)
	info := extInfo()
	finish := Reply(c, types.RelayFormatOpenAI, info)
	writeAnswer(c, chatAnswer("first"))
	finish()
	require.NotNil(t, TakeRetry(c))
	assert.Empty(t, recorder.Body.String())

	// The second retry exceeds the budget of 1: the answer is released as a
	// continue and the denial is recorded.
	info.RetryIndex = 1
	finish = Reply(c, types.RelayFormatOpenAI, info)
	writeAnswer(c, chatAnswer("second"))
	finish()
	assert.Nil(t, TakeRetry(c))
	assert.Contains(t, recorder.Body.String(), "second")
	require.NotNil(t, info.RequestPluginRuntime)
	assert.Equal(t, 1, info.RequestPluginRuntime.RetryExhausted)
	assert.Len(t, info.RequestPluginRuntime.Retries, 1)
}

func TestReplyRetryExhaustedAtZeroBudget(t *testing.T) {
	setupExtension(t, extensionInstance(`{"mode":"retryAlways"}`))
	t.Setenv("REQUEST_PLUGIN_RETRY_MAX", "0")
	c, recorder := replyContext(t, "/v1/chat/completions", types.RelayFormatOpenAI)
	setClientBody(t, c, `{"model":"gpt"}`)
	info := extInfo()
	finish := Reply(c, types.RelayFormatOpenAI, info)
	writeAnswer(c, chatAnswer("whole"))
	finish()
	assert.Nil(t, TakeRetry(c))
	assert.Contains(t, recorder.Body.String(), "whole")
	require.NotNil(t, info.RequestPluginRuntime)
	assert.Equal(t, 1, info.RequestPluginRuntime.RetryExhausted)
}

func TestReplyRetryDeniedAfterBytesReleased(t *testing.T) {
	setupExtension(t, extensionInstance(`{"mode":"retryOnText","text":"retry"}`))
	c, recorder := replyContext(t, "/v1/chat/completions", types.RelayFormatOpenAI)
	info := extInfo()
	finish := Reply(c, types.RelayFormatOpenAI, info)
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.WriteHeader(http.StatusOK)
	_, _ = c.Writer.Write([]byte(chatChunk("hello ", "")))
	_, _ = c.Writer.Write([]byte(chatChunk("retry now", "")))
	_, _ = c.Writer.Write([]byte(chatChunk("", "stop")))
	_, _ = c.Writer.Write([]byte("data: [DONE]\n\n"))
	finish()
	assert.Nil(t, TakeRetry(c))
	assert.Equal(t, "hello retry now", chatText(recorder.Body.String()))
	require.NotNil(t, info.RequestPluginRuntime)
	assert.Equal(t, 1, info.RequestPluginRuntime.RetryDeniedReleased)
}

func TestReplyWithoutCapabilityRetryIsInvalid(t *testing.T) {
	setupExtension(t, `[{"id":"plain","name":"Plain","plugin":"rp-plain-retry","enabled":true,"global":true,"config":{}}]`)
	c, recorder := replyContext(t, "/v1/chat/completions", types.RelayFormatOpenAI)
	info := extInfo()
	finish := Reply(c, types.RelayFormatOpenAI, info)
	writeAnswer(c, chatAnswer("answer"))
	finish()
	assert.Nil(t, TakeRetry(c))
	assert.Equal(t, http.StatusInternalServerError, recorder.Code)
	assert.Equal(t, "request_plugin_failed", gjson.Get(recorder.Body.String(), "error.code").Str)
}

func TestReplyUsageHiddenWithoutCapability(t *testing.T) {
	setupExtension(t, extensionInstance(`{"mode":"usage"}`))
	c, _ := replyContext(t, "/v1/chat/completions", types.RelayFormatOpenAI)
	info := extInfo()
	finish := Reply(c, types.RelayFormatOpenAI, info)
	writeAnswer(c, answerWithUsage("hi", "stop", 2, 3))
	finish()
	step := stepOf(t, info.RequestPluginSteps, "ext", StageReply)
	require.NotEmpty(t, step.Findings)
	assert.Equal(t, "stop:5", step.Findings[0].Rule)
}

func TestReplyRetryStopsLaterReplyInstances(t *testing.T) {
	setupExtension(t, `[
		{"id":"ext","name":"Extensions","plugin":"rp-ext","enabled":true,"global":true,"config":{"mode":"retry","code":"first"}},
		{"id":"plain","name":"Plain","plugin":"rp-plain-retry","enabled":true,"global":true,"config":{}}
	]`)
	c, recorder := replyContext(t, "/v1/chat/completions", types.RelayFormatOpenAI)
	info := extInfo()
	finish := Reply(c, types.RelayFormatOpenAI, info)
	writeAnswer(c, chatAnswer("answer"))
	finish()
	retry := TakeRetry(c)
	require.NotNil(t, retry)
	assert.Equal(t, "first", retry.Code)
	assert.Empty(t, recorder.Body.String())
	for _, step := range info.RequestPluginSteps {
		assert.NotEqual(t, "plain", step.Instance, "the later reply instance did not run")
	}
}

func TestReplyRetryWindowExhausted(t *testing.T) {
	setupExtension(t, extensionInstance(`{"mode":"retryAlways"}`))
	t.Setenv("REQUEST_PLUGIN_RETRY_WINDOW_MS", "50")
	c, recorder := replyContext(t, "/v1/chat/completions", types.RelayFormatOpenAI)
	setClientBody(t, c, `{"model":"gpt"}`)
	info := extInfo()
	plan := planOf(c)
	plan.ex().started = time.Now().Add(-time.Second)
	finish := Reply(c, types.RelayFormatOpenAI, info)
	writeAnswer(c, chatAnswer("whole"))
	finish()
	assert.Nil(t, TakeRetry(c))
	assert.Contains(t, recorder.Body.String(), "whole")
	require.NotNil(t, info.RequestPluginRuntime)
	assert.Equal(t, 1, info.RequestPluginRuntime.RetryExhausted)
}

func TestRetryBillingSuppressionFlag(t *testing.T) {
	setupExtension(t, extensionInstance(`{"mode":"retryAlways"}`))
	t.Setenv("REQUEST_PLUGIN_BILL_RETRIES", "off")
	c, _ := replyContext(t, "/v1/chat/completions", types.RelayFormatOpenAI)
	setClientBody(t, c, `{"model":"gpt"}`)
	info := extInfo()
	finish := Reply(c, types.RelayFormatOpenAI, info)
	writeAnswer(c, chatAnswer("first"))
	finish()
	require.NotNil(t, TakeRetry(c))
	assert.True(t, c.GetBool(BillingSuppressed), "the discarded attempt's settlement is suppressed")
}

func TestReplyRetryPatchRejectsGuardedMembers(t *testing.T) {
	for name, patch := range map[string]string{
		"stream":  `[{"op":"replace","path":"/stream","value":true}]`,
		"model":   `[{"op":"replace","path":"/model","value":"other"}]`,
		"billing": `[{"op":"replace","path":"/n","value":2}]`,
	} {
		t.Run(name, func(t *testing.T) {
			setupExtension(t, extensionInstance(`{"mode":"retry","patch":`+patch+`}`))
			c, recorder := replyContext(t, "/v1/chat/completions", types.RelayFormatOpenAI)
			setClientBody(t, c, `{"model":"gpt","stream":false}`)
			info := extInfo()
			finish := Reply(c, types.RelayFormatOpenAI, info)
			writeAnswer(c, chatAnswer("answer"))
			finish()
			assert.Nil(t, TakeRetry(c))
			// The patch was rejected as an invalid result: the plugin
			// failure stops the answer.
			assert.Equal(t, http.StatusInternalServerError, recorder.Code)
			assert.Equal(t, "request_plugin_failed", gjson.Get(recorder.Body.String(), "error.code").Str)
		})
	}
}

func TestResampleChoose(t *testing.T) {
	setupExtension(t, extensionInstance(`{"mode":"resample","samples":2,"set":{"temperature":0.5},"choose":"mask","pick":1}`))
	c, recorder := replyContext(t, "/v1/chat/completions", types.RelayFormatOpenAI)
	info := extInfo()
	finish := Reply(c, types.RelayFormatOpenAI, info)
	writeAnswer(c, chatAnswer("original"))
	finish()
	assert.True(t, SamplingActive(c))
	assert.Empty(t, recorder.Body.String())

	storage, err := common.GetBodyStorage(c)
	require.NoError(t, err)
	body, err := storage.Bytes()
	require.NoError(t, err)
	assert.Equal(t, 0.5, gjson.GetBytes(body, "temperature").Float())

	for _, text := range []string{"sampleA", "sampleB"} {
		info.RetryIndex++
		finish = Reply(c, types.RelayFormatOpenAI, info)
		writeAnswer(c, chatAnswer(text))
		finish()
	}
	assert.True(t, SamplingReady(c))
	outcome := FinishSampling(c, info)
	require.NotNil(t, outcome)
	assert.Equal(t, "***mpleB", gjson.GetBytes(outcome.Body, "choices.0.message.content").Str)
	SyncRuntime(c, info)
	require.NotNil(t, info.RequestPluginRuntime)
	require.NotNil(t, info.RequestPluginRuntime.Samples)
	assert.Equal(t, 2, info.RequestPluginRuntime.Samples.Requested)
	assert.Equal(t, 2, info.RequestPluginRuntime.Samples.OK)
	require.NotNil(t, info.RequestPluginRuntime.Samples.Chosen)
	assert.Equal(t, 1, *info.RequestPluginRuntime.Samples.Chosen)
	// The stored client body is restored to before the sample overrides.
	storage, err = common.GetBodyStorage(c)
	require.NoError(t, err)
	body, err = storage.Bytes()
	require.NoError(t, err)
	assert.JSONEq(t, `{}`, string(body))
	assert.NotEmpty(t, stepOf(t, info.RequestPluginSteps, "ext", "choose").Action)
}

func TestResampleInvalidChooseFallsBackToFirst(t *testing.T) {
	setupExtension(t, extensionInstance(`{"mode":"resample","samples":2,"choose":"invalid"}`))
	c, _ := replyContext(t, "/v1/chat/completions", types.RelayFormatOpenAI)
	info := extInfo()
	finish := Reply(c, types.RelayFormatOpenAI, info)
	writeAnswer(c, chatAnswer("original"))
	finish()
	for _, text := range []string{"sampleA", "sampleB"} {
		info.RetryIndex++
		finish = Reply(c, types.RelayFormatOpenAI, info)
		writeAnswer(c, chatAnswer(text))
		finish()
	}
	outcome := FinishSampling(c, info)
	require.NotNil(t, outcome)
	assert.Equal(t, "sampleA", gjson.GetBytes(outcome.Body, "choices.0.message.content").Str)
	chooseStep := stepOf(t, info.RequestPluginSteps, "ext", "choose")
	assert.Equal(t, "fail", chooseStep.Action)
	assert.Equal(t, jsplugin.TransformErrorResult, chooseStep.Error)
}

func TestResampleChooseRetry(t *testing.T) {
	setupExtension(t, extensionInstance(`{"mode":"resample","samples":2,"choose":"retry","choosePatch":[{"op":"replace","path":"/messages","value":[]}],"chooseSet":{"top_p":0.9},"chooseState":{"again":1}}`))
	c, _ := replyContext(t, "/v1/chat/completions", types.RelayFormatOpenAI)
	setClientBody(t, c, `{"model":"gpt","messages":[{"role":"user","content":"hi"}]}`)
	info := extInfo()
	finish := Reply(c, types.RelayFormatOpenAI, info)
	writeAnswer(c, chatAnswer("original"))
	finish()
	for _, text := range []string{"sampleA", "sampleB"} {
		info.RetryIndex++
		finish = Reply(c, types.RelayFormatOpenAI, info)
		writeAnswer(c, chatAnswer(text))
		finish()
	}
	outcome := FinishSampling(c, info)
	require.NotNil(t, outcome)
	retry := TakeRetry(c)
	require.NotNil(t, retry)
	assert.Equal(t, "choose.retry", retry.Code)
	assert.Equal(t, 0.9, gjson.GetBytes(retry.Body, "top_p").Float())
	assert.JSONEq(t, `[]`, gjson.GetBytes(retry.Body, "messages").Raw)
	plan := planOf(c)
	assert.JSONEq(t, `{"again":1}`, string(plan.stateOf("ext")))
	// 2 samples + 1 retry consumed the retry budget; index counts retries.
	assert.Equal(t, 1, plan.retryContext().Index)
	assert.Equal(t, 2, plan.retryContext().Remaining)
}

func TestResampleAllFailed(t *testing.T) {
	setupExtension(t, extensionInstance(`{"mode":"resample","samples":2}`))
	c, _ := replyContext(t, "/v1/chat/completions", types.RelayFormatOpenAI)
	info := extInfo()
	finish := Reply(c, types.RelayFormatOpenAI, info)
	writeAnswer(c, chatAnswer("original"))
	finish()
	for range 2 {
		info.RetryIndex++
		finish = Reply(c, types.RelayFormatOpenAI, info)
		c.Writer.Header().Set("Content-Type", "application/json")
		c.Writer.WriteHeader(http.StatusOK)
		finish()
	}
	assert.True(t, SamplingReady(c))
	assert.Nil(t, FinishSampling(c, info))
	SyncRuntime(c, info)
	require.NotNil(t, info.RequestPluginRuntime.Samples)
	assert.Equal(t, 0, info.RequestPluginRuntime.Samples.OK)
}

func TestResampleExhaustedBudgetReleasesAnswer(t *testing.T) {
	setupExtension(t, extensionInstance(`{"mode":"resample","samples":2}`))
	t.Setenv("REQUEST_PLUGIN_RETRY_MAX", "1")
	c, recorder := replyContext(t, "/v1/chat/completions", types.RelayFormatOpenAI)
	info := extInfo()
	finish := Reply(c, types.RelayFormatOpenAI, info)
	writeAnswer(c, chatAnswer("original"))
	finish()
	assert.False(t, SamplingActive(c))
	assert.Contains(t, recorder.Body.String(), "original")
	require.NotNil(t, info.RequestPluginRuntime)
	assert.Equal(t, 1, info.RequestPluginRuntime.RetryExhausted)
}

func TestResampleOnlyNonStream(t *testing.T) {
	setupExtension(t, extensionInstance(`{"mode":"resample","samples":2}`))
	c, recorder := replyContext(t, "/v1/chat/completions", types.RelayFormatOpenAI)
	info := extInfo()
	finish := Reply(c, types.RelayFormatOpenAI, info)
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.WriteHeader(http.StatusOK)
	_, _ = c.Writer.Write([]byte(chatChunk("answer", "stop")))
	finish()
	// A stream resample result is an invalid result: the answer fails with
	// request_plugin_failed, not a resample.
	assert.False(t, SamplingActive(c))
	assert.Contains(t, recorder.Body.String(), "request_plugin_failed")
}

func TestDryRunExtensionEchoesAndState(t *testing.T) {
	setupExtension(t, extensionInstance(`{"mode":"retry","code":"refusal","patch":[{"op":"replace","path":"/messages/0/content","value":"x"}],"model":"gpt-2","channel":"next"}`))
	reply := "no"
	result := DryRun(context.Background(), DryRunInput{Format: "openai", Model: "gpt", Group: "default", Body: []byte(`{"model":"gpt"}`), Reply: &reply})
	require.Nil(t, result.Failed)
	encoded, err := common.Marshal(result)
	require.NoError(t, err)
	replyJSON := gjson.GetBytes(encoded, "reply")
	assert.Equal(t, "refusal", replyJSON.Get("retry.code").Str)
	assert.Equal(t, "gpt-2", replyJSON.Get("retry.model").Str)
	assert.Equal(t, "next", replyJSON.Get("retry.channel").Str)
	assert.Equal(t, `[{"op":"replace","path":"/messages/0/content","value":"x"}]`, replyJSON.Get("retry.patch").Raw)
	// A dry run never applies the patch.
	assert.JSONEq(t, `{"model":"gpt"}`, gjson.GetBytes(encoded, "body").Raw)

	setupExtension(t, extensionInstance(`{"mode":"resample","samples":3}`))
	result = DryRun(context.Background(), DryRunInput{Format: "openai", Model: "gpt", Body: []byte(`{"model":"gpt"}`), Reply: &reply})
	encoded, err = common.Marshal(result)
	require.NoError(t, err)
	assert.Equal(t, int64(3), gjson.GetBytes(encoded, "reply.resample.samples").Int())

	// State and retry context come from the dry-run input.
	setupExtension(t, extensionInstance(`{"ingressMode":"state","ingressState":{"v":1},"mode":"retryOnce"}`))
	result = DryRun(context.Background(), DryRunInput{
		Format: "openai", Model: "gpt", Body: []byte(`{"model":"gpt"}`), Reply: &reply,
		State: map[string]json.RawMessage{"ext": json.RawMessage(`{"seed":1}`)},
		Retry: &jsplugin.TransformRetry{Index: 2, Remaining: 1, Codes: []string{"a", "b"}},
	})
	encoded, err = common.Marshal(result)
	require.NoError(t, err)
	assert.JSONEq(t, `{"v":1}`, gjson.GetBytes(encoded, "state.ext").Raw)
}

func TestRelayCompleteHostBudgetAndScope(t *testing.T) {
	var calls int
	usage := jsplugin.RelayCompleteUsage{InputTokens: 1, OutputTokens: 1}
	var relayErr error
	SetRelayCompleteRunner(func(ctx context.Context, c *gin.Context, request jsplugin.RelayCompleteRequest) (text, model, finishReason string, got jsplugin.RelayCompleteUsage, err error) {
		calls++
		if relayErr != nil {
			return "", "", "", usage, relayErr
		}
		return "R", request.Model, "stop", usage, nil
	})
	t.Cleanup(func() { SetRelayCompleteRunner(nil) })
	run := func(config string) string {
		t.Helper()
		setupExtension(t, extensionInstance(config))
		c := newContext(`{"model":"gpt"}`, "default")
		_, record, apiErr := Ingress(c, types.RelayFormatOpenAI)
		require.Nil(t, apiErr)
		notice := ""
		for _, entry := range record {
			if entry.Notice != nil {
				notice += entry.Notice["en"]
			}
		}
		return notice
	}
	calls = 0
	notice := run(`{"ingressMode":"complete","calls":4}`)
	assert.Equal(t, 4, calls)
	assert.Equal(t, "ok:R|ok:R|ok:R|ok:R", notice)
	calls = 0
	notice = run(`{"ingressMode":"complete","calls":5}`)
	assert.Equal(t, 4, calls)
	assert.Contains(t, notice, "ok:R|ok:R|ok:R|ok:R|err:")
	assert.Contains(t, notice, "at most 4 calls")

	// Token budget across calls.
	usage = jsplugin.RelayCompleteUsage{InputTokens: 5000, OutputTokens: 0}
	calls = 0
	notice = run(`{"ingressMode":"complete","calls":2}`)
	assert.Equal(t, 2, calls)
	assert.Contains(t, notice, "ok:R|err:")
	assert.Contains(t, notice, "token budget")
	usage = jsplugin.RelayCompleteUsage{InputTokens: 1, OutputTokens: 1}

	// The host switch turns the utility off.
	t.Setenv("REQUEST_PLUGIN_RELAY_COMPLETE_ENABLED", "off")
	calls = 0
	notice = run(`{"ingressMode":"complete","calls":1}`)
	assert.Equal(t, 0, calls)
	assert.Contains(t, notice, "disabled")
	t.Setenv("REQUEST_PLUGIN_RELAY_COMPLETE_ENABLED", "on")

	// Model outside the instance's models is refused before the runner.
	calls = 0
	setupExtension(t, `[{"id":"ext","name":"Extensions","plugin":"rp-ext","enabled":true,"global":true,"models":["gpt"],"config":{"ingressMode":"complete","calls":1,"model":"other"}}]`)
	c := newContext(`{"model":"gpt"}`, "default")
	common.SetContextKey(c, constant.ContextKeyOriginalModel, "gpt")
	_, record, apiErr := Ingress(c, types.RelayFormatOpenAI)
	require.Nil(t, apiErr)
	require.NotEmpty(t, record)
	assert.Equal(t, 0, calls)
	assert.Contains(t, record[0].Notice["en"], "model scope")

	// The runner's error reaches the plugin with the host message only.
	relayErr = context.DeadlineExceeded
	calls = 0
	notice = run(`{"ingressMode":"complete","calls":1}`)
	assert.Equal(t, 1, calls)
	assert.Contains(t, notice, "deadline")
	relayErr = nil

	// An internal host call bypasses request plugins entirely.
	calls = 0
	setupExtension(t, extensionInstance(`{"ingressMode":"complete","calls":1}`))
	c = newContext(`{"model":"gpt"}`, "default")
	BypassPlugins(c)
	steps, record, apiErr := Ingress(c, types.RelayFormatOpenAI)
	assert.Nil(t, steps)
	assert.Empty(t, record)
	assert.Nil(t, apiErr)
	assert.Equal(t, 0, calls)
}
