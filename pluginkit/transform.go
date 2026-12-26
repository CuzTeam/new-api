package pluginkit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/MoeForge/moego/regexp"
	"github.com/MoeForge/moejs"
	"github.com/QuantumNous/new-api/relaykit/match"
)

// TransformStages are the stage hooks of the request processing part, in the
// order a request meets them.
var TransformStages = []string{"ingress", "request", "outbound", "egress"}

// ReportHook is the export that receives a finished request, off the request
// path. It gives a plugin a request processing part, as a stage hook does,
// but it is not a stage: it runs once per request and has no effects.
const ReportHook = "report"

// ReplyHook is the export that reads the model's answer as it reaches the
// client and may stop it or mask parts of it, never write into it. It gives
// a plugin a request processing part, as a stage hook does.
const ReplyHook = "reply"

// ChooseHook is the export that picks one of the samples a reply hook asked
// for with action "resample". It belongs to the resample-choose@1 extension.
const ChooseHook = "choose"

// Limits of the request processing extensions, part of the published plugin
// contract (pluginkit/v1.md).
const (
	maxRetryPatchOps         = 512
	maxRetryModelRunes       = 128
	maxResampleSamples       = 4
	minResampleSamples       = 2
	maxRelayMessages         = 512
	maxRelayMessageRunes     = 1 << 20
	maxRelayMaxTokens        = 4096
	minRelayMaxTokens        = 1
	maxRelayTotalRunes       = 8 << 20
	maxRelayTimeoutMS        = 15000
	maxRelayModelRunes       = 128
	maxTransformRetryMessage = 256
)

var mediaPlaceholderPattern = regexp.MustCompile(`\[media:\d+\]`)

// ReasoningEfforts are the reasoning efforts a retry set override or a
// relay.complete request may name.
var reasoningEfforts = []string{"none", "minimal", "low", "medium", "high", "xhigh", "max"}

// TransformRetry is the read-only ctx.retry of a request-retry@1 plugin.
type TransformRetry struct {
	Index     int      `json:"index"`
	Remaining int      `json:"remaining"`
	ElapsedMs int64    `json:"elapsedMs"`
	Codes     []string `json:"codes"`
}

// TransformUsage is the token usage of an answer.
type TransformUsage struct {
	InputTokens  int `json:"inputTokens"`
	OutputTokens int `json:"outputTokens"`
	TotalTokens  int `json:"totalTokens"`
}

// RetryOverrides is the set member of a retry or resample result: request
// parameters for the next attempt.
type RetryOverrides struct {
	Temperature     *float64 `json:"temperature,omitempty"`
	TopP            *float64 `json:"top_p,omitempty"`
	MaxTokens       *int     `json:"max_tokens,omitempty"`
	ReasoningEffort string   `json:"reasoning_effort,omitempty"`
}

// ReplyRetry is the retry member of a reply or choose result, checked by
// CallReply or CallChoose.
type ReplyRetry struct {
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
	// Patch is the raw JSON array of JSON patch operations for the next
	// attempt's client body.
	Patch   json.RawMessage `json:"patch,omitempty"`
	Set     *RetryOverrides `json:"set,omitempty"`
	Model   string          `json:"model,omitempty"`
	Channel string          `json:"channel,omitempty"`
}

// ReplyResample is the resample action of a reply result, checked by
// CallReply.
type ReplyResample struct {
	Samples int             `json:"samples"`
	Set     *RetryOverrides `json:"set,omitempty"`
}

// ChooseCandidate is one buffered sample a choose hook picks from.
type ChooseCandidate struct {
	Index        int             `json:"index"`
	Text         string          `json:"text"`
	FinishReason string          `json:"finishReason,omitempty"`
	Usage        *TransformUsage `json:"usage,omitempty"`
}

// ChooseResult is a choose hook result whose shape CallChoose checked. Pick
// is meaningful when Retry is nil.
type ChooseResult struct {
	Pick     int
	Masks    []ReplyMask
	Findings []TransformFinding
	Notice   LocalizedText
	State    json.RawMessage
	Retry    *ReplyRetry
}

// Limits on a stage hook result, part of the published plugin contract
// (v1.md).
const (
	maxTransformFindings      = 64
	maxTransformTextRunes     = 256
	maxTransformNoticeRunes   = 200
	maxTransformNoticeLocales = 8
)

// Limits on a reply hook result, part of the published plugin contract.
const (
	maxReplyHold  = 8192
	maxReplyMasks = 1024
)

var transformCodePattern = regexp.MustCompile(`^[a-z0-9_.-]{1,64}$`)

// Limits on meta.scope, part of the published plugin contract.
const (
	maxScopeModels       = 100
	maxScopeModelRunes   = 128
	maxScopeChannelTypes = 64
)

// TransformScope is the range of requests a request processing plugin is
// made for. Models are exact names or re: expressions. At least one of the
// model rules and channel type lists must be non-empty.
type TransformScope struct {
	Models       []string `json:"models,omitempty"`
	ChannelTypes []int    `json:"channelTypes,omitempty"`
}

