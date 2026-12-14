CREATE TYPE campaign_status AS ENUM ('draft', 'live', 'paused');

CREATE TABLE advertisers (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name text NOT NULL,
  currency text NOT NULL DEFAULT 'USD' CHECK (currency IN ('USD', 'EUR', 'GBP')),
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE campaigns (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  advertiser_id uuid NOT NULL REFERENCES advertisers (id),
  name text NOT NULL,
  status campaign_status NOT NULL DEFAULT 'draft',
  budget numeric(12, 2),
  tags text[]
);
