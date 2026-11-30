package persistence

type API struct {
	SoftAuditBase
	Method    string `json:"method"`
	Path      string `json:"path"`
	Name      string `json:"name"`
	GroupName string `json:"group_name"`
	Status    string `json:"status"`
}

func (API) TableName() string { return "sys_apis" }

type MenuAPI struct {
	TenantID int64 `gorm:"primaryKey"`
	MenuID   int64 `gorm:"primaryKey"`
	APIID    int64 `gorm:"primaryKey"`
}

func (MenuAPI) TableName() string { return "sys_menu_apis" }