func decodeTransformScope(value any) (*TransformScope, error) {
	object, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("plugin meta scope must be an object")
	}
	for field := range object {
		if field != "models" && field != "channelTypes" {
			return nil, fmt.Errorf("plugin meta scope has unknown field %q", field)
		}
	}
	models, err := strictStringSlice(object, "models")
	if err != nil {
		return nil, fmt.Errorf("plugin meta scope.models must be an array of strings")
	}
	channelTypes, err := integerSliceMetaField(object, "channelTypes")
	if err != nil {
		return nil, fmt.Errorf("plugin meta scope.channelTypes must be an array of integers")
	}
	if len(models) > maxScopeModels || len(channelTypes) > maxScopeChannelTypes {
		return nil, fmt.Errorf("plugin meta scope lists at most %d models and %d channel types", maxScopeModels, maxScopeChannelTypes)
	}
	scope := &TransformScope{}
	for _, model := range models {
		if model == "" || strings.TrimSpace(model) != model || utf8.RuneCountInString(model) > maxScopeModelRunes {
			return nil, fmt.Errorf("plugin meta scope.models must hold names of 1 to %d characters without surrounding spaces", maxScopeModelRunes)
		}
		if slices.Contains(scope.Models, model) {
			return nil, fmt.Errorf("plugin meta scope.models lists %q twice", model)
		}
		if err := match.ValidateModelRule(model); err != nil {
			return nil, fmt.Errorf("plugin meta scope.models has an invalid model regex %q: %w", model, err)
		}
		scope.Models = append(scope.Models, model)
	}
	for _, channelType := range channelTypes {
		if channelType <= 0 {
			return nil, fmt.Errorf("plugin meta scope.channelTypes must hold positive channel types")
		}
		if slices.Contains(scope.ChannelTypes, channelType) {
			return nil, fmt.Errorf("plugin meta scope.channelTypes lists %d twice", channelType)
		}
		scope.ChannelTypes = append(scope.ChannelTypes, channelType)
	}
	if len(scope.Models) == 0 && len(scope.ChannelTypes) == 0 {
		return nil, fmt.Errorf("plugin meta scope must list at least one model or channel type; leave it out for a plugin an administrator places")
	}
	return scope, nil
}

// HasTransformPart reports whether the plugin exports a stage hook.
func (m Meta) HasTransformPart() bool {
	return len(m.transformHooks) > 0
}

// TransformHooks returns the stage hooks the plugin exports, in
// TransformStages order, then ReplyHook and ReportHook when it exports them;
// nil when it has no request processing part.
func (m Meta) TransformHooks() []string {
	return slices.Clone(m.transformHooks)
}

// TransformHooks returns the stage hooks the plugin exports, in
// TransformStages order, then ReplyHook and ReportHook when it exports them;
// nil when it has no request processing part.
func (p *LoadedPlugin) TransformHooks() []string {
	return p.Meta.TransformHooks()
}

type TransformChannel struct {
	ID   int `json:"id"`
	Type int `json:"type"`
}

type TransformInstance struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// TransformUser is the user a request comes from.
type TransformUser struct {
	ID       int    `json:"id"`
	Username string `json:"username"`
}

// TransformSession is the client session a request belongs to, on a host
// that recognizes sessions.
type TransformSession struct {
	ID   string `json:"id"`
	Turn int    `json:"turn"`
}

// TransformToken is the API token a request comes with.
type TransformToken struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// TransformContext is the ctx a stage hook receives. Config is the instance
// config with the schema defaults applied (ValidateConfig).
type TransformContext struct {
	Stage         string `json:"stage"`
	Format        string `json:"format"`
	Path          string `json:"path"`
	Model         string `json:"model"`
	UpstreamModel string `json:"upstreamModel,omitempty"`
	// Group and User are left zero by a host without user groups or users,
	// and hooks then receive no ctx.group or ctx.user.
	Group   string            `json:"group,omitempty"`
	Channel *TransformChannel `json:"channel,omitempty"`
	Attempt int               `json:"attempt"`
	User    TransformUser     `json:"user,omitzero"`
	// Token is nil when the request has none.
	Token *TransformToken `json:"token,omitempty"`
	// Client and Session are host-specific: the client the host recognized
	// (empty, or "unknown", when none) and the client session (nil when
	// none). new-api leaves them unset.
	Client   string            `json:"client,omitempty"`
	Session  *TransformSession `json:"session,omitempty"`
	Instance TransformInstance `json:"instance"`
	Config   json.RawMessage   `json:"config"`
	// Media gives the hook's utils the request's attachments; nil when the
	// stage offers none.
	Media MediaSource `json:"-"`
	// MediaReadHash is the source digest the administrator approved for
	// this instance. Leave empty to deny utils.mediaRead.
	MediaReadHash string `json:"-"`
	// State is the request-local state of this instance under
	// request-state@1; nil when it has none.
	State json.RawMessage `json:"-"`
	// Retry is the retry context of this request under request-retry@1.
	Retry *TransformRetry `json:"-"`
	// ReplyFinishReason and ReplyUsage are the answer metadata a reply hook
	// reads under reply-usage@1, when the answer is final and carries them.
	ReplyFinishReason string          `json:"-"`
	ReplyUsage        *TransformUsage `json:"-"`
	// keywordFields are the plugin's keywords format properties.
	keywordFields []string
	// capabilities are the capabilities the plugin declared for this call.
	capabilities []string
}

// HasCapability reports whether the plugin declared the capability token.
func (m Meta) HasCapability(name string) bool {
	return slices.Contains(m.RequiredCapabilities, name)
}

func (c *TransformContext) hasCapability(name string) bool {
	return c != nil && slices.Contains(c.capabilities, name)
}

type TransformMedia struct {
	Index    int    `json:"index"`
	Path     string `json:"path"`
	MimeType string `json:"mimeType"`
	Bytes    int    `json:"bytes"`
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
}

type TransformSummary struct {
	MessageCount       int    `json:"messageCount"`
	ToolCount          int    `json:"toolCount"`
	LastUserTextLength int    `json:"lastUserTextLength"`
	TotalTextLength    int    `json:"totalTextLength"`
	HasImages          bool   `json:"hasImages"`
	ReasoningEffort    string `json:"reasoningEffort"`
}

// TransformRequest is the req a stage hook receives.
type TransformRequest struct {
	Body    json.RawMessage   `json:"body"`
	Headers map[string]string `json:"headers,omitempty"`
	Media   []TransformMedia  `json:"media,omitempty"`
	Summary *TransformSummary `json:"summary,omitempty"`
	// Form marks a Body that holds the text fields of a multipart form body.
	Form bool `json:"form,omitempty"`
}

type TransformFinding struct {
	Rule     string `json:"rule"`
	Category string `json:"category,omitempty"`
	Path     string `json:"path,omitempty"`
	Count    int    `json:"count"`
}

// TransformResult is a stage hook result whose shape CallTransform checked.
type TransformResult struct {
	Action   string          // "continue" or "reject"
	Effects  json.RawMessage // raw JSON array, nil when absent; the caller decodes per stage
	Findings []TransformFinding
	Code     string
	Message  string
	RuleID   string
	// Notice is the plugin's plain explanation of what it did, which the host
	// shows users in the log; nil when absent.
	Notice LocalizedText
	// State is the request-local state to replace this instance's state with
	// under request-state@1; nil when the result omitted it.
	State json.RawMessage
}

