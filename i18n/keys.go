package i18n

// Message keys of i18n/locales/*.yaml, for text the backend translates itself:
// errors returned to AI clients, emails and notifications. Web console messages
// are not listed here; the web console translates them (see common.Message).

// Errors returned to AI clients
const (
	MsgDatabaseError          = "common.database_error"
	MsgAuthUserBanned         = "auth.user_banned"
	MsgTokenGetInfoFailed     = "token.get_info_failed"
	MsgTokenInvalid           = "token.invalid"
	MsgTokenNotProvided       = "token.not_provided"
	MsgTokenStatusUnavailable = "token.status_unavailable"

	MsgAuthClientIPUnresolved     = "auth.client_ip_unresolved"
	MsgAuthTokenIPNotAllowed      = "auth.token_ip_not_allowed"
	MsgAuthTokenGroupForbidden    = "auth.token_group_forbidden"
	MsgAuthTokenGroupDeprecated   = "auth.token_group_deprecated"
	MsgAuthChannelSelectForbidden = "auth.channel_select_forbidden"

	MsgRateLimitReached      = "rate_limit.reached"
	MsgRateLimitTotalReached = "rate_limit.total_reached"

	MsgDistributorInvalidRequest               = "distributor.invalid_request"
	MsgDistributorInvalidChannelId             = "distributor.invalid_channel_id"
	MsgDistributorChannelDisabled              = "distributor.channel_disabled"
	MsgDistributorTokenNoModelAccess           = "distributor.token_no_model_access"
	MsgDistributorTokenModelForbidden          = "distributor.token_model_forbidden"
	MsgDistributorModelNameRequired            = "distributor.model_name_required"
	MsgDistributorInvalidPlayground            = "distributor.invalid_playground_request"
	MsgDistributorGroupAccessDenied            = "distributor.group_access_denied"
	MsgDistributorGetChannelFailed             = "distributor.get_channel_failed"
	MsgDistributorModelNotFound                = "distributor.model_not_found"
	MsgDistributorNoAvailableChannel           = "distributor.no_available_channel"
	MsgDistributorNoAvailableChannelTaskPlugin = "distributor.no_available_channel_task_plugin"
	MsgDistributorInvalidParseModel            = "distributor.invalid_request_parse_model"

	MsgQuotaUserInsufficient             = "quota.user_insufficient"
	MsgQuotaPreConsumeInsufficient       = "quota.pre_consume_insufficient"
	MsgQuotaSubscriptionInsufficient     = "quota.subscription_insufficient"
	MsgRelayModelPriceNotConfigured      = "relay.model_price_not_configured"
	MsgRelayModelPriceNotConfiguredAdmin = "relay.model_price_not_configured_admin"
	MsgRelayTaskUsagePriceUnsupported    = "relay.task_usage_price_unsupported"
	MsgRelaySharedTaskPriceNeedsOverride = "relay.shared_task_price_needs_override"
	MsgRelayTaskPriceNotConfigured       = "relay.task_price_not_configured"
	MsgRelayTaskChannelDisabled          = "relay.task_channel_disabled"
	MsgRelayGroupSaturated               = "relay.group_saturated"
	MsgRelayGroupUpstreamSaturated       = "relay.group_upstream_saturated"
	MsgRelayRetryGetChannelFailed        = "relay.retry_get_channel_failed"
	MsgRelayRetryNoAvailableChannel      = "relay.retry_no_available_channel"
	MsgRelayAccessTokenUnsupported       = "relay.access_token_unsupported"
	MsgRelayRequestRejected              = "relay.request_rejected"
	MsgRelayRequestPluginFailed          = "relay.request_plugin_failed"
	MsgRelayResponseRejected             = "relay.response_rejected"
	MsgRelayUpstreamNoOutput             = "relay.upstream_no_output"
)

