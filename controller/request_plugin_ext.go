package controller

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	pluginruntime "github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relay"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relay/requestplugin"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func init() {
	requestplugin.SetRelayCompleteRunner(runInternalRelayComplete)
}

// reparseRelayRequest parses the stored client body again after a request
// plugin retry changed it, so the next attempt is built from the new request.
func reparseRelayRequest(c *gin.Context, relayFormat types.RelayFormat, relayInfo *relaycommon.RelayInfo) *types.NewAPIError {
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		if common.IsRequestBodyTooLargeError(err) || errors.Is(err, common.ErrRequestBodyTooLarge) {
			return types.NewErrorWithStatusCode(err, types.ErrorCodeReadRequestBodyFailed, http.StatusRequestEntityTooLarge, types.ErrOptionWithSkipRetry())
		}
		return types.NewErrorWithStatusCode(err, types.ErrorCodeReadRequestBodyFailed, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	c.Request.Body = io.NopCloser(storage)
	request, err := helper.GetAndValidateRequest(c, relayFormat)
	if err != nil {
		if common.IsRequestBodyTooLargeError(err) || errors.Is(err, common.ErrRequestBodyTooLarge) {
			return types.NewErrorWithStatusCode(err, types.ErrorCodeReadRequestBodyFailed, http.StatusRequestEntityTooLarge, types.ErrOptionWithSkipRetry())
		}
		return types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	relayInfo.Request = request
	return nil
}

// preparePluginRetry prepares the next attempt after an accepted reply retry:
// it switches the model, parses the changed body and starts a fresh billing
// session when each attempt is billed.
func preparePluginRetry(c *gin.Context, relayFormat types.RelayFormat, relayInfo *relaycommon.RelayInfo, retry *requestplugin.RetryDirective) *types.NewAPIError {
	if retry.Model != "" {
		if !requestplugin.TokenAllowsModel(c, retry.Model) {
			return types.NewErrorWithStatusCode(errors.New("This token has no access to the requested model"), types.ErrorCodeInvalidRequest, http.StatusForbidden, types.ErrOptionWithSkipRetry())
		}
		relayInfo.OriginModelName = retry.Model
		common.SetContextKey(c, constant.ContextKeyOriginalModel, retry.Model)
	}
	if err := reparseRelayRequest(c, relayFormat, relayInfo); err != nil {
		return err
	}
	if requestplugin.BillRetries() {
		if relayInfo.Billing != nil && relayInfo.Billing.NeedsRefund() {
			relayInfo.Billing.Refund(c)
		}
		relayInfo.Billing = nil
		if err := relay.PrepareRequestBilling(c, relayInfo); err != nil {
			return err
		}
	} else {
		// The retried attempt's settlement was skipped; the next attempt
		// bills normally on the same session.
		common.SetContextKey(c, constant.ContextKeyRequestPluginBillingSuppressed, false)
	}
	relayInfo.LastError = nil
	return nil
}

// prepareSampleAttempt prepares one resample attempt: the sample overrides
// are in the stored body and each sample is billed on its own.
func prepareSampleAttempt(c *gin.Context, relayFormat types.RelayFormat, relayInfo *relaycommon.RelayInfo) *types.NewAPIError {
	if err := reparseRelayRequest(c, relayFormat, relayInfo); err != nil {
		return err
	}
	if relayInfo.Billing != nil && relayInfo.Billing.NeedsRefund() {
		relayInfo.Billing.Refund(c)
	}
	relayInfo.Billing = nil
	if err := relay.PrepareRequestBilling(c, relayInfo); err != nil {
		return err
	}
	common.SetContextKey(c, constant.ContextKeyRequestPluginBillingSuppressed, false)
	relayInfo.LastError = nil
	return nil
}

// selectNextPluginChannel picks the next channel of the request's candidate
// order that no earlier attempt used, and falls back to last when none is
// left.
func selectNextPluginChannel(c *gin.Context, relayInfo *relaycommon.RelayInfo, retryParam *service.RetryParam, attempted map[int]bool, last *model.Channel) (*model.Channel, *types.NewAPIError) {
	if last == nil {
		return getChannel(c, relayInfo, retryParam)
	}
	if relayInfo.ChannelMeta == nil {
		// Force channel selection instead of the pre-selected context one.
		relayInfo.ChannelMeta = &relaycommon.ChannelMeta{}
	}
	for offset := 0; offset <= len(attempted)+1; offset++ {
		selectParam := *retryParam
		retry := retryParam.GetRetry() + offset
		selectParam.Retry = &retry
		channel, err := getChannel(c, relayInfo, &selectParam)
		if err != nil || channel == nil {
			break
		}
		if !attempted[channel.Id] {
			return channel, nil
		}
	}
	// No untried candidate: fall back to the same channel.
	same := last
	if full, err := model.CacheGetChannel(last.Id); err == nil && full != nil {
		same = full
	}
	relayInfo.ChannelMeta = nil
	if err := middleware.SetupContextForSelectedChannel(c, same, relayInfo.OriginModelName); err != nil {
		return nil, err
	}
	return getChannel(c, relayInfo, retryParam)
}

// writeSampleOutcome writes the chosen resample answer to the client.
func writeSampleOutcome(c *gin.Context, outcome *requestplugin.SampleOutcome) {
	header := c.Writer.Header()
	for name, values := range outcome.Header {
		if strings.EqualFold(name, "Content-Length") {
			continue
		}
		header[name] = append([]string(nil), values...)
	}
	header.Set("Content-Length", strconv.Itoa(len(outcome.Body)))
	status := outcome.Status
	if status == 0 {
		status = http.StatusOK
	}
	c.Writer.WriteHeader(status)
	_, _ = c.Writer.Write(outcome.Body)
}

// internalAuthKeys are the request context keys an internal relay call
// inherits from the outer request: the user, token and group identity.
var internalAuthKeys = []any{
	constant.ContextKeyUserId, constant.ContextKeyUserName, constant.ContextKeyUserQuota,
	constant.ContextKeyUserGroup, constant.ContextKeyUsingGroup, constant.ContextKeyUserEmail,
	constant.ContextKeyUserSetting, constant.ContextKeyUserStatus,
	constant.ContextKeyTokenId, constant.ContextKeyTokenKey, constant.ContextKeyTokenUnlimited,
	constant.ContextKeyTokenGroup, constant.ContextKeyTokenModelLimitEnabled, constant.ContextKeyTokenModelLimit,
	constant.ContextKeyTokenCrossGroupRetry, constant.ContextKeyTokenAutoGroups,
	"role",
}

// runInternalRelayComplete runs utils.relay.complete's internal model call as
// an ordinary OpenAI Chat Completions relay request on the current user and
// token, without request processing plugins. It returns only host-side
// errors, never an upstream response body.
func runInternalRelayComplete(ctx context.Context, outer *gin.Context, request pluginruntime.RelayCompleteRequest) (text, modelName, finishReason string, usage pluginruntime.RelayCompleteUsage, err error) {
	body := gin.H{"model": request.Model, "stream": false, "max_tokens": request.MaxTokens, "messages": func() []gin.H {
		messages := make([]gin.H, 0, len(request.Messages))
		for _, message := range request.Messages {
			messages = append(messages, gin.H{"role": message.Role, "content": message.Content})
		}
		return messages
	}()}
	if request.Temperature != nil {
		body["temperature"] = *request.Temperature
	}
	encoded, err := common.Marshal(body)
	if err != nil {
		return "", "", "", usage, errors.New("relay.complete could not build its request")
	}
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(encoded)).WithContext(ctx)
	c.Request.Header.Set("Content-Type", "application/json")
	for _, key := range internalAuthKeys {
		if value, exists := outer.Get(keyToString(key)); exists {
			c.Set(keyToString(key), value)
		}
	}
	c.Set(common.RequestIdKey, common.NewRequestId())
	requestplugin.BypassPlugins(c)
	// Select the channel and set the context keys the relay handlers read,
	// the same way the router does for an ordinary request.
	middleware.Distribute()(c)
	if c.IsAborted() || recorder.Code >= http.StatusBadRequest {
		return "", "", "", usage, internalRelayError(recorder.Code)
	}
	Relay(c, types.RelayFormatOpenAI)
	if recorder.Code < http.StatusOK || recorder.Code >= http.StatusMultipleChoices {
		return "", "", "", usage, internalRelayError(recorder.Code)
	}
	answer := gjson.ParseBytes(recorder.Body.Bytes())
	content := answer.Get("choices.0.message.content")
	if content.Type != gjson.String {
		return "", "", "", usage, errors.New("relay.complete received no text from the model")
	}
	modelName = answer.Get("model").Str
	if modelName == "" {
		modelName = request.Model
	}
	finishReason = answer.Get("choices.0.finish_reason").Str
	usage = pluginruntime.RelayCompleteUsage{
		InputTokens:  int(answer.Get("usage.prompt_tokens").Int()),
		OutputTokens: int(answer.Get("usage.completion_tokens").Int()),
	}
	return content.Str, modelName, finishReason, usage, nil
}

// keyToString renders a context key value as the string gin stores it by.
func keyToString(key any) string {
	return fmt.Sprint(key)
}

// internalRelayError maps an internal relay status to a host-side error
// message without any upstream response text.
func internalRelayError(status int) error {
	switch {
	case status == http.StatusForbidden, status == http.StatusUnauthorized:
		return errors.New("relay.complete was denied by the model or token permission check")
	case status == http.StatusPaymentRequired, status == http.StatusTooManyRequests:
		return errors.New("relay.complete failed: insufficient quota")
	case status == http.StatusBadRequest:
		return errors.New("relay.complete failed: the internal request was rejected")
	case status == 0:
		return errors.New("relay.complete failed: no response from the host relay")
	default:
		return errors.New("relay.complete failed: the internal relay request failed")
	}
}