// Classes of a TransformError.
const (
	TransformErrorThrow    = "throw"
	TransformErrorTimeout  = "timeout"
	TransformErrorMemory   = "memory"
	TransformErrorCanceled = "canceled"
	TransformErrorResult   = "invalid_result"
	TransformErrorFailed   = "error"
)

// TransformError is a failed CallTransform. Its text names the plugin, the
// hook, the class and, for an invalid result, the member at fault, never a
// value: stage hooks read request bodies, and errors reach logs.
type TransformError struct {
	Plugin string
	Hook   string
	Class  string
	// Thrown is the message a throwing hook threw. It may quote the request,
	// so it is not part of Error; only an administrator's dry run shows it.
	Thrown string
	reason string
	cause  error
}

func (e *TransformError) Error() string {
	switch e.Class {
	case TransformErrorThrow:
		return fmt.Sprintf("plugin %s hook %s threw an error", e.Plugin, e.Hook)
	case TransformErrorTimeout:
		return fmt.Sprintf("plugin %s hook %s timed out", e.Plugin, e.Hook)
	case TransformErrorMemory:
		return fmt.Sprintf("plugin %s hook %s ran past its memory limit", e.Plugin, e.Hook)
	case TransformErrorCanceled:
		return fmt.Sprintf("plugin %s hook %s was canceled", e.Plugin, e.Hook)
	case TransformErrorResult:
		return fmt.Sprintf("plugin %s hook %s returned an invalid result: %s", e.Plugin, e.Hook, e.reason)
	}
	if e.reason != "" {
		return fmt.Sprintf("plugin %s hook %s failed: %s", e.Plugin, e.Hook, e.reason)
	}
	return fmt.Sprintf("plugin %s hook %s failed", e.Plugin, e.Hook)
}

func (e *TransformError) Unwrap() error {
	return e.cause
}

type transformContextKey struct{}

// CallTransform runs one stage hook, tctx.Stage, and validates the result
// shape. tctx.Config, req.Body and req.Headers are passed to JavaScript
// without copies, so the caller must not change them afterwards. Every error
// is a *TransformError. utils.fetch uses the Fetcher of ctx in ingress and
// egress; request and outbound have no network.
func (p *LoadedPlugin) CallTransform(ctx context.Context, tctx TransformContext, req TransformRequest) (TransformResult, error) {
	failure := &TransformError{Plugin: p.Meta.Key, Hook: tctx.Stage, Class: TransformErrorFailed}
	if !slices.Contains(TransformStages, tctx.Stage) || !slices.Contains(p.Meta.transformHooks, tctx.Stage) {
		failure.reason = "the plugin does not export it"
		return TransformResult{}, failure
	}
	request := map[string]any{"body": RawJSON(req.Body)}
	if req.Headers != nil {
		request["headers"] = req.Headers
	}
	if req.Form {
		request["form"] = true
	}
	if len(req.Media) > 0 {
		media := make([]any, 0, len(req.Media))
		for _, item := range req.Media {
			entry := map[string]any{"index": item.Index, "path": item.Path, "mimeType": item.MimeType, "bytes": item.Bytes}
			if item.Width > 0 {
				entry["width"] = item.Width
			}
			if item.Height > 0 {
				entry["height"] = item.Height
			}
			media = append(media, entry)
		}
		request["media"] = media
	}
	if summary := req.Summary; summary != nil {
		request["summary"] = map[string]any{
			"messageCount":       summary.MessageCount,
			"toolCount":          summary.ToolCount,
			"lastUserTextLength": summary.LastUserTextLength,
			"totalTextLength":    summary.TotalTextLength,
			"hasImages":          summary.HasImages,
			"reasoningEffort":    summary.ReasoningEffort,
		}
	}
	if tctx.Stage != "ingress" && tctx.Stage != "egress" {
		ctx = WithFetcher(ctx, nil)
	}
	// utils.paramOverride reads the stage from tctx.
	tctx.keywordFields = p.Meta.ConfigSchema.KeywordFields()
	tctx.capabilities = p.Meta.RequiredCapabilities
	callCtx := context.WithValue(ctx, transformContextKey{}, &tctx)
	result, effects, err := p.Engine.CallPathWithMemberJSON(callCtx, 0, "effects", tctx.Stage, nil, p.transformHookContext(&tctx), request)
	if err != nil {
		failure.classify(err)
		return TransformResult{}, failure
	}
	decoded, reason := decodeTransformResult(result, effects, p.Meta)
	if reason != "" {
		failure.Class, failure.reason = TransformErrorResult, reason
		return TransformResult{}, failure
	}
	return decoded, nil
}

// CallReport runs the report hook with tctx.Stage "report" on record, the JSON
// of a finished request. The return value is ignored. utils.fetch uses the
// Fetcher of ctx. Every error is a *TransformError.
func (p *LoadedPlugin) CallReport(ctx context.Context, tctx TransformContext, record json.RawMessage) error {
	failure := &TransformError{Plugin: p.Meta.Key, Hook: ReportHook, Class: TransformErrorFailed}
	if !slices.Contains(p.Meta.transformHooks, ReportHook) {
		failure.reason = "the plugin does not export it"
		return failure
	}
	tctx.Stage = ReportHook
	tctx.keywordFields = p.Meta.ConfigSchema.KeywordFields()
	tctx.capabilities = p.Meta.RequiredCapabilities
	callCtx := context.WithValue(ctx, transformContextKey{}, &tctx)
	if _, _, err := p.Engine.call(callCtx, callOptions{discardResult: true}, ReportHook, nil, p.transformHookContext(&tctx), RawJSON(record)); err != nil {
		failure.classify(err)
		return failure
	}
	return nil
}

