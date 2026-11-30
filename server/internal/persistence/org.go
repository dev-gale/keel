package persistence

type Org struct {
	SoftAuditBase
	ParentID *int64 `json:"parent_id"`
	Name     string `json:"name"`
	Code     string `json:"code"`
	Sort     int    `json:"sort"`
	Status   string `json:"status"`
	Children []Org  `gorm:"-" json:"children,omitempty"`
}

func (Org) TableName() string { return "sys_orgs" }
