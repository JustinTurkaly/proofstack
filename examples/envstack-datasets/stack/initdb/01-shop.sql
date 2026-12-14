CREATE TABLE customers (
  id uuid PRIMARY KEY,
  name text NOT NULL,
  email text NOT NULL UNIQUE,
  tier text NOT NULL DEFAULT 'basic'
);

CREATE TABLE orders (
  id uuid PRIMARY KEY,
  customer_id uuid NOT NULL REFERENCES customers (id),
  total_cents bigint NOT NULL CHECK (total_cents > 0),
  status text NOT NULL,
  placed_on date NOT NULL
);