// transformHookContext is the ctx argument of a stage, reply or report hook.
func (p *LoadedPlugin) transformHookContext(tctx *TransformContext) map[string]any {
	config := p.hookConfig(tctx)
	if len(config) == 0 {
		config = json.RawMessage("{}")
	}
	hookCtx := map[string]any{
		"stage":    tctx.Stage,
		"format":   tctx.Format,
		"path":     tctx.Path,
		"model":    tctx.Model,
		"attempt":  tctx.Attempt,
		"instance": map[string]any{"id": tctx.Instance.ID, "name": tctx.Instance.Name},
		"config":   RawJSON(config),
	}
	if tctx.Group != "" {
		hookCtx["group"] = tctx.Group
	}
	if tctx.User != (TransformUser{}) {
		hookCtx["user"] = map[string]any{"id": tctx.User.ID, "username": tctx.User.Username}
	}
	if tctx.Client != "" && tctx.Client != "unknown" {
		hookCtx["client"] = tctx.Client
	}
	if tctx.Session != nil && tctx.Session.ID != "" {
		hookCtx["session"] = map[string]any{"id": tctx.Session.ID, "turn": tctx.Session.Turn}
	}
	if tctx.Token != nil {
		hookCtx["token"] = map[string]any{"id": tctx.Token.ID, "name": tctx.Token.Name}
	}
	if tctx.UpstreamModel != "" {
		hookCtx["upstreamModel"] = tctx.UpstreamModel
	}
	if tctx.Channel != nil {
		hookCtx["channel"] = map[string]any{"id": tctx.Channel.ID, "type": tctx.Channel.Type}
	}
	if tctx.hasCapability(CapabilityRequestState) {
		if len(tctx.State) > 0 && string(tctx.State) != "null" {
			hookCtx["state"] = RawJSON(tctx.State)
		} else {
			hookCtx["state"] = map[string]any{}
		}
	}
	if tctx.hasCapability(CapabilityRequestRetry) {
		retry := tctx.Retry
		if retry == nil {
			retry = &TransformRetry{Codes: []string{}}
		}
		codes := retry.Codes
		if codes == nil {
			codes = []string{}
		}
		hookCtx["retry"] = map[string]any{
			"index":     retry.Index,
			"remaining": retry.Remaining,
			"elapsedMs": retry.ElapsedMs,
			"codes":     codes,
		}
	}
	return hookCtx
}

// classify sets the class of a failed hook call from its error.
func (e *TransformError) classify(err error) {
	e.cause = err
	var hookErr *HookError
	switch {
	case errors.As(err, &hookErr):
		e.Class, e.Thrown = TransformErrorThrow, hookErr.Message
	case errors.Is(err, moejs.ErrMemoryLimit):
		e.Class = TransformErrorMemory
	case errors.Is(err, ErrCallTimeout), errors.Is(err, ErrCallAdmissionTimeout), errors.Is(err, context.DeadlineExceeded):
		e.Class = TransformErrorTimeout
	case errors.Is(err, context.Canceled):
		e.Class = TransformErrorCanceled
	}
}

// decodeTransformResult checks a stage hook result: {action: "continue",
// effects?, findings?} or {action: "reject", code, message?, ruleId?,
// findings?}, plus state under request-state@1. The reason it returns names
// the member at fault, never its value.
func decodeTransformResult(result any, effects json.RawMessage, meta Meta) (TransformResult, string) {
	object, ok := result.(map[string]any)
	if !ok {
		return TransformResult{}, "the result must be an object"
	}
	action, _ := object["action"].(string)
	decoded := TransformResult{Action: action}
	var reason string
	if decoded.Notice, decoded.Findings, reason = decodeNoticeAndFindings(object); reason != "" {
		return TransformResult{}, reason
	}
	withState := meta.HasCapability(CapabilityRequestState)
	base := []string{"action", "findings", "notice"}
	if withState {
		base = append(base, "state")
	}
	switch action {
	case "continue":
		if err := allowMembers(object, "", append(base, "effects")...); err != nil {
			return TransformResult{}, err.Error()
		}
		if object["effects"] != nil {
			if _, isArray := object["effects"].([]any); !isArray {
				return TransformResult{}, "effects must be an array"
			}
			decoded.Effects = effects
		}
	case "reject":
		if err := allowMembers(object, "", append(base, "code", "message", "ruleId")...); err != nil {
			return TransformResult{}, err.Error()
		}
		code, err := optionalString(object, "code", "")
		if err != nil || !transformCodePattern.MatchString(code) {
			return TransformResult{}, "code must match " + transformCodePattern.String()
		}
		decoded.Code = code
		for _, member := range []struct {
			name   string
			target *string
		}{{"message", &decoded.Message}, {"ruleId", &decoded.RuleID}} {
			text, err := optionalString(object, member.name, "")
			if err != nil || utf8.RuneCountInString(text) > maxTransformTextRunes {
				return TransformResult{}, fmt.Sprintf("%s must be a string of at most %d characters", member.name, maxTransformTextRunes)
			}
			*member.target = text
		}
	default:
		return TransformResult{}, `action must be "continue" or "reject"`
	}
	if withState {
		state, present, reason := decodeResultState(object)
		if reason != "" {
			return TransformResult{}, reason
		}
		if present {
			decoded.State = state
		}
	}
	return decoded, ""
}

// decodeResultState reads the state member of a result under
// request-state@1: nil clears the instance state. present is false when the
// result omitted the member.
func decodeResultState(object map[string]any) (state json.RawMessage, present bool, reason string) {
	value, exists := object["state"]
	if !exists {
		return nil, false, ""
	}
	if value == nil {
		return json.RawMessage("null"), true, ""
	}
	validated, err := validateTransformState(value)
	if err != nil {
		return nil, true, "state " + err.Error()
	}
	return validated, true, ""
}

// validateTransformState checks a state value and returns its JSON text. It
// follows json.clone's normalization and limits, with the 16 KiB size bound
// of request state.
func validateTransformState(value any) (json.RawMessage, error) {
	budget := &jsonStateBudget{ctx: context.Background(), bytes: 4 * maxTransformStateBytes, nodes: maxJSONToolNodes}
	if _, err := newJSONStateNode(value, 0, budget); err != nil {
		return nil, err
	}
	encoded, err := marshalJSON(value)
	if err != nil {
		return nil, err
	}
	if len(encoded) > maxTransformStateBytes {
		return nil, fmt.Errorf("exceeds %d bytes", maxTransformStateBytes)
	}
	return encoded, nil
}

