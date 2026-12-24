package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	UpstreamPriceDomain = "sourcesdata.com"
	upstreamPriceURL    = "https://" + UpstreamPriceDomain + "/api/v1/model-plaza"
	maxCatalogBytes     = 8 << 20
)

// Only the public channel card is imported. Reference prices, tool charges and
// descriptions are independent of channel model billing. Only rate_multiplier
// sets the standard group rate, never a visitor's user_rate_multiplier.
type plazaPriceGroup struct {
	ID               int64    `json:"id"`
	Name             string   `json:"name"`
	Platform         string   `json:"platform"`
	Rate             *float64 `json:"rate_multiplier"`
	ImageIndependent bool     `json:"image_rate_independent"`
	ImageRate        *float64 `json:"image_rate_multiplier"`
	VideoIndependent bool     `json:"video_rate_independent"`
	VideoRate        *float64 `json:"video_rate_multiplier"`
	Models           []struct {
		Name        string               `json:"name"`
		Platform    string               `json:"platform"`
		Currency    string               `json:"pricing_currency"`
		Basis       string               `json:"long_context_basis"`
		Pricing     *ChannelModelPricing `json:"pricing"`
		TimePricing *ChannelTimePricing  `json:"time_pricing"`
	} `json:"models"`
}

// Prices is the published paid card for manual multipliers. BasePrices is
// the original card for local rates that already incorporate the supplier rate.
type UpstreamPriceGroup struct {
	ID         int64                 `json:"id"`
	Name       string                `json:"name"`
	Platform   string                `json:"platform"`
	Rate       float64               `json:"rate"`
	Prices     []ChannelModelPricing `json:"prices"`
	BasePrices []ChannelModelPricing `json:"base_prices,omitempty"`
}

func fetchUpstreamPrices(ctx context.Context, transport http.RoundTripper) ([]UpstreamPriceGroup, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, upstreamPriceURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", "zh-CN")
	req.Header.Set("User-Agent", "Sub2API/1.0 (Model Plaza pricing sync)")
	client := http.Client{
		Transport:     transport,
		Timeout:       20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("model plaza HTTP %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxCatalogBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxCatalogBytes {
		return nil, errors.New("model plaza response too large")
	}
	return parseUpstreamPrices(body)
}

func parseUpstreamPrices(body []byte) ([]UpstreamPriceGroup, error) {
	var envelope struct {
		Code *int `json:"code"`
		Data struct {
			Groups []plazaPriceGroup `json:"groups"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, err
	}
	if envelope.Code == nil || *envelope.Code != 0 || len(envelope.Data.Groups) == 0 {
		return nil, errors.New("empty or unsuccessful model plaza response")
	}
	result := make([]UpstreamPriceGroup, 0, len(envelope.Data.Groups))
	ids := make(map[int64]bool)
	for _, g := range envelope.Data.Groups {
		g.Name = strings.TrimSpace(g.Name)
		if g.ID <= 0 || ids[g.ID] || g.Name == "" || strings.ContainsRune(g.Name, 0) || g.Platform == "" || len(g.Models) == 0 || g.Rate == nil || *g.Rate < 0 {
			return nil, fmt.Errorf("invalid model plaza group %d", g.ID)
		}
		ids[g.ID] = true
		out := UpstreamPriceGroup{ID: g.ID, Name: g.Name, Platform: g.Platform, Rate: *g.Rate}
		seen := make(map[string]bool)
		for _, m := range g.Models {
			name := strings.TrimSpace(m.Name)
			key := normalizeChannelPricingModelName(name)
			if name == "" || seen[key] || strings.ContainsAny(name, "*\x00") || m.Platform != g.Platform || m.Pricing == nil ||
				(m.Basis != "" && m.Basis != "whole_request") {
				return nil, fmt.Errorf("invalid model in group %d", g.ID)
			}
			seen[key] = true
			p := m.Pricing
			p.ID, p.ChannelID, p.CreatedAt, p.UpdatedAt = 0, 0, time.Time{}, time.Time{}
			p.Models = []string{name}
			p.Platform = g.Platform
			p.SourceCurrency = strings.ToUpper(strings.TrimSpace(m.Currency))
			if p.SourceCurrency == "CREDIT" {
				p.SourceCurrency = ""
			}
			p.TimePricing = m.TimePricing
			if p.Intervals == nil {
				p.Intervals = []PricingInterval{}
			}
			rate := g.Rate
			switch p.BillingMode {
			case BillingModeToken:
				if p.InputPrice == nil || p.OutputPrice == nil {
					return nil, fmt.Errorf("incomplete token prices in group %d", g.ID)
				}
			case BillingModeImage:
				if g.ImageIndependent {
					rate = g.ImageRate
				}
			case BillingModeVideo:
				if g.VideoIndependent {
					rate = g.VideoRate
				}
			case BillingModePerRequest:
			default:
				return nil, fmt.Errorf("unsupported pricing mode in group %d", g.ID)
			}
			paid := p.Clone()
			if rate == nil || !scaleChannelUnitPrices(&paid, *rate) || !scaleChannelUnitPrices(p, 1) {
				return nil, fmt.Errorf("invalid price or multiplier in group %d", g.ID)
			}
			for i := range p.Intervals {
				if len([]rune(p.Intervals[i].TierLabel)) > 50 || strings.ContainsRune(p.Intervals[i].TierLabel, 0) {
					return nil, fmt.Errorf("invalid price tier in group %d", g.ID)
				}
				p.Intervals[i].SortOrder = i
				paid.Intervals[i].SortOrder = i
			}
			out.BasePrices = append(out.BasePrices, *p)
			out.Prices = append(out.Prices, paid)
		}
		if err := validatePricingEntries(out.Prices); err != nil {
			return nil, fmt.Errorf("validate group %d: %w", g.ID, err)
		}
		if err := validatePricingEntries(out.BasePrices); err != nil {
			return nil, fmt.Errorf("validate base prices in group %d: %w", g.ID, err)
		}
		result = append(result, out)
	}
	return result, nil
}
