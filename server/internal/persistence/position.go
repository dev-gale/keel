package persistence

type Position struct {
	SoftAuditBase
	Code   string `json:"code"`
	Name   string `json:"name"`
	Sort   int    `json:"sort"`
	Status string `json:"status"`
}

func (Position) TableName() string { return "sys_positions" }