// decodeNoticeAndFindings reads the notice and findings members a stage or
// reply hook result shares.
func decodeNoticeAndFindings(object map[string]any) (LocalizedText, []TransformFinding, string) {
	var notice LocalizedText
	var findings []TransformFinding
	if object["notice"] != nil {
		var err error
		notice, err = decodeLocalizedText(object["notice"], "notice", maxTransformNoticeRunes)
		if err != nil || len(notice) > maxTransformNoticeLocales {
			return nil, nil, fmt.Sprintf(`notice must be a string or a locale object with "en", at most %d locales of at most %d characters`, maxTransformNoticeLocales, maxTransformNoticeRunes)
		}
	}
	if object["findings"] == nil {
		return notice, nil, ""
	}
	items, isArray := object["findings"].([]any)
	if !isArray {
		return nil, nil, "findings must be an array"
	}
	if len(items) > maxTransformFindings {
		return nil, nil, fmt.Sprintf("findings must not exceed %d entries", maxTransformFindings)
	}
	for index, item := range items {
		subject := fmt.Sprintf("findings[%d]", index)
		finding, isObject := item.(map[string]any)
		if !isObject {
			return nil, nil, subject + " must be an object"
		}
		if err := allowMembers(finding, subject, "rule", "category", "path", "count"); err != nil {
			return nil, nil, err.Error()
		}
		var entry TransformFinding
		for _, member := range []struct {
			name     string
			target   *string
			required bool
		}{{"rule", &entry.Rule, true}, {"category", &entry.Category, false}, {"path", &entry.Path, false}} {
			text, err := optionalString(finding, member.name, subject)
			if err != nil || (member.required && text == "") || utf8.RuneCountInString(text) > maxTransformTextRunes {
				return nil, nil, fmt.Sprintf("%s.%s must be a string of at most %d characters", subject, member.name, maxTransformTextRunes)
			}
			*member.target = text
		}
		count, isInteger := integerValue(finding["count"])
		if !isInteger || count < 0 {
			return nil, nil, subject + ".count must be a non-negative integer"
		}
		entry.Count = int(count)
		findings = append(findings, entry)
	}
	return notice, findings, ""
}

// ReplyOutput is one answer a reply hook reads: Text is what this instance
// has not passed on yet, Offset the UTF-16 code units of the answer it
// passed on before Text, and Final that no more text follows.
type ReplyOutput struct {
	Index  int
	Text   string
	Offset int
	Final  bool
}

// ReplyMask is a span of one output's Text to replace, in UTF-16 code units.
type ReplyMask struct {
	Index    int
	Start    int
	End      int
	Category string
}

// ReplyResult is a reply hook result whose shape CallReply checked.
type ReplyResult struct {
	Action   string // "continue", "pass", "stop", "retry" or "resample"
	Masks    []ReplyMask
	Hold     int
	Findings []TransformFinding
	Notice   LocalizedText
	Code     string
	Message  string
	State    json.RawMessage
	Retry    *ReplyRetry
	Resample *ReplyResample
}

// CallReply runs the reply hook with tctx.Stage "reply" on outputs and checks
// the result: each mask names an output of the call and lies within its
// text. utils.fetch uses the Fetcher of ctx. Every error is a
// *TransformError.
func (p *LoadedPlugin) CallReply(ctx context.Context, tctx TransformContext, stream bool, outputs []ReplyOutput) (ReplyResult, error) {
	failure := &TransformError{Plugin: p.Meta.Key, Hook: ReplyHook, Class: TransformErrorFailed}
	if !slices.Contains(p.Meta.transformHooks, ReplyHook) {
		failure.reason = "the plugin does not export it"
		return ReplyResult{}, failure
	}
	tctx.Stage = ReplyHook
	items := make([]any, 0, len(outputs))
	lengths := make(map[int]int, len(outputs))
	for _, output := range outputs {
		items = append(items, map[string]any{"index": output.Index, "text": output.Text, "offset": output.Offset, "final": output.Final})
		lengths[output.Index] = UTF16Len(output.Text)
	}
	tctx.keywordFields = p.Meta.ConfigSchema.KeywordFields()
	tctx.capabilities = p.Meta.RequiredCapabilities
	callCtx := context.WithValue(ctx, transformContextKey{}, &tctx)
	res := map[string]any{"stream": stream, "outputs": items}
	if p.Meta.HasCapability(CapabilityReplyUsage) {
		if tctx.ReplyFinishReason != "" {
			res["finishReason"] = tctx.ReplyFinishReason
		}
		if tctx.ReplyUsage != nil {
			res["usage"] = map[string]any{
				"inputTokens":  tctx.ReplyUsage.InputTokens,
				"outputTokens": tctx.ReplyUsage.OutputTokens,
				"totalTokens":  tctx.ReplyUsage.TotalTokens,
			}
		}
	}
	result, _, err := p.Engine.call(callCtx, callOptions{}, ReplyHook, nil, p.transformHookContext(&tctx), res)
	if err != nil {
		failure.classify(err)
		return ReplyResult{}, failure
	}
	decoded, reason := decodeReplyResult(result, lengths, stream, p.Meta)
	if reason != "" {
		failure.Class, failure.reason = TransformErrorResult, reason
		return ReplyResult{}, failure
	}
	return decoded, nil
}

