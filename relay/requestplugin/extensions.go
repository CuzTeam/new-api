package requestplugin

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/pkg/requestpatch"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/relayconvert/reasoning"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/setting/request_plugin_setting"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Environment variables of the request processing extensions.
const (
	EnvRetryMax             = "REQUEST_PLUGIN_RETRY_MAX"
	EnvRetryWindowMS        = "REQUEST_PLUGIN_RETRY_WINDOW_MS"
	EnvRelayCompleteEnabled = "REQUEST_PLUGIN_RELAY_COMPLETE_ENABLED"
	EnvResampleMax          = "REQUEST_PLUGIN_RESAMPLE_MAX"
	EnvBillRetries          = "REQUEST_PLUGIN_BILL_RETRIES"
)

// Limits of the host-side extension budgets, part of pluginkit/v1.md.
const (
	defaultRetryMax         = 5
	maxRetryMax             = 20
	defaultRetryWindowMS    = 120_000
	maxRetryWindowMS        = 600_000
	defaultResampleMax      = 4
	maxResampleMax          = 4
	minResampleMax          = 2
	maxRelayCallsPerRequest = 4
	maxRelayTokensPerReq    = 8192
	maxRelayTimePerRequest  = 30 * time.Second
	maxRelayTimePerCall     = 15 * time.Second
)

// BillingSuppressed is the gin context key set on an attempt a retry will
// discard while REQUEST_PLUGIN_BILL_RETRIES is off.
const BillingSuppressed = string(constant.ContextKeyRequestPluginBillingSuppressed)

// retryRecord is one accepted retry or resample in the public runtime record.
type retryRecord struct {
	Instance   string `json:"instance"`
	Code       string `json:"code"`
	Attempt    int    `json:"attempt"`
	DurationMs int64  `json:"durationMs"`
}

type relayCallRecord struct {
	Model        string `json:"model"`
	Purpose      string `json:"purpose,omitempty"`
	InputTokens  int    `json:"inputTokens"`
	OutputTokens int    `json:"outputTokens"`
	DurationMs   int64  `json:"durationMs"`
	Status       string `json:"status"`
}

type sampleStats struct {
	Requested int  `json:"requested"`
	OK        int  `json:"ok"`
	Chosen    *int `json:"chosen,omitempty"`
}

// RetryDirective is an accepted reply retry waiting for the next attempt.
type RetryDirective struct {
	Instance string
	Code     string
	Attempt  int
	// Channel is "same" or "next".
	Channel string
	// Model is the model the retry switches to, "" when unchanged.
	Model string
	// Body is the request seed: the stored client body after ingress and all
	// accepted retry patches and overrides of this and earlier attempts.
	Body []byte
}

// sampleCandidate is one buffered sample of a resample.
type sampleCandidate struct {
	Index        int
	Body         []byte
	Status       int
	Header       http.Header
	Text         string
	FinishReason string
	Usage        *jsplugin.TransformUsage
}

// samplingState is the request-local state of an accepted resample.
type samplingState struct {
	Requested int
	Remaining int
	OK        int
	Instance  *request_plugin_setting.Instance
	Plugin    *jsplugin.LoadedPlugin
	Code      string
	Attempt   int
	// Base is the stored client body before the sample overrides.
	Base []byte
	// Header is the header of the first sampled answer, replayed for the
	// chosen answer.
	Candidates []sampleCandidate
	// Finish is set when choose ran (or deliberately did not).
	Chosen *sampleCandidate
	// Retry is an accepted retry the choose hook asked for.
	Retry *RetryDirective
}

// requestExtensions is the per-request state and budget of the request
// processing extensions. A Plan owns one for one client request.
type requestExtensions struct {
	started time.Time
	states  map[string]json.RawMessage

	retryMax       int
	retryWindow    time.Duration
	retryIndex     int // completed retry actions
	samplesUsed    int // samples that consumed retry budget
	codes          []string
	deniedRetry    int
	exhaustedRetry int

	relayCalls  int
	relayTokens int
	relayTime   time.Duration

	pending  *RetryDirective
	sampling *samplingState

	attempts  int
	retries   []retryRecord
	relayLog  []relayCallRecord
	sampleLog *sampleStats
}

func newRequestExtensions(started time.Time) *requestExtensions {
	return &requestExtensions{
		started:     started,
		states:      map[string]json.RawMessage{},
		retryMax:    envInt(EnvRetryMax, defaultRetryMax, maxRetryMax),
		retryWindow: time.Duration(envInt(EnvRetryWindowMS, defaultRetryWindowMS, maxRetryWindowMS)) * time.Millisecond,
	}
}

// envInt reads an integer environment setting within [0, max]; an empty or
// invalid value keeps fallback.
func envInt(name string, fallback, upper int) int {
	value := common.GetEnvOrDefault(name, fallback)
	if value < 0 {
		value = fallback
	}
	if value > upper {
		value = upper
	}
	return value
}

func resampleMax() int {
	return envInt(EnvResampleMax, defaultResampleMax, maxResampleMax)
}

// BillRetries reports whether each real retry attempt is billed; on by default.
func BillRetries() bool { return billRetries() }

