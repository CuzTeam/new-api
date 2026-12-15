package pluginkit

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func compileExtensionPlugin(t *testing.T, capabilities, exports string) *LoadedPlugin {
	t.Helper()
	source := `export const meta = {apiVersion: 1, key: "ext-test", name: "Extensions", version: "1.0.0", author: {name: "Test"}, requiredCapabilities: ` + capabilities + `};` + exports
	plugin, err := CompilePlugin(source, Options{})
	require.NoError(t, err)
	return plugin
}

func TestExtensionCapabilitiesDeclared(t *testing.T) {
	extensions := []string{
		CapabilityRequestRetry,
		CapabilityRequestState,
		CapabilityRelayComplete,
		CapabilityResampleChoose,
		CapabilityReplyUsage,
	}
	supported := SupportedCapabilities()
	for _, token := range extensions {
		assert.True(t, HasCapability(token), token)
		assert.Contains(t, supported, token)
	}
	// An old host's supported list lacks the extension tokens: loading a
	// plugin that declares one fails naming the token.
	legacy := []string{CapabilityJSONClone, CapabilitySubmitSSEDelta, CapabilityJSONOrder, CapabilityDurationAuto}
	for _, token := range extensions {
		err := ValidateCapabilityDeclaration([]string{token}, legacy)
		require.Error(t, err)
		assert.ErrorContains(t, err, token)
	}
	require.NoError(t, ValidateCapabilityDeclaration(extensions, supported))
	assert.ErrorContains(t, ValidateCapabilityDeclaration([]string{CapabilityRequestRetry, CapabilityRequestRetry}, supported), CapabilityRequestRetry)

	_, err := CompilePlugin(`export const meta = {apiVersion: 1, key: "ext-test", name: "Extensions", version: "1.0.0", author: {name: "Test"}, requiredCapabilities: ["request-retry@1", "request-state@1", "relay-complete@1", "resample-choose@1", "reply-usage@1"]};
export function reply() { return {action: "continue"}; }
export function choose() { return {pick: 0}; }`, Options{})
	require.NoError(t, err)

	_, err = CompilePlugin(`export const meta = {apiVersion: 1, key: "ext-test", name: "Extensions", version: "1.0.0", author: {name: "Test"}, requiredCapabilities: ["request-retry@2"]};
export function reply() { return {action: "continue"}; }`, Options{})
	require.ErrorContains(t, err, "request-retry@2")
}

func TestRequestStateResultsAndContext(t *testing.T) {
	plugin := compileExtensionPlugin(t, `["request-state@1"]`, `
export function ingress(ctx) {
  if (ctx.config.mode === "omit") return {action: "continue"};
  if (ctx.config.mode === "null") return {action: "continue", state: null};
  if (ctx.config.mode === "large") return {action: "continue", state: {text: "x".repeat(17000)}};
  if (ctx.config.mode === "deep") { let value = 0; for (let i = 0; i < 40; i++) value = [value]; return {action: "continue", state: value}; }
  if (ctx.config.mode === "echo") return {action: "continue", state: {seen: ctx.state.seed + 1}};
  return {action: "continue", state: {a: 1, nested: {b: "x"}}};
}`)
	call := func(mode string, tctx TransformContext) (TransformResult, error) {
		tctx.Stage = "ingress"
		tctx.Config = json.RawMessage(`{"mode":"` + mode + `"}`)
		return plugin.CallTransform(context.Background(), tctx, TransformRequest{Body: json.RawMessage(`{"model":"gpt"}`)})
	}
	result, err := call("object", TransformContext{})
	require.NoError(t, err)
	assert.JSONEq(t, `{"a":1,"nested":{"b":"x"}}`, string(result.State))
	result, err = call("omit", TransformContext{})
	require.NoError(t, err)
	assert.Nil(t, result.State)
	result, err = call("null", TransformContext{})
	require.NoError(t, err)
	assert.Equal(t, "null", string(result.State))
	_, err = call("large", TransformContext{})
	require.ErrorContains(t, err, "state")
	assert.ErrorContains(t, err, "invalid result")
	_, err = call("deep", TransformContext{})
	require.ErrorContains(t, err, "invalid result")
	result, err = call("echo", TransformContext{State: json.RawMessage(`{"seed":41}`)})
	require.NoError(t, err)
	assert.JSONEq(t, `{"seen":42}`, string(result.State))

	// A plugin that did not declare the capability gets the old strict
	// result: state is an unknown member.
	plain := compileExtensionPlugin(t, `[]`, `export function ingress() { return {action: "continue", state: {a: 1}}; }`)
	_, err = plain.CallTransform(context.Background(), TransformContext{Stage: "ingress"}, TransformRequest{Body: json.RawMessage(`{}`)})
	require.ErrorContains(t, err, `unknown member "state"`)
}