// decodeReplyResult checks a reply hook result: {action: "continue", mask?,
// hold?, findings?, notice?}, {action: "stop", code, message?, findings?,
// notice?}, and under the extensions retry and resample. lengths are the
// UTF-16 lengths of the texts by output index. The reason it returns names
// the member at fault, never its value.
func decodeReplyResult(result any, lengths map[int]int, stream bool, meta Meta) (ReplyResult, string) {
	object, ok := result.(map[string]any)
	if !ok {
		return ReplyResult{}, "the result must be an object"
	}
	action, _ := object["action"].(string)
	decoded := ReplyResult{Action: action}
	var reason string
	if decoded.Notice, decoded.Findings, reason = decodeNoticeAndFindings(object); reason != "" {
		return ReplyResult{}, reason
	}
	base := []string{"action", "findings", "notice"}
	if meta.HasCapability(CapabilityRequestState) {
		base = append(base, "state")
	}
	switch action {
	case "continue":
		if err := allowMembers(object, "", append(base, "mask", "hold")...); err != nil {
			return ReplyResult{}, err.Error()
		}
		if object["hold"] != nil {
			hold, isInteger := integerValue(object["hold"])
			if !isInteger || hold < 0 || hold > maxReplyHold {
				return ReplyResult{}, fmt.Sprintf("hold must be an integer from 0 to %d", maxReplyHold)
			}
			decoded.Hold = int(hold)
		}
		if object["mask"] != nil {
			masks, reason := decodeReplyMasks(object["mask"], lengths)
			if reason != "" {
				return ReplyResult{}, reason
			}
			decoded.Masks = masks
		}
	case "pass":
		allowed := []string{"action"}
		if meta.HasCapability(CapabilityRequestState) {
			allowed = append(allowed, "state")
		}
		if err := allowMembers(object, "", allowed...); err != nil {
			return ReplyResult{}, err.Error()
		}
	case "stop":
		if err := allowMembers(object, "", append(base, "code", "message")...); err != nil {
			return ReplyResult{}, err.Error()
		}
		code, err := optionalString(object, "code", "")
		if err != nil || !transformCodePattern.MatchString(code) {
			return ReplyResult{}, "code must match " + transformCodePattern.String()
		}
		decoded.Code = code
		message, err := optionalString(object, "message", "")
		if err != nil || utf8.RuneCountInString(message) > maxTransformTextRunes {
			return ReplyResult{}, fmt.Sprintf("message must be a string of at most %d characters", maxTransformTextRunes)
		}
		decoded.Message = message
	case "retry":
		if !meta.HasCapability(CapabilityRequestRetry) {
			return ReplyResult{}, replyActionError(meta)
		}
		if err := allowMembers(object, "", append(base, "code", "message", "patch", "set", "model", "channel")...); err != nil {
			return ReplyResult{}, err.Error()
		}
		retry, reason := decodeReplyRetry(object)
		if reason != "" {
			return ReplyResult{}, reason
		}
		decoded.Retry = retry
	case "resample":
		if !meta.HasCapability(CapabilityResampleChoose) {
			return ReplyResult{}, replyActionError(meta)
		}
		if stream {
			return ReplyResult{}, "resample is available only for a non-stream answer"
		}
		if err := allowMembers(object, "", append(base, "samples", "set")...); err != nil {
			return ReplyResult{}, err.Error()
		}
		resample, reason := decodeReplyResample(object)
		if reason != "" {
			return ReplyResult{}, reason
		}
		decoded.Resample = resample
	default:
		return ReplyResult{}, replyActionError(meta)
	}
	if meta.HasCapability(CapabilityRequestState) {
		state, present, reason := decodeResultState(object)
		if reason != "" {
			return ReplyResult{}, reason
		}
		if present {
			decoded.State = state
		}
	}
	return decoded, ""
}

// replyActionError is the invalid action message for the capabilities the
// plugin declared. A plugin without extensions keeps the original message.
func replyActionError(meta Meta) string {
	actions := `"continue", "pass" or "stop"`
	if meta.HasCapability(CapabilityRequestRetry) && meta.HasCapability(CapabilityResampleChoose) {
		return `action must be "continue", "pass", "stop", "retry" or "resample"`
	}
	if meta.HasCapability(CapabilityRequestRetry) {
		return `action must be "continue", "pass", "stop" or "retry"`
	}
	if meta.HasCapability(CapabilityResampleChoose) {
		return `action must be "continue", "pass", "stop" or "resample"`
	}
	return "action must be " + actions
}

// decodeReplyMasks checks a mask array against the text lengths of a call.
func decodeReplyMasks(value any, lengths map[int]int) ([]ReplyMask, string) {
	items, isArray := value.([]any)
	if !isArray || len(items) > maxReplyMasks {
		return nil, fmt.Sprintf("mask must be an array of at most %d entries", maxReplyMasks)
	}
	var masks []ReplyMask
	for index, item := range items {
		subject := fmt.Sprintf("mask[%d]", index)
		mask, isObject := item.(map[string]any)
		if !isObject {
			return nil, subject + " must be an object"
		}
		if err := allowMembers(mask, subject, "index", "start", "end", "category"); err != nil {
			return nil, err.Error()
		}
		output, isInteger := integerValue(mask["index"])
		length, known := lengths[int(output)]
		if !isInteger || !known {
			return nil, subject + ".index must be the index of an output of the call"
		}
		start, startInteger := integerValue(mask["start"])
		end, endInteger := integerValue(mask["end"])
		if !startInteger || !endInteger || start < 0 || start >= end || end > int64(length) {
			return nil, subject + " must satisfy 0 <= start < end <= text.length"
		}
		category, err := optionalString(mask, "category", subject)
		if err != nil || utf8.RuneCountInString(category) > maxTransformTextRunes {
			return nil, fmt.Sprintf("%s.category must be a string of at most %d characters", subject, maxTransformTextRunes)
		}
		masks = append(masks, ReplyMask{Index: int(output), Start: int(start), End: int(end), Category: category})
	}
	return masks, ""
}

