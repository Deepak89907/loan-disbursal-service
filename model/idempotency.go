package model

import (
	"time"
)

type Idempotency struct {
	ID             uint      `json:"id" gorm:"primaryKey;autoIncrement"`
	IdempotencyKey string    `json:"idempotency_key" gorm:"uniqueIndex;not null"`
	DisbursementID uint      `json:"disbursement_id" gorm:"not null"`
	CreatedAt      time.Time `json:"created_at" gorm:"autoCreateTime"`
}

func (Idempotency) TableName() string {
	return "idempotency_keys"
}