func TestRetryResultShape(t *testing.T) {
	plugin := compileExtensionPlugin(t, `["request-retry@1", "request-state@1"]`, `
export function reply() {
  return {action: "retry", code: "refusal", message: "refused", patch: [{op: "replace", path: "/messages/0/content", value: "rewritten"}],
    set: {temperature: 0.8, top_p: 0.9, max_tokens: 256, reasoning_effort: "high"}, model: "gpt-2", channel: "next",
    findings: [{rule: "r", count: 1}], notice: "Retrying", state: {retried: true}};
}`)
	result, err := plugin.CallReply(context.Background(), TransformContext{Instance: TransformInstance{Name: "retry"}}, false, []ReplyOutput{{Index: 0, Text: "no", Final: true}})
	require.NoError(t, err)
	assert.Equal(t, "retry", result.Action)
	require.NotNil(t, result.Retry)
	assert.Equal(t, "refusal", result.Retry.Code)
	assert.Equal(t, "refused", result.Retry.Message)
	assert.JSONEq(t, `[{"op":"replace","path":"/messages/0/content","value":"rewritten"}]`, string(result.Retry.Patch))
	require.NotNil(t, result.Retry.Set)
	assert.Equal(t, 0.8, *result.Retry.Set.Temperature)
	assert.Equal(t, 0.9, *result.Retry.Set.TopP)
	assert.Equal(t, 256, *result.Retry.Set.MaxTokens)
	assert.Equal(t, "high", result.Retry.Set.ReasoningEffort)
	assert.Equal(t, "gpt-2", result.Retry.Model)
	assert.Equal(t, "next", result.Retry.Channel)
	assert.JSONEq(t, `{"retried":true}`, string(result.State))
	require.Len(t, result.Findings, 1)
	assert.Equal(t, LocalizedText{"en": "Retrying"}, result.Notice)

	// A retry result without the capability keeps the old invalid action.
	plain := compileExtensionPlugin(t, `[]`, `export function reply() { return {action: "retry", code: "x"}; }`)
	_, err = plain.CallReply(context.Background(), TransformContext{}, false, []ReplyOutput{{Index: 0, Text: "a", Final: true}})
	require.ErrorAs(t, err, new(*TransformError))
	assert.ErrorContains(t, err, `action must be "continue", "pass" or "stop"`)

	// Invalid retry members are invalid results naming the member.
	bad := map[string]string{
		"code":             `{"action":"retry","code":"BAD CODE"}`,
		"code missing":     `{"action":"retry"}`,
		"message too long": `{"action":"retry","code":"x","message":"` + strings.Repeat("a", 257) + `"}`,
		"patch too long":   `{"action":"retry","code":"x","patch":[` + strings.TrimSuffix(strings.Repeat(`{"op":"remove","path":"/a"},`, 513), ",") + `]}`,
		"patch bad op":     `{"action":"retry","code":"x","patch":[{"op":"replace","path":"/a"}]}`,
		"patch media":      `{"action":"retry","code":"x","patch":[{"op":"replace","path":"/a","value":"[media:0]"}]}`,
		"temperature":      `{"action":"retry","code":"x","set":{"temperature":2.5}}`,
		"top_p":            `{"action":"retry","code":"x","set":{"top_p":-0.1}}`,
		"max_tokens":       `{"action":"retry","code":"x","set":{"max_tokens":0}}`,
		"reasoning_effort": `{"action":"retry","code":"x","set":{"reasoning_effort":"extreme"}}`,
		"set unknown":      `{"action":"retry","code":"x","set":{"top_k":1}}`,
		"model":            `{"action":"retry","code":"x","model":""}`,
		"channel":          `{"action":"retry","code":"x","channel":"other"}`,
		"retry unknown":    `{"action":"retry","code":"x","keep":true}`,
		"resample low":     `{"action":"resample","samples":1}`,
		"resample high":    `{"action":"resample","samples":5}`,
		"resample unknown": `{"action":"resample","samples":2,"patch":[]}`,
	}
	for name, body := range bad {
		t.Run(name, func(t *testing.T) {
			invalid := compileExtensionPlugin(t, `["request-retry@1", "resample-choose@1", "request-state@1"]`, `export function reply() { return `+body+`; }`)
			_, err := invalid.CallReply(context.Background(), TransformContext{}, false, []ReplyOutput{{Index: 0, Text: "a", Final: true}})
			require.Error(t, err)
			var transformErr *TransformError
			require.ErrorAs(t, err, &transformErr)
			assert.Equal(t, TransformErrorResult, transformErr.Class)
		})
	}
	// Streaming resample is an invalid result even though the shape is valid.
	streamPlugin := compileExtensionPlugin(t, `["resample-choose@1"]`, `export function reply() { return {action: "resample", samples: 2}; }`)
	_, err = streamPlugin.CallReply(context.Background(), TransformContext{}, true, []ReplyOutput{{Index: 0, Text: "a", Final: true}})
	require.ErrorContains(t, err, "non-stream")
	// Non-stream resample decodes with its overrides.
	result, err = streamPlugin.CallReply(context.Background(), TransformContext{}, false, []ReplyOutput{{Index: 0, Text: "a", Final: true}})
	require.NoError(t, err)
	require.NotNil(t, result.Resample)
	assert.Equal(t, 2, result.Resample.Samples)
}

