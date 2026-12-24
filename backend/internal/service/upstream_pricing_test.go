//go:build unit

package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

const samplePlaza = `{"code":0,"data":{"groups":[{
 "id":325,"platform":"openai","name":"Example","rate_multiplier":0.08,
 "image_rate_independent":true,"image_rate_multiplier":0.75,
 "models":[
 {"name":"sample-token","platform":"openai","pricing_currency":"CREDIT",
 "official_pricing":{"input_price":35},"pricing":{
 "billing_mode":"token","input_price":0.000008,"output_price":0.00004,
 "cache_write_price":0.00001,"cache_write_1h_price":0.00001,"cache_write_12h_price":0.00002,
 "cache_read_price":0,"image_input_price":null,"image_output_price":0.00001,
 "intervals":[{"min_tokens":0,"max_tokens":272000,"input_price":0.000008},
 {"min_tokens":272000,"max_tokens":null,"input_price":0.000016,"output_price":0.00006}]},
 "time_pricing":{"timezone":"Asia/Shanghai","weekdays_only":true,"periods":[{"start_time":"09:00:00","end_time":"12:00:00","multiplier":2}]}},
 {"name":"example-image","platform":"openai","pricing":{"billing_mode":"image","per_request_price":0.08,"reasoning_effort_multipliers":{"high":1.83},
 "intervals":[{"min_tokens":0,"tier_label":"2K","per_request_price":0.16}]}}
 ]}]}}`

func TestUpstreamPricingStandardRateAndLocalBilling(t *testing.T) {
	groups, err := parseUpstreamPrices([]byte(samplePlaza))
	require.NoError(t, err)
	baseCard := groups[0].BasePrices[0]
	require.InDelta(t, 8, *baseCard.InputPrice*1e6, 1e-12)
	require.InDelta(t, 16, *baseCard.Intervals[1].InputPrice*1e6, 1e-12)
	require.InDelta(t, .08, *groups[0].BasePrices[1].PerRequestPrice, 1e-12)
	p := groups[0].Prices[0]
	require.InDelta(t, 0.64, *p.InputPrice*1e6, 1e-12)
	require.InDelta(t, 3.2, *p.OutputPrice*1e6, 1e-12)
	require.InDelta(t, 1.6, *p.CacheWrite12hPrice*1e6, 1e-12)
	require.InDelta(t, 0.8, *p.ImageOutputPrice*1e6, 1e-12)
	require.Nil(t, p.ImageInputPrice)
	require.NotNil(t, p.CacheReadPrice)
	require.Zero(t, *p.CacheReadPrice)
	require.Nil(t, p.FastMultiplier)
	require.InDelta(t, 1.28, *p.Intervals[1].InputPrice*1e6, 1e-12)
	image := groups[0].Prices[1]
	require.InDelta(t, .06, *image.PerRequestPrice, 1e-12)
	require.InDelta(t, .12, *image.Intervals[0].PerRequestPrice, 1e-12)
	require.Equal(t, 1.83, image.ReasoningEffortMultipliers["high"])
	g := &Group{ID: 12, RateMultiplier: 1.5, Platform: "openai", LongContextPricingEnabled: true}
	cs := &ChannelService{}
	cs.cache.Store(populateChannelCache([]Channel{{ID: 1, Status: StatusActive, GroupIDs: []int64{12}, ModelPricing: groups[0].Prices}}, map[int64]string{12: "openai"}))
	bs := NewBillingService(&config.Config{}, nil)
	charge := CostInput{Ctx: context.Background(), Model: "sample-token", GroupID: &g.ID, Group: g, RateMultiplier: g.RateMultiplier,
		Resolver: NewModelPricingResolver(cs, bs), PricingAt: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)}
	for _, n := range []int{1000, 272000, 272001} {
		charge.Tokens.InputTokens = n
		cost, err := bs.CalculateCostUnified(charge)
		require.NoError(t, err)
		want := float64(n) * .64e-6
		if n > 272000 {
			want *= 2
		}
		require.InDelta(t, want, cost.TotalCost, 1e-12)
		require.InDelta(t, want*1.5, cost.ActualCost, 1e-12)
	}
	charge.PricingAt = charge.PricingAt.Add(2 * time.Hour)
	charge.Tokens.InputTokens = 1000
	cost, err := bs.CalculateCostUnified(charge)
	require.NoError(t, err)
	require.InDelta(t, .00064*1.5*2, cost.ActualCost, 1e-12)
}