// envBool reads a boolean environment setting accepting true/false, 1/0,
// on/off, yes/no and enabled/disabled; an unset or unrecognized value keeps
// fallback.
func envBool(name string, fallback bool) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "1", "true", "on", "yes", "enabled":
		return true
	case "0", "false", "off", "no", "disabled":
		return false
	}
	return fallback
}

func billRetries() bool {
	return envBool(EnvBillRetries, true)
}

func relayCompleteEnabled() bool {
	return envBool(EnvRelayCompleteEnabled, true)
}

// stateOf returns one instance's state under request-state@1.
func (p *Plan) stateOf(instanceID string) json.RawMessage {
	state := p.ex().states[instanceID]
	if len(state) == 0 || string(state) == "null" {
		return nil
	}
	return state
}

// applyState replaces one instance's state with a result's state: nil keeps
// it, "null" clears it.
func (p *Plan) applyState(instanceID string, state json.RawMessage) {
	if state == nil {
		return
	}
	ex := p.ex()
	if string(state) == "null" {
		delete(ex.states, instanceID)
		return
	}
	ex.states[instanceID] = slices.Clone(state)
}

// stateBytes is the sum of the serialized stored states.
func (p *Plan) stateBytes() int {
	if p == nil || p.ext == nil {
		return 0
	}
	total := 0
	for _, state := range p.ext.states {
		total += len(state)
	}
	return total
}

// retryContext is ctx.retry for a hook.
func (p *Plan) retryContext() *jsplugin.TransformRetry {
	ex := p.ex()
	remaining := ex.retryMax - ex.retryIndex - ex.samplesUsed
	if remaining < 0 {
		remaining = 0
	}
	elapsed := time.Since(ex.started).Milliseconds()
	if elapsed < 0 {
		elapsed = 0
	}
	return &jsplugin.TransformRetry{Index: ex.retryIndex, Remaining: remaining, ElapsedMs: elapsed, Codes: slices.Clone(ex.codes)}
}

// retryBudgetExhausted reports whether the retry budget denies another retry
// or sample. reason is "exhausted" when it does.
func (p *Plan) retryBudgetExhausted(extra int) bool {
	ex := p.ex()
	if extra <= 0 {
		extra = 1
	}
	if ex.retryIndex+ex.samplesUsed+extra > ex.retryMax {
		return true
	}
	return ex.retryWindow > 0 && time.Since(ex.started) >= ex.retryWindow
}

// remainingSamples is how many retry budget units are left.
func (p *Plan) remainingRetry() int {
	ex := p.ex()
	return max(0, ex.retryMax-ex.retryIndex-ex.samplesUsed)
}

// BeginAttempt counts one channel attempt of the request for the public
// runtime summary.
func BeginAttempt(c *gin.Context) {
	if plan := planOf(c); plan != nil {
		plan.ex().attempts++
	}
}

// attemptIndex increments and returns the attempt counter of the plan.
func (p *Plan) nextAttempt() int {
	ex := p.ex()
	ex.attempts++
	return ex.attempts
}

// retryAllowed checks the budget for one retry of instance and records the
// denial when it is not allowed. It returns "none", "denied_released" or
// "exhausted".
func (p *Plan) retryDenied(released bool, extra int) string {
	ex := p.ex()
	if released {
		ex.deniedRetry++
		return "denied_released"
	}
	if p.retryBudgetExhausted(extra) {
		ex.exhaustedRetry++
		return "exhausted"
	}
	return "none"
}

// applyRetryState applies one accepted retry's patch, set overrides and
// model switch to body, in that order, and checks the guarded members. It
// returns the new body, or an error naming the rule the retry broke.
func applyRetryState(body []byte, retry *jsplugin.ReplyRetry, format string) ([]byte, error) {
	if len(body) == 0 {
		return nil, fmt.Errorf("there is no client body to patch")
	}
	current := body
	if len(retry.Patch) > 0 {
		array, err := common.Marshal([]any{map[string]any{"type": requestpatch.EffectJSONPatch, "ops": json.RawMessage(retry.Patch)}})
		if err != nil {
			return nil, fmt.Errorf("the patch is not valid JSON")
		}
		effects, err := requestpatch.DecodeTransformEffects(array, requestpatch.EffectJSONPatch)
		if err != nil {
			return nil, err
		}
		patched, _, err := requestpatch.Apply(current, nil, effects, nil)
		if err != nil {
			return nil, err
		}
		current = patched
	}
	if retry.Set != nil {
		next, err := applyRetryOverrides(current, retry.Set, format)
		if err != nil {
			return nil, err
		}
		current = next
	}
	if err := relaycommon.SameBillingFields(body, current); err != nil {
		return nil, err
	}
	if retry.Model != "" {
		next, err := sjson.SetBytes(current, "model", retry.Model)
		if err != nil {
			return nil, fmt.Errorf("the model could not be set")
		}
		current = next
	}
	return current, nil
}

