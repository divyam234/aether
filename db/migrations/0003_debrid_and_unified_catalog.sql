-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS /* TEMPLATE: schema */debrid_accounts (
    id                UUID PRIMARY KEY,
    provider          TEXT NOT NULL CHECK (provider IN (
        'realdebrid', 'torbox', 'alldebrid', 'premiumize',
        'debridlink', 'offcloud', 'easydebrid'
    )),
    label             TEXT NOT NULL,
    api_key_encrypted BYTEA NOT NULL,
    key_preview         TEXT NOT NULL DEFAULT '',
    proxy_url_encrypted BYTEA,
    proxy_preview       TEXT NOT NULL DEFAULT '',
    priority            INTEGER NOT NULL DEFAULT 100,
    enabled           BOOLEAN NOT NULL DEFAULT TRUE,
    account_status    TEXT,
    account_username  TEXT,
    expires_at        TIMESTAMPTZ,
    last_checked_at   TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_debrid_accounts_enabled_priority
    ON /* TEMPLATE: schema */debrid_accounts(enabled, priority ASC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS /* TEMPLATE: schema */debrid_accounts;
-- +goose StatementEnd