func TestReplyUsageCapability(t *testing.T) {
	exports := `export function reply(ctx, res) {
  return {action: "continue", findings: [{rule: res.finishReason || "none", count: res.usage ? res.usage.totalTokens : 0}]};
}`
	with := compileExtensionPlugin(t, `["reply-usage@1"]`, exports)
	result, err := with.CallReply(context.Background(), TransformContext{ReplyFinishReason: "stop", ReplyUsage: &TransformUsage{InputTokens: 1, OutputTokens: 2, TotalTokens: 3}}, false,
		[]ReplyOutput{{Index: 0, Text: "a", Final: true}})
	require.NoError(t, err)
	require.Len(t, result.Findings, 1)
	assert.Equal(t, "stop", result.Findings[0].Rule)
	assert.Equal(t, 3, result.Findings[0].Count)

	without := compileExtensionPlugin(t, `[]`, exports)
	result, err = without.CallReply(context.Background(), TransformContext{ReplyFinishReason: "stop", ReplyUsage: &TransformUsage{InputTokens: 1, OutputTokens: 2, TotalTokens: 3}}, false,
		[]ReplyOutput{{Index: 0, Text: "a", Final: true}})
	require.NoError(t, err)
	require.Len(t, result.Findings, 1)
	assert.Equal(t, "none", result.Findings[0].Rule)
	assert.Equal(t, 0, result.Findings[0].Count)
}