// applyRetryOverrides applies a retry set member to a client body in its
// protocol.
func applyRetryOverrides(body []byte, set *jsplugin.RetryOverrides, format string) ([]byte, error) {
	current := body
	paths := map[string]string{"temperature": "temperature", "top_p": "top_p", "max_tokens": "max_tokens", "reasoning_effort": "reasoning_effort"}
	switch format {
	case "claude":
		paths["max_tokens"] = "max_tokens"
	case "openai_responses":
		paths["max_tokens"] = "max_output_tokens"
		paths["reasoning_effort"] = "reasoning.effort"
	case "gemini":
		paths["temperature"] = "generationConfig.temperature"
		paths["top_p"] = "generationConfig.topP"
		paths["max_tokens"] = "generationConfig.maxOutputTokens"
		paths["reasoning_effort"] = "generationConfig.thinkingConfig.thinkingLevel"
	}
	if set.MaxTokens != nil && format == "openai" && gjson.GetBytes(current, "max_completion_tokens").Exists() {
		paths["max_tokens"] = "max_completion_tokens"
	}
	var err error
	setValue := func(path string, value any) {
		if err != nil {
			return
		}
		current, err = sjson.SetBytes(current, path, value)
	}
	if set.Temperature != nil {
		setValue(paths["temperature"], *set.Temperature)
	}
	if set.TopP != nil {
		setValue(paths["top_p"], *set.TopP)
	}
	if set.MaxTokens != nil {
		setValue(paths["max_tokens"], *set.MaxTokens)
	}
	if set.ReasoningEffort != "" {
		setValue(paths["reasoning_effort"], set.ReasoningEffort)
	}
	if err != nil {
		return nil, fmt.Errorf("the set overrides could not be applied")
	}
	return current, nil
}

// instanceAllowsModel reports whether a retry or relay.complete request for
// model stays within the instance's models, its confirmed scope and the
// plugin's declared scope.
func instanceAllowsModel(instance *request_plugin_setting.Instance, plugin *jsplugin.LoadedPlugin, model string) bool {
	if instance == nil || plugin == nil || model == "" {
		return false
	}
	base := reasoning.ParseModelModifiers(model).Base
	allowed := func(list []string) bool {
		return len(list) == 0 || slices.Contains(list, model) || slices.Contains(list, base)
	}
	if !allowed(instance.Models) {
		return false
	}
	if instance.PluginScope != nil && !allowed(instance.PluginScope.Models) {
		return false
	}
	if plugin.Meta.Scope != nil && !allowed(plugin.Meta.Scope.Models) {
		return false
	}
	return true
}

// extensionCall is the plan and instance of one hook call, carried in the
// hook's context for the host utilities that need the request.
type extensionCall struct {
	plan     *Plan
	instance *request_plugin_setting.Instance
	plugin   *jsplugin.LoadedPlugin
}

type extensionCallKey struct{}

func withExtensionCall(ctx context.Context, plan *Plan, instance *request_plugin_setting.Instance, plugin *jsplugin.LoadedPlugin) context.Context {
	return context.WithValue(ctx, extensionCallKey{}, &extensionCall{plan: plan, instance: instance, plugin: plugin})
}

func extensionCallOf(ctx context.Context) *extensionCall {
	call, _ := ctx.Value(extensionCallKey{}).(*extensionCall)
	return call
}

// RelayCompleteRunner sends one internal model request for
// utils.relay.complete. The controller sets it; it runs the relay without
// request plugins and returns the answer. Errors name only a host-side
// reason.
type RelayCompleteRunner func(ctx context.Context, c *gin.Context, request jsplugin.RelayCompleteRequest) (text, model, finishReason string, usage jsplugin.RelayCompleteUsage, err error)

var relayCompleteRunner RelayCompleteRunner

// SetRelayCompleteRunner sets the host function that sends
// utils.relay.complete's internal model calls.
func SetRelayCompleteRunner(runner RelayCompleteRunner) {
	relayCompleteRunner = runner
}

func init() {
	jsplugin.SetRelayCompleteFunc(relayComplete)
}

