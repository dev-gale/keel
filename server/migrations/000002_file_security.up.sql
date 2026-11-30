ALTER TABLE sys_files
    ADD COLUMN scan_status VARCHAR(32) NOT NULL DEFAULT 'pending_scan',
    ADD COLUMN scan_engine VARCHAR(32) NOT NULL DEFAULT '',
    ADD COLUMN scan_signature_version VARCHAR(128) NOT NULL DEFAULT '',
    ADD COLUMN scanned_at TIMESTAMPTZ,
    ADD COLUMN scan_duration_ms BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN scan_result TEXT NOT NULL DEFAULT '',
    ADD COLUMN scan_error TEXT NOT NULL DEFAULT '',
    ADD COLUMN scan_attempts INT NOT NULL DEFAULT 0;

ALTER TABLE sys_files
    ADD CONSTRAINT chk_sys_files_scan_status
    CHECK (scan_status IN ('pending_scan', 'scanning', 'clean', 'infected', 'failed'));

CREATE INDEX idx_files_scan_queue ON sys_files (scan_status, updated_at)
    WHERE deleted_at IS NULL;
