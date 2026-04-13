package model

import (
	"time"
)

type Reconciliation struct {
	ID                  uint      `json:"id" gorm:"primaryKey;autoIncrement"`
	ExternalReferenceID string    `json:"external_reference_id" gorm:"index;not null"`
	BankStatus          string    `json:"bank_status" gorm:"type:varchar(20);not null"`
	SystemStatus        string    `json:"system_status" gorm:"type:varchar(20);not null"`
	MismatchFlag        bool      `json:"mismatch_flag" gorm:"default:false"`
	CreatedAt           time.Time `json:"created_at" gorm:"autoCreateTime"`
}

func (Reconciliation) TableName() string {
	return "reconciliations"
}
