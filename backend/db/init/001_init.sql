CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- USERS (persistent profile + elo)
CREATE TABLE IF NOT EXISTS users (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  username TEXT NOT NULL UNIQUE,
  email TEXT UNIQUE,


  external_auth_id TEXT UNIQUE,

  elo INTEGER NOT NULL DEFAULT 1000,

  avatar_url TEXT,
  last_seen_at TIMESTAMPTZ,

  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Auto-update users.updated_at on UPDATE
CREATE OR REPLACE FUNCTION set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
  NEW.updated_at = now();
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_users_updated_at ON users;
CREATE TRIGGER trg_users_updated_at
BEFORE UPDATE ON users
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();


-- TERM DEFINITIONS
CREATE TABLE IF NOT EXISTS term_definitions (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

  term_key TEXT UNIQUE,

  name TEXT NOT NULL UNIQUE,
  rarity TEXT,

  -- Keep canonical base stats + moves here
  base_stats JSONB NOT NULL DEFAULT '{}'::jsonb,
  moves JSONB NOT NULL DEFAULT '[]'::jsonb,

  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);


-- OWNED TERMS (per-user instances)
CREATE TABLE IF NOT EXISTS owned_terms (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  term_definition_id UUID NOT NULL REFERENCES term_definitions(id),

  nickname TEXT,

  level INTEGER NOT NULL DEFAULT 1,
  xp INTEGER NOT NULL DEFAULT 0,

  current_hp INTEGER NOT NULL DEFAULT 0,
  max_hp INTEGER NOT NULL DEFAULT 0,
  power INTEGER NOT NULL DEFAULT 0,

  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

  CONSTRAINT owned_terms_level_check CHECK (level >= 1),
  CONSTRAINT owned_terms_xp_check CHECK (xp >= 0),
  CONSTRAINT owned_terms_hp_check CHECK (current_hp >= 0 AND max_hp >= 0 AND current_hp <= max_hp),
  CONSTRAINT owned_terms_power_check CHECK (power >= 0),

  CONSTRAINT owned_terms_user_term_unique UNIQUE (user_id, term_definition_id)
);

CREATE INDEX IF NOT EXISTS idx_owned_terms_user_id ON owned_terms(user_id);


-- ITEM DEFINITIONS (catalog)
CREATE TABLE IF NOT EXISTS item_definitions (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

  item_key TEXT NOT NULL UNIQUE,

  name TEXT NOT NULL UNIQUE,
  description TEXT,

  category TEXT,
  stack_limit INTEGER NOT NULL DEFAULT 999,
  usable_in_battle BOOLEAN NOT NULL DEFAULT false,
  usable_in_world BOOLEAN NOT NULL DEFAULT false,

  effect JSONB NOT NULL DEFAULT '{}'::jsonb,

  meta JSONB NOT NULL DEFAULT '{}'::jsonb,

  CONSTRAINT item_stack_limit_check CHECK (stack_limit >= 1)
);


-- inventory (per-user quantities) + updatedAt tracking
CREATE TABLE IF NOT EXISTS inventories (
  user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE OR REPLACE FUNCTION create_inventory_for_user()
RETURNS TRIGGER AS $$
BEGIN
  INSERT INTO inventories (user_id) VALUES (NEW.id)
  ON CONFLICT (user_id) DO NOTHING;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_users_create_inventory ON users;
CREATE TRIGGER trg_users_create_inventory
AFTER INSERT ON users
FOR EACH ROW
EXECUTE FUNCTION create_inventory_for_user();

CREATE TABLE IF NOT EXISTS inventory_items (
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  item_definition_id UUID NOT NULL REFERENCES item_definitions(id),
  quantity INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (user_id, item_definition_id),
  CONSTRAINT inventory_quantity_check CHECK (quantity >= 0)
);

CREATE INDEX IF NOT EXISTS idx_inventory_items_user_id ON inventory_items(user_id);

-- Touch inventories.updated_at whenever inventory changes
CREATE OR REPLACE FUNCTION touch_inventory_updated_at()
RETURNS TRIGGER AS $$
DECLARE
  uid UUID;
BEGIN
  uid := COALESCE(NEW.user_id, OLD.user_id);

  INSERT INTO inventories (user_id, updated_at)
  VALUES (uid, now())
  ON CONFLICT (user_id) DO UPDATE SET updated_at = EXCLUDED.updated_at;

  RETURN COALESCE(NEW, OLD);
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_inventory_items_touch ON inventory_items;
CREATE TRIGGER trg_inventory_items_touch
AFTER INSERT OR UPDATE OR DELETE ON inventory_items
FOR EACH ROW
EXECUTE FUNCTION touch_inventory_updated_at();

--completed battle history (active battle state stays in Redis)
CREATE TABLE IF NOT EXISTS battles (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  player_a UUID NOT NULL REFERENCES users(id),
  player_b UUID NOT NULL REFERENCES users(id),
  winner UUID REFERENCES users(id),

  completed_at TIMESTAMPTZ NOT NULL DEFAULT now(),

  meta JSONB NOT NULL DEFAULT '{}'::jsonb
);

CREATE INDEX IF NOT EXISTS idx_battles_completed_at ON battles(completed_at);
CREATE INDEX IF NOT EXISTS idx_battles_player_a ON battles(player_a);
CREATE INDEX IF NOT EXISTS idx_battles_player_b ON battles(player_b);