// decodeReplyRetry checks the retry members of a reply or choose result.
func decodeReplyRetry(object map[string]any) (*ReplyRetry, string) {
	code, err := optionalString(object, "code", "")
	if err != nil || !transformCodePattern.MatchString(code) {
		return nil, "code must match " + transformCodePattern.String()
	}
	message, err := optionalString(object, "message", "")
	if err != nil || utf8.RuneCountInString(message) > maxTransformRetryMessage {
		return nil, fmt.Sprintf("message must be a string of at most %d characters", maxTransformRetryMessage)
	}
	retry := &ReplyRetry{Code: code, Message: message, Channel: "same"}
	if object["patch"] != nil {
		patch, reason := decodeReplyPatch(object["patch"])
		if reason != "" {
			return nil, reason
		}
		retry.Patch = patch
	}
	if object["set"] != nil {
		set, reason := decodeRetryOverrides(object["set"])
		if reason != "" {
			return nil, reason
		}
		retry.Set = set
	}
	if object["model"] != nil {
		model, err := optionalString(object, "model", "")
		if err != nil || strings.TrimSpace(model) == "" || utf8.RuneCountInString(model) > maxRetryModelRunes {
			return nil, fmt.Sprintf("model must be a non-empty string of at most %d characters", maxRetryModelRunes)
		}
		retry.Model = model
	}
	if object["channel"] != nil {
		channel, err := optionalString(object, "channel", "")
		if err != nil || (channel != "same" && channel != "next") {
			return nil, `channel must be "same" or "next"`
		}
		retry.Channel = channel
	}
	return retry, ""
}

// decodeReplyPatch checks the patch member of a retry result: a JSON patch
// array of at most 512 operations, same shape as a json.patch effect. The
// host applies and guards it against the client body.
func decodeReplyPatch(value any) (json.RawMessage, string) {
	items, isArray := value.([]any)
	if !isArray || len(items) > maxRetryPatchOps {
		return nil, fmt.Sprintf("patch must be an array of at most %d JSON patch operations", maxRetryPatchOps)
	}
	for index, item := range items {
		subject := fmt.Sprintf("patch[%d]", index)
		op, isObject := item.(map[string]any)
		if !isObject {
			return nil, subject + " must be an object"
		}
		name, _ := op["op"].(string)
		var allowed []string
		switch name {
		case "add", "replace", "test":
			allowed = []string{"op", "path", "value"}
		case "remove":
			allowed = []string{"op", "path"}
		case "move", "copy":
			allowed = []string{"op", "path", "from"}
		default:
			return nil, subject + ".op must be add, remove, replace, move, copy or test"
		}
		if err := allowMembers(op, subject, allowed...); err != nil {
			return nil, err.Error()
		}
		path, _ := op["path"].(string)
		if _, isString := op["path"].(string); !isString || path == "" || !strings.HasPrefix(path, "/") {
			return nil, subject + ".path must be a JSON Pointer"
		}
		if name == "move" || name == "copy" {
			from, isString := op["from"].(string)
			if !isString || from == "" || !strings.HasPrefix(from, "/") {
				return nil, subject + ".from must be a JSON Pointer"
			}
		}
		if name == "add" || name == "replace" || name == "test" {
			if _, present := op["value"]; !present {
				return nil, subject + " requires a value"
			}
			if containsMediaPlaceholder(op["value"]) {
				return nil, subject + ": a patch value must not contain a media placeholder"
			}
		}
	}
	encoded, err := marshalJSON(items)
	if err != nil {
		return nil, "patch must be a JSON value"
	}
	return encoded, ""
}

func containsMediaPlaceholder(value any) bool {
	switch typed := value.(type) {
	case string:
		return mediaPlaceholderPattern.MatchString(typed)
	case []any:
		return slices.ContainsFunc(typed, containsMediaPlaceholder)
	case map[string]any:
		for _, item := range typed {
			if containsMediaPlaceholder(item) {
				return true
			}
		}
	}
	return false
}

// decodeReplyResample checks the resample members of a reply result.
func decodeReplyResample(object map[string]any) (*ReplyResample, string) {
	samples, ok := integerValue(object["samples"])
	if !ok || samples < minResampleSamples || samples > maxResampleSamples {
		return nil, fmt.Sprintf("samples must be an integer from %d to %d", minResampleSamples, maxResampleSamples)
	}
	resample := &ReplyResample{Samples: int(samples)}
	if object["set"] != nil {
		set, reason := decodeRetryOverrides(object["set"])
		if reason != "" {
			return nil, reason
		}
		resample.Set = set
	}
	return resample, ""
}

// decodeRetryOverrides checks a retry set member.
func decodeRetryOverrides(value any) (*RetryOverrides, string) {
	object, ok := value.(map[string]any)
	if !ok {
		return nil, "set must be an object"
	}
	if err := allowMembers(object, "set", "temperature", "top_p", "max_tokens", "reasoning_effort"); err != nil {
		return nil, err.Error()
	}
	set := &RetryOverrides{}
	if object["temperature"] != nil {
		number, ok := numberValue(object["temperature"])
		if !ok || number < 0 || number > 2 {
			return nil, "set.temperature must be a number from 0 to 2"
		}
		set.Temperature = &number
	}
	if object["top_p"] != nil {
		number, ok := numberValue(object["top_p"])
		if !ok || number < 0 || number > 1 {
			return nil, "set.top_p must be a number from 0 to 1"
		}
		set.TopP = &number
	}
	if object["max_tokens"] != nil {
		number, ok := integerValue(object["max_tokens"])
		if !ok || number < 1 || number > 1_000_000 {
			return nil, "set.max_tokens must be an integer from 1 to 1000000"
		}
		value := int(number)
		set.MaxTokens = &value
	}
	if object["reasoning_effort"] != nil {
		effort, err := optionalString(object, "reasoning_effort", "set")
		if err != nil || !slices.Contains(reasoningEfforts, effort) {
			return nil, "set.reasoning_effort must be one of " + strings.Join(reasoningEfforts, ", ")
		}
		set.ReasoningEffort = effort
	}
	return set, ""
}

func numberValue(value any) (float64, bool) {
	switch number := value.(type) {
	case float64:
		return number, true
	case int:
		return float64(number), true
	case int64:
		return float64(number), true
	}
	return 0, false
}

