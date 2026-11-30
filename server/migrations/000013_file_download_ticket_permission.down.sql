UPDATE sys_apis AS old
SET method = 'GET', path = '/api/v1/files/:id/download'
WHERE old.method = 'POST' AND old.path = '/api/v1/files/:id/download-ticket' AND old.deleted_at IS NULL
  AND NOT EXISTS (
    SELECT 1 FROM sys_apis AS target
    WHERE target.tenant_id = old.tenant_id AND target.method = 'GET'
      AND target.path = '/api/v1/files/:id/download' AND target.deleted_at IS NULL
  );
