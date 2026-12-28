CREATE TABLE IF NOT EXISTS users (
  id          uuid PRIMARY KEY,
  email       text NOT NULL UNIQUE,
  pw_hash     text NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS sessions (
  token_hash  bytea PRIMARY KEY,
  user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at  timestamptz NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS reports (
  id             uuid PRIMARY KEY,
  owner_id       uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  status         text NOT NULL,
  status_detail  text NOT NULL DEFAULT '',
  file_name      text NOT NULL DEFAULT '',
  mime           text NOT NULL,
  size_bytes     integer NOT NULL,
  pages          integer NOT NULL DEFAULT 0,
  sex            text NOT NULL DEFAULT '',
  age            integer NOT NULL DEFAULT 0,
  file           bytea NOT NULL,
  sha256         text NOT NULL,
  keep           boolean NOT NULL DEFAULT false,
  confirmed_hash text NOT NULL DEFAULT '',
  created_at     timestamptz NOT NULL DEFAULT now(),
  confirmed_at   timestamptz
);
CREATE INDEX IF NOT EXISTS reports_owner_created ON reports (owner_id, created_at DESC);
CREATE TABLE IF NOT EXISTS observations (
  id         uuid PRIMARY KEY,
  owner_id   uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  report_id  uuid NOT NULL REFERENCES reports(id) ON DELETE CASCADE,
  position   integer NOT NULL,
  state      text NOT NULL DEFAULT 'proposed',
  data       jsonb NOT NULL
);
CREATE INDEX IF NOT EXISTS observations_owner_report ON observations (owner_id, report_id, position);
CREATE TABLE IF NOT EXISTS usage_daily (
  day   date NOT NULL,
  kind  text NOT NULL,
  n     integer NOT NULL DEFAULT 0,
  PRIMARY KEY (day, kind)
);
CREATE TABLE IF NOT EXISTS audit (
  id        bigserial PRIMARY KEY,
  at        timestamptz NOT NULL DEFAULT now(),
  owner_id  uuid,
  report_id uuid,
  event     text NOT NULL
);
