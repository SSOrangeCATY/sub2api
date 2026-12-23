package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

func NewUpstreamPricingRepository(db *sql.DB) service.UpstreamPricingRepository {
	return &channelRepository{db: db}
}

func (r *channelRepository) UpstreamPricingDue(ctx context.Context) (enabled, due bool, err error) {
	err = r.db.QueryRowContext(ctx, `
        SELECT enabled, last_attempt IS NULL OR
               last_attempt < NOW() - CASE WHEN failed THEN INTERVAL '5 minutes' ELSE INTERVAL '1 hour' END
        FROM upstream_channel_pricing WHERE id = 1`).Scan(&enabled, &due)
	return
}

func readUpstreamState(ctx context.Context, db dbExec, lock bool) (*service.UpstreamPricingState, error) {
	var s service.UpstreamPricingState
	var mappings, catalog []byte
	query := `
        SELECT enabled, version, mappings, catalog, last_attempt, last_success, failed
        FROM upstream_channel_pricing WHERE id = 1`
	if lock {
		query += " FOR UPDATE"
	}
	if err := db.QueryRowContext(ctx, query).Scan(&s.Enabled, &s.Version, &mappings, &catalog, &s.LastAttempt, &s.LastSuccess, &s.Failed); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(mappings, &s.Mappings); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(catalog, &s.Catalog); err != nil {
		return nil, err
	}

	// Include disabled accounts and groups with no live accounts. Never select API
	// keys, proxies, or the full credentials document.
	rows, err := db.QueryContext(ctx, `
        SELECT g.id, g.name, g.platform, g.rate_multiplier,
               COALESCE(g.model_pricing NOT IN ('[]'::jsonb, 'null'::jsonb), false),
               c.id IS NOT NULL AND c.upstream_plaza_id IS NULL, COALESCE(c.upstream_plaza_id, 0),
               a.id, COALESCE(a.name, ''), COALESCE(a.type, ''), COALESCE(a.credentials->>'base_url', ''),
               COALESCE(a.platform, ''), COALESCE(a.credentials->>'api_protocol', ''),
               COALESCE(a.credentials->>'account_mode', ''), COALESCE(a.credentials->'api_base_urls', '{}'::jsonb)
        FROM groups g
        LEFT JOIN channel_groups cg ON cg.group_id = g.id
        LEFT JOIN channels c ON c.id = cg.channel_id
        LEFT JOIN account_groups ag ON ag.group_id = g.id
        LEFT JOIN accounts a ON a.id = ag.account_id AND a.deleted_at IS NULL
        WHERE g.deleted_at IS NULL AND g.status = 'active'
        ORDER BY g.id, a.id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	s.Groups = []service.UpstreamLocalGroup{}
	for rows.Next() {
		var g service.UpstreamLocalGroup
		var a service.UpstreamPriceAccount
		var accountID sql.NullInt64
		var urls []byte
		if err := rows.Scan(&g.ID, &g.Name, &g.Platform, &g.LocalRate, &g.HasOverrides, &g.ManualChannel, &g.CurrentID,
			&accountID, &a.Name, &a.Type, &a.BaseURL, &a.Platform, &a.Protocol, &a.Mode, &urls); err != nil {
			return nil, err
		}
		if len(s.Groups) == 0 || s.Groups[len(s.Groups)-1].ID != g.ID {
			s.Groups = append(s.Groups, g)
		}
		if accountID.Valid {
			if err := json.Unmarshal(urls, &a.ProtocolURLs); err != nil {
				a.Type = ""
			}
			group := &s.Groups[len(s.Groups)-1]
			group.Accounts = append(group.Accounts, a)
		}
	}
	return &s, rows.Err()
}

func (r *channelRepository) ReadUpstreamPricing(ctx context.Context) (*service.UpstreamPricingState, error) {
	s, err := readUpstreamState(ctx, r.db, false)
	if err != nil {
		return nil, err
	}
	s.Plan()
	return s, nil
}

// Serialize all writers on the settings row. HTTP fetches happen outside
// the transaction. An older request cannot overwrite a newer result.
func (r *channelRepository) ApplyUpstreamPricing(ctx context.Context, change service.UpstreamPricingChange) (*service.UpstreamPricingState, []int64, error) {
	var state *service.UpstreamPricingState
	var changed []int64
	err := r.runInTx(ctx, func(tx *sql.Tx) error {
		s, err := readUpstreamState(ctx, tx, true)
		if err != nil {
			return err
		}
		state = s
		previous := s.Catalog
		if change.Attempt != nil && (s.LastAttempt == nil || change.Attempt.After(*s.LastAttempt)) {
			s.LastAttempt = change.Attempt
			s.Failed = len(change.Catalog) == 0
			if !s.Failed {
				s.Catalog = change.Catalog
				s.LastSuccess = change.Attempt
			}
			raw, err := json.Marshal(s.Catalog)
			if err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, `UPDATE upstream_channel_pricing SET last_attempt=$1,last_success=$2,failed=$3,catalog=$4 WHERE id=1`, s.LastAttempt, s.LastSuccess, s.Failed, raw); err != nil {
				return err
			}
		}
		if cfg := change.Settings; cfg != nil {
			if cfg.Version != s.Version {
				return service.ErrUpstreamPricingConflict
			}
			if cfg.Enabled && s.NeedsRefresh() {
				return service.ErrUpstreamPricingInvalid
			}
			// Disabled groups are absent from the preview. Preserve exclusions
			// and mappings for when those groups are reactivated.
			mappings := s.Mappings
			for _, g := range s.Groups {
				id, provided := cfg.Mappings[g.ID]
				if !provided {
					continue
				}
				if id == 0 {
					delete(mappings, g.ID)
					continue
				}
				if id != -1 && s.Mappings[g.ID] != id && !slices.ContainsFunc(s.Catalog, func(u service.UpstreamPriceGroup) bool { return u.ID == id && u.Platform == g.Platform }) {
					return service.ErrUpstreamPricingInvalid
				}
				mappings[g.ID] = id
			}
			s.Enabled = cfg.Enabled
			s.Version++
			raw, err := json.Marshal(mappings)
			if err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, `UPDATE upstream_channel_pricing SET enabled=$1,mappings=$2,version=$3 WHERE id=1`, s.Enabled, raw, s.Version); err != nil {
				return err
			}
		}
		targets := s.Plan()
		changed, err = applyUpstreamChannels(ctx, tx, s, targets, previous)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return state, changed, nil
}

type upstreamChannel struct {
	id     int64
	status string
	groups []int64
}

func loadUpstreamChannels(ctx context.Context, tx *sql.Tx) (map[int64]upstreamChannel, error) {
	rows, err := tx.QueryContext(ctx, `
        SELECT upstream_plaza_id, id, status,
               ARRAY(SELECT group_id FROM channel_groups WHERE channel_id = channels.id ORDER BY group_id)
        FROM channels WHERE upstream_plaza_id IS NOT NULL ORDER BY id FOR UPDATE`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	channels := map[int64]upstreamChannel{}
	for rows.Next() {
		var c upstreamChannel
		var id int64
		if err := rows.Scan(&id, &c.id, &c.status, pq.Array(&c.groups)); err != nil {
			return nil, err
		}
		channels[id] = c
	}
	return channels, rows.Err()
}

// Name is unique across manual and automatic channels. A manual name collision
// must neither transfer ownership nor prevent unrelated groups from detaching.
func upstreamChannelName(ctx context.Context, tx *sql.Tx, p service.UpstreamPriceGroup, channelID int64) (string, error) {
	base := fmt.Sprintf("%s · #%d · %.45s", service.UpstreamPriceDomain, p.ID, p.Name)
	name := base
	for suffix := 2; ; suffix++ {
		var taken bool
		if err := tx.QueryRowContext(ctx,
			"SELECT EXISTS (SELECT 1 FROM channels WHERE name = $1 AND id <> $2)", name, channelID,
		).Scan(&taken); err != nil {
			return "", err
		}
		if !taken {
			return name, nil
		}
		name = fmt.Sprintf("%s (%d)", base, suffix)
	}
}

func applyUpstreamChannels(ctx context.Context, tx *sql.Tx, s *service.UpstreamPricingState, targets map[int64][]int64, previous []service.UpstreamPriceGroup) ([]int64, error) {
	channels, err := loadUpstreamChannels(ctx, tx)
	if err != nil {
		return nil, err
	}
	var changed []int64
	// Detach first so two groups can swap channels without violating the unique
	// channel_groups(group_id) constraint. Preserve IDs for historical usage.
	for id, c := range channels {
		if !slices.Equal(c.groups, targets[id]) {
			if _, err := tx.ExecContext(ctx, "DELETE FROM channel_groups WHERE channel_id=$1", c.id); err != nil {
				return nil, err
			}
			changed = append(changed, c.groups...)
		}
		if len(targets[id]) == 0 && c.status == service.StatusActive {
			if _, err := tx.ExecContext(ctx, "UPDATE channels SET status='disabled',updated_at=NOW() WHERE id=$1", c.id); err != nil {
				return nil, err
			}
		}
	}
	old := make(map[int64]service.UpstreamPriceGroup, len(previous))
	for _, p := range previous {
		old[p.ID] = p
	}
	scope := []service.UpstreamMonitorGroup{}
	for _, p := range s.Catalog {
		ids := targets[p.ID]
		if len(ids) == 0 {
			continue
		}
		c, exists := channels[p.ID]
		if !exists || c.status != service.StatusActive || !reflect.DeepEqual(old[p.ID], p) {
			name, err := upstreamChannelName(ctx, tx, p, c.id)
			if err != nil {
				return nil, err
			}
			if !exists {
				err = tx.QueryRowContext(ctx, `
                    INSERT INTO channels (name, upstream_plaza_id, status, billing_model_source)
                    VALUES ($1, $2, 'active', 'upstream') RETURNING id`, name, p.ID).Scan(&c.id)
			} else {
				_, err = tx.ExecContext(ctx, `UPDATE channels SET name=$1,status='active',updated_at=NOW() WHERE id=$2`, name, c.id)
			}
			if err != nil {
				return nil, err
			}
			// The repository assigns database IDs in place. Keep the snapshot clean.
			prices := make([]service.ChannelModelPricing, len(p.Prices))
			for i := range p.Prices {
				prices[i] = p.Prices[i].Clone()
			}
			if err := replaceModelPricingTx(ctx, tx, c.id, prices); err != nil {
				return nil, err
			}
			changed = append(changed, ids...)
		}
		if !slices.Equal(c.groups, ids) {
			if _, err := tx.ExecContext(ctx, `INSERT INTO channel_groups(channel_id,group_id) SELECT $1, unnest($2::bigint[])`, c.id, pq.Array(ids)); err != nil {
				return nil, err
			}
			changed = append(changed, ids...)
		}
		models := []string{}
		for _, price := range p.Prices {
			models = append(models, price.Models...)
		}
		for _, gid := range ids {
			scope = append(scope, service.UpstreamMonitorGroup{GroupID: gid, Platform: p.Platform, Models: models})
		}
	}
	for i := range s.Groups {
		g := &s.Groups[i]
		g.CurrentID = 0
		if s.Enabled {
			g.CurrentID = g.TargetID
		}
	}
	raw, err := json.Marshal(scope)
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE upstream_channel_pricing SET monitor_scope=$1 WHERE id=1 AND monitor_scope IS DISTINCT FROM $1::jsonb`, raw)
	return changed, err
}
