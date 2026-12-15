-- Balance continues to be the sole spendable amount. paid_balance is the
-- verified principal contained in balance + frozen_balance, never extra money.
-- Keep both accounting fields internal to settlement, outside public user DTOs.
ALTER TABLE users
    ADD COLUMN paid_balance numeric(20,8) NOT NULL DEFAULT 0 CHECK (paid_balance >= 0),
    ADD COLUMN paid_usage_total numeric(30,8) NOT NULL DEFAULT 0 CHECK (paid_usage_total >= 0);

-- Old usage logs did not prove a cash debit. Never retroactively grant or revoke
-- rewards. Clear unverified spend flags only for unfinished invitations.
DROP TRIGGER affiliate_usage ON usage_logs;
UPDATE affiliate_activity SET spent=false WHERE spent AND rewarded_at IS NULL;

-- Seed only provable remaining principal for users who can still participate.
-- Never count unknown or promotional opening balances as paid, or historical
-- spend toward the activity award. Compare with the current wallet ceiling.
WITH candidates AS (
    SELECT u.id FROM users u WHERE u.deleted_at IS NULL
      AND (u.created_at >= now()-interval '72 hours'
        OR EXISTS (SELECT 1 FROM affiliate_activity a WHERE a.invitee_id=u.id AND a.rewarded_at IS NULL))
), receipts AS (
    SELECT user_id, amount, created_at FROM paid_balance_credits
    UNION ALL
    SELECT o.user_id, greatest(o.amount-o.bonus_amount,0), o.paid_at
    FROM payment_orders o WHERE o.order_type='balance' AND o.status='COMPLETED'
      AND o.paid_at IS NOT NULL AND NOT EXISTS (
          SELECT 1 FROM redeem_codes r JOIN paid_balance_credits p ON p.redeem_code_id=r.id
          WHERE r.code=o.recharge_code AND p.user_id=o.user_id)
), funds AS (
    SELECT c.id, sum(r.amount) AS principal, min(r.created_at) AS since
    FROM candidates c JOIN receipts r ON r.user_id=c.id GROUP BY c.id
)
UPDATE users u SET paid_balance=greatest(0,least(u.balance+u.frozen_balance,
    f.principal
    - COALESCE((SELECT sum(round(l.actual_cost,8)) FROM usage_logs l
        WHERE l.user_id=f.id AND l.created_at>=f.since AND l.billing_type=0 AND l.actual_cost>0),0)
    + COALESCE((SELECT sum(r.value) FROM redeem_codes r WHERE r.used_by=f.id
        AND r.used_at>=f.since AND r.type IN ('balance','admin_balance') AND r.value<0),0)))
FROM funds f WHERE u.id=f.id;

-- Admin receipts are created after credit, redeem receipts before credit. The
-- deferred trigger runs once per immutable paid receipt at the end of either transaction.
CREATE FUNCTION wallet_add_paid_receipt() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE users SET paid_balance=least(paid_balance+NEW.amount,greatest(0,balance+frozen_balance))
    WHERE id=NEW.user_id AND deleted_at IS NULL;
    RETURN NULL;
END;
$$;
CREATE CONSTRAINT TRIGGER wallet_paid_receipt AFTER INSERT ON paid_balance_credits
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION wallet_add_paid_receipt();

-- Balance corrections also reduce the available principal when necessary, but
-- only usage settlement statements increment paid_usage_total.
CREATE FUNCTION wallet_clamp_principal() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.paid_balance:=least(NEW.paid_balance,greatest(0,NEW.balance+NEW.frozen_balance));
    RETURN NEW;
END;
$$;
CREATE TRIGGER wallet_clamp BEFORE UPDATE OF balance,frozen_balance,paid_balance ON users
    FOR EACH ROW WHEN (NEW.paid_balance>0) EXECUTE FUNCTION wallet_clamp_principal();

-- Spend the unverified/gift portion first. A hold moves money between available
-- and frozen balances. Only capture reduces the combined amount.
CREATE FUNCTION wallet_paid_part(principal numeric, funds numeric, cost numeric)
RETURNS numeric LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
    SELECT greatest(0, principal-greatest(0,round(funds-cost,8)))
$$;

-- One proof per invitation. Reuse the login/reward function and its transaction,
-- unique ledger entry and locking, without relying on asynchronous usage logs.
CREATE TABLE affiliate_paid_spend (
    user_id bigint PRIMARY KEY REFERENCES affiliate_activity(invitee_id) ON DELETE CASCADE,
    amount numeric(20,8) NOT NULL CHECK (amount>0),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TRIGGER affiliate_usage AFTER INSERT ON affiliate_paid_spend
    FOR EACH ROW EXECUTE FUNCTION affiliate_record_activity();

CREATE FUNCTION wallet_record_paid_usage() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO affiliate_paid_spend(user_id,amount)
    SELECT NEW.id,NEW.paid_usage_total-OLD.paid_usage_total
    FROM affiliate_activity a
    WHERE a.invitee_id=NEW.id AND a.rewarded_at IS NULL AND NOT a.spent
      AND a.bound_at<=statement_timestamp()
      AND EXISTS (SELECT 1 FROM settings WHERE key='affiliate_enabled' AND value='true')
    ON CONFLICT DO NOTHING;
    RETURN NULL;
END;
$$;
CREATE TRIGGER wallet_paid_usage AFTER UPDATE OF paid_usage_total ON users
    FOR EACH ROW WHEN (NEW.paid_usage_total>OLD.paid_usage_total)
    EXECUTE FUNCTION wallet_record_paid_usage();
