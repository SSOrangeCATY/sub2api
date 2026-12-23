package service

import (
	"context"
	"log/slog"
	"net/url"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

type UpstreamPricingSettings struct {
	Enabled bool `json:"enabled"`
	// Zero/absent = automatic, -1 = exclude, positive = supplier group ID.
	Mappings map[int64]int64 `json:"mappings"`
	Version  int64           `json:"version"`
}

type UpstreamPricingState struct {
	UpstreamPricingSettings
	LastSuccess     *time.Time           `json:"last_success"`
	LastAttempt     *time.Time           `json:"last_attempt"`
	Failed          bool                 `json:"failed"`
	RefreshRequired bool                 `json:"refresh_required"`
	Catalog         []UpstreamPriceGroup `json:"catalog"`
	Groups          []UpstreamLocalGroup `json:"groups"`
}

// Only endpoint fields are selected from account credentials. Never expose or
// send local credentials when fetching the public catalog.
type UpstreamPriceAccount struct {
	Name, Type, BaseURL      string
	Platform, Protocol, Mode string
	ProtocolURLs             map[string]string
}

type UpstreamLocalGroup struct {
	ID            int64                  `json:"id"`
	Name          string                 `json:"name"`
	Platform      string                 `json:"platform"`
	LocalRate     float64                `json:"local_rate"`
	HasOverrides  bool                   `json:"has_overrides"`
	Accounts      []UpstreamPriceAccount `json:"-"`
	AccountCount  int                    `json:"account_count"`
	MatchedCount  int                    `json:"matched_count"`
	ManualChannel bool                   `json:"manual_channel"`
	CurrentID     int64                  `json:"current_id"`
	AutoID        int64                  `json:"auto_id"`
	TargetID      int64                  `json:"target_id"`
	Reason        string                 `json:"reason"`
}

func supplierURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(u.Hostname()), "."))
	return host == UpstreamPriceDomain || strings.HasSuffix(host, "."+UpstreamPriceDomain)
}

func (a UpstreamPriceAccount) matches() bool {
	if a.Type != AccountTypeAPIKey && a.Type != AccountTypeUpstream {
		return false
	}
	// Adaptive accounts can silently fall back to a provider's native
	// endpoint for a missing protocol. Verify those effective URLs as well.
	account := Account{Platform: a.Platform, Type: a.Type, Credentials: map[string]any{
		"api_protocol": a.Protocol, "account_mode": a.Mode, "base_url": a.BaseURL,
	}}
	if account.IsAdaptiveAPIProtocol() {
		urls := map[string]any{}
		for protocol, raw := range a.ProtocolURLs {
			urls[protocol] = raw
		}
		account.Credentials["api_base_urls"] = urls
		for _, protocol := range []string{APIProtocolChatCompletions, APIProtocolResponses, APIProtocolAnthropic} {
			if account.providerSupportsProtocol(protocol) && !supplierURL(account.GetCNProtocolBaseURL(protocol)) {
				return false
			}
		}
		if a.BaseURL == "" && len(urls) > 0 {
			return supplierURL(account.GetCNProtocolBaseURL(APIProtocolChatCompletions)) && allSupplierURLs(a.ProtocolURLs)
		}
	}
	return supplierURL(a.BaseURL) && allSupplierURLs(a.ProtocolURLs)
}

func allSupplierURLs(urls map[string]string) bool {
	for _, raw := range urls {
		if strings.TrimSpace(raw) != "" && !supplierURL(raw) {
			return false
		}
	}
	return true
}

// Match by exact platform and an unambiguous name. Account names may already
// reflect the supplier's group via upstream_billing_group_sync_enabled.
func (g *UpstreamLocalGroup) match(catalog []UpstreamPriceGroup) (int64, string) {
	g.AccountCount = len(g.Accounts)
	g.MatchedCount = 0
	for _, a := range g.Accounts {
		if a.matches() {
			g.MatchedCount++
		}
	}
	switch {
	case g.AccountCount == 0:
		return 0, "empty"
	case g.MatchedCount != g.AccountCount:
		return 0, "mixed"
	case g.ManualChannel:
		return 0, "manual"
	}
	var match, only int64
	var partial bool
	count := 0
	for _, source := range catalog {
		if source.Platform != g.Platform {
			continue
		}
		count++
		only = source.ID
		nameMatches := func(name string) bool { return strings.EqualFold(strings.TrimSpace(name), source.Name) }
		groupHit := nameMatches(g.Name)
		accountHits := 0
		for _, a := range g.Accounts {
			if nameMatches(a.Name) {
				accountHits++
			}
		}
		if groupHit || accountHits > 0 {
			partial = !groupHit && accountHits != g.AccountCount
			if match != 0 {
				return 0, "ambiguous"
			}
			match = source.ID
		}
	}
	if count == 1 && match == 0 {
		return only, "unique"
	}
	if match == 0 {
		return 0, "unmatched"
	}
	// One account name alone cannot identify the rest of a multi-account group.
	if partial {
		return 0, "ambiguous"
	}
	return match, "auto"
}

// Require a recent preview before enabling billing. Existing bindings keep
// the last good catalog during a supplier outage.
func (s *UpstreamPricingState) NeedsRefresh() bool {
	return len(s.Catalog) == 0 || s.LastSuccess == nil || (!s.Enabled && time.Since(*s.LastSuccess) > time.Hour)
}

