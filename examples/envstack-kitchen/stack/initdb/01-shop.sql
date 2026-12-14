CREATE TABLE orders (
  id bigint PRIMARY KEY,
  item text NOT NULL,
  placed_at timestamptz NOT NULL DEFAULT now()
);