func TestChooseResultAndCapability(t *testing.T) {
	plugin := compileExtensionPlugin(t, `["resample-choose@1", "request-state@1"]`, `
export function choose(ctx, res) {
  return {pick: 1, mask: [{index: 1, start: 0, end: 1, category: "cat"}], findings: [{rule: "r", count: 1}], notice: "Picked", state: {chosen: 1}};
}`)
	candidates := []ChooseCandidate{{Index: 0, Text: "a"}, {Index: 1, Text: "bc", FinishReason: "stop"}}
	result, err := plugin.CallChoose(context.Background(), TransformContext{Instance: TransformInstance{ID: "rp"}, Retry: &TransformRetry{}}, candidates)
	require.NoError(t, err)
	assert.Equal(t, 1, result.Pick)
	require.Len(t, result.Masks, 1)
	assert.Equal(t, ReplyMask{Index: 1, Start: 0, End: 1, Category: "cat"}, result.Masks[0])
	assert.JSONEq(t, `{"chosen":1}`, string(result.State))
	assert.Equal(t, LocalizedText{"en": "Picked"}, result.Notice)

	// Invalid pick, mask and action are invalid results; a throwing choose is
	// a thrown error (the host then falls back to pick 0).
	for name, body := range map[string]string{
		"pick out of range": `{"pick":2}`,
		"pick missing":      `{}`,
		"mask past text":    `{"pick":0,"mask":[{"index":0,"start":0,"end":3}]}`,
		"mask unknown":      `{"pick":0,"mask":[{"index":5,"start":0,"end":1}]}`,
		"action":            `{"action":"other"}`,
		"retry no retry":    `{"action":"retry","code":"x"}`,
		"unknown":           `{"pick":0,"hold":1}`,
	} {
		t.Run(name, func(t *testing.T) {
			invalid := compileExtensionPlugin(t, `["resample-choose@1"]`, `export function choose() { return `+body+`; }`)
			_, err := invalid.CallChoose(context.Background(), TransformContext{}, candidates)
			require.Error(t, err)
			var transformErr *TransformError
			require.ErrorAs(t, err, &transformErr)
			assert.Equal(t, TransformErrorResult, transformErr.Class)
		})
	}
	throwing := compileExtensionPlugin(t, `["resample-choose@1"]`, `export function choose() { throw new Error("no pick"); }`)
	_, err = throwing.CallChoose(context.Background(), TransformContext{}, candidates)
	var transformErr *TransformError
	require.ErrorAs(t, err, &transformErr)
	assert.Equal(t, TransformErrorThrow, transformErr.Class)

	// choose without resample-choose@1 is an invalid result.
	plain := compileExtensionPlugin(t, `[]`, `export function choose() { return {pick: 0}; }`)
	_, err = plain.CallChoose(context.Background(), TransformContext{}, candidates)
	require.ErrorContains(t, err, "choose requires resample-choose@1")

	// A retry from choose needs request-retry@1 as well.
	retryPlugin := compileExtensionPlugin(t, `["resample-choose@1", "request-retry@1"]`, `export function choose() { return {action: "retry", code: "bad", patch: [{op: "replace", path: "/a", value: 1}]}; }`)
	result, err = retryPlugin.CallChoose(context.Background(), TransformContext{}, candidates)
	require.NoError(t, err)
	require.NotNil(t, result.Retry)
	assert.Equal(t, "bad", result.Retry.Code)
	assert.Equal(t, "same", result.Retry.Channel)
}

