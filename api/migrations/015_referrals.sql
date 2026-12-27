-- Only a successful INSERT can attribute an invite. Repeated sign-ins take
-- the ON CONFLICT UPDATE path and never create or replace a referral.
ALTER TABLE users ADD COLUMN signup_code text;
CREATE TABLE referrals (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  inviter_id uuid NOT NULL REFERENCES users,
  friend_id uuid NOT NULL UNIQUE REFERENCES users,
  created_at timestamptz NOT NULL DEFAULT now(),
  qualified_day_id uuid UNIQUE REFERENCES order_days,
  qualified_at timestamptz,
  food_cents bigint,
  inviter_points integer,
  CHECK (friend_id <> inviter_id),
  CHECK (num_nonnulls(qualified_day_id,qualified_at,food_cents,inviter_points) IN (0,4)),
  CHECK (food_cents > 3000 AND inviter_points IN (200,250,300))
);
CREATE INDEX referrals_inviter ON referrals(inviter_id,qualified_at);
ALTER TABLE referrals ENABLE ROW LEVEL SECURITY;
CREATE POLICY referral_read ON referrals FOR SELECT
  USING (inviter_id=md_actor() OR friend_id=md_actor() OR md_vendor());

ALTER TABLE points_ledger DROP CONSTRAINT points_ledger_reason_check,
  ADD COLUMN referral_id uuid REFERENCES referrals,
  ADD CONSTRAINT points_ledger_reason_check CHECK (reason IN ('earn','redeem','refund','adjust','referral')),
  ADD CHECK ((reason='referral') = (referral_id IS NOT NULL)),
  ADD CHECK (reason <> 'referral' OR (delta>0 AND order_day_id IS NULL));
CREATE UNIQUE INDEX referral_credit_once ON points_ledger(referral_id,user_id) WHERE referral_id IS NOT NULL;
CREATE POLICY protected_referral ON points_ledger AS RESTRICTIVE FOR INSERT
  WITH CHECK (reason <> 'referral');
CREATE POLICY immutable_referral ON points_ledger AS RESTRICTIVE FOR UPDATE
  USING (reason <> 'referral') WITH CHECK (reason <> 'referral');
CREATE POLICY retain_referral ON points_ledger AS RESTRICTIVE FOR DELETE USING (reason <> 'referral');

CREATE FUNCTION capture_referral() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER
SET search_path FROM CURRENT AS $$
BEGIN
  INSERT INTO referrals(inviter_id,friend_id)
    SELECT id,NEW.id FROM users WHERE loyalty_id=NEW.signup_code AND id<>NEW.id;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'Invalid referral code' USING ERRCODE='P1001';
  END IF;
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION capture_referral() FROM PUBLIC;
CREATE TRIGGER referral_signup AFTER INSERT ON users FOR EACH ROW
  WHEN (NEW.signup_code IS NOT NULL) EXECUTE FUNCTION capture_referral();

-- The same schedule supplies the customer-facing tier labels and payout.
CREATE FUNCTION referral_bonuses() RETURNS integer[] LANGUAGE sql IMMUTABLE AS $$
  SELECT ARRAY[200,250,300]
$$;

-- Serialize competing deliveries for a friend. The second statement sees
-- committed sibling deliveries even if this transaction had to wait.
CREATE FUNCTION credit_referral() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER
SET search_path FROM CURRENT AS $$
DECLARE
  invite referrals%ROWTYPE;
  food bigint;
  lifetime bigint;
  bonus integer;
  policy jsonb;
BEGIN
  SELECT r.* INTO invite FROM referrals r JOIN orders o ON o.user_id=r.friend_id
    WHERE o.id=NEW.order_id AND r.qualified_at IS NULL FOR UPDATE OF r;
  IF NOT FOUND THEN RETURN NEW; END IF;

  SELECT sum(items_cents) INTO food FROM order_days
    WHERE order_id=NEW.order_id AND status='delivered';
  IF food IS NULL OR food<=3000 THEN RETURN NEW; END IF;

  SELECT value->'loyalty' INTO policy FROM settings WHERE key='config';
  IF NOT coalesce((policy->>'enabled')::boolean,true) THEN RETURN NEW; END IF;
  SELECT coalesce(sum(delta),0) INTO lifetime FROM points_ledger
    WHERE user_id=invite.inviter_id AND reason='earn';
  -- Use the configured tier thresholds at qualification, including when
  -- the kitchen has never saved settings and runs on the default tiers.
  SELECT (referral_bonuses())[least(3,greatest(1,count(*)::int))] INTO bonus
    FROM jsonb_array_elements(coalesce(
      policy->'tiers',
      '[{"min_lifetime":0},{"min_lifetime":500},{"min_lifetime":1500}]'::jsonb)) tier
    WHERE (tier->>'min_lifetime')::bigint<=lifetime;

  UPDATE referrals SET qualified_day_id=NEW.id, qualified_at=clock_timestamp(),
    food_cents=food, inviter_points=bonus WHERE id=invite.id AND qualified_at IS NULL;
  IF FOUND THEN
    INSERT INTO points_ledger(user_id,delta,reason,referral_id,note) VALUES
      (invite.inviter_id,bonus,'referral',invite.id,'Friend qualified'),
      (invite.friend_id,100,'referral',invite.id,'Welcome bonus');
  END IF;
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION credit_referral() FROM PUBLIC;
CREATE TRIGGER referral_delivered AFTER UPDATE OF status ON order_days FOR EACH ROW
  WHEN (OLD.status='out_for_delivery' AND NEW.status='delivered') EXECUTE FUNCTION credit_referral();
