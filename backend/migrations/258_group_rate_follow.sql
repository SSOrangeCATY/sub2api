-- Keep the effective selling rate in the existing column used by every billing path.
ALTER TABLE groups
    ADD COLUMN account_rate_mode varchar(12) NOT NULL DEFAULT 'manual'
        CHECK (account_rate_mode IN ('manual','fixed','percent')),
    ADD COLUMN account_rate_markup numeric(12,4) NOT NULL DEFAULT 0
        CHECK (account_rate_markup >= 0 AND account_rate_markup < 100000000);

CREATE FUNCTION set_group_account_rate() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    low_rate numeric;
    high_rate numeric;
    price numeric;
BEGIN
    IF NEW.account_rate_mode = 'manual' THEN RETURN NEW; END IF;
    SELECT min(a.rate_multiplier), max(a.rate_multiplier) INTO low_rate, high_rate
    FROM account_groups ag JOIN accounts a ON a.id = ag.account_id
    WHERE ag.group_id = NEW.id AND a.deleted_at IS NULL;
    IF low_rate = high_rate THEN
        price := round(CASE NEW.account_rate_mode
            WHEN 'fixed' THEN low_rate + NEW.account_rate_markup
            ELSE low_rate * (1 + NEW.account_rate_markup / 100) END, 4);
    END IF;
    IF price IS NULL OR price <= 0 OR price >= 1000000 THEN
        IF OLD.account_rate_mode IS DISTINCT FROM NEW.account_rate_mode OR
           OLD.account_rate_markup IS DISTINCT FROM NEW.account_rate_markup THEN
            RAISE EXCEPTION 'Group requires a uniform account rate and a valid selling rate';
        END IF;
        NEW.rate_multiplier := OLD.rate_multiplier;
    ELSE
        NEW.rate_multiplier := price;
    END IF;
    IF NEW.rate_multiplier IS DISTINCT FROM OLD.rate_multiplier THEN
        NEW.updated_at := now();
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER group_account_rate BEFORE UPDATE OF account_rate_mode, account_rate_markup, rate_multiplier
    ON groups FOR EACH ROW EXECUTE FUNCTION set_group_account_rate();

-- Take group locks in a stable order. The BEFORE trigger re-reads all live members
-- after the lock, including concurrent commits, and ignores partial/mixed prices.
CREATE FUNCTION refresh_group_account_rates() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    affected bigint[];
    gid bigint;
BEGIN
    IF TG_TABLE_NAME = 'accounts' THEN
        SELECT array_agg(group_id) INTO affected FROM account_groups WHERE account_id = NEW.id;
    ELSIF TG_OP = 'DELETE' THEN
        affected := ARRAY[OLD.group_id];
    ELSIF TG_OP = 'INSERT' THEN
        affected := ARRAY[NEW.group_id];
    ELSE
        affected := ARRAY[OLD.group_id, NEW.group_id];
    END IF;
    FOR gid IN SELECT id FROM groups WHERE id = ANY(affected) AND deleted_at IS NULL
        AND account_rate_mode <> 'manual' ORDER BY id FOR NO KEY UPDATE
    LOOP
        UPDATE groups SET rate_multiplier = rate_multiplier WHERE id = gid;
    END LOOP;
    RETURN NULL;
END;
$$;
CREATE TRIGGER account_price_change AFTER UPDATE OF rate_multiplier, deleted_at ON accounts
    FOR EACH ROW WHEN (OLD.rate_multiplier IS DISTINCT FROM NEW.rate_multiplier
        OR OLD.deleted_at IS DISTINCT FROM NEW.deleted_at) EXECUTE FUNCTION refresh_group_account_rates();
CREATE TRIGGER account_group_price_change AFTER INSERT OR DELETE OR UPDATE OF group_id, account_id
    ON account_groups FOR EACH ROW EXECUTE FUNCTION refresh_group_account_rates();
