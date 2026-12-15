//go:build integration || welfareintegration

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestReferralPaidActivityAndReplay(t *testing.T) {
	ctx := t.Context()
	owner, friend := newWelfareFixture(t), newWelfareFixture(t)
	db := owner.db
	client := welfareEntClient(owner)
	sr := NewSettingRepository(client)
	config := map[string]string{
		"affiliate_enabled": "true", "affiliate_login_days": "2", "affiliate_activity_reward": "3.5",
		"affiliate_admin_recharge_enabled": "true", "affiliate_rebate_freeze_hours": "0", "affiliate_rebate_rate": "1",
		"affiliate_rebate_duration_days": "0", "affiliate_rebate_per_invitee_cap": "0",
	}
	for k := range config {
		var old string
		err := db.QueryRow("SELECT value FROM settings WHERE key=$1", k).Scan(&old)
		t.Cleanup(func() {
			if err == nil {
				require.NoError(t, sr.Set(context.Background(), k, old))
			} else {
				_, e := db.Exec("DELETE FROM settings WHERE key=$1", k)
				require.NoError(t, e)
			}
		})
	}
	require.NoError(t, sr.SetMultiple(ctx, config))
	settings := service.NewSettingService(sr, nil)
	aff := service.NewAffiliateService(NewAffiliateRepository(client, db), settings, nil, nil)
	a, err := aff.EnsureUserAffiliate(ctx, owner.uid)
	require.NoError(t, err)
	b, err := aff.EnsureUserAffiliate(ctx, friend.uid)
	require.NoError(t, err)
	require.Error(t, aff.BindInviterByCode(ctx, friend.uid, b.AffCode))
	require.NoError(t, aff.BindInviterByCode(ctx, friend.uid, a.AffCode))
	require.Error(t, aff.BindInviterByCode(ctx, owner.uid, b.AffCode))
	receipts := NewRedeemCodeRepository(client)
	users := NewUserRepository(client, db)
	admin := service.NewAdminService(nil, users, nil, nil, nil, nil, receipts, nil, nil, nil, nil, nil, nil, client, settings, nil, nil, nil, nil, aff, nil, nil, nil, nil, nil)
	redeem := service.NewRedeemService(receipts, users, nil, nil, nil, client, nil, aff)
	check := func(expected float64) {
		t.Helper()
		var balance, history, quota float64
		require.NoError(t, db.QueryRow("SELECT balance, aff_history_quota, aff_quota FROM users JOIN user_affiliates ON id=user_id WHERE id=$1", owner.uid).Scan(&balance, &history, &quota))
		require.InDelta(t, expected, balance, 1e-8)
		require.InDelta(t, expected, history, 1e-8)
		require.Zero(t, quota)
	}
	for _, source := range []string{"gift", "paid"} {
		_, err = admin.UpdateUserBalance(ctx, friend.uid, 100, "add", "test", source)
		require.NoError(t, err)
		if source == "paid" {
			check(1)
		} else {
			check(0)
		}
		code := welfareTestCode(t, friend, receipts, source, 50)
		_, err = redeem.Redeem(ctx, friend.uid, code.Code)
		require.NoError(t, err)
		_, err = redeem.Redeem(ctx, friend.uid, code.Code)
		require.Error(t, err)
		if source == "paid" {
			check(1.5)
		} else {
			check(0)
		}
	}
	_, err = admin.UpdateUserBalance(ctx, friend.uid, 10, "subtract", "test", "gift")
	require.NoError(t, err)
	require.NoError(t, sr.Set(ctx, "affiliate_admin_recharge_enabled", "false"))
	_, err = admin.UpdateUserBalance(ctx, friend.uid, 100, "add", "test", "paid")
	require.NoError(t, err)
	check(1.5)
	var key, account int64
	require.NoError(t, db.QueryRow("INSERT INTO api_keys(user_id,name,key) VALUES($1,'test',$2) RETURNING id", friend.uid, friend.prefix).Scan(&key))
	require.NoError(t, db.QueryRow("INSERT INTO accounts(name,platform,type) VALUES($1,'openai','apikey') RETURNING id", friend.prefix).Scan(&account))
	t.Cleanup(func() {
		for _, q := range []string{"DELETE FROM usage_logs WHERE api_key_id=$1", "DELETE FROM api_keys WHERE id=$1"} {
			_, e := db.Exec(q, key)
			require.NoError(t, e)
		}
		_, e := db.Exec("DELETE FROM accounts WHERE id=$1", account)
		require.NoError(t, e)
	})
	login := func(hour int) {
		_, e := db.Exec("UPDATE users SET last_login_at=date_trunc('day',now())+interval '1 day'+make_interval(hours=>$1) WHERE id=$2", hour, friend.uid)
		require.NoError(t, e)
	}
	spend := func(cost float64) {
		_, e := db.Exec("INSERT INTO usage_logs(user_id,api_key_id,account_id,model,actual_cost,request_id) VALUES($1,$2,$3,'test',$4,$5)", friend.uid, key, account, cost, fmt.Sprint(time.Now().UnixNano()))
		require.NoError(t, e)
	}
	login(1)
	login(2)
	spend(0)
	check(1.5)
	spend(1)
	check(1.5)
	login(25)
	check(5)
	login(49)
	spend(1)
	check(5)
	detail, err := aff.GetAffiliateDetail(ctx, owner.uid)
	require.NoError(t, err)
	require.Len(t, detail.Invitees, 1)
	require.True(t, detail.Invitees[0].Rewarded)
	require.Equal(t, 2, detail.Invitees[0].LoginDays)
	require.Equal(t, 5.0, detail.Invitees[0].TotalRebate)
	require.ErrorIs(t, aff.LinkInviter(ctx, friend.uid, a.AffCode), service.ErrAffiliateAlreadyBound)
	records, _, err := NewAffiliateRepository(client, db).ListAffiliateRebateRecords(ctx, service.AffiliateRecordFilter{Page: 1, PageSize: 100})
	require.NoError(t, err)
	var sources []string
	for _, row := range records {
		if row.InviterID == owner.uid {
			sources = append(sources, row.RewardSource)
		}
	}
	require.ElementsMatch(t, []string{"activity", "code", "admin"}, sources)
	// Reverse the order: two qualifying login dates, then concurrent usage events.
	other := newWelfareFixture(t)
	require.NoError(t, aff.LinkInviter(ctx, other.uid, a.AffCode))
	for _, hour := range []int{1, 25} {
		_, e := db.Exec("UPDATE users SET last_login_at=date_trunc('day',now())+interval '1 day'+make_interval(hours=>$1) WHERE id=$2", hour, other.uid)
		require.NoError(t, e)
	}
	check(5)
	var otherKey int64
	require.NoError(t, db.QueryRow("INSERT INTO api_keys(user_id,name,key) VALUES($1,'test',$2) RETURNING id", other.uid, other.prefix).Scan(&otherKey))
	t.Cleanup(func() {
		for _, q := range []string{"DELETE FROM usage_logs WHERE api_key_id=$1", "DELETE FROM api_keys WHERE id=$1"} {
			_, e := db.Exec(q, otherKey)
			require.NoError(t, e)
		}
	})
	results := make(chan error, 4)
	for i := range 4 {
		go func() {
			_, e := db.Exec("INSERT INTO usage_logs(user_id,api_key_id,account_id,model,actual_cost,request_id) VALUES($1,$2,$3,'test',1,$4)", other.uid, otherKey, account, fmt.Sprintf("%s-%d", other.prefix, i))
			results <- e
		}()
	}
	for range 4 {
		require.NoError(t, <-results)
	}
	check(8.5)
	require.NoError(t, sr.Set(ctx, "affiliate_rebate_freeze_hours", "12"))
	frozen := welfareTestCode(t, friend, receipts, service.BalanceSourcePaid, 100)
	_, err = redeem.Redeem(ctx, friend.uid, frozen.Code)
	require.NoError(t, err)
	detail, err = aff.GetAffiliateDetail(ctx, owner.uid)
	require.NoError(t, err)
	require.Equal(t, 1.0, detail.AffFrozenQuota)
	require.Equal(t, 9.5, detail.AffHistoryQuota)
	require.Zero(t, detail.AffQuota)

}