func TestRelayCompleteUtility(t *testing.T) {
	requests := make(chan RelayCompleteRequest, 4)
	SetRelayCompleteFunc(func(ctx context.Context, tctx TransformContext, request RelayCompleteRequest) (RelayCompleteResponse, error) {
		requests <- request
		return RelayCompleteResponse{Text: "ok", Model: request.Model, FinishReason: "stop", Usage: RelayCompleteUsage{InputTokens: 3, OutputTokens: 4}}, nil
	})
	t.Cleanup(func() { SetRelayCompleteFunc(nil) })

	plugin := compileExtensionPlugin(t, `["relay-complete@1"]`, `
export function ingress(ctx) {
  if (ctx.config.catch) {
    try { utils.relay.complete({model: "a", messages: [{role: "user", content: "x"}]}); } catch (e) { return {action: "continue", findings: [{rule: "caught", count: 1}]}; }
  }
  if (ctx.config.bad) { utils.relay.complete(JSON.parse(ctx.config.bad)); return {action: "continue"}; }
  const r = utils.relay.complete({model: "gpt-2", messages: [{role: "user", content: "hi"}], purpose: "judge"});
  return {action: "continue", findings: [{rule: r.text + "/" + r.finishReason + "/" + r.usage.inputTokens, count: utils.hasCapability("relay-complete@1") ? 1 : 0}]};
}
export function request() { utils.relay.complete({model: "a", messages: [{role: "user", content: "x"}]}); return {action: "continue"}; }
export function reply() { return {action: "continue"}; }`)

	tctx := TransformContext{Stage: "ingress", Config: json.RawMessage(`{}`)}
	result, err := plugin.CallTransform(context.Background(), tctx, TransformRequest{Body: json.RawMessage(`{}`)})
	require.NoError(t, err)
	require.Len(t, result.Findings, 1)
	assert.Equal(t, "ok/stop/3", result.Findings[0].Rule)
	assert.Equal(t, 1, result.Findings[0].Count)
	request := <-requests
	assert.Equal(t, "gpt-2", request.Model)
	assert.Equal(t, 512, request.MaxTokens)
	assert.Equal(t, 15000, request.TimeoutMs)
	assert.Equal(t, "judge", request.Purpose)
	require.Len(t, request.Messages, 1)
	assert.Equal(t, "hi", request.Messages[0].Content)

	// Only ingress, reply and choose may call it.
	_, err = plugin.CallTransform(context.Background(), TransformContext{Stage: "request", Config: json.RawMessage(`{}`)}, TransformRequest{Body: json.RawMessage(`{}`)})
	var transformErr *TransformError
	require.ErrorAs(t, err, &transformErr)
	assert.Equal(t, TransformErrorThrow, transformErr.Class)
	assert.Contains(t, transformErr.Thrown, "not available in request")

	// An undeclared capability throws.
	plain := compileExtensionPlugin(t, `[]`, `export function ingress() { utils.relay.complete({model: "a", messages: [{role: "user", content: "x"}]}); return {action: "continue"}; }`)
	_, err = plain.CallTransform(context.Background(), TransformContext{Stage: "ingress"}, TransformRequest{Body: json.RawMessage(`{}`)})
	require.ErrorAs(t, err, &transformErr)
	assert.Contains(t, transformErr.Thrown, "not available in ingress")

	// A plugin may catch the host error.
	SetRelayCompleteFunc(func(ctx context.Context, tctx TransformContext, request RelayCompleteRequest) (RelayCompleteResponse, error) {
		return RelayCompleteResponse{}, assert.AnError
	})
	result, err = plugin.CallTransform(context.Background(), TransformContext{Stage: "ingress", Config: json.RawMessage(`{"catch":true}`)}, TransformRequest{Body: json.RawMessage(`{}`)})
	require.NoError(t, err)
	require.Len(t, result.Findings, 1)
	assert.Equal(t, "caught", result.Findings[0].Rule)

	// choose may call it too.
	SetRelayCompleteFunc(func(ctx context.Context, tctx TransformContext, request RelayCompleteRequest) (RelayCompleteResponse, error) {
		return RelayCompleteResponse{Text: "pick", Model: request.Model, Usage: RelayCompleteUsage{InputTokens: 1, OutputTokens: 1}}, nil
	})
	choosePlugin := compileExtensionPlugin(t, `["resample-choose@1", "relay-complete@1"]`, `
export function choose(ctx, res) {
  const r = utils.relay.complete({model: "gpt", messages: [{role: "user", content: "judge"}]});
  return {pick: r.text === "pick" ? 1 : 0};
}`)
	choice, err := choosePlugin.CallChoose(context.Background(), TransformContext{}, []ChooseCandidate{{Index: 0, Text: "a"}, {Index: 1, Text: "b"}})
	require.NoError(t, err)
	assert.Equal(t, 1, choice.Pick)

	// Argument validation.
	for name, argument := range map[string]string{
		"empty model":   `{"model":"","messages":[{"role":"user","content":"x"}]}`,
		"no messages":   `{"model":"m","messages":[]}`,
		"role":          `{"model":"m","messages":[{"role":"tool","content":"x"}]}`,
		"content":       `{"model":"m","messages":[{"role":"user","content":1}]}`,
		"message extra": `{"model":"m","messages":[{"role":"user","content":"x","name":"n"}]}`,
		"max_tokens":    `{"model":"m","messages":[{"role":"user","content":"x"}],"max_tokens":4097}`,
		"temperature":   `{"model":"m","messages":[{"role":"user","content":"x"}],"temperature":3}`,
		"purpose":       `{"model":"m","messages":[{"role":"user","content":"x"}],"purpose":"chat"}`,
		"timeout":       `{"model":"m","messages":[{"role":"user","content":"x"}],"timeout_ms":15001}`,
		"unknown":       `{"model":"m","messages":[{"role":"user","content":"x"}],"extra":1}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := plugin.CallTransform(context.Background(), TransformContext{Stage: "ingress", Config: json.RawMessage(`{"bad":` + strconvQuote(argument) + `}`)}, TransformRequest{Body: json.RawMessage(`{}`)})
			require.Error(t, err)
		})
	}
}

func strconvQuote(value string) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func TestRetryAndStateContextInjection(t *testing.T) {
	plugin := compileExtensionPlugin(t, `["request-retry@1", "request-state@1"]`, `
export function reply(ctx) {
  throw new Error(JSON.stringify({retry: ctx.retry, state: ctx.state}));
}`)
	_, err := plugin.CallReply(context.Background(), TransformContext{
		Retry: &TransformRetry{Index: 2, Remaining: 3, ElapsedMs: 250, Codes: []string{"a", "b"}},
		State: json.RawMessage(`{"x":1}`),
	}, false, []ReplyOutput{{Index: 0, Text: "a", Final: true}})
	var transformErr *TransformError
	require.ErrorAs(t, err, &transformErr)
	assert.Equal(t, TransformErrorThrow, transformErr.Class)
	start := strings.Index(transformErr.Thrown, "{")
	require.GreaterOrEqual(t, start, 0)
	assert.JSONEq(t, `{"retry":{"index":2,"remaining":3,"elapsedMs":250,"codes":["a","b"]},"state":{"x":1}}`, transformErr.Thrown[start:])

	// Without the capabilities the context members are absent.
	plain := compileExtensionPlugin(t, `[]`, `export function reply(ctx) { throw new Error(JSON.stringify({retry: typeof ctx.retry, state: typeof ctx.state})); }`)
	_, err = plain.CallReply(context.Background(), TransformContext{Retry: &TransformRetry{}, State: json.RawMessage(`{"x":1}`)}, false, []ReplyOutput{{Index: 0, Text: "a", Final: true}})
	require.ErrorAs(t, err, &transformErr)
	start = strings.Index(transformErr.Thrown, "{")
	assert.JSONEq(t, `{"retry":"undefined","state":"undefined"}`, transformErr.Thrown[start:])
}

func TestExtensionFixtureReplay(t *testing.T) {
	source := `export const meta = {apiVersion: 1, key: "ext-fixture", name: "Extension fixture", version: "1.0.0", author: {name: "Test"}, requiredCapabilities: ["resample-choose@1", "request-state@1"]};
export function choose(ctx, res) {
  return {pick: res.candidates.length > 1 ? 1 : 0, state: {seen: (ctx.state && ctx.state.seed) || 0}};
}`
	fixture := `{"cases":[
		{"name":"picks the second candidate","hook":"choose","args":[{"instance":{"id":"rp","name":"x"},"config":{}},{"candidates":[{"index":0,"text":"a"},{"index":1,"text":"b"}]}],"expected":{"pick":1,"state":{"seen":0}}},
		{"name":"picks the only candidate","hook":"choose","args":[{"instance":{"id":"rp","name":"x"},"config":{},"state":{"seed":7}},{"candidates":[{"index":0,"text":"a"}]}],"expected":{"pick":0,"state":{"seen":7}}}
	]}`
	report, err := ReplayFixture(context.Background(), source, []byte(fixture))
	require.NoError(t, err)
	assert.Equal(t, 2, report.Passed)
}