// Emails and the name of the token created at registration, in the
// recipient's language
const (
	MsgUserDefaultTokenName = "user.default_token_name"

	MsgEmailVerificationSubject  = "email.verification.subject"
	MsgEmailVerificationGreeting = "email.verification.greeting"
	MsgEmailVerificationCode     = "email.verification.code"
	MsgEmailVerificationValidity = "email.verification.validity"

	MsgEmailActivationHeading = "email.activation.heading"
	MsgEmailActivationAction  = "email.activation.action"

	MsgEmailPasswordResetSubject      = "email.password_reset.subject"
	MsgEmailPasswordResetHeading      = "email.password_reset.heading"
	MsgEmailPasswordResetGreeting     = "email.password_reset.greeting"
	MsgEmailPasswordResetAction       = "email.password_reset.action"
	MsgEmailPasswordResetLink         = "email.password_reset.link"
	MsgEmailPasswordResetLinkFallback = "email.password_reset.link_fallback"
	MsgEmailPasswordResetValidity     = "email.password_reset.validity"

	MsgEmailWelcomeSubject         = "email.welcome.subject"
	MsgEmailWelcomeTopBar          = "email.welcome.top_bar"
	MsgEmailWelcomeEyebrow         = "email.welcome.eyebrow"
	MsgEmailWelcomeTitle           = "email.welcome.title"
	MsgEmailWelcomeIntro           = "email.welcome.intro"
	MsgEmailWelcomeIntroSecondary  = "email.welcome.intro_secondary"
	MsgEmailWelcomeTagline         = "email.welcome.tagline"
	MsgEmailWelcomeGetStartedTitle = "email.welcome.get_started_title"
	MsgEmailWelcomeGetStartedBody  = "email.welcome.get_started_body"
	MsgEmailWelcomeTryFirstLabel   = "email.welcome.try_first_label"
	MsgEmailWelcomeTip1Title       = "email.welcome.tip_1_title"
	MsgEmailWelcomeTip1Body        = "email.welcome.tip_1_body"
	MsgEmailWelcomeTip1LinkLabel   = "email.welcome.tip_1_link_label"
	MsgEmailWelcomeTip2Title       = "email.welcome.tip_2_title"
	MsgEmailWelcomeTip2Body        = "email.welcome.tip_2_body"
	MsgEmailWelcomeTip2LinkLabel   = "email.welcome.tip_2_link_label"
	MsgEmailWelcomeTip3Title       = "email.welcome.tip_3_title"
	MsgEmailWelcomeTip3Body        = "email.welcome.tip_3_body"
	MsgEmailWelcomeTip3LinkLabel   = "email.welcome.tip_3_link_label"
	MsgEmailWelcomeTip4Title       = "email.welcome.tip_4_title"
	MsgEmailWelcomeTip4Body        = "email.welcome.tip_4_body"
	MsgEmailWelcomeTip4LinkLabel   = "email.welcome.tip_4_link_label"
	MsgEmailWelcomeFeaturesTitle   = "email.welcome.features_title"
	MsgEmailWelcomeFeature1Title   = "email.welcome.feature_1_title"
	MsgEmailWelcomeFeature1Body    = "email.welcome.feature_1_body"
	MsgEmailWelcomeFeature2Title   = "email.welcome.feature_2_title"
	MsgEmailWelcomeFeature2Body    = "email.welcome.feature_2_body"
	MsgEmailWelcomeClosingTitle    = "email.welcome.closing_title"
	MsgEmailWelcomeClosingBody     = "email.welcome.closing_body"
	MsgEmailWelcomeHelpTitle       = "email.welcome.help_title"
	MsgEmailWelcomeHelpBody        = "email.welcome.help_body"
	MsgEmailWelcomeHelpLinkLabel   = "email.welcome.help_link_label"
	MsgEmailWelcomeOpenLabel       = "email.welcome.open_label"
	MsgEmailWelcomeExploreLabel    = "email.welcome.explore_label"

	MsgEmailSubscriptionConfirmationSubject  = "email.subscription_confirmation.subject"
	MsgEmailSubscriptionConfirmationHeading  = "email.subscription_confirmation.heading"
	MsgEmailSubscriptionConfirmationGreeting = "email.subscription_confirmation.greeting"
	MsgEmailSubscriptionConfirmationActive   = "email.subscription_confirmation.active"
	MsgEmailSubscriptionConfirmationDetails  = "email.subscription_confirmation.details"
	MsgEmailSubscriptionConfirmationNote     = "email.subscription_confirmation.note"

	MsgEmailSubscriptionUpdateSubject  = "email.subscription_update.subject"
	MsgEmailSubscriptionUpdateHeading  = "email.subscription_update.heading"
	MsgEmailSubscriptionUpdateGreeting = "email.subscription_update.greeting"
	MsgEmailSubscriptionUpdateBody     = "email.subscription_update.body"
	MsgEmailSubscriptionUpdateDetails  = "email.subscription_update.details"
	MsgEmailSubscriptionUpdateNote     = "email.subscription_update.note"

	MsgEmailSubscriptionPlanLabel       = "email.subscription.plan_label"
	MsgEmailSubscriptionPriceLabel      = "email.subscription.price_label"
	MsgEmailSubscriptionDurationLabel   = "email.subscription.duration_label"
	MsgEmailSubscriptionValidUntilLabel = "email.subscription.valid_until_label"
	MsgEmailSubscriptionNextResetLabel  = "email.subscription.next_reset_label"
	MsgEmailSubscriptionManageAction    = "email.subscription.manage_action"
	MsgEmailSubscriptionDurationYear    = "email.subscription.duration_year"
	MsgEmailSubscriptionDurationMonth   = "email.subscription.duration_month"
	MsgEmailSubscriptionDurationDay     = "email.subscription.duration_day"
	MsgEmailSubscriptionDurationHour    = "email.subscription.duration_hour"
	MsgEmailSubscriptionDurationSeconds = "email.subscription.duration_seconds"

	MsgEmailBindingSubject     = "email.binding.subject"
	MsgEmailBindingNewIntro    = "email.binding.new_intro"
	MsgEmailBindingOldIntro    = "email.binding.old_intro"
	MsgEmailBindingCode        = "email.binding.code"
	MsgEmailBindingNewValidity = "email.binding.new_validity"
	MsgEmailBindingOldValidity = "email.binding.old_validity"

	MsgEmailSecurityNoticeSubject = "email.security_notice.subject"
	MsgEmailSecurityNoticeChanged = "email.security_notice.changed"
	MsgEmailSecurityNoticeAdvice  = "email.security_notice.advice"

	MsgSecurityEventPasswordUpdated      = "email.security_event.password_updated"
	MsgSecurityEventEmailChangeRequested = "email.security_event.email_change_requested"
	MsgSecurityEventEmailChanged         = "email.security_event.email_changed"
	MsgSecurityEventEmailConfirmed       = "email.security_event.email_confirmed"
	MsgSecurityEventLoginLinked          = "email.security_event.login_linked"
	MsgSecurityEventLoginUnlinked        = "email.security_event.login_unlinked"
	MsgSecurityEventWeChatLinked         = "email.security_event.wechat_linked"
)

