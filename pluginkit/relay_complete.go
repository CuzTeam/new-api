package pluginkit

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/MoeForge/moejs"
)

// RelayCompleteRequest is the request of utils.relay.complete: an internal
// model call the host sends for a rewrite, a judge or another request
// processing purpose.
type RelayCompleteRequest struct {
	Model       string         `json:"model"`
	Messages    []RelayMessage `json:"messages"`
	MaxTokens   int            `json:"max_tokens,omitempty"`
	Temperature *float64       `json:"temperature,omitempty"`
	Purpose     string         `json:"purpose,omitempty"`
	TimeoutMs   int            `json:"timeout_ms,omitempty"`
}

// RelayMessage is one message of a RelayCompleteRequest.
type RelayMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// RelayCompleteUsage is the token usage of an internal model call.
type RelayCompleteUsage struct {
	InputTokens  int `json:"inputTokens"`
	OutputTokens int `json:"outputTokens"`
}

// RelayCompleteResponse is the answer of utils.relay.complete.
type RelayCompleteResponse struct {
	Text         string             `json:"text"`
	Model        string             `json:"model"`
	FinishReason string             `json:"finishReason,omitempty"`
	Usage        RelayCompleteUsage `json:"usage"`
}

// RelayCompleteFunc sends one internal model call for utils.relay.complete.
// The host enforces authentication, billing, model access and the per-request
// budget, and returns an error whose message names only a host-side reason.
type RelayCompleteFunc func(ctx context.Context, tctx TransformContext, request RelayCompleteRequest) (RelayCompleteResponse, error)

// SetRelayCompleteFunc sets the function utils.relay.complete calls and keeps
// the rest of the host; nil removes it.
func SetRelayCompleteFunc(fn RelayCompleteFunc) {
	host := *hostConfig()
	host.RelayComplete = fn
	currentHost.Store(&host)
}

// relayComplete is utils.relay.complete(req): an internal model call in an
// ingress, reply or choose hook of a plugin declaring relay-complete@1. The
// host function blocks while the call runs and stops the hook's clock, as
// utils.fetch waits.
func (c *runtimeCall) relayComplete(r *moejs.Realm, argument moejs.Value) (moejs.Value, error) {
	available := c.transform != nil && c.transform.hasCapability(CapabilityRelayComplete) &&
		(c.hook == "ingress" || c.hook == ReplyHook || c.hook == ChooseHook)
	if !available {
		return moejs.Undefined(), fmt.Errorf("utils.relay.complete is not available in %s", c.hook)
	}
	request, err := relayCompleteRequest(r, argument)
	if err != nil {
		return moejs.Undefined(), err
	}
	fn := hostConfig().RelayComplete
	if fn == nil {
		return moejs.Undefined(), fmt.Errorf("utils.relay.complete is not available on this host")
	}
	var response RelayCompleteResponse
	if interrupted := c.offSlot(r, "utils.relay.complete", func() {
		response, err = fn(c.ctx, *c.transform, request)
	}); interrupted != nil {
		return moejs.Undefined(), interrupted
	}
	if err != nil {
		return moejs.Undefined(), err
	}
	result := r.NewObject()
	members := []struct {
		name  string
		value moejs.Value
	}{
		{"text", moejs.String(response.Text)},
		{"model", moejs.String(response.Model)},
	}
	if response.FinishReason != "" {
		members = append(members, struct {
			name  string
			value moejs.Value
		}{"finishReason", moejs.String(response.FinishReason)})
	}
	usage := r.NewObject()
	for _, member := range []struct {
		name  string
		value moejs.Value
	}{{"inputTokens", moejs.Int(int64(response.Usage.InputTokens))}, {"outputTokens", moejs.Int(int64(response.Usage.OutputTokens))}} {
		if err := usage.CreateDataPropertyOrThrow(r, r.KeyFromGoString(member.name), member.value); err != nil {
			return moejs.Undefined(), err
		}
	}
	usageValue, err := r.FromGo(usage)
	if err != nil {
		return moejs.Undefined(), err
	}
	members = append(members, struct {
		name  string
		value moejs.Value
	}{"usage", usageValue})
	for _, member := range members {
		if err := result.CreateDataPropertyOrThrow(r, r.KeyFromGoString(member.name), member.value); err != nil {
			return moejs.Undefined(), err
		}
	}
	return r.FromGo(result)
}

