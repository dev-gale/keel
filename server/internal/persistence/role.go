package persistence

type Role struct {
	SoftAuditBase
	Code      string `json:"code"`
	Name      string `json:"name"`
	DataScope string `json:"data_scope"`
	Status    string `json:"status"`
}

func (Role) TableName() string { return "sys_roles" }

type RoleMenu struct {
	TenantID int64 `gorm:"primaryKey"`
	RoleID   int64 `gorm:"primaryKey"`
	MenuID   int64 `gorm:"primaryKey"`
}

type RoleOrg struct {
	TenantID int64 `gorm:"primaryKey"`
	RoleID   int64 `gorm:"primaryKey"`
	OrgID    int64 `gorm:"primaryKey"`
}

func (RoleOrg) TableName() string { return "sys_role_orgs" }

func (RoleMenu) TableName() string { return "sys_role_menus" }