// Plan consults every non-deleted account, including disabled members. An
// explicit mapping can resolve a name, never override the domain check.
func (s *UpstreamPricingState) Plan() map[int64][]int64 {
	s.RefreshRequired = s.NeedsRefresh()
	targets := map[int64][]int64{}
	for i := range s.Groups {
		g := &s.Groups[i]
		g.AutoID, g.Reason = g.match(s.Catalog)
		g.TargetID = g.AutoID
		if id := s.Mappings[g.ID]; id != 0 {
			g.TargetID = 0
			if id > 0 && g.AccountCount > 0 && g.MatchedCount == g.AccountCount && !g.ManualChannel {
				for _, p := range s.Catalog {
					if p.ID == id && p.Platform == g.Platform {
						g.TargetID = id
						break
					}
				}
			}
		}
		if s.Enabled && g.TargetID > 0 {
			targets[g.TargetID] = append(targets[g.TargetID], g.ID)
		}
	}
	return targets
}

var (
	ErrUpstreamPricingConflict = infraerrors.Conflict("UPSTREAM_PRICING_CONFLICT", "Settings changed. Reload the pricing preview.")
	ErrUpstreamPricingInvalid  = infraerrors.BadRequest("UPSTREAM_PRICING_INVALID", "Refresh the catalog and check group mappings before enabling sync.")
	ErrUpstreamChannelManaged  = infraerrors.Conflict("UPSTREAM_CHANNEL_MANAGED", "Manage this channel through upstream pricing sync.")
)

type UpstreamPricingChange struct {
	Settings *UpstreamPricingSettings
	Attempt  *time.Time
	Catalog  []UpstreamPriceGroup
}
type UpstreamPricingRepository interface {
	UpstreamPricingDue(ctx context.Context) (enabled, due bool, err error)
	ReadUpstreamPricing(ctx context.Context) (*UpstreamPricingState, error)
	ApplyUpstreamPricing(ctx context.Context, change UpstreamPricingChange) (state *UpstreamPricingState, changedGroups []int64, err error)
}

type upstreamPricingWorker struct {
	repo   UpstreamPricingRepository
	cancel context.CancelFunc
	done   chan struct{}
}

func (s *ChannelService) ReadUpstreamPricing(ctx context.Context) (*UpstreamPricingState, error) {
	return s.upstream.repo.ReadUpstreamPricing(ctx)
}

func (s *ChannelService) SaveUpstreamPricing(ctx context.Context, settings UpstreamPricingSettings) (*UpstreamPricingState, error) {
	return s.applyUpstreamPricing(ctx, UpstreamPricingChange{Settings: &settings})
}

func (s *ChannelService) RefreshUpstreamPricing(ctx context.Context) (*UpstreamPricingState, error) {
	started := time.Now().UTC()
	catalog, err := fetchUpstreamPrices(ctx, nil)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		slog.Warn("upstream model plaza refresh failed", "error", err)
	}
	// A failed request never replaces the last validated snapshot. Local
	// membership changes still have to detach newly mixed groups.
	return s.applyUpstreamPricing(ctx, UpstreamPricingChange{Attempt: &started, Catalog: catalog})
}

func (s *ChannelService) applyUpstreamPricing(ctx context.Context, change UpstreamPricingChange) (*UpstreamPricingState, error) {
	state, changed, err := s.upstream.repo.ApplyUpstreamPricing(ctx, change)
	if err == nil && len(changed) > 0 {
		s.invalidateCache()
		s.invalidateAuthCacheForGroups(ctx, changed)
	}
	return state, err
}

func (s *ChannelService) reconcileUpstreamPricing(ctx context.Context, scheduled bool) error {
	enabled, due, err := s.upstream.repo.UpstreamPricingDue(ctx)
	if err != nil || !enabled {
		return err
	}
	if scheduled && due {
		_, err = s.RefreshUpstreamPricing(ctx)
	} else {
		_, err = s.applyUpstreamPricing(ctx, UpstreamPricingChange{})
	}
	return err
}

// Recheck membership after local admin writes without waiting for the next
// remote refresh and without making any network calls to the supplier.
func (s *ChannelService) RecheckUpstreamPricing() {
	if s.upstream == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.reconcileUpstreamPricing(ctx, false); err != nil {
		slog.Warn("recheck upstream pricing", "error", err)
	}
}

func (s *adminServiceImpl) recheckUpstreamPricing() {
	if v, ok := s.channelCacheInvalidator.(interface{ RecheckUpstreamPricing() }); ok {
		v.RecheckUpstreamPricing()
	}
}

func (s *ChannelService) startUpstreamPricing(repo UpstreamPricingRepository) {
	ctx, cancel := context.WithCancel(context.Background())
	s.upstream = &upstreamPricingWorker{repo: repo, cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(s.upstream.done)
		timer := time.NewTimer(0)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				run, stop := context.WithTimeout(ctx, 40*time.Second)
				if err := s.reconcileUpstreamPricing(run, true); err != nil && ctx.Err() == nil {
					slog.Warn("scheduled upstream pricing sync", "error", err)
				}
				stop()
				timer.Reset(time.Minute)
			}
		}
	}()
}

func (s *ChannelService) StopUpstreamPricing() {
	if s != nil && s.upstream != nil {
		s.upstream.cancel()
		<-s.upstream.done
	}
}
