-- Existing explicit settings (including a disabled program) are preserved.
ALTER TABLE user_affiliate_ledger
    ADD COLUMN paid_receipt_id bigint REFERENCES paid_balance_credits(redeem_code_id) ON DELETE SET NULL,
    ADD COLUMN activity_reward boolean NOT NULL DEFAULT false;
CREATE UNIQUE INDEX affiliate_paid_receipt_once ON user_affiliate_ledger(paid_receipt_id)
    WHERE paid_receipt_id IS NOT NULL;
CREATE UNIQUE INDEX affiliate_activity_once ON user_affiliate_ledger(source_user_id)
    WHERE activity_reward;

CREATE TABLE affiliate_activity (
    invitee_id bigint PRIMARY KEY REFERENCES user_affiliates(user_id) ON DELETE CASCADE,
    bound_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    login_days integer NOT NULL DEFAULT 0,
    last_day date,
    spent boolean NOT NULL DEFAULT false,
    rewarded_at timestamptz
);
INSERT INTO affiliate_activity(invitee_id,bound_at) SELECT user_id,created_at FROM user_affiliates WHERE inviter_id IS NOT NULL;

CREATE FUNCTION affiliate_begin_tracking() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO affiliate_activity(invitee_id) VALUES(NEW.user_id) ON CONFLICT DO NOTHING;
    RETURN NULL;
END;
$$;
CREATE TRIGGER affiliate_bound AFTER INSERT OR UPDATE OF inviter_id ON user_affiliates
    FOR EACH ROW WHEN (NEW.inviter_id IS NOT NULL) EXECUTE FUNCTION affiliate_begin_tracking();

-- Post an already recorded accrual directly, without touching unrelated available
-- or frozen quota. Keep the same transfer snapshots as a manual withdrawal.
CREATE FUNCTION affiliate_credit_balance(owner_id bigint, reward numeric) RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    credit numeric;
BEGIN
    IF reward IS NULL OR reward <= 0 THEN RAISE EXCEPTION 'Invalid reward'; END IF;
    UPDATE users SET balance = balance + reward, updated_at = now()
        WHERE id = owner_id AND deleted_at IS NULL RETURNING balance INTO STRICT credit;
    INSERT INTO user_affiliate_ledger(user_id,action,amount,balance_after,aff_quota_after,
        aff_frozen_quota_after,aff_history_quota_after)
        SELECT user_id,'transfer',reward,credit,aff_quota,aff_frozen_quota,aff_history_quota
        FROM user_affiliates WHERE user_id = owner_id;
END;
$$;

-- The first positive billed usage and distinct successful login days may arrive
-- in either order. Lock the invitee's progress until both postings commit.
CREATE FUNCTION affiliate_record_activity() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    uid bigint;
    event_at timestamptz;
    login_day date;
    progress affiliate_activity%ROWTYPE;
    owner_id bigint;
    threshold integer;
    reward numeric(20,8);
BEGIN
    IF TG_TABLE_NAME = 'users' THEN
        uid := NEW.id;
        event_at := NEW.last_login_at;
        login_day := (event_at AT TIME ZONE 'Asia/Shanghai')::date;
    ELSE
        uid := NEW.user_id;
        event_at := NEW.created_at;
    END IF;
    SELECT * INTO progress FROM affiliate_activity
        WHERE invitee_id = uid AND rewarded_at IS NULL AND bound_at <= event_at
          AND (login_day IS NOT NULL OR NOT spent)
        FOR UPDATE;
    IF NOT FOUND OR NOT EXISTS (SELECT 1 FROM settings WHERE key='affiliate_enabled' AND value='true') THEN
        RETURN NULL;
    END IF;
    IF login_day IS NULL THEN
        progress.spent := true;
    ELSIF progress.last_day IS NULL OR login_day > progress.last_day THEN
        progress.login_days := progress.login_days + 1;
        progress.last_day := login_day;
    END IF;
    UPDATE affiliate_activity SET spent=progress.spent, login_days=progress.login_days,
        last_day=progress.last_day WHERE invitee_id=uid;
    IF NOT progress.spent THEN RETURN NULL; END IF;

    SELECT COALESCE((SELECT value::integer FROM settings WHERE key='affiliate_login_days'),7),
           COALESCE((SELECT value::numeric FROM settings WHERE key='affiliate_activity_reward'),0)
        INTO threshold,reward;
    IF threshold < 1 OR progress.login_days < threshold OR reward <= 0 THEN RETURN NULL; END IF;
    SELECT a.inviter_id INTO owner_id FROM user_affiliates a
        JOIN users u ON u.id=a.inviter_id AND u.deleted_at IS NULL
        WHERE a.user_id=uid AND a.inviter_id <> uid;
    IF owner_id IS NULL THEN RETURN NULL; END IF;
    UPDATE user_affiliates SET aff_history_quota=aff_history_quota+reward, updated_at=now()
        WHERE user_id=owner_id;
    INSERT INTO user_affiliate_ledger(user_id,action,amount,source_user_id,activity_reward)
        VALUES(owner_id,'accrue',reward,uid,true);
    PERFORM affiliate_credit_balance(owner_id,reward);
    UPDATE affiliate_activity SET rewarded_at=now() WHERE invitee_id=uid;
    RETURN NULL;
END;
$$;
CREATE TRIGGER affiliate_login AFTER UPDATE OF last_login_at ON users
    FOR EACH ROW WHEN (NEW.last_login_at IS NOT NULL AND OLD.last_login_at IS DISTINCT FROM NEW.last_login_at)
    EXECUTE FUNCTION affiliate_record_activity();
CREATE TRIGGER affiliate_usage AFTER INSERT ON usage_logs
    FOR EACH ROW WHEN (NEW.actual_cost > 0) EXECUTE FUNCTION affiliate_record_activity();