// relayComplete is the pluginkit host callback of utils.relay.complete. It
// enforces model scope, token model limits and the per-request budget, then
// runs one internal relay call.
func relayComplete(ctx context.Context, tctx jsplugin.TransformContext, request jsplugin.RelayCompleteRequest) (jsplugin.RelayCompleteResponse, error) {
	if !relayCompleteEnabled() {
		return jsplugin.RelayCompleteResponse{}, fmt.Errorf("relay.complete is disabled on this host")
	}
	call := extensionCallOf(ctx)
	if call == nil || call.plan == nil || call.plan.ginContext == nil || call.plan.ginContext.Request == nil {
		return jsplugin.RelayCompleteResponse{}, fmt.Errorf("relay.complete is not available in a dry run")
	}
	if !instanceAllowsModel(call.instance, call.plugin, request.Model) {
		return jsplugin.RelayCompleteResponse{}, fmt.Errorf("model %q is not in the plugin's model scope", request.Model)
	}
	c := call.plan.ginContext
	if !tokenAllowsModel(c, request.Model) {
		return jsplugin.RelayCompleteResponse{}, fmt.Errorf("this token has no access to model %q", request.Model)
	}
	ex := call.plan.ex()
	if ex.relayCalls >= maxRelayCallsPerRequest {
		return jsplugin.RelayCompleteResponse{}, fmt.Errorf("utils.relay.complete allows at most %d calls per request", maxRelayCallsPerRequest)
	}
	if ex.relayTokens >= maxRelayTokensPerReq {
		return jsplugin.RelayCompleteResponse{}, fmt.Errorf("utils.relay.complete used up its %d token budget for this request", maxRelayTokensPerReq)
	}
	if ex.relayTime >= maxRelayTimePerRequest {
		return jsplugin.RelayCompleteResponse{}, fmt.Errorf("utils.relay.complete used up its %s time budget for this request", maxRelayTimePerRequest)
	}
	if relayCompleteRunner == nil {
		return jsplugin.RelayCompleteResponse{}, fmt.Errorf("relay.complete is not available on this host")
	}
	timeout := time.Duration(request.TimeoutMs) * time.Millisecond
	if timeout <= 0 || timeout > maxRelayTimePerCall {
		timeout = maxRelayTimePerCall
	}
	if remaining := maxRelayTimePerRequest - ex.relayTime; remaining < timeout {
		timeout = remaining
	}
	if timeout <= 0 {
		return jsplugin.RelayCompleteResponse{}, fmt.Errorf("utils.relay.complete used up its %s time budget for this request", maxRelayTimePerRequest)
	}
	if remaining := maxRelayTokensPerReq - ex.relayTokens; request.MaxTokens > remaining {
		request.MaxTokens = remaining
	}
	if request.MaxTokens < 1 {
		return jsplugin.RelayCompleteResponse{}, fmt.Errorf("utils.relay.complete used up its %d token budget for this request", maxRelayTokensPerReq)
	}
	timeoutCtx, cancel := context.WithTimeout(c.Request.Context(), timeout)
	defer cancel()
	started := time.Now()
	text, model, finishReason, usage, err := relayCompleteRunner(timeoutCtx, c, request)
	duration := time.Since(started)
	ex.relayCalls++
	ex.relayTime += duration
	status := "ok"
	if err != nil {
		status = "error"
	}
	ex.relayLog = append(ex.relayLog, relayCallRecord{Model: request.Model, Purpose: request.Purpose, InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens, DurationMs: duration.Milliseconds(), Status: status})
	ex.relayTokens += usage.InputTokens + usage.OutputTokens
	if err != nil {
		return jsplugin.RelayCompleteResponse{}, err
	}
	if ex.relayTokens > maxRelayTokensPerReq {
		return jsplugin.RelayCompleteResponse{}, fmt.Errorf("utils.relay.complete used up its %d token budget for this request", maxRelayTokensPerReq)
	}
	return jsplugin.RelayCompleteResponse{Text: text, Model: model, FinishReason: finishReason, Usage: jsplugin.RelayCompleteUsage{InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens}}, nil
}

// TokenAllowsModel reports whether the request token model limit admits model.
func TokenAllowsModel(c *gin.Context, model string) bool {
	return tokenAllowsModel(c, model)
}

// tokenAllowsModel reports whether the request's token model limit admits
// model. It mirrors middleware.TokenModelLimitAllows without importing
// middleware (which imports this package).
func tokenAllowsModel(c *gin.Context, model string) bool {
	if !common.GetContextKeyBool(c, constant.ContextKeyTokenModelLimitEnabled) {
		return true
	}
	value, ok := common.GetContextKey(c, constant.ContextKeyTokenModelLimit)
	if !ok {
		return false
	}
	limit, ok := value.(map[string]bool)
	if !ok {
		return false
	}
	if limit[model] {
		return true
	}
	if formatted := ratio_setting.FormatMatchingModelName(model); limit[formatted] {
		return true
	}
	return limit[ratio_setting.RoutingMatchModelName(model)]
}

// runtimeRecord is the public runtime summary of the request plugins of one
// request: attempts, retries, state size, relay calls and samples.
type runtimeRecord struct {
	Attempts            int               `json:"attempts"`
	Retries             []retryRecord     `json:"retries,omitempty"`
	StateBytes          int               `json:"stateBytes"`
	RelayCalls          []relayCallRecord `json:"relay_calls,omitempty"`
	Samples             *sampleStats      `json:"samples,omitempty"`
	RetryDeniedReleased int               `json:"retry_denied_released,omitempty"`
	RetryExhausted      int               `json:"retry_exhausted,omitempty"`
}

