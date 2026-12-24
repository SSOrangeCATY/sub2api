//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestUpstreamPricingLifecycle(t *testing.T) {
	ctx := context.Background()
	db := integrationDB
	repo := &channelRepository{db: db}
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, query, args...)
		require.NoError(t, err)
	}
	insert := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		require.NoError(t, db.QueryRowContext(ctx, query, args...).Scan(&id))
		return id
	}
	group := insert("INSERT INTO groups(name,platform,rate_multiplier) VALUES ($1,'openai',1.5) RETURNING id", t.Name())
	t.Cleanup(func() {
		exec("DELETE FROM channels WHERE upstream_plaza_id=77321")
		exec("DELETE FROM groups WHERE id=$1", group)
		exec("DELETE FROM accounts WHERE name=$1", t.Name())
		exec("UPDATE upstream_channel_pricing SET enabled=false,version=1,mappings='{}',catalog='[]',failed=false,last_success=NULL,last_attempt=NULL,monitor_scope='[]'")
	})
	local := insert(`INSERT INTO accounts(name,type,platform,credentials) VALUES ($1,'apikey','openai','{"base_url":"https://sourcesdata.com/v1"}') RETURNING id`, t.Name())
	exec("INSERT INTO account_groups(account_id,group_id) VALUES ($1,$2)", local, group)
	price := .00000064
	input := service.ChannelModelPricing{Platform: "openai", Models: []string{"test-model"}, BillingMode: service.BillingModeToken, InputPrice: &price, OutputPrice: &price}
	rawPrice := .000008
	rawCard := input.Clone()
	rawCard.InputPrice = &rawPrice
	catalog := []service.UpstreamPriceGroup{{ID: 77321, Name: t.Name(), Platform: "openai", Rate: .08, Prices: []service.ChannelModelPricing{input}, BasePrices: []service.ChannelModelPricing{rawCard}}}
	conflict := &service.Channel{Name: "sourcesdata.com · #77321 · " + t.Name(), Status: service.StatusActive}
	require.NoError(t, repo.Create(ctx, conflict))
	t.Cleanup(func() { require.NoError(t, repo.Delete(ctx, conflict.ID)) })
	now := time.Now().UTC().Truncate(time.Microsecond)
	stale := now.Add(-2 * time.Hour)
	expired, _, err := repo.ApplyUpstreamPricing(ctx, service.UpstreamPricingChange{Attempt: &stale, Catalog: catalog})
	require.NoError(t, err)
	require.True(t, expired.RefreshRequired)
	_, _, err = repo.ApplyUpstreamPricing(ctx, service.UpstreamPricingChange{Settings: &service.UpstreamPricingSettings{Enabled: true, Version: expired.Version}})
	require.ErrorIs(t, err, service.ErrUpstreamPricingInvalid)
	preview, changed, err := repo.ApplyUpstreamPricing(ctx, service.UpstreamPricingChange{Attempt: &now, Catalog: catalog})
	require.NoError(t, err)
	require.Empty(t, changed)
	require.False(t, preview.Enabled)
	require.False(t, preview.RefreshRequired)
	cfg := service.UpstreamPricingSettings{Enabled: true, Version: preview.Version}
	result, changed, err := repo.ApplyUpstreamPricing(ctx, service.UpstreamPricingChange{Settings: &cfg})
	require.NoError(t, err)
	require.Contains(t, changed, group)
	require.True(t, result.Enabled)
	_, _, err = repo.ApplyUpstreamPricing(ctx, service.UpstreamPricingChange{Settings: &cfg})
	require.ErrorIs(t, err, service.ErrUpstreamPricingConflict)
	id, err := repo.GetChannelIDByGroupID(ctx, group)
	require.NoError(t, err)
	require.Positive(t, id)
	ch, err := repo.GetByID(ctx, id)
	require.NoError(t, err)
	require.Equal(t, int64(77321), ch.UpstreamPlazaID)
	require.NotEqual(t, conflict.ID, ch.ID)
	require.Equal(t, conflict.Name+" (2)", ch.Name)
	for _, g := range result.Groups {
		if g.ID == group {
			require.Equal(t, 1.5, g.LocalRate)
		}
	}
	require.ErrorIs(t, repo.Delete(ctx, id), service.ErrUpstreamChannelManaged)
	svc := service.NewChannelService(repo, nil, nil, nil, nil)
	_, err = svc.Update(ctx, id, &service.UpdateChannelInput{Name: "manual update"})
	require.ErrorIs(t, err, service.ErrUpstreamChannelManaged)
	require.Equal(t, price, *ch.ModelPricing[0].InputPrice)
	require.False(t, ch.RestrictModels)
	require.Equal(t, service.BillingModelSourceUpstream, ch.BillingModelSource)
	for _, mode := range []string{"fixed", "percent", "manual"} {
		exec("UPDATE groups SET account_rate_mode=$1, rate_multiplier=1.5 WHERE id=$2", mode, group)
		svc.InvalidateCache()
		resolved := svc.GetChannelModelPricing(ctx, group, "test-model")
		require.NotNil(t, resolved)
		want := rawPrice
		if mode == "manual" {
			want = price
		}
		require.InDelta(t, want, *resolved.InputPrice, 1e-15)
	}
	monitor := NewChannelMonitorV2Repository(db)
	status, err := monitor.GetConfig(ctx)
	require.NoError(t, err)
	require.Len(t, status.Upstream, 1)
	require.Equal(t, group, status.Upstream[0].GroupID)
	require.Equal(t, []string{"test-model"}, status.Upstream[0].Models)
	next := now.Add(time.Second)
	_, changed, err = repo.ApplyUpstreamPricing(ctx, service.UpstreamPricingChange{Attempt: &next, Catalog: catalog})
	require.NoError(t, err)
	require.Empty(t, changed)
	next = next.Add(time.Second)
	price = 1.2e-6
	_, changed, err = repo.ApplyUpstreamPricing(ctx, service.UpstreamPricingChange{Attempt: &next, Catalog: catalog})
	require.NoError(t, err)
	require.Contains(t, changed, group)
	failedAt := next.Add(time.Second)
	failed, changed, err := repo.ApplyUpstreamPricing(ctx, service.UpstreamPricingChange{Attempt: &failedAt})
	require.NoError(t, err)
	require.True(t, failed.Failed)
	require.Empty(t, changed)
	ch, err = repo.GetByID(ctx, id)
	require.NoError(t, err)
	require.Equal(t, price, *ch.ModelPricing[0].InputPrice)
	other := insert(`INSERT INTO accounts(name,type,platform,status,credentials) VALUES ($1,'apikey','openai','disabled','{"base_url":"https://elsewhere.example"}') RETURNING id`, t.Name())
	exec("INSERT INTO account_groups(account_id,group_id) VALUES ($1,$2)", other, group)
	_, changed, err = repo.ApplyUpstreamPricing(ctx, service.UpstreamPricingChange{})
	require.NoError(t, err)
	require.Contains(t, changed, group)
	binding, err := repo.GetChannelIDByGroupID(ctx, group)
	require.NoError(t, err)
	require.Zero(t, binding)
	status, err = monitor.GetConfig(ctx)
	require.NoError(t, err)
	require.Empty(t, status.Upstream)
	exec("UPDATE accounts SET deleted_at=NOW() WHERE id=$1", other)
	_, changed, err = repo.ApplyUpstreamPricing(ctx, service.UpstreamPricingChange{})
	require.NoError(t, err)
	require.Contains(t, changed, group)
	binding, err = repo.GetChannelIDByGroupID(ctx, group)
	require.NoError(t, err)
	require.Equal(t, id, binding)
	cfg.Enabled = false
	cfg.Version = result.Version
	_, _, err = repo.ApplyUpstreamPricing(ctx, service.UpstreamPricingChange{Settings: &cfg})
	require.NoError(t, err)
	binding, err = repo.GetChannelIDByGroupID(ctx, group)
	require.NoError(t, err)
	require.Zero(t, binding)
	var rate float64
	require.NoError(t, db.QueryRowContext(ctx, "SELECT rate_multiplier FROM groups WHERE id=$1", group).Scan(&rate))
	require.Equal(t, 1.5, rate)
	manual := &service.Channel{Name: t.Name() + " manual", Status: service.StatusActive, GroupIDs: []int64{group}, BillingModelSource: service.BillingModelSourceRequested}
	require.NoError(t, repo.Create(ctx, manual))
	t.Cleanup(func() { require.NoError(t, repo.Delete(ctx, manual.ID)) })
	cfg.Version++
	cfg.Enabled = true
	cfg.Mappings = map[int64]int64{group: 77321}
	_, changed, err = repo.ApplyUpstreamPricing(ctx, service.UpstreamPricingChange{Settings: &cfg})
	require.NoError(t, err)
	require.Empty(t, changed)
	binding, err = repo.GetChannelIDByGroupID(ctx, group)
	require.NoError(t, err)
	require.Equal(t, manual.ID, binding)
}
