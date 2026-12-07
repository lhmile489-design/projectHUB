-- ProjectHub P0 schema. Structure authority: internal/store/migrations.
-- Field semantics and constraint rationale: docs/数据库设计.md.

CREATE TABLE IF NOT EXISTS schema_migrations (
    version INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    checksum TEXT NOT NULL,
    applied_at INTEGER NOT NULL
);

CREATE TABLE users (
    id INTEGER PRIMARY KEY,
    username TEXT NOT NULL,
    username_key TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL,
    role TEXT NOT NULL DEFAULT 'member' CHECK (role IN ('admin', 'member')),
    password_hash TEXT NOT NULL,
    must_change_password INTEGER NOT NULL DEFAULT 1 CHECK (must_change_password IN (0, 1)),
    disabled_at INTEGER,
    failed_logins INTEGER NOT NULL DEFAULT 0 CHECK (failed_logins >= 0),
    locked_until INTEGER,
    created_at INTEGER NOT NULL,
    created_by INTEGER REFERENCES users(id),
    updated_at INTEGER NOT NULL,
    updated_by INTEGER NOT NULL REFERENCES users(id),
    version INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE workspace (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    team_name TEXT NOT NULL,
    initialized_at INTEGER NOT NULL,
    version INTEGER NOT NULL DEFAULT 1,
    updated_at INTEGER NOT NULL,
    updated_by INTEGER NOT NULL REFERENCES users(id)
);

CREATE TABLE sessions (
    id INTEGER PRIMARY KEY,
    token_hash TEXT NOT NULL UNIQUE,
    user_id INTEGER NOT NULL REFERENCES users(id),
    created_at INTEGER NOT NULL,
    last_seen_at INTEGER NOT NULL,
    user_agent TEXT
);

CREATE INDEX ix_sessions_user ON sessions(user_id);

CREATE TABLE groups (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    name_key TEXT NOT NULL UNIQUE,
    sort_order INTEGER NOT NULL,
    created_at INTEGER NOT NULL,
    created_by INTEGER NOT NULL REFERENCES users(id),
    updated_at INTEGER NOT NULL,
    updated_by INTEGER NOT NULL REFERENCES users(id),
    version INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE projects (
    id INTEGER PRIMARY KEY,
    group_id INTEGER NOT NULL REFERENCES groups(id),
    owner_id INTEGER NOT NULL REFERENCES users(id),
    name TEXT NOT NULL,
    name_key TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'pending', 'blocked', 'paused', 'done')),
    progress INTEGER NOT NULL DEFAULT 0 CHECK (progress BETWEEN 0 AND 100),
    start_date TEXT CHECK (start_date IS NULL OR date(start_date) = start_date),
    due_date TEXT CHECK (due_date IS NULL OR date(due_date) = due_date),
    description TEXT,
    link TEXT CHECK (link IS NULL OR link LIKE 'http://%' OR link LIKE 'https://%'),
    tags TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(tags) AND json_type(tags) = 'array'),
    trashed_at INTEGER,
    trashed_by INTEGER REFERENCES users(id),
    created_at INTEGER NOT NULL,
    created_by INTEGER NOT NULL REFERENCES users(id),
    updated_at INTEGER NOT NULL,
    updated_by INTEGER NOT NULL REFERENCES users(id),
    version INTEGER NOT NULL DEFAULT 1,
    CHECK (start_date IS NULL OR due_date IS NULL OR due_date >= start_date),
    CHECK ((trashed_at IS NULL) = (trashed_by IS NULL))
);

CREATE UNIQUE INDEX ux_projects_name_active ON projects(name_key) WHERE trashed_at IS NULL;
CREATE INDEX ix_projects_group ON projects(group_id);
CREATE INDEX ix_projects_owner ON projects(owner_id);
CREATE INDEX ix_projects_trashed ON projects(trashed_at) WHERE trashed_at IS NOT NULL;

CREATE TABLE project_members (
    project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users(id),
    added_at INTEGER NOT NULL,
    added_by INTEGER NOT NULL,
    PRIMARY KEY (project_id, user_id)
);

CREATE INDEX ix_project_members_user ON project_members(user_id);

CREATE TABLE tasks (
    id INTEGER PRIMARY KEY,
    project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    description TEXT,
    assignee_id INTEGER REFERENCES users(id),
    due_date TEXT CHECK (due_date IS NULL OR date(due_date) = due_date),
    priority TEXT NOT NULL DEFAULT 'medium' CHECK (priority IN ('high', 'medium', 'low')),
    status TEXT NOT NULL DEFAULT 'todo' CHECK (status IN ('todo', 'doing', 'done')),
    completed_at INTEGER,
    completed_by INTEGER,
    created_at INTEGER NOT NULL,
    created_by INTEGER NOT NULL REFERENCES users(id),
    updated_at INTEGER NOT NULL,
    updated_by INTEGER NOT NULL REFERENCES users(id),
    version INTEGER NOT NULL DEFAULT 1,
    CHECK ((status = 'done') = (completed_at IS NOT NULL)),
    CHECK ((status = 'done') = (completed_by IS NOT NULL))
);

CREATE INDEX ix_tasks_project ON tasks(project_id, status);
CREATE INDEX ix_tasks_assignee ON tasks(assignee_id, status, due_date);
CREATE INDEX ix_tasks_due_open ON tasks(due_date) WHERE status <> 'done';

CREATE TABLE progress_logs (
    id INTEGER PRIMARY KEY,
    project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    author_id INTEGER NOT NULL REFERENCES users(id),
    kind TEXT NOT NULL DEFAULT 'note'
        CHECK (kind IN ('note', 'progress', 'blocker', 'decision')),
    body TEXT NOT NULL,
    created_at INTEGER NOT NULL
);

CREATE INDEX ix_progress_logs_project ON progress_logs(project_id, created_at DESC);

CREATE TABLE change_log (
    seq INTEGER PRIMARY KEY AUTOINCREMENT,
    entity TEXT NOT NULL
        CHECK (entity IN ('workspace', 'user', 'group', 'project', 'project_member', 'task', 'log', 'backup')),
    entity_id INTEGER NOT NULL,
    project_id INTEGER,
    op TEXT NOT NULL CHECK (op IN ('create', 'update', 'delete', 'trash', 'restore', 'purge')),
    version INTEGER,
    actor_id INTEGER,
    at INTEGER NOT NULL
);

CREATE INDEX ix_change_log_at ON change_log(at);

CREATE TABLE client_requests (
    request_id TEXT NOT NULL,
    user_id INTEGER NOT NULL,
    entity TEXT NOT NULL,
    entity_id INTEGER NOT NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (request_id, user_id)
);

CREATE INDEX ix_client_requests_created_at ON client_requests(created_at);

CREATE TABLE backup_runs (
    id INTEGER PRIMARY KEY,
    kind TEXT NOT NULL CHECK (kind IN ('auto', 'manual')),
    status TEXT NOT NULL CHECK (status IN ('ok', 'failed')),
    file_name TEXT UNIQUE,
    size_bytes INTEGER CHECK (size_bytes IS NULL OR size_bytes >= 0),
    error TEXT,
    started_at INTEGER NOT NULL,
    finished_at INTEGER NOT NULL,
    actor_id INTEGER,
    removed_at INTEGER,
    CHECK (
        (status = 'ok' AND file_name IS NOT NULL AND size_bytes IS NOT NULL AND error IS NULL)
        OR (status = 'failed' AND error IS NOT NULL)
    )
);