// syncRuntime copies the plan's runtime summary onto info so the consume or
// error log can show it.
func (p *Plan) syncRuntime(info *relaycommon.RelayInfo) {
	if p == nil || info == nil || p.ext == nil {
		return
	}
	ex := p.ext
	record := &relaycommon.RequestPluginRuntime{
		Attempts:            ex.attempts,
		StateBytes:          p.stateBytes(),
		RetryDeniedReleased: ex.deniedRetry,
		RetryExhausted:      ex.exhaustedRetry,
	}
	for _, retry := range ex.retries {
		record.Retries = append(record.Retries, relaycommon.RequestPluginRetryRecord{Instance: retry.Instance, Code: retry.Code, Attempt: retry.Attempt, DurationMs: retry.DurationMs})
	}
	for _, call := range ex.relayLog {
		record.RelayCalls = append(record.RelayCalls, relaycommon.RequestPluginRelayCall{Model: call.Model, Purpose: call.Purpose, InputTokens: call.InputTokens, OutputTokens: call.OutputTokens, DurationMs: call.DurationMs, Status: call.Status})
	}
	if ex.sampleLog != nil {
		samples := &relaycommon.RequestPluginSamples{Requested: ex.sampleLog.Requested, OK: ex.sampleLog.OK}
		if ex.sampleLog.Chosen != nil {
			chosen := *ex.sampleLog.Chosen
			samples.Chosen = &chosen
		}
		record.Samples = samples
	}
	info.RequestPluginRuntime = record
}

// SyncRuntime copies the request's plugin runtime summary to info.
func SyncRuntime(c *gin.Context, info *relaycommon.RelayInfo) {
	if plan := planOf(c); plan != nil {
		plan.syncRuntime(info)
	}
}

// handleReplyAction accepts a reply retry or resample result. accepted is
// true when the host took the action; failure names why an action was an
// invalid result (the reply failure path). A denied retry or resample is not
// an error: the answer goes on as a continue.
func (r *replyCheck) handleReplyAction(target *replyTarget, result jsplugin.ReplyResult) (accepted bool, failure string) {
	if r.plan == nil {
		return false, ""
	}
	if r.plan.dryRun {
		if result.Action == "retry" {
			if result.Retry == nil {
				return false, "retry result has no retry data"
			}
			if result.Retry.Model != "" && !instanceAllowsModel(target.instance, target.plugin, result.Retry.Model) {
				return false, fmt.Sprintf("model %q is outside the plugin's model scope", result.Retry.Model)
			}
			return true, ""
		}
		if result.Action == "resample" {
			if result.Resample == nil {
				return false, "resample result has no resample data"
			}
			if result.Resample.Samples > resampleMax() {
				return false, fmt.Sprintf("samples exceeds the host limit of %d", resampleMax())
			}
			return true, ""
		}
	}
	if r.plan.ginContext == nil {
		return false, ""
	}
	c := r.plan.ginContext
	ex := r.plan.ex()
	switch result.Action {
	case "retry":
		if result.Retry == nil {
			return false, "retry result has no retry data"
		}
		if r.plan.retryDenied(r.released, 0) != "none" {
			return false, ""
		}
		if result.Retry.Model != "" && !instanceAllowsModel(target.instance, target.plugin, result.Retry.Model) {
			return false, fmt.Sprintf("model %q is outside the plugin's model scope", result.Retry.Model)
		}
		body := readStageBody(c)
		if body.body == nil {
			return false, "there is no JSON client body to retry"
		}
		next, err := applyRetryState(body.body, result.Retry, r.call.Format)
		if err != nil {
			return false, err.Error()
		}
		if err := body.replace(c, next); err != nil {
			return false, err.Error()
		}
		channel := result.Retry.Channel
		if channel == "" {
			channel = "same"
		}
		ex.codes = append(ex.codes, result.Retry.Code)
		ex.retryIndex++
		ex.retries = append(ex.retries, retryRecord{Instance: target.instance.ID, Code: result.Retry.Code, Attempt: r.call.Attempt, DurationMs: target.duration.Milliseconds()})
		ex.pending = &RetryDirective{Instance: target.instance.ID, Code: result.Retry.Code, Attempt: r.call.Attempt, Channel: channel, Model: result.Retry.Model, Body: next}
		if !billRetries() {
			common.SetContextKey(c, constant.ContextKeyRequestPluginBillingSuppressed, true)
		}
		return true, ""
	case "resample":
		if result.Resample == nil {
			return false, "resample result has no resample data"
		}
		samples := result.Resample.Samples
		if samples > resampleMax() {
			return false, fmt.Sprintf("samples exceeds the host limit of %d", resampleMax())
		}
		if r.plan.retryDenied(r.released, samples) != "none" {
			return false, ""
		}
		body := readStageBody(c)
		if body.body == nil {
			return false, "there is no JSON client body to sample"
		}
		base := slices.Clone(body.body)
		next := base
		if result.Resample.Set != nil {
			var err error
			if next, err = applyRetryOverrides(base, result.Resample.Set, r.call.Format); err != nil {
				return false, err.Error()
			}
		}
		if err := relaycommon.SameBillingFields(base, next); err != nil {
			return false, err.Error()
		}
		if err := body.replace(c, next); err != nil {
			return false, err.Error()
		}
		ex.samplesUsed += samples
		ex.sampleLog = &sampleStats{Requested: samples}
		ex.sampling = &samplingState{Requested: samples, Remaining: samples, Instance: target.instance, Plugin: target.plugin, Code: "resample", Attempt: r.call.Attempt, Base: base}
		return true, ""
	}
	return false, ""
}

// RetryDirectiveOf returns and clears the accepted retry waiting for the next
// attempt, or nil.
func TakeRetry(c *gin.Context) *RetryDirective {
	plan := planOf(c)
	if plan == nil || plan.ext == nil || plan.ext.pending == nil {
		return nil
	}
	retry := plan.ext.pending
	plan.ext.pending = nil
	return retry
}