func TestUpstreamPricingRatePrecedence(t *testing.T) {
	raw := `{"code":0,"data":{"groups":[{"id":1,"name":"supplier","platform":"openai",
        "rate_multiplier":2,"user_rate_multiplier":0.3,
        "image_rate_independent":true,"image_rate_multiplier":0,
        "video_rate_independent":true,"video_rate_multiplier":0.5,
        "models":[
            {"name":"request","platform":"openai","pricing":{"billing_mode":"per_request","per_request_price":3}},
            {"name":"image","platform":"openai","pricing":{"billing_mode":"image","per_request_price":4}},
            {"name":"video","platform":"openai","pricing":{"billing_mode":"video","per_request_price":5}}
        ]}]}}`
	groups, err := parseUpstreamPrices([]byte(raw))
	require.NoError(t, err)
	require.Equal(t, 2.0, groups[0].Rate)
	for i, expected := range []float64{6, 0, 2.5} {
		require.NotNil(t, groups[0].Prices[i].PerRequestPrice)
		require.InDelta(t, expected, *groups[0].Prices[i].PerRequestPrice, 1e-12)
	}
	for _, replacement := range []string{"null", "-1"} {
		_, err = parseUpstreamPrices([]byte(strings.Replace(raw, `"image_rate_multiplier":0`, `"image_rate_multiplier":`+replacement, 1)))
		require.Error(t, err)
	}
}

func TestUpstreamPricingRejectsInvalidFeed(t *testing.T) {
	for _, bad := range []string{
		"{}", `{"code":0,"data":{"groups":[]}}`, strings.Replace(samplePlaza, `"code":0`, `"code":1`, 1),
		strings.Replace(samplePlaza, "sample-token", "*", 1), strings.Replace(samplePlaza, "0.000008", "null", 1),
		strings.Replace(samplePlaza, "0.000016", "-0.1", 1), strings.Replace(samplePlaza, "0.08", "null", 1),
		strings.Replace(samplePlaza, "example-image", "SAMPLE-TOKEN", 1),
	} {
		_, err := parseUpstreamPrices([]byte(bad))
		require.Error(t, err)
	}
}

func TestUpstreamPricingEligibility(t *testing.T) {
	a := UpstreamPriceAccount{Name: "Example", Type: AccountTypeAPIKey, BaseURL: " HTTPS://SourcesData.COM:443/v1 "}
	other := a
	other.BaseURL = "https://elsewhere.example/v1"
	alt := a
	alt.Name = "Other"
	adaptive := a
	adaptive.Platform = PlatformDeepseek
	adaptive.Protocol = APIProtocolAdaptive
	require.False(t, adaptive.matches(), "missing adaptive protocols use other domains")
	adaptive.ProtocolURLs = map[string]string{APIProtocolChatCompletions: a.BaseURL, APIProtocolAnthropic: a.BaseURL, APIProtocolResponses: a.BaseURL}
	require.True(t, adaptive.matches())
	mixed := a
	mixed.ProtocolURLs = map[string]string{"responses": other.BaseURL}
	for _, raw := range []string{"", "sourcesdata.com", "https://sourcesdata.com.example/v1", "https://othersourcesdata.com", "https://sourcesdata.com@other.example", "https://other.example/sourcesdata.com", "https://other.example@sourcesdata.com", "ftp://sourcesdata.com"} {
		require.False(t, supplierURL(raw), raw)
	}
	for _, raw := range []string{"https://sourcesdata.com/v1", "https://api.sourcesdata.com/v1", "https://deep.api.sourcesdata.com/v1", "https://API.SOURCESDATA.COM:443/v1."} {
		require.True(t, supplierURL(raw), raw)
	}
	state := UpstreamPricingState{UpstreamPricingSettings: UpstreamPricingSettings{Enabled: true, Mappings: map[int64]int64{3: 325, 4: 325, 5: -1, 8: 325, 9: 325}},
		Catalog: []UpstreamPriceGroup{{ID: 325, Name: "Example", Platform: "openai"}, {ID: 30, Name: "Other", Platform: "openai"}},
		Groups: []UpstreamLocalGroup{
			{ID: 1, Name: "example ", Platform: "openai", Accounts: []UpstreamPriceAccount{a, a}},
			{ID: 2, Name: "local", Platform: "openai", Accounts: []UpstreamPriceAccount{a}},
			{ID: 3, Name: "Example", Platform: "openai", Accounts: []UpstreamPriceAccount{a, other}},
			{ID: 4, Name: "Example", Platform: "openai"},
			{ID: 5, Name: "Example", Platform: "openai", Accounts: []UpstreamPriceAccount{a}},
			{ID: 6, Name: "Example", Platform: "openai", Accounts: []UpstreamPriceAccount{mixed}},
			{ID: 7, Name: "Example", Platform: "openai", Accounts: []UpstreamPriceAccount{a, alt}},
			{ID: 8, Name: "local", Platform: "openai", Accounts: []UpstreamPriceAccount{alt}},
			{ID: 9, Name: "Example", Platform: "openai", Accounts: []UpstreamPriceAccount{a}, ManualChannel: true},
			{ID: 10, Name: "Example", Platform: "anthropic", Accounts: []UpstreamPriceAccount{a}},
		}}
	require.Equal(t, map[int64][]int64{325: {1, 2, 8}}, state.Plan())
	require.Equal(t, "mixed", state.Groups[2].Reason)
	require.Equal(t, "ambiguous", state.Groups[6].Reason)
	single := UpstreamLocalGroup{Platform: "openai", Name: "unrelated", Accounts: []UpstreamPriceAccount{other}}
	single.Accounts[0].BaseURL = a.BaseURL
	single.Accounts[0].Name = "unrelated"
	id, reason := single.match(state.Catalog[:1])
	require.Equal(t, int64(325), id)
	require.Equal(t, "unique", reason)
	id, reason = single.match(state.Catalog)
	require.Zero(t, id)
	require.Equal(t, "unmatched", reason)
	encoded, err := json.Marshal(state)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "elsewhere.example")
	state.Enabled = false
	require.Empty(t, state.Plan())
}

