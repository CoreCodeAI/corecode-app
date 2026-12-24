package i18n

// Message keys of i18n/locales/*.yaml, for text the backend translates itself:
// errors returned to AI clients, emails and notifications. Web console messages
// are not listed here; the web console translates them (see common.Message).

// Errors returned to AI clients
const (
	MsgDatabaseError            = "common.database_error"
	MsgAuthUserBanned           = "auth.user_banned"
	MsgTokenGetInfoFailed       = "token.get_info_failed"
	MsgTokenInvalid             = "token.invalid"
	MsgTokenNotProvided         = "token.not_provided"
	MsgTokenStatusUnavailable   = "token.status_unavailable"
	MsgTokenDailyQuotaExhausted = "token.daily_quota_exhausted"

	MsgAuthClientIPUnresolved     = "auth.client_ip_unresolved"
	MsgAuthTokenIPNotAllowed      = "auth.token_ip_not_allowed"
	MsgAuthTokenGroupForbidden    = "auth.token_group_forbidden"
	MsgAuthTokenGroupDeprecated   = "auth.token_group_deprecated"
	MsgAuthChannelSelectForbidden = "auth.channel_select_forbidden"

	MsgAuthClaudeCodeOnly           = "auth.claude_code_only"
	MsgAuthCodexOnly                = "auth.codex_only"
	MsgAuthCodexOnlyResponses       = "auth.codex_only_responses"
	MsgAuthClaudeCodeVersionTooLow  = "auth.claude_code_version_too_low"
	MsgAuthClaudeCodeVersionTooHigh = "auth.claude_code_version_too_high"

	MsgRateLimitReached      = "rate_limit.reached"
	MsgRateLimitTotalReached = "rate_limit.total_reached"

	MsgUserConcurrencyLimitReached  = "rate_limit.user_concurrency_reached"
	MsgUserConcurrencyLimitNextTier = "rate_limit.user_concurrency_next_tier"
	MsgTokenConcurrencyLimitReached = "rate_limit.token_concurrency_reached"
	MsgLargeRequestBodyBusy         = "rate_limit.large_request_body_busy"

	MsgViolationSuspended                 = "violation.suspended"
	MsgViolationConversationBlocked       = "violation.conversation_blocked"
	MsgViolationConversationBlockedQuoted = "violation.conversation_blocked_quoted"
	MsgViolationClientCheckBlocked        = "violation.client_check_blocked"
	MsgViolationModelRefusalBlocked       = "violation.model_refusal_blocked"
	MsgViolationResendBlocked             = "violation.resend_blocked"
	MsgRiskGateBlocked                    = "violation.risk_gate_blocked"
	MsgRiskGateKeyword                    = "violation.risk_gate_keyword"
	MsgRiskGateHeld                       = "violation.risk_gate_held"

	MsgDistributorInvalidRequest         = "distributor.invalid_request"
	MsgDistributorInvalidChannelId       = "distributor.invalid_channel_id"
	MsgDistributorChannelDisabled        = "distributor.channel_disabled"
	MsgDistributorTokenNoModelAccess     = "distributor.token_no_model_access"
	MsgDistributorTokenModelForbidden    = "distributor.token_model_forbidden"
	MsgDistributorModelNameRequired      = "distributor.model_name_required"
	MsgDistributorInvalidPlayground      = "distributor.invalid_playground_request"
	MsgDistributorGroupAccessDenied      = "distributor.group_access_denied"
	MsgDistributorGetChannelFailed       = "distributor.get_channel_failed"
	MsgDistributorModelNotFound          = "distributor.model_not_found"
	MsgDistributorNoAvailableChannel     = "distributor.no_available_channel"
	MsgDistributorInvalidParseModel      = "distributor.invalid_request_parse_model"
	MsgDistributorModelNotServed         = "distributor.model_not_served"
	MsgDistributorModelInOtherGroups     = "distributor.model_in_other_groups"
	MsgDistributorModelWrongEndpoint     = "distributor.model_wrong_endpoint"
	MsgDistributorTaskModelInOtherGroups = "distributor.task_model_in_other_groups"
	MsgDistributorTaskModelWrongEndpoint = "distributor.task_model_wrong_endpoint"
	MsgDistributorNewConversation        = "distributor.new_conversation_required"

	MsgQuotaUserInsufficient                  = "quota.user_insufficient"
	MsgQuotaPreConsumeInsufficient            = "quota.pre_consume_insufficient"
	MsgQuotaShortfallAboveCap                 = "quota.shortfall_above_cap"
	MsgQuotaSubscriptionInsufficient          = "quota.subscription_insufficient"
	MsgQuotaSubscriptionAndWalletInsufficient = "quota.subscription_and_wallet_insufficient"
	MsgQuotaTokenInsufficient                 = "quota.token_insufficient"

	// English one-line summaries of the quota refusals, appended in brackets
	// to the Chinese text for a reader who stated no language
	// (TBilingual). Every locale carries the English text.
	MsgQuotaUserInsufficientGloss                  = "quota.user_insufficient_gloss"
	MsgQuotaPreConsumeInsufficientGloss            = "quota.pre_consume_insufficient_gloss"
	MsgQuotaShortfallAboveCapGloss                 = "quota.shortfall_above_cap_gloss"
	MsgQuotaSubscriptionInsufficientGloss          = "quota.subscription_insufficient_gloss"
	MsgQuotaSubscriptionAndWalletInsufficientGloss = "quota.subscription_and_wallet_insufficient_gloss"
	MsgQuotaTokenInsufficientGloss                 = "quota.token_insufficient_gloss"
	MsgRelayModelPriceNotConfigured                = "relay.model_price_not_configured"
	MsgRelayModelPriceNotConfiguredAdmin           = "relay.model_price_not_configured_admin"
	MsgRelayTaskUsagePriceUnsupported              = "relay.task_usage_price_unsupported"
	MsgRelaySharedTaskPriceNeedsOverride           = "relay.shared_task_price_needs_override"
	MsgRelayTaskPriceNotConfigured                 = "relay.task_price_not_configured"
	MsgRelayTaskChannelDisabled                    = "relay.task_channel_disabled"
	MsgRelayGroupSaturated                         = "relay.group_saturated"
	MsgRelayGroupUpstreamSaturated                 = "relay.group_upstream_saturated"
	MsgRelayTaskUpstreamUnavailable                = "relay.task_upstream_unavailable"
	MsgRelayRetryGetChannelFailed                  = "relay.retry_get_channel_failed"
	MsgRelayRetryNoAvailableChannel                = "relay.retry_no_available_channel"
	MsgRelayAccessTokenUnsupported                 = "relay.access_token_unsupported"
	MsgRelayRequestRejected                        = "relay.request_rejected"
	MsgRelayRequestPluginFailed                    = "relay.request_plugin_failed"
	MsgRelayResponseRejected                       = "relay.response_rejected"
	MsgRelayUnavailable                            = "relay.unavailable"
	MsgRelayInvalidInput                           = "relay.invalid_input"
	MsgRelayTooLarge                               = "relay.too_large"
	MsgRelayTaskFailed                             = "relay.task_failed"
	MsgRelayUpstreamEmptyStream                    = "relay.upstream_empty_stream"

	// The hint appended to Anthropic's 400 for a thinking signature it cannot
	// verify, and its English form for a reader who stated no language
	// (TBilingual).
	MsgRelayThinkingSignatureHint      = "relay.thinking_signature_hint"
	MsgRelayThinkingSignatureHintGloss = "relay.thinking_signature_hint_gloss"
)

