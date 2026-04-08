-- Seed data for local development.
-- Run with: cat scripts/seed.sql | docker exec -i fintech-postgres psql -U fintech -d bnpl
--
-- Passwords use pgcrypto's crypt() with gen_salt('bf', 10) — this produces
-- a real bcrypt hash (Blowfish, cost 10) that Go's bcrypt library can verify.
-- The 'bf' algorithm in pgcrypto is compatible with golang.org/x/crypto/bcrypt.
--
-- Dev credentials:
--   acme@example.com     / acme123
--   fashion@example.com  / fashion123

-- Merchants
INSERT INTO merchants (id, name, email, password) VALUES
  ('a1111111-1111-1111-1111-111111111111', 'Acme Electronics', 'acme@example.com',
    crypt('acme123', gen_salt('bf', 10))),
  ('b2222222-2222-2222-2222-222222222222', 'Fashion Forward', 'fashion@example.com',
    crypt('fashion123', gen_salt('bf', 10)))
ON CONFLICT (email) DO NOTHING;

-- Customers
INSERT INTO customers (id, name, email) VALUES
  ('c1111111-1111-1111-1111-111111111111', 'Alice Johnson', 'alice@example.com'),
  ('c2222222-2222-2222-2222-222222222222', 'Bob Smith', 'bob@example.com'),
  ('c3333333-3333-3333-3333-333333333333', 'Carol Williams', 'carol@example.com')
ON CONFLICT (email) DO NOTHING;

-- Order 1: Alice buys $120.00 from Acme, 4 installments
INSERT INTO orders (id, merchant_id, customer_id, total_cents, num_installments) VALUES
  ('d1111111-1111-1111-1111-111111111111', 'a1111111-1111-1111-1111-111111111111', 'c1111111-1111-1111-1111-111111111111', 12000, 4)
ON CONFLICT DO NOTHING;

INSERT INTO installments (id, order_id, installment_num, amount_cents, due_date) VALUES
  ('e1111111-1111-1111-1111-111111111111', 'd1111111-1111-1111-1111-111111111111', 1, 3000, CURRENT_DATE + INTERVAL '14 days'),
  ('e2222222-2222-2222-2222-222222222222', 'd1111111-1111-1111-1111-111111111111', 2, 3000, CURRENT_DATE + INTERVAL '28 days'),
  ('e3333333-3333-3333-3333-333333333333', 'd1111111-1111-1111-1111-111111111111', 3, 3000, CURRENT_DATE + INTERVAL '42 days'),
  ('e4444444-4444-4444-4444-444444444444', 'd1111111-1111-1111-1111-111111111111', 4, 3000, CURRENT_DATE + INTERVAL '56 days')
ON CONFLICT DO NOTHING;

-- Order 2: Bob buys $99.99 from Acme, 4 installments (tests odd-cent split)
INSERT INTO orders (id, merchant_id, customer_id, total_cents, num_installments) VALUES
  ('d2222222-2222-2222-2222-222222222222', 'a1111111-1111-1111-1111-111111111111', 'c2222222-2222-2222-2222-222222222222', 9999, 4)
ON CONFLICT DO NOTHING;

INSERT INTO installments (id, order_id, installment_num, amount_cents, due_date) VALUES
  ('f1111111-1111-1111-1111-111111111111', 'd2222222-2222-2222-2222-222222222222', 1, 2500, CURRENT_DATE + INTERVAL '14 days'),
  ('f2222222-2222-2222-2222-222222222222', 'd2222222-2222-2222-2222-222222222222', 2, 2500, CURRENT_DATE + INTERVAL '28 days'),
  ('f3333333-3333-3333-3333-333333333333', 'd2222222-2222-2222-2222-222222222222', 3, 2500, CURRENT_DATE + INTERVAL '42 days'),
  ('f4444444-4444-4444-4444-444444444444', 'd2222222-2222-2222-2222-222222222222', 4, 2499, CURRENT_DATE + INTERVAL '56 days')
ON CONFLICT DO NOTHING;

-- Order 3: Carol buys $50.00 from Fashion Forward, 2 installments (1st already paid)
INSERT INTO orders (id, merchant_id, customer_id, total_cents, num_installments) VALUES
  ('d3333333-3333-3333-3333-333333333333', 'b2222222-2222-2222-2222-222222222222', 'c3333333-3333-3333-3333-333333333333', 5000, 2)
ON CONFLICT DO NOTHING;

INSERT INTO installments (id, order_id, installment_num, amount_cents, due_date, status, paid_at) VALUES
  ('01111111-1111-1111-1111-111111111111', 'd3333333-3333-3333-3333-333333333333', 1, 2500, CURRENT_DATE - INTERVAL '7 days', 'paid', NOW() - INTERVAL '7 days'),
  ('02222222-2222-2222-2222-222222222222', 'd3333333-3333-3333-3333-333333333333', 2, 2500, CURRENT_DATE + INTERVAL '7 days', 'pending', NULL)
ON CONFLICT DO NOTHING;