// SamplingActive reports that the request is running resample samples.
func SamplingActive(c *gin.Context) bool {
	plan := planOf(c)
	return plan != nil && plan.ext != nil && plan.ext.sampling != nil && plan.ext.sampling.Remaining > 0
}

// SamplingReady reports that all resample samples were attempted and the
// choose hook is next.
func SamplingReady(c *gin.Context) bool {
	plan := planOf(c)
	return plan != nil && plan.ext != nil && plan.ext.sampling != nil && plan.ext.sampling.Remaining == 0
}

// SamplingPending reports whether a resample is in progress (samples left or
// choose pending).
func SamplingPending(c *gin.Context) bool {
	plan := planOf(c)
	return plan != nil && plan.ext != nil && plan.ext.sampling != nil
}

// AbortSampling restores the client body before the sample overrides and
// drops the resample.
func AbortSampling(c *gin.Context) {
	plan := planOf(c)
	if plan == nil || plan.ext == nil || plan.ext.sampling == nil {
		return
	}
	sampling := plan.ext.sampling
	plan.ext.sampling = nil
	if sampling.Base != nil {
		_ = replaceStoredBody(c, sampling.Base)
	}
}

// SampleOutcome is the chosen answer of a finished resample.
type SampleOutcome struct {
	Body   []byte
	Status int
	Header http.Header
	Retry  *RetryDirective
	Chosen *int
}

// FinishSampling runs the choose hook of a finished resample and returns the
// chosen answer, or an accepted retry the choose hook asked for. nil when no
// sample succeeded. It records the choose step and record on info when set.
func FinishSampling(c *gin.Context, info *relaycommon.RelayInfo) *SampleOutcome {
	plan := planOf(c)
	if plan == nil || plan.ext == nil || plan.ext.sampling == nil {
		return nil
	}
	ex := plan.ext
	sampling := ex.sampling
	ex.sampling = nil
	if sampling.Base != nil {
		_ = replaceStoredBody(c, sampling.Base)
	}
	ex.sampleLog.OK = len(sampling.Candidates)
	if len(sampling.Candidates) == 0 {
		return nil
	}
	call := Call{Format: string(types.RelayFormatOpenAI), Path: "", Model: "", Attempt: sampling.Attempt}
	if info != nil {
		call = attemptCall(c, info)
	}
	tctx := jsplugin.TransformContext{
		Stage:    StageReply,
		Format:   call.Format,
		Path:     call.Path,
		Model:    call.Model,
		Group:    call.Group,
		Channel:  call.Channel,
		Attempt:  call.Attempt,
		User:     call.User,
		Token:    call.Token,
		Instance: jsplugin.TransformInstance{ID: sampling.Instance.ID, Name: sampling.Instance.Name},
		Config:   sampling.Instance.Config,
		State:    plan.stateOf(sampling.Instance.ID),
		Retry:    plan.retryContext(),
	}
	candidates := make([]jsplugin.ChooseCandidate, 0, len(sampling.Candidates))
	for _, candidate := range sampling.Candidates {
		candidates = append(candidates, jsplugin.ChooseCandidate{Index: candidate.Index, Text: candidate.Text, FinishReason: candidate.FinishReason, Usage: candidate.Usage})
	}
	ctx := withExtensionCall(c.Request.Context(), plan, sampling.Instance, sampling.Plugin)
	started := time.Now()
	result, err := sampling.Plugin.CallChoose(ctx, tctx, candidates)
	duration := time.Since(started).Milliseconds()
	chooseParam := relaycommon.RequestPluginStep{Instance: sampling.Instance.ID, Name: sampling.Instance.Name, Plugin: sampling.Instance.Plugin, Version: sampling.Plugin.Meta.Version, Stage: "choose", DurationMS: duration}
	if err != nil {
		class := jsplugin.TransformErrorFailed
		var transformErr *jsplugin.TransformError
		if errors.As(err, &transformErr) {
			class = transformErr.Class
		}
		step := Step{RequestPluginStep: chooseParam, Detail: class + ": " + err.Error()}
		step.Action, step.Error = "fail", class
		if info != nil {
			info.RequestPluginSteps = append(info.RequestPluginSteps, step.RequestPluginStep)
		}
		// An invalid or throwing choose picks the first candidate.
		chosen := sampling.Candidates[0]
		if ex.sampleLog != nil {
			first := chosen.Index
			ex.sampleLog.Chosen = &first
		}
		return finishChosen(call.Format, &chosen, nil)
	}
	plan.applyState(sampling.Instance.ID, result.State)
	// A retry from choose needs request-retry@1; CallChoose already checked
	// the capability and shape.
	if result.Retry != nil {
		if result.Retry.Model != "" && !instanceAllowsModel(sampling.Instance, sampling.Plugin, result.Retry.Model) {
			chosen := sampling.Candidates[0]
			return finishChosen(call.Format, &chosen, nil)
		}
		body := readStageBody(c)
		if body.body == nil {
			chosen := sampling.Candidates[0]
			return finishChosen(call.Format, &chosen, nil)
		}
		if plan.retryDenied(false, 0) == "none" {
			next, applyErr := applyRetryState(body.body, result.Retry, call.Format)
			if applyErr == nil && body.replace(c, next) == nil {
				channel := result.Retry.Channel
				if channel == "" {
					channel = "same"
				}
				ex.codes = append(ex.codes, result.Retry.Code)
				ex.retryIndex++
				ex.retries = append(ex.retries, retryRecord{Instance: sampling.Instance.ID, Code: result.Retry.Code, Attempt: sampling.Attempt, DurationMs: duration})
				ex.pending = &RetryDirective{Instance: sampling.Instance.ID, Code: result.Retry.Code, Attempt: sampling.Attempt, Channel: channel, Model: result.Retry.Model, Body: next}
				if !billRetries() {
					common.SetContextKey(c, constant.ContextKeyRequestPluginBillingSuppressed, true)
				}
				step := Step{RequestPluginStep: chooseParam}
				step.Action = "retry"
				if info != nil {
					info.RequestPluginSteps = append(info.RequestPluginSteps, step.RequestPluginStep)
				}
				return &SampleOutcome{Retry: ex.pending}
			}
		}
		// A denied or unapplicable choose retry falls back to the first
		// candidate.
		chosen := sampling.Candidates[0]
		return finishChosen(call.Format, &chosen, nil)
	}
	index := slices.IndexFunc(sampling.Candidates, func(candidate sampleCandidate) bool { return candidate.Index == result.Pick })
	if index < 0 {
		index = 0
	}
	chosen := sampling.Candidates[index]
	chosenBody := chosen.Body
	if len(result.Masks) > 0 {
		chosenBody = applyChooseMasks(call.Format, chosen.Body, chosen.Index, result.Masks)
	}
	chosen.Body = chosenBody
	if ex.sampleLog != nil {
		chosenIndex := chosen.Index
		ex.sampleLog.Chosen = &chosenIndex
	}
	record := relaycommon.RequestPluginRecord{Plugin: sampling.Instance.Plugin, Name: pluginName(sampling.Plugin.Meta), Stage: "choose", Findings: countsOf(result.Findings), Notice: mapClone(result.Notice)}
	if len(record.Findings) > 0 || len(record.Notice) > 0 {
		if info != nil {
			info.RequestPluginRecord = append(info.RequestPluginRecord, record)
		}
	}
	step := Step{RequestPluginStep: chooseParam}
	step.Action, step.Effects = "continue", len(result.Masks)
	if info != nil {
		info.RequestPluginSteps = append(info.RequestPluginSteps, step.RequestPluginStep)
	}
	outcome := finishChosen(call.Format, &chosen, result.Masks)
	if ex.sampleLog != nil {
		outcome.Chosen = ex.sampleLog.Chosen
	}
	return outcome
}

