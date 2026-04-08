-- The merchant API owns the 'merchant' schema.
-- All tables this service creates live here, not in 'public'.
--
-- Why separate schemas instead of separate databases?
-- Schema separation gives us a clear ownership boundary with lower operational cost:
--   - The seam is visible: if we ever split to separate DBs, we know exactly what to move.
--   - The merchant API has read-only access to public.* (BNPL engine tables) for auth and stats.
--   - The BNPL engine never touches merchant.* tables.
-- This enforces the "who owns what" rule without the complexity of syncing two databases.

CREATE SCHEMA IF NOT EXISTS merchant;

-- Future tables owned by the merchant API go here.
-- Examples: merchant.refresh_tokens, merchant.audit_log, merchant.notification_preferences
--
-- For Phase 2, auth uses public.merchants (created by the BNPL engine migration).
-- The merchant API only READs that table — it does not write to it.
-- Merchant creation is the BNPL engine's responsibility.
