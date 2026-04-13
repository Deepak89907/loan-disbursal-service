package model

import (
	"time"
)

type AccountBalance struct {
	ID         uint      `json:"id" gorm:"primaryKey;autoIncrement"`
	CustomerID string    `json:"customer_id" gorm:"uniqueIndex;not null"`
	Balance    float64   `json:"balance" gorm:"not null;default:0"`
	HeldAmount float64   `json:"held_amount" gorm:"not null;default:0"`
	Currency   string    `json:"currency" gorm:"type:varchar(3);default:'INR';not null"`
	CreatedAt  time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt  time.Time `json:"updated_at" gorm:"autoUpdateTime"`
}

func (AccountBalance) TableName() string {
	return "account_balances"
}

func (a *AccountBalance) AvailableBalance() float64 {
	return a.Balance - a.HeldAmount
}