func finishChosen(format string, chosen *sampleCandidate, _ []jsplugin.ReplyMask) *SampleOutcome {
	return &SampleOutcome{Body: chosen.Body, Status: chosen.Status, Header: chosen.Header}
}

func countsOf(findings []jsplugin.TransformFinding) []relaycommon.RequestPluginCount {
	var counts []relaycommon.RequestPluginCount
	for _, finding := range findings {
		counts = append(counts, relaycommon.RequestPluginCount{Category: finding.Category, Count: finding.Count})
	}
	return counts
}

func mapClone(notice jsplugin.LocalizedText) map[string]string {
	if len(notice) == 0 {
		return nil
	}
	return maps.Clone(notice)
}

// sampleWriter buffers one resample sample answer without writing it to the
// client.
type sampleWriter struct {
	gin.ResponseWriter
	c      *gin.Context
	info   *relaycommon.RelayInfo
	plan   *Plan
	format string
	body   []byte
	status int
	header http.Header
	mu     sync.Mutex
}

func newSampleWriter(c *gin.Context, plan *Plan) *sampleWriter {
	return &sampleWriter{ResponseWriter: c.Writer, c: c, plan: plan}
}

func (w *sampleWriter) WriteHeader(code int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if code > 0 {
		w.status = code
	}
}

func (w *sampleWriter) WriteHeaderNow() {}

func (w *sampleWriter) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.status == 0 {
		w.status = http.StatusOK
	}
	w.body = append(w.body, data...)
	return len(data), nil
}

func (w *sampleWriter) WriteString(text string) (int, error) { return w.Write([]byte(text)) }

func (w *sampleWriter) Flush() {}

func (w *sampleWriter) Status() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.status != 0 {
		return w.status
	}
	return http.StatusOK
}

func (w *sampleWriter) Written() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.status != 0 || len(w.body) > 0
}