func TestFollowingUniformGroupRates(t *testing.T) {
	db := welfareTestDB(t)
	tx, err := db.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	var group, a, b int64
	require.NoError(t, tx.QueryRow("INSERT INTO groups(name) VALUES($1) RETURNING id", fmt.Sprintf("rate-%d", time.Now().UnixNano())).Scan(&group))
	for _, id := range []*int64{&a, &b} {
		require.NoError(t, tx.QueryRow("INSERT INTO accounts(name,type,platform,rate_multiplier) VALUES('test','apikey','openai',2) RETURNING id").Scan(id))
		_, err = tx.Exec("INSERT INTO account_groups(group_id,account_id) VALUES($1,$2)", group, *id)
		require.NoError(t, err)
	}
	check := func(q string, id int64, expected float64) {
		t.Helper()
		_, e := tx.Exec(q, id)
		require.NoError(t, e)
		var price float64
		require.NoError(t, tx.QueryRow("SELECT rate_multiplier FROM groups WHERE id=$1", group).Scan(&price))
		require.InDelta(t, expected, price, 1e-8)
	}
	check("UPDATE groups SET account_rate_mode='fixed',account_rate_markup=0.25 WHERE id=$1", group, 2.25)
	check("UPDATE accounts SET rate_multiplier=3 WHERE id=$1", a, 2.25)
	check("UPDATE accounts SET rate_multiplier=3 WHERE id=$1", b, 3.25)
	check("UPDATE groups SET account_rate_mode='percent',account_rate_markup=10 WHERE id=$1", group, 3.3)
	check("UPDATE accounts SET rate_multiplier=4 WHERE id=$1", b, 3.3)
	check("UPDATE accounts SET deleted_at=now() WHERE id=$1", a, 4.4)
	check("DELETE FROM account_groups WHERE account_id=$1", b, 4.4)
	check("UPDATE groups SET account_rate_mode='manual',rate_multiplier=1.2345 WHERE id=$1", group, 1.2345)
	check("UPDATE accounts SET deleted_at=NULL WHERE id=$1", a, 1.2345)
}