// Emails and the name of the token created at registration, in the
// recipient's language
const (
	MsgUserDefaultTokenName = "user.default_token_name"

	MsgEmailVerificationSubject  = "email.verification.subject"
	MsgEmailVerificationGreeting = "email.verification.greeting"
	MsgEmailVerificationCode     = "email.verification.code"
	MsgEmailVerificationValidity = "email.verification.validity"

	MsgEmailPasswordResetSubject      = "email.password_reset.subject"
	MsgEmailPasswordResetGreeting     = "email.password_reset.greeting"
	MsgEmailPasswordResetLink         = "email.password_reset.link"
	MsgEmailPasswordResetLinkFallback = "email.password_reset.link_fallback"
	MsgEmailPasswordResetValidity     = "email.password_reset.validity"

	MsgEmailMagicLinkSubject      = "email.magic_link.subject"
	MsgEmailMagicLinkGreeting     = "email.magic_link.greeting"
	MsgEmailMagicLinkCode         = "email.magic_link.code"
	MsgEmailMagicLinkLink         = "email.magic_link.link"
	MsgEmailMagicLinkLinkFallback = "email.magic_link.link_fallback"
	MsgEmailMagicLinkValidity     = "email.magic_link.validity"

	MsgEmailBindingSubject     = "email.binding.subject"
	MsgEmailBindingNewIntro    = "email.binding.new_intro"
	MsgEmailBindingOldIntro    = "email.binding.old_intro"
	MsgEmailBindingCode        = "email.binding.code"
	MsgEmailBindingNewValidity = "email.binding.new_validity"
	MsgEmailBindingOldValidity = "email.binding.old_validity"
	MsgEmailStepUpSubject      = "email.step_up.subject"
	MsgEmailStepUpIntro        = "email.step_up.intro"
	MsgEmailStepUpValidity     = "email.step_up.validity"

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

	MsgEmailInvoiceIssuedSubject   = "email.invoice.issued_subject"
	MsgEmailInvoiceIssuedBody      = "email.invoice.issued_body"
	MsgEmailInvoiceRejectedSubject = "email.invoice.rejected_subject"
	MsgEmailInvoiceRejectedBody    = "email.invoice.rejected_body"
	MsgEmailInvoiceTaxReturned     = "email.invoice.tax_returned"
	MsgEmailInvoiceCenterLink      = "email.invoice.center_link"
)

// Low-quota notices, in the recipient's saved language
const (
	MsgNotifyQuotaLowTitle             = "notify.quota_low_title"
	MsgNotifySubscriptionQuotaLowTitle = "notify.subscription_quota_low_title"
	MsgNotifyQuotaLowBark              = "notify.quota_low_bark"
	MsgNotifyQuotaLowGotify            = "notify.quota_low_gotify"
	MsgNotifyQuotaLowEmail             = "notify.quota_low_email"
	MsgNotifyBalanceHoursTitle         = "notify.balance_hours_title"
	MsgNotifyBalanceHoursPlain         = "notify.balance_hours_plain"
	MsgNotifyBalanceHoursEmail         = "notify.balance_hours_email"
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

// Enterprise pricing applications sent to administrators
const (
	MsgEnterpriseApplicationSubject = "enterprise.application_subject"
	MsgEnterpriseApplicationContent = "enterprise.application_content"
)