func (w *sampleWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// finish stores the buffered sample answer as a candidate and restores the
// client writer.
func (w *sampleWriter) finish() {
	w.mu.Lock()
	body, status := slices.Clone(w.body), w.status
	w.mu.Unlock()
	header := w.ResponseWriter.Header().Clone()
	if w.c.Writer == gin.ResponseWriter(w) {
		w.c.Writer = w.ResponseWriter
	}
	plan := w.plan
	if plan == nil || plan.ext == nil || plan.ext.sampling == nil {
		return
	}
	sampling := plan.ext.sampling
	text, finishReason, usage, ok := answerTextAndMeta(w.format, body)
	if status >= 200 && status < 300 && ok && text != "" {
		candidate := sampleCandidate{Index: len(sampling.Candidates), Body: body, Status: status, Header: header, Text: text, FinishReason: finishReason, Usage: usage}
		sampling.Candidates = append(sampling.Candidates, candidate)
	}
	if sampling.Remaining > 0 {
		sampling.Remaining--
	}
	plan.syncRuntime(w.info)
}

// answerTextAndMeta reads the assistant text, finish reason and usage of a
// whole answer in the client's format.
func answerTextAndMeta(format string, body []byte) (text, finishReason string, usage *jsplugin.TransformUsage, ok bool) {
	check := &replyCheck{outputs: map[int]*replyOutput{}, parts: map[[2]int]int{}}
	fields, readable := check.answerFields(types.RelayFormat(format), body)
	if !readable {
		return "", "", nil, false
	}
	var builder strings.Builder
	for _, field := range fields {
		builder.WriteString(field.text)
	}
	answer := gjson.ParseBytes(body)
	switch types.RelayFormat(format) {
	case types.RelayFormatOpenAI:
		finishReason = answer.Get("choices.0.finish_reason").Str
		usage = &jsplugin.TransformUsage{InputTokens: int(answer.Get("usage.prompt_tokens").Int()), OutputTokens: int(answer.Get("usage.completion_tokens").Int()), TotalTokens: int(answer.Get("usage.total_tokens").Int())}
	case types.RelayFormatOpenAIResponses:
		finishReason = answer.Get("status").Str
		usage = &jsplugin.TransformUsage{InputTokens: int(answer.Get("usage.input_tokens").Int()), OutputTokens: int(answer.Get("usage.output_tokens").Int()), TotalTokens: int(answer.Get("usage.total_tokens").Int())}
	case types.RelayFormatClaude:
		finishReason = answer.Get("stop_reason").Str
		usage = &jsplugin.TransformUsage{InputTokens: int(answer.Get("usage.input_tokens").Int()), OutputTokens: int(answer.Get("usage.output_tokens").Int()), TotalTokens: int(answer.Get("usage.input_tokens").Int() + answer.Get("usage.output_tokens").Int())}
	case types.RelayFormatGemini:
		finishReason = answer.Get("candidates.0.finishReason").Str
		usage = &jsplugin.TransformUsage{InputTokens: int(answer.Get("usageMetadata.promptTokenCount").Int()), OutputTokens: int(answer.Get("usageMetadata.candidatesTokenCount").Int()), TotalTokens: int(answer.Get("usageMetadata.totalTokenCount").Int())}
	}
	if usage != nil && usage.TotalTokens == 0 {
		usage.TotalTokens = usage.InputTokens + usage.OutputTokens
	}
	return builder.String(), finishReason, usage, true
}

// maskChooseText replaces the masked spans of one candidate text.
func maskChooseText(text string, masks []jsplugin.ReplyMask) string {
	slices.SortFunc(masks, func(a, b jsplugin.ReplyMask) int { return cmp.Compare(a.Start, b.Start) })
	var merged []jsplugin.ReplyMask
	for _, mask := range masks {
		if last := len(merged) - 1; last >= 0 && mask.Start < merged[last].End {
			merged[last].End = max(merged[last].End, mask.End)
			continue
		}
		merged = append(merged, mask)
	}
	var builder strings.Builder
	from := 0
	for _, mask := range merged {
		start, stop := utf16Byte(text, mask.Start, false), utf16Byte(text, mask.End, true)
		if start < from || stop > len(text) {
			continue
		}
		builder.WriteString(text[from:start])
		builder.WriteString(replyMask)
		from = stop
	}
	builder.WriteString(text[from:])
	return builder.String()
}

// applyChooseMasks applies the masks of the chosen candidate to its answer
// body, using the existing reply text fields of the format.
func applyChooseMasks(format string, body []byte, chosenIndex int, masks []jsplugin.ReplyMask) []byte {
	var own []jsplugin.ReplyMask
	for _, mask := range masks {
		if mask.Index == chosenIndex {
			own = append(own, mask)
		}
	}
	if len(own) == 0 || len(body) == 0 {
		return body
	}
	check := &replyCheck{outputs: map[int]*replyOutput{}, parts: map[[2]int]int{}}
	fields, readable := check.answerFields(types.RelayFormat(format), body)
	if !readable || len(fields) == 0 {
		return body
	}
	var original strings.Builder
	for _, field := range fields {
		original.WriteString(field.text)
	}
	next := maskChooseText(original.String(), own)
	if next == original.String() {
		return body
	}
	if updated, err := sjson.SetBytes(body, fields[0].path, next); err == nil {
		body = updated
	}
	for _, field := range fields[1:] {
		if updated, err := sjson.SetBytes(body, field.path, ""); err == nil {
			body = updated
		}
	}
	return body
}
