package handler

import (
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

const keyBillingInfoSchemaVersion = 1
const keyBillingGroupProofHeader = "X-Sub2API-Billing-Group-Identity"
const keyBillingDirectGroupProof = "direct-key-v1"

type keyBillingInfoResponse struct {
	Object                  string    `json:"object"`
	SchemaVersion           int       `json:"schema_version"`
	BillingScope            string    `json:"billing_scope"`
	GroupRateMultiplier     float64   `json:"group_rate_multiplier"`
	UserRateMultiplier      *float64  `json:"user_rate_multiplier,omitempty"`
	ResolvedRateMultiplier  float64   `json:"resolved_rate_multiplier"`
	PeakRateEnabled         bool      `json:"peak_rate_enabled"`
	PeakStart               *string   `json:"peak_start,omitempty"`
	PeakEnd                 *string   `json:"peak_end,omitempty"`
	PeakRateMultiplier      *float64  `json:"peak_rate_multiplier,omitempty"`
	AppliedPeakMultiplier   *float64  `json:"applied_peak_multiplier,omitempty"`
	EffectiveRateMultiplier float64   `json:"effective_rate_multiplier"`
	Timezone                *string   `json:"timezone,omitempty"`
	ObservedAt              time.Time `json:"observed_at"`
	GroupIdentity           string    `json:"group_identity,omitempty"`
	GroupID                 int64     `json:"group_id,omitempty"`
	GroupName               string    `json:"group_name,omitempty"`
}

// KeyBillingInfo returns the token billing multiplier effective for the authenticated API key.
// GET /v1/sub2api/billing
func (h *GatewayHandler) KeyBillingInfo(c *gin.Context) {
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok {
		h.errorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return
	}
	if h.cfg != nil && h.cfg.RunMode == config.RunModeSimple {
		h.errorResponse(c, http.StatusNotFound, "not_found_error", "Billing information is not supported in simple mode")
		return
	}
	if apiKey.GroupID == nil {
		h.errorResponse(c, http.StatusForbidden, "permission_error", "API key is not assigned to a group")
		return
	}
	if apiKey.Group == nil {
		h.errorResponse(c, http.StatusInternalServerError, "api_error", "Billing information is unavailable")
		return
	}

	wantsGroupProof := c.GetHeader(keyBillingGroupProofHeader) == keyBillingDirectGroupProof
	if wantsGroupProof {
		// Dynamic routing is not evidence of the Key's fixed assigned group.
		// The middleware may already have resolved a monitored fallback.
		if apiKey.Group.ID <= 0 || apiKey.Group.ID != *apiKey.GroupID || apiKey.Group.GroupType == service.GroupTypeFallback || apiKey.Group.MonitorFallbackRouted || strings.TrimSpace(apiKey.Group.Name) == "" || apiKey.User.UsesPurchasePricing() {
			c.Header("Cache-Control", "no-store")
			h.errorResponse(c, http.StatusConflict, "invalid_request_error", "A direct key billing group is required")
			return
		}
	}

	if apiKey.User.UsesPurchasePricing() {
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"object": "sub2api.key_billing", "schema_version": 2, "billing_scope": "selected_account_cost", "billing_identity": service.BillingIdentityPurchase, "dynamic_rate": true, "cost_basis": "account_stats_cost_or_total_cost_times_account_rate", "observed_at": timezone.Now().UTC()})
		return
	}
	if apiKey.Group.GroupType == service.GroupTypeFallback {
		if h.apiKeyService == nil {
			h.errorResponse(c, http.StatusServiceUnavailable, "api_error", "Fallback routing information is unavailable")
			return
		}
		routed, _, err := h.apiKeyService.ResolveMonitorFallbackKey(c.Request.Context(), apiKey, strings.TrimSpace(c.Query("model")))
		if err != nil {
			h.errorResponse(c, http.StatusServiceUnavailable, "api_error", "No available fallback route for billing information")
			return
		}
		apiKey = routed
	}
	resolvedRate, ok := h.resolveKeyBillingRate(c, apiKey)
	if !ok {
		h.errorResponse(c, http.StatusInternalServerError, "api_error", "Billing information is unavailable")
		return
	}

	c.Header("Cache-Control", "no-store")
	result := buildKeyBillingInfo(apiKey, resolvedRate, timezone.Now())
	if wantsGroupProof {
		result.GroupIdentity = keyBillingDirectGroupProof
		result.GroupID = apiKey.Group.ID
		result.GroupName = apiKey.Group.Name
	}
	c.JSON(http.StatusOK, result)
}

func (h *GatewayHandler) resolveKeyBillingRate(c *gin.Context, apiKey *service.APIKey) (float64, bool) {
	groupRate := apiKey.Group.RateMultiplier
	if apiKey.Group.MonitorFallbackRouted {
		return groupRate, true
	}
	switch apiKey.Group.Platform {
	case service.PlatformOpenAI, service.PlatformGrok:
		if h.openAIGatewayService == nil {
			return 0, false
		}
		return h.openAIGatewayService.ResolveUserGroupRateMultiplier(c.Request.Context(), apiKey.UserID, *apiKey.GroupID, groupRate), true
	default:
		if h.gatewayService == nil {
			return 0, false
		}
		return h.gatewayService.ResolveUserGroupRateMultiplier(c.Request.Context(), apiKey.UserID, *apiKey.GroupID, groupRate), true
	}
}

func buildKeyBillingInfo(apiKey *service.APIKey, resolvedRate float64, now time.Time) keyBillingInfoResponse {
	groupRate := apiKey.Group.RateMultiplier
	var userRate *float64
	if resolvedRate != groupRate {
		userRate = &resolvedRate
	}
	appliedPeak := apiKey.Group.PeakMultiplierAt(now)

	response := keyBillingInfoResponse{
		Object:                  "sub2api.key_billing",
		SchemaVersion:           keyBillingInfoSchemaVersion,
		BillingScope:            "token",
		GroupRateMultiplier:     groupRate,
		UserRateMultiplier:      userRate,
		ResolvedRateMultiplier:  resolvedRate,
		PeakRateEnabled:         apiKey.Group.PeakRateEnabled,
		EffectiveRateMultiplier: resolvedRate * appliedPeak,
		ObservedAt:              now.UTC(),
	}
	if apiKey.Group.PeakRateEnabled {
		response.PeakStart = &apiKey.Group.PeakStart
		response.PeakEnd = &apiKey.Group.PeakEnd
		response.PeakRateMultiplier = &apiKey.Group.PeakRateMultiplier
		response.AppliedPeakMultiplier = &appliedPeak
		tz := timezone.Location().String()
		response.Timezone = &tz
	}
	return response
}
