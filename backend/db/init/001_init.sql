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

-- deterministic dev seed data for battle MVP
INSERT INTO users (id, username, email, elo, external_auth_id)
VALUES
  ('11111111-1111-1111-1111-111111111111', 'kelvin_dev', 'kelvin@dev.local', 1200, 'dev-kelvin'),
  ('22222222-2222-2222-2222-222222222222', 'andy_dev', 'andy@dev.local', 1200, 'dev-andy')
ON CONFLICT (id) DO NOTHING;

-- Canonicalize renamed term keys on existing DBs before upsert-by-id below.
DO $$
BEGIN
  IF EXISTS (
    SELECT 1
    FROM term_definitions
    WHERE id = 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa6'::uuid
      AND term_key = 'redis'
  ) THEN
    IF EXISTS (
      SELECT 1
      FROM term_definitions
      WHERE term_key = 'recursion'
        AND id <> 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa6'::uuid
    ) THEN
      DELETE FROM owned_terms ot
      USING term_definitions td
      WHERE ot.term_definition_id = td.id
        AND td.term_key = 'recursion'
        AND td.id <> 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa6'::uuid
        AND EXISTS (
          SELECT 1
          FROM owned_terms keep
          WHERE keep.user_id = ot.user_id
            AND keep.term_definition_id = 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa6'::uuid
        );

      UPDATE owned_terms
      SET term_definition_id = 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa6'::uuid
      WHERE term_definition_id IN (
        SELECT id
        FROM term_definitions
        WHERE term_key = 'recursion'
          AND id <> 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa6'::uuid
      );

      DELETE FROM term_definitions
      WHERE term_key = 'recursion'
        AND id <> 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa6'::uuid;
    END IF;

    UPDATE term_definitions
    SET term_key = 'recursion',
        name = 'Recursion'
    WHERE id = 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa6'::uuid;
  END IF;

  IF EXISTS (
    SELECT 1
    FROM term_definitions
    WHERE id = 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaa10'::uuid
      AND term_key = 'recursion'
  ) THEN
    IF EXISTS (
      SELECT 1
      FROM term_definitions
      WHERE term_key = 'gemini'
        AND id <> 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaa10'::uuid
    ) THEN
      DELETE FROM owned_terms ot
      USING term_definitions td
      WHERE ot.term_definition_id = td.id
        AND td.term_key = 'gemini'
        AND td.id <> 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaa10'::uuid
        AND EXISTS (
          SELECT 1
          FROM owned_terms keep
          WHERE keep.user_id = ot.user_id
            AND keep.term_definition_id = 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaa10'::uuid
        );

      UPDATE owned_terms
      SET term_definition_id = 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaa10'::uuid
      WHERE term_definition_id IN (
        SELECT id
        FROM term_definitions
        WHERE term_key = 'gemini'
          AND id <> 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaa10'::uuid
      );

      DELETE FROM term_definitions
      WHERE term_key = 'gemini'
        AND id <> 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaa10'::uuid;
    END IF;

    UPDATE term_definitions
    SET term_key = 'gemini',
        name = 'Gemini'
    WHERE id = 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaa10'::uuid;
  END IF;
END
$$;

