DROP INDEX IF EXISTS idx_files_scan_queue;

ALTER TABLE sys_files DROP CONSTRAINT IF EXISTS chk_sys_files_scan_status;

ALTER TABLE sys_files
    DROP COLUMN IF EXISTS scan_attempts,
    DROP COLUMN IF EXISTS scan_error,
    DROP COLUMN IF EXISTS scan_result,
    DROP COLUMN IF EXISTS scan_duration_ms,
    DROP COLUMN IF EXISTS scanned_at,
    DROP COLUMN IF EXISTS scan_signature_version,
    DROP COLUMN IF EXISTS scan_engine,
    DROP COLUMN IF EXISTS scan_status;
