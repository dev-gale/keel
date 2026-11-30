-- Expand legacy parent-only branches, then add ancestors for every grant.
-- A branch with an explicit descendant already records a selection.
WITH RECURSIVE branches (tenant_id, role_id, root_id, menu_id) AS (
    SELECT rm.tenant_id, rm.role_id, rm.menu_id, rm.menu_id
    FROM sys_role_menus rm
    JOIN sys_roles r ON r.tenant_id = rm.tenant_id AND r.id = rm.role_id
    JOIN sys_menus m ON m.tenant_id = rm.tenant_id AND m.id = rm.menu_id
    WHERE r.deleted_at IS NULL AND m.deleted_at IS NULL
    UNION
    SELECT b.tenant_id, b.role_id, b.root_id, child.id
    FROM branches b
    JOIN sys_menus child ON child.tenant_id = b.tenant_id AND child.parent_id = b.menu_id
    WHERE child.deleted_at IS NULL
), legacy_parents AS (
    SELECT b.tenant_id, b.role_id, b.root_id
    FROM branches b
    LEFT JOIN sys_role_menus rm ON rm.tenant_id = b.tenant_id AND rm.role_id = b.role_id
        AND rm.menu_id = b.menu_id AND b.menu_id <> b.root_id
    GROUP BY b.tenant_id, b.role_id, b.root_id
    HAVING count(rm.menu_id) = 0
), selected AS (
    SELECT b.tenant_id, b.role_id, b.menu_id
    FROM branches b
    LEFT JOIN legacy_parents lp USING (tenant_id, role_id, root_id)
    WHERE b.menu_id = b.root_id OR lp.root_id IS NOT NULL
), grants (tenant_id, role_id, menu_id) AS (
    SELECT tenant_id, role_id, menu_id FROM selected
    UNION
    SELECT g.tenant_id, g.role_id, parent.id
    FROM grants g
    JOIN sys_menus m ON m.tenant_id = g.tenant_id AND m.id = g.menu_id
    JOIN sys_menus parent ON parent.tenant_id = g.tenant_id AND parent.id = m.parent_id
    WHERE parent.deleted_at IS NULL
)
INSERT INTO sys_role_menus (tenant_id, role_id, menu_id)
SELECT tenant_id, role_id, menu_id FROM grants
ON CONFLICT (tenant_id, role_id, menu_id) DO NOTHING;