INSERT INTO term_definitions (id, term_key, name, rarity, base_stats, moves)
VALUES
  (
    'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa1',
    'python',
    'Python',
    'COMMON',
    '{"hp": 112, "power": 45}'::jsonb,
    '[
      {"moveId":"indent-strike","name":"Venom Script","power":34,"accuracy":100,"pp":30},
      {"moveId":"duck-typing","name":"Exponential Runtime","power":42,"accuracy":95,"pp":20},
      {"moveId":"pip-blast","name":"Clean Syntax","power":38,"accuracy":100,"pp":25},
      {"moveId":"lambda-burst","name":"Indent Restore","power":50,"accuracy":85,"pp":15}
    ]'::jsonb
  ),
  (
    'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2',
    'git',
    'Git',
    'COMMON',
    '{"hp": 108, "power": 48}'::jsonb,
    '[
      {"moveId":"commit-cut","name":"Commit Cut","power":36,"accuracy":100,"pp":25},
      {"moveId":"rebase-rush","name":"Hard Reset","power":44,"accuracy":92,"pp":18},
      {"moveId":"merge-smash","name":"Branch Slice","power":40,"accuracy":95,"pp":20},
      {"moveId":"stash-break","name":"Stash Recover","power":47,"accuracy":88,"pp":15}
    ]'::jsonb
  ),
  (
    'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa3',
    'docker',
    'Docker',
    'RARE',
    '{"hp": 120, "power": 43}'::jsonb,
    '[
      {"moveId":"container-crush","name":"Container Slam","power":35,"accuracy":100,"pp":28},
      {"moveId":"compose-wave","name":"Image Rebuild","power":41,"accuracy":96,"pp":22},
      {"moveId":"image-storm","name":"Port Punch","power":46,"accuracy":90,"pp":17},
      {"moveId":"layer-shield","name":"Daemon Drive","power":33,"accuracy":100,"pp":30}
    ]'::jsonb
  ),
  (
    'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa4',
    'react',
    'React',
    'COMMON',
    '{"hp": 110, "power": 46}'::jsonb,
    '[
      {"moveId":"jsx-jab","name":"Component Crash","power":35,"accuracy":100,"pp":30},
      {"moveId":"hook-slam","name":"Re-render Chain","power":43,"accuracy":93,"pp":18},
      {"moveId":"fiber-flash","name":"Virtual DOM Hit","power":40,"accuracy":95,"pp":22},
      {"moveId":"state-surge","name":"Hot Reload","power":49,"accuracy":87,"pp":15}
    ]'::jsonb
  ),
  (
    'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa5',
    'claude',
    'Claude',
    'LEGENDARY',
    '{"hp": 118, "power": 44}'::jsonb,
    '[
      {"moveId":"goroutine-gale","name":"Routine Draft","power":37,"accuracy":100,"pp":26},
      {"moveId":"channel-clash","name":"Polished Deliverable","power":45,"accuracy":91,"pp":18},
      {"moveId":"mutex-maul","name":"Calm Response","power":42,"accuracy":95,"pp":20},
      {"moveId":"pointer-pulse","name":"Instant Answer","power":48,"accuracy":89,"pp":16}
    ]'::jsonb
  ),
  (
    'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa6',
    'recursion',
    'Recursion',
    'COMMON',
    '{"hp": 106, "power": 47}'::jsonb,
    '[
      {"moveId":"cache-crash","name":"Self-Call","power":36,"accuracy":100,"pp":28},
      {"moveId":"pubsub-pulse","name":"Base Case Restore","power":44,"accuracy":93,"pp":18},
      {"moveId":"ttl-tornado","name":"Recursive Tap","power":41,"accuracy":95,"pp":20},
      {"moveId":"key-sweep","name":"Return Value","power":46,"accuracy":90,"pp":17}
    ]'::jsonb
  ),
  (
    'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa7',
    'chatgpt',
    'ChatGPT',
    'LEGENDARY',
    '{"hp": 124, "power": 50}'::jsonb,
    '[
      {"moveId":"prompt-burst","name":"Prompt Burst","power":40,"accuracy":95,"pp":18},
      {"moveId":"context-guard","name":"Hallucination Cannon","power":130,"accuracy":92,"pp":16},
      {"moveId":"token-nova","name":"Token Stream","power":48,"accuracy":88,"pp":14},
      {"moveId":"reasoning-wave","name":"Context Refresh","power":42,"accuracy":94,"pp":17}
    ]'::jsonb
  ),
  (
    'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa8',
    'cpp',
    'C++',
    'RARE',
    '{"hp": 116, "power": 49}'::jsonb,
    '[
      {"moveId":"pointer-pierce","name":"Hello World!","power":39,"accuracy":95,"pp":18},
      {"moveId":"template-burst","name":"Int Main","power":45,"accuracy":90,"pp":15},
      {"moveId":"memory-wall","name":"Pointer Strike","power":37,"accuracy":97,"pp":20},
      {"moveId":"compile-crash","name":"Using Namespace STD","power":43,"accuracy":92,"pp":16}
    ]'::jsonb
  ),
  (
    'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa9',
    'java',
    'Java',
    'COMMON',
    '{"hp": 114, "power": 46}'::jsonb,
    '[
      {"moveId":"jvm-beam","name":"Bytecode Blast","power":36,"accuracy":97,"pp":21},
      {"moveId":"bytecode-break","name":"JIT Amplifier","power":42,"accuracy":92,"pp":17},
      {"moveId":"spring-shield","name":"Class Cast","power":38,"accuracy":95,"pp":19},
      {"moveId":"thread-barrage","name":"Garbage Collection","power":41,"accuracy":93,"pp":18}
    ]'::jsonb
  ),
  (
    'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaa10',
    'gemini',
    'Gemini',
    'LEGENDARY',
    '{"hp": 126, "power": 52}'::jsonb,
    '[
      {"moveId":"base-case","name":"Data From Chrome","power":40,"accuracy":96,"pp":19},
      {"moveId":"call-stack","name":"Model Recovery","power":46,"accuracy":90,"pp":15},
      {"moveId":"infinite-echo","name":"Inference Pulse","power":50,"accuracy":86,"pp":13},
      {"moveId":"self-similar-strike","name":"Output Refinement","power":44,"accuracy":92,"pp":16}
    ]'::jsonb
  )
ON CONFLICT (id) DO UPDATE SET
  term_key = EXCLUDED.term_key,
  name = EXCLUDED.name,
  rarity = EXCLUDED.rarity,
  base_stats = EXCLUDED.base_stats,
  moves = EXCLUDED.moves;

INSERT INTO owned_terms (id, user_id, term_definition_id, nickname, level, xp, current_hp, max_hp, power)
VALUES
  ('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb001', '11111111-1111-1111-1111-111111111111', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa1', 'Py', 8, 0, 112, 112, 45),
  ('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb002', '11111111-1111-1111-1111-111111111111', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2', 'Gitty', 8, 0, 108, 108, 48),
  ('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb003', '11111111-1111-1111-1111-111111111111', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa3', 'Dock', 8, 0, 120, 120, 43),
  ('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb004', '22222222-2222-2222-2222-222222222222', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa4', 'Reacty', 8, 0, 110, 110, 46),
  ('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb005', '22222222-2222-2222-2222-222222222222', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa5', 'Claudey', 8, 0, 118, 118, 44),
  ('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb006', '22222222-2222-2222-2222-222222222222', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa6', 'Redi', 8, 0, 106, 106, 47)
ON CONFLICT (id) DO NOTHING;
