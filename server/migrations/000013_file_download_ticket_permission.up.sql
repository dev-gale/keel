-- Keep the API IDs used by existing menu grants, including cloned tenant grants.
UPDATE sys_apis AS old
SET method = 'POST', path = '/api/v1/files/:id/download-ticket'
WHERE old.method = 'GET' AND old.path = '/api/v1/files/:id/download' AND old.deleted_at IS NULL
  AND NOT EXISTS (
    SELECT 1 FROM sys_apis AS target
    WHERE target.tenant_id = old.tenant_id AND target.method = 'POST'
      AND target.path = '/api/v1/files/:id/download-ticket' AND target.deleted_at IS NULL
  );