func TestFollowingAdminEditAndReload(t *testing.T) {
	db := welfareTestDB(t)
	ctx := t.Context()
	client := welfareEntClient(&welfareFixture{db: db})
	repo := NewAdminGroupRepository(client, db)
	admin := service.NewAdminService(nil, nil, repo, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, client, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	var gid, aid int64
	require.NoError(t, db.QueryRow("INSERT INTO groups(name) VALUES($1) RETURNING id", fmt.Sprintf("follow-%d", time.Now().UnixNano())).Scan(&gid))
	t.Cleanup(func() {
		_, e := db.Exec("DELETE FROM scheduler_outbox WHERE group_id=$1", gid)
		require.NoError(t, e)
		_, e = db.Exec("DELETE FROM groups WHERE id=$1", gid)
		require.NoError(t, e)
		_, e = db.Exec("DELETE FROM accounts WHERE id=$1", aid)
		require.NoError(t, e)
	})
	mode, markup := "percent", 15.0
	edit := &service.UpdateGroupInput{AccountRateMode: &mode, AccountRateMarkup: &markup}
	_, err := admin.UpdateGroup(ctx, gid, edit)
	require.ErrorContains(t, err, "same rate")
	require.NoError(t, db.QueryRow("INSERT INTO accounts(name,type,platform,rate_multiplier) VALUES('edit','apikey','anthropic',2) RETURNING id").Scan(&aid))
	_, err = db.Exec("INSERT INTO account_groups(group_id,account_id) VALUES($1,$2)", gid, aid)
	require.NoError(t, err)
	result, err := admin.UpdateGroup(ctx, gid, edit)
	require.NoError(t, err)
	require.Equal(t, 2.3, result.RateMultiplier)
	_, err = db.Exec("UPDATE accounts SET rate_multiplier=1.2 WHERE id=$1", aid)
	require.NoError(t, err)
	current, err := admin.GetGroup(ctx, gid)
	require.NoError(t, err)
	require.NotNil(t, current.AccountRateBase)
	require.Equal(t, 1.2, *current.AccountRateBase)
	require.Equal(t, 1.38, current.RateMultiplier)
	require.Equal(t, mode, current.AccountRateMode)
	require.Equal(t, markup, current.AccountRateMarkup)
}