type plazaTransport func(*http.Request) (*http.Response, error)

func (f plazaTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestUpstreamPricingPublicFetch(t *testing.T) {
	calls := 0
	transport := plazaTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, "GET", req.Method)
		require.Equal(t, "https://sourcesdata.com/api/v1/model-plaza", req.URL.String())
		require.Empty(t, req.Header.Get("Authorization"))
		require.Empty(t, req.Header.Get("Cookie"))
		if calls == 1 {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(samplePlaza))}, nil
		}
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"https://elsewhere.example/"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	groups, err := fetchUpstreamPrices(context.Background(), transport)
	require.NoError(t, err)
	require.Len(t, groups, 1)
	_, err = fetchUpstreamPrices(context.Background(), transport)
	require.Error(t, err)
	require.Equal(t, 2, calls)
}

func TestUpstreamPricingMonitorScope(t *testing.T) {
	original := ChannelMonitorV2Config{GroupIDs: []int64{1}, Platforms: []ChannelMonitorV2PlatformConfig{
		{Platform: "openai", Enabled: true, Models: []string{"original"}}, {Platform: "gemini", Enabled: true}},
		Upstream: []UpstreamMonitorGroup{{GroupID: 2, Platform: "openai", Models: []string{"model"}}, {GroupID: 3, Platform: "openai", Models: []string{"private"}}, {GroupID: 4, Platform: "gemini", Models: []string{"image"}}}}
	view := original
	view.includeUpstream(ChannelMonitorV2Filter{RestrictGroups: true, AllowedGroupIDs: []int64{2, 4}})
	require.Equal(t, []int64{1, 2, 4}, view.GroupIDs)
	require.Equal(t, []string{"original"}, view.Platforms[0].Models)
	require.Equal(t, []string{"model"}, view.Platforms[0].SyncedModels)
	require.Empty(t, view.Platforms[1].Models)
	require.Equal(t, []string{"image"}, view.Platforms[1].SyncedModels)
	require.Equal(t, []string{"original"}, original.Platforms[0].Models)
	require.Equal(t, []int64{1}, original.GroupIDs)
}

func TestUpstreamPricingAliasesAndManualIsolation(t *testing.T) {
	paid, raw := 0.0000007, 0.00001
	ch := Channel{ID: 1, Status: StatusActive, UpstreamPlazaID: 325, GroupIDs: []int64{10, 11},
		ModelPricing:         []ChannelModelPricing{{Platform: PlatformDeepseek, Models: []string{"deepseek-flash"}, InputPrice: &paid}},
		UpstreamBasePrices:   []ChannelModelPricing{{Platform: PlatformDeepseek, Models: []string{"deepseek-flash"}, InputPrice: &raw}},
		UpstreamBaseGroupIDs: []int64{10}}
	cs := &ChannelService{}
	ctx := context.Background()
	cs.cache.Store(populateChannelCache([]Channel{ch}, map[int64]string{10: PlatformDeepseek, 11: PlatformDeepseek}))
	for _, name := range []string{"deepseek-v4.1-flash", "deepseek-v4.1-flash-1017", "deepseek-v4.1-flash-1214"} {
		fixed := cs.GetChannelModelPricing(ctx, 10, name)
		require.NotNil(t, fixed)
		require.InDelta(t, raw, *fixed.InputPrice, 1e-15)
		require.Nil(t, cs.GetChannelModelPricing(ctx, 11, name))
	}
	require.Nil(t, cs.GetChannelModelPricing(ctx, 10, "deepseek-v4.1-flash-other"))
	manual := cs.GetChannelModelPricing(ctx, 11, "deepseek-flash")
	require.NotNil(t, manual)
	require.InDelta(t, paid, *manual.InputPrice, 1e-15)
}
