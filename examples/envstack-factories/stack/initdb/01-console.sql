CREATE TABLE advertisers (
  id uuid PRIMARY KEY,
  name text NOT NULL UNIQUE,
  currency text NOT NULL DEFAULT 'USD',
  time_zone text NOT NULL
);

CREATE TABLE campaigns (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  advertiser_id uuid NOT NULL REFERENCES advertisers (id),
  name text NOT NULL,
  objective text NOT NULL CHECK (objective IN ('awareness', 'traffic', 'conversions')),
  daily_budget_cents bigint NOT NULL CHECK (daily_budget_cents BETWEEN 100 AND 1000000),
  start_date date NOT NULL,
  platforms text[] NOT NULL,
  status text NOT NULL DEFAULT 'active',
  version int NOT NULL DEFAULT 1
);

CREATE TABLE campaign_sync (
  campaign_id uuid NOT NULL REFERENCES campaigns (id),
  platform text NOT NULL,
  status text NOT NULL,
  version int NOT NULL DEFAULT 1,
  PRIMARY KEY (campaign_id, platform)
);
