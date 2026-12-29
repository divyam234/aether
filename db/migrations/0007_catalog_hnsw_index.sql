-- +goose Up
-- +goose StatementBegin
-- Replace the untrained vchordrq (lists = []) index on catalog_items with pgvector HNSW.
-- vchordrq with empty lists and residual_quantization created on an empty table returns
-- identical degenerate results for every query; HNSW supports incremental inserts cleanly
-- with high recall and millisecond ANN queries.
SET LOCAL maintenance_work_mem = '512MB';
SET LOCAL max_parallel_maintenance_workers = 0;

DROP INDEX IF EXISTS /* TEMPLATE: schema */idx_catalog_items_vchordrq_768;

CREATE INDEX IF NOT EXISTS idx_catalog_items_hnsw_768
    ON /* TEMPLATE: schema */catalog_items
    USING hnsw ((embedding::halfvec(768)) halfvec_cosine_ops)
    WITH (m = 16, ef_construction = 64)
    WHERE dimensions = 768 AND embedding IS NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS /* TEMPLATE: schema */idx_catalog_items_hnsw_768;
-- +goose StatementEnd