// CallChoose runs the choose hook with the buffered samples and checks its
// result: {pick, mask?, findings?, notice?, state?} or a retry result. It is
// available to a plugin declaring resample-choose@1. Every error is a
// *TransformError.
func (p *LoadedPlugin) CallChoose(ctx context.Context, tctx TransformContext, candidates []ChooseCandidate) (ChooseResult, error) {
	failure := &TransformError{Plugin: p.Meta.Key, Hook: ChooseHook, Class: TransformErrorFailed}
	if !p.Meta.HasCapability(CapabilityResampleChoose) {
		failure.Class, failure.reason = TransformErrorResult, "choose requires resample-choose@1"
		return ChooseResult{}, failure
	}
	if !slices.Contains(p.Meta.transformHooks, ChooseHook) {
		failure.reason = "the plugin does not export it"
		return ChooseResult{}, failure
	}
	tctx.Stage = ReplyHook
	items := make([]any, 0, len(candidates))
	lengths := make(map[int]int, len(candidates))
	for _, candidate := range candidates {
		entry := map[string]any{"index": candidate.Index, "text": candidate.Text}
		if candidate.FinishReason != "" {
			entry["finishReason"] = candidate.FinishReason
		}
		if candidate.Usage != nil {
			entry["usage"] = map[string]any{
				"inputTokens":  candidate.Usage.InputTokens,
				"outputTokens": candidate.Usage.OutputTokens,
				"totalTokens":  candidate.Usage.TotalTokens,
			}
		}
		items = append(items, entry)
		lengths[candidate.Index] = UTF16Len(candidate.Text)
	}
	tctx.keywordFields = p.Meta.ConfigSchema.KeywordFields()
	tctx.capabilities = p.Meta.RequiredCapabilities
	callCtx := context.WithValue(ctx, transformContextKey{}, &tctx)
	result, _, err := p.Engine.call(callCtx, callOptions{}, ChooseHook, nil, p.transformHookContext(&tctx), map[string]any{"candidates": items})
	if err != nil {
		failure.classify(err)
		return ChooseResult{}, failure
	}
	decoded, reason := decodeChooseResult(result, lengths, p.Meta)
	if reason != "" {
		failure.Class, failure.reason = TransformErrorResult, reason
		return ChooseResult{}, failure
	}
	return decoded, nil
}

// decodeChooseResult checks a choose hook result: {pick, mask?, findings?,
// notice?, state?} or {action: "retry", ...}. A pick must name one of the
// candidates; an invalid one is an invalid result, which the host treats as
// pick 0.
func decodeChooseResult(result any, lengths map[int]int, meta Meta) (ChooseResult, string) {
	object, ok := result.(map[string]any)
	if !ok {
		return ChooseResult{}, "the result must be an object"
	}
	decoded := ChooseResult{}
	notice, findings, reason := decodeNoticeAndFindings(object)
	decoded.Notice, decoded.Findings = notice, findings
	if reason != "" {
		return ChooseResult{}, reason
	}
	if action, present := object["action"]; present && action != nil {
		if action != "retry" {
			return ChooseResult{}, `action must be "retry" or absent`
		}
		if !meta.HasCapability(CapabilityRequestRetry) {
			return ChooseResult{}, "retry requires request-retry@1"
		}
		base := []string{"action", "findings", "notice"}
		if meta.HasCapability(CapabilityRequestState) {
			base = append(base, "state")
		}
		if err := allowMembers(object, "", append(base, "code", "message", "patch", "set", "model", "channel")...); err != nil {
			return ChooseResult{}, err.Error()
		}
		retry, reason := decodeReplyRetry(object)
		if reason != "" {
			return ChooseResult{}, reason
		}
		decoded.Retry = retry
	} else {
		base := []string{"pick", "findings", "notice"}
		if meta.HasCapability(CapabilityRequestState) {
			base = append(base, "state")
		}
		if err := allowMembers(object, "", append(base, "mask")...); err != nil {
			return ChooseResult{}, err.Error()
		}
		pick, isInteger := integerValue(object["pick"])
		if !isInteger || pick < 0 || int(pick) >= len(lengths) {
			return ChooseResult{}, "pick must be the index of a candidate"
		}
		decoded.Pick = int(pick)
		if object["mask"] != nil {
			masks, reason := decodeReplyMasks(object["mask"], lengths)
			if reason != "" {
				return ChooseResult{}, reason
			}
			decoded.Masks = masks
		}
	}
	if meta.HasCapability(CapabilityRequestState) {
		state, present, reason := decodeResultState(object)
		if reason != "" {
			return ChooseResult{}, reason
		}
		if present {
			decoded.State = state
		}
	}
	return decoded, ""
}

// UTF16Len is the length of text in UTF-16 code units, as JavaScript counts
// a string.
func UTF16Len(text string) int {
	length := 0
	for _, r := range text {
		length++
		if r >= 0x10000 {
			length++
		}
	}
	return length
}

// ParamOverrideFunc runs the host parameter override for utils.paramOverride
// with the calling hook's context. result is the JSON text utils.paramOverride
// returns to JS: {body, headers?} or {reject}.
type ParamOverrideFunc func(ctx TransformContext, body json.RawMessage, override json.RawMessage) (result json.RawMessage, err error)

// paramOverride is utils.paramOverride(body, override): the host parameter
// override, in an outbound hook only. The Go function bounds its own work.
func (c *runtimeCall) paramOverride(r *moejs.Realm, body, override moejs.Value) (moejs.Value, error) {
	if c.transform == nil || c.transform.Stage != "outbound" || c.hook != "outbound" {
		return moejs.Undefined(), fmt.Errorf("utils.paramOverride is not available in %s", c.hook)
	}
	fn := hostConfig().ParamOverride
	if fn == nil {
		return moejs.Undefined(), fmt.Errorf("utils.paramOverride is not available on this host")
	}
	texts := make([]json.RawMessage, 0, 2)
	for _, argument := range []struct {
		name  string
		value moejs.Value
	}{{"body", body}, {"override", override}} {
		isArray, err := r.IsArray(argument.value)
		if err != nil {
			return moejs.Undefined(), err
		}
		if !argument.value.IsObject() || isArray {
			return moejs.Undefined(), r.TypeError("utils.paramOverride %s must be an object", argument.name)
		}
		text, err := c.runtime.AppendJSON(nil, argument.value)
		if err != nil {
			return moejs.Undefined(), err
		}
		texts = append(texts, text)
	}
	result, err := fn(*c.transform, texts[0], texts[1])
	if err != nil {
		return moejs.Undefined(), err
	}
	return c.runtime.ParseJSONString(string(result))
}