// Low-quota notices, in the recipient's saved language
const (
	MsgNotifyQuotaLowTitle             = "notify.quota_low_title"
	MsgNotifySubscriptionQuotaLowTitle = "notify.subscription_quota_low_title"
	MsgNotifyQuotaLowBark              = "notify.quota_low_bark"
	MsgNotifyQuotaLowGotify            = "notify.quota_low_gotify"
	MsgNotifyQuotaLowEmail             = "notify.quota_low_email"
)

// Channel notices sent to administrators who receive them and to model update
// watchers
const (
	MsgChannelNotifyDisabledSubject  = "channel.notify_disabled_subject"
	MsgChannelNotifyDisabledContent  = "channel.notify_disabled_content"
	MsgChannelNotifyEnabledSubject   = "channel.notify_enabled_subject"
	MsgChannelNotifyEnabledContent   = "channel.notify_enabled_content"
	MsgChannelNotifyScheduledSubject = "channel.notify_scheduled_subject"
	MsgChannelTestCompletedSubject   = "channel.test_completed_subject"
	MsgChannelTestCompletedContent   = "channel.test_completed_content"
	MsgChannelResponseTimeExceeded   = "channel.response_time_exceeded"

	MsgChannelUpstreamUpdateNotifySubject   = "channel.upstream_update_notify_subject"
	MsgChannelUpstreamUpdateSummary         = "channel.upstream_update_summary"
	MsgChannelUpstreamUpdateChangedChannels = "channel.upstream_update_changed_channels"
	MsgChannelUpstreamUpdateMoreChannels    = "channel.upstream_update_more_channels"
	MsgChannelUpstreamUpdateAddedModels     = "channel.upstream_update_added_models"
	MsgChannelUpstreamUpdateRemovedModels   = "channel.upstream_update_removed_models"
	MsgChannelUpstreamUpdateFailedChannels  = "channel.upstream_update_failed_channels"
	MsgChannelUpstreamUpdateMoreOmitted     = "channel.upstream_update_more_omitted"
)
