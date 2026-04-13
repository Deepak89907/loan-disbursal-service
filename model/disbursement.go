package model

import (
	"time"
)

type DisbursementStatus string

const (
	StatusCreated    DisbursementStatus = "created"
	StatusProcessing DisbursementStatus = "processing"
	StatusSuccess    DisbursementStatus = "success"
	StatusFailed     DisbursementStatus = "failed"
	StatusRetrying   DisbursementStatus = "retrying"
	StatusUnknown    DisbursementStatus = "unknown"
)

type Disbursement struct {
	ID              uint               `json:"id" gorm:"primaryKey;autoIncrement"`
	LoanID          string             `json:"loan_id" gorm:"uniqueIndex;not null"`
	CustomerID      string             `json:"customer_id" gorm:"index;not null"`
	Amount          float64            `json:"amount" gorm:"not null"`
	AccountNumber   string             `json:"account_number" gorm:"not null"`
	IFSCCode        string             `json:"ifsc_code" gorm:"not null"`
	CustomerName    string             `json:"customer_name" gorm:"not null"`
	Status          DisbursementStatus `json:"status" gorm:"type:varchar(20);default:'created';not null"`
	SelectedChannel string             `json:"selected_channel" gorm:"type:varchar(20)"`
	RetryCount      int                `json:"retry_count" gorm:"default:0"`
	CreatedAt       time.Time          `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt       time.Time          `json:"updated_at" gorm:"autoUpdateTime"`

	PaymentAttempts []PaymentAttempt `json:"payment_attempts,omitempty" gorm:"foreignKey:DisbursementID"`
}

func (Disbursement) TableName() string {
	return "disbursements"
}
