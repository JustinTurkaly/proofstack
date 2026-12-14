-- The console's tables, with the kinds of rules infer reads: keys with and
-- without defaults, an enum type, checks on one column and on two, a short
-- varchar, a ref to a column that isn't the key, and a migration table.
CREATE TYPE tier AS ENUM ('standard', 'gold');

CREATE TABLE advertisers (
  id uuid PRIMARY KEY,
  name text NOT NULL UNIQUE,
  code varchar(3) NOT NULL,
  currency text NOT NULL CHECK (currency = 'USD'),
  tier tier NOT NULL,
  time_zone text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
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

CREATE TABLE media (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  seq bigint GENERATED ALWAYS AS IDENTITY,
  advertiser_id uuid NOT NULL REFERENCES advertisers (id),
  kind text NOT NULL CHECK (kind IN ('image', 'video')),
  width integer NOT NULL CHECK (width > 0),
  duration_seconds integer CHECK (duration_seconds BETWEEN 1 AND 600),
  meta jsonb NOT NULL,
  CHECK ((kind = 'video') = (duration_seconds IS NOT NULL))
);

CREATE TABLE campaign_sync (
  campaign_id uuid NOT NULL REFERENCES campaigns (id),
  platform text NOT NULL CHECK (platform IN ('social', 'search')),
  status text NOT NULL,
  synced boolean NOT NULL,
  PRIMARY KEY (campaign_id, platform)
);

CREATE TABLE users (
  email text PRIMARY KEY,
  name text NOT NULL
);

CREATE TABLE tokens (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  owner text NOT NULL REFERENCES users (email),
  hash bytea NOT NULL UNIQUE,
  expires_at timestamptz
);

CREATE TABLE schema_migrations (name text PRIMARY KEY);