// relayCompleteRequest reads utils.relay.complete's argument: {model,
// messages, max_tokens?, temperature?, purpose?, timeout_ms?}.
func relayCompleteRequest(r *moejs.Realm, argument moejs.Value) (RelayCompleteRequest, error) {
	if !argument.IsObject() {
		return RelayCompleteRequest{}, r.TypeError("utils.relay.complete request must be an object")
	}
	exported, err := r.ToGoStrict(argument)
	if err != nil {
		return RelayCompleteRequest{}, err
	}
	members, ok := exported.(map[string]any)
	if !ok {
		return RelayCompleteRequest{}, r.TypeError("utils.relay.complete request must be an object")
	}
	request := RelayCompleteRequest{MaxTokens: 512, TimeoutMs: maxRelayTimeoutMS}
	for name, value := range members {
		switch name {
		case "model":
			model, isString := value.(string)
			if !isString || strings.TrimSpace(model) == "" || utf8.RuneCountInString(model) > maxRelayModelRunes {
				return RelayCompleteRequest{}, r.TypeError("utils.relay.complete model must be a non-empty string of at most %d characters", maxRelayModelRunes)
			}
			request.Model = model
		case "messages":
			items, isArray := value.([]any)
			if !isArray || len(items) == 0 || len(items) > maxRelayMessages {
				return RelayCompleteRequest{}, r.TypeError("utils.relay.complete messages must be an array of 1 to %d messages", maxRelayMessages)
			}
			total := 0
			for index, item := range items {
				message, isObject := item.(map[string]any)
				if !isObject {
					return RelayCompleteRequest{}, r.TypeError("utils.relay.complete messages[%d] must be an object", index)
				}
				for member := range message {
					if member != "role" && member != "content" {
						return RelayCompleteRequest{}, r.TypeError("utils.relay.complete messages[%d] has unsupported member %q", index, member)
					}
				}
				role, _ := message["role"].(string)
				content, contentIsString := message["content"].(string)
				if role != "system" && role != "user" && role != "assistant" {
					return RelayCompleteRequest{}, r.TypeError(`utils.relay.complete messages[%d].role must be "system", "user" or "assistant"`, index)
				}
				if !contentIsString || utf8.RuneCountInString(content) > maxRelayMessageRunes {
					return RelayCompleteRequest{}, r.TypeError("utils.relay.complete messages[%d].content must be a string", index)
				}
				total += utf8.RuneCountInString(content)
				request.Messages = append(request.Messages, RelayMessage{Role: role, Content: content})
			}
			if total > maxRelayTotalRunes {
				return RelayCompleteRequest{}, r.TypeError("utils.relay.complete messages are too large")
			}
		case "max_tokens":
			if value == nil {
				continue
			}
			number, isInteger := integerValue(value)
			if !isInteger || number < minRelayMaxTokens || number > maxRelayMaxTokens {
				return RelayCompleteRequest{}, r.TypeError("utils.relay.complete max_tokens must be an integer from %d to %d", minRelayMaxTokens, maxRelayMaxTokens)
			}
			request.MaxTokens = int(number)
		case "temperature":
			if value == nil {
				continue
			}
			number, ok := numberValue(value)
			if !ok || number < 0 || number > 2 {
				return RelayCompleteRequest{}, r.TypeError("utils.relay.complete temperature must be a number from 0 to 2")
			}
			request.Temperature = &number
		case "purpose":
			if value == nil {
				continue
			}
			purpose, isString := value.(string)
			if !isString || (purpose != "rewrite" && purpose != "judge" && purpose != "other") {
				return RelayCompleteRequest{}, r.TypeError(`utils.relay.complete purpose must be "rewrite", "judge" or "other"`)
			}
			request.Purpose = purpose
		case "timeout_ms":
			if value == nil {
				continue
			}
			number, isInteger := integerValue(value)
			if !isInteger || number < 1 || number > maxRelayTimeoutMS {
				return RelayCompleteRequest{}, r.TypeError("utils.relay.complete timeout_ms must be an integer from 1 to %d", maxRelayTimeoutMS)
			}
			request.TimeoutMs = int(number)
		default:
			return RelayCompleteRequest{}, r.TypeError("utils.relay.complete request has unsupported member %q", name)
		}
	}
	if request.Model == "" {
		return RelayCompleteRequest{}, r.TypeError("utils.relay.complete model is required")
	}
	if len(request.Messages) == 0 {
		return RelayCompleteRequest{}, r.TypeError("utils.relay.complete messages are required")
	}
	return request, nil
}

// relayNamespace is the utils.relay object.
func relayNamespace(runtime *moejs.Runtime, currentCall func() *runtimeCall) (moejs.Value, error) {
	r := runtime.Realm()
	return namespaceObject(r, map[string]moejs.Value{
		"complete": runtime.Function("complete", 1, func(r *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			call := currentCall()
			if call == nil {
				return moejs.Undefined(), fmt.Errorf("utils.relay.complete is not available outside hooks")
			}
			return call.relayComplete(r, moejs.Arg(args, 0))
		}),
	})
}
