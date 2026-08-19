CREATE TABLE IF NOT EXISTS courses (id text PRIMARY KEY, title text NOT NULL, audience text NOT NULL, retention_days integer NOT NULL);
CREATE TABLE IF NOT EXISTS packages (id text PRIMARY KEY, course_id text NOT NULL REFERENCES courses(id), status text NOT NULL, quota_bytes bigint NOT NULL, created_at timestamptz NOT NULL);
CREATE TABLE IF NOT EXISTS package_versions (id text PRIMARY KEY, package_id text NOT NULL REFERENCES packages(id), version text NOT NULL, size_bytes bigint NOT NULL, sha256 text NOT NULL, status text NOT NULL, UNIQUE(package_id, version));
CREATE TABLE IF NOT EXISTS claims (id text PRIMARY KEY, package_version_id text NOT NULL REFERENCES package_versions(id), user_id text NOT NULL, status text NOT NULL, bytes_used bigint NOT NULL, UNIQUE(package_version_id, user_id));
CREATE TABLE IF NOT EXISTS audits (id bigserial PRIMARY KEY, actor_id text NOT NULL, action text NOT NULL, target_id text NOT NULL, created_at timestamptz NOT NULL);
