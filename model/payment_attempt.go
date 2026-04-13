package model

import (
	"time"
)

type PaymentAttemptStatus string

const (
	AttemptStatusPending PaymentAttemptStatus = "pending"
	AttemptStatusSent    PaymentAttemptStatus = "sent"
	AttemptStatusSuccess PaymentAttemptStatus = "success"
	AttemptStatusFailed  PaymentAttemptStatus = "failed"
	AttemptStatusUnknown PaymentAttemptStatus = "unknown"
)

type PaymentAttempt struct {
	ID                  uint                 `json:"id" gorm:"primaryKey;autoIncrement"`
	DisbursementID      uint                 `json:"disbursement_id" gorm:"index;not null"`
	Channel             string               `json:"channel" gorm:"type:varchar(20);not null"`
	Status              PaymentAttemptStatus  `json:"status" gorm:"type:varchar(20);default:'pending';not null"`
	AttemptNumber       int                  `json:"attempt_number" gorm:"not null"`
	ExternalReferenceID string               `json:"external_reference_id" gorm:"index"`
	FailureReason       string               `json:"failure_reason"`
	CreatedAt           time.Time            `json:"created_at" gorm:"autoCreateTime"`
}

func (PaymentAttempt) TableName() string {
	return "payment_attempts"
}
