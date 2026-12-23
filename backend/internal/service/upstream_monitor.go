package service

import (
	"context"
	"slices"
)

type UpstreamMonitorGroup struct {
	GroupID  int64    `json:"group_id"`
	Name     string   `json:"name,omitempty"`
	Platform string   `json:"platform"`
	Models   []string `json:"models"`
}

// SyncedMonitorGroups reads the channel cache once. With no synced channels
// the V1 monitor needs no additional group or subscription queries.
func (s *ChannelService) SyncedMonitorGroups(ctx context.Context, keys *APIKeyService, userID int64, language string) ([]UpstreamMonitorGroup, error) {
	result := []UpstreamMonitorGroup{}
	cache, err := s.loadCache(ctx)
	if err != nil {
		return nil, err
	}
	active := false
	for _, ch := range cache.byID {
		if ch.IsActive() && ch.UpstreamPlazaID != 0 {
			active = true
			break
		}
	}
	if !active {
		return result, nil
	}
	groups, err := keys.GetAvailableGroups(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, g := range groups {
		ch := cache.channelByGroupID[g.ID]
		if ch == nil || !ch.IsActive() || ch.UpstreamPlazaID == 0 {
			continue
		}
		name, _ := g.I18n.Localize(language, g.Name, g.Description)
		item := UpstreamMonitorGroup{GroupID: g.ID, Name: name, Platform: g.Platform}
		for _, price := range ch.ModelPricing {
			item.Models = append(item.Models, price.Models...)
		}
		result = append(result, item)
	}
	return result, nil
}

// Merge only into the viewer's runtime config. Removing an automatic binding
// restores the operator's original filters, including empty lists meaning all.
func (cfg *ChannelMonitorV2Config) includeUpstream(filter ChannelMonitorV2Filter) {
	if len(cfg.Upstream) == 0 {
		return
	}
	cfg.Platforms = slices.Clone(cfg.Platforms)
	cfg.GroupIDs = slices.Clone(cfg.GroupIDs)
	upstream := cfg.Upstream
	cfg.Upstream = nil
	for _, g := range upstream {
		if filter.RestrictGroups && !slices.Contains(filter.AllowedGroupIDs, g.GroupID) {
			continue
		}
		i := slices.IndexFunc(cfg.Platforms, func(p ChannelMonitorV2PlatformConfig) bool { return p.Platform == g.Platform })
		if i < 0 {
			i = len(cfg.Platforms)
			cfg.Platforms = append(cfg.Platforms, ChannelMonitorV2PlatformConfig{Platform: g.Platform, Enabled: true})
		}
		p := &cfg.Platforms[i]
		if !p.Enabled {
			continue
		}
		cfg.Upstream = append(cfg.Upstream, g)
		if len(cfg.GroupIDs) > 0 {
			cfg.GroupIDs = append(cfg.GroupIDs, g.GroupID)
		}
		p.SyncedModels = append(p.SyncedModels, g.Models...)
	}
	for i := range cfg.Platforms {
		p := &cfg.Platforms[i]
		if len(p.SyncedModels) > 0 {
			p.SyncedModels = normalizeStringSet(p.SyncedModels)
		}
	}
	cfg.GroupIDs = normalizeInt64Set(cfg.GroupIDs)
}
