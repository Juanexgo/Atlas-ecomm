-- Link Atlas users to an external identity provider. The provider-scoped user id
-- (the JWT `sub`) is stored here so federated sign-ins map to a single account.
ALTER TABLE users ADD COLUMN IF NOT EXISTS external_id TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_external_id ON users(external_id) WHERE external_id IS NOT NULL;
