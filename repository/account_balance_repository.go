package repository

import (
	"context"
	"fmt"
	"loan-disbursal-service/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type AccountBalanceRepository interface {
	FindByCustomerID(ctx context.Context, customerID string) (*model.AccountBalance, error)
	Create(ctx context.Context, balance *model.AccountBalance) error
	// DeductWithinTx atomically deducts amount inside an existing transaction.
	// Uses SELECT FOR UPDATE to prevent concurrent deduction races.
	DeductWithinTx(ctx context.Context, tx *gorm.DB, customerID string, amount float64) error
	// ReverseDeductionWithinTx returns held funds back to available balance.
	ReverseDeductionWithinTx(ctx context.Context, tx *gorm.DB, customerID string, amount float64) error
	// CommitDeductionWithinTx finalizes a hold — removes from held and balance.
	CommitDeductionWithinTx(ctx context.Context, tx *gorm.DB, customerID string, amount float64) error
}

type accountBalanceRepository struct {
	db *gorm.DB
}

func NewAccountBalanceRepository(db *gorm.DB) AccountBalanceRepository {
	return &accountBalanceRepository{db: db}
}

func (r *accountBalanceRepository) FindByCustomerID(ctx context.Context, customerID string) (*model.AccountBalance, error) {
	var ab model.AccountBalance
	err := r.db.WithContext(ctx).Where("customer_id = ?", customerID).First(&ab).Error
	if err != nil {
		return nil, err
	}
	return &ab, nil
}

func (r *accountBalanceRepository) Create(ctx context.Context, balance *model.AccountBalance) error {
	return r.db.WithContext(ctx).Create(balance).Error
}

func (r *accountBalanceRepository) DeductWithinTx(ctx context.Context, tx *gorm.DB, customerID string, amount float64) error {
	var ab model.AccountBalance
	query := tx.WithContext(ctx)
	if tx.Dialector.Name() != "sqlite" {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := query.Where("customer_id = ?", customerID).First(&ab).Error
	if err != nil {
		return fmt.Errorf("account not found for customer %s: %w", customerID, err)
	}

	if ab.AvailableBalance() < amount {
		return fmt.Errorf("insufficient balance: available=%.2f required=%.2f", ab.AvailableBalance(), amount)
	}

	return tx.WithContext(ctx).
		Model(&model.AccountBalance{}).
		Where("customer_id = ?", customerID).
		Update("held_amount", gorm.Expr("held_amount + ?", amount)).Error
}

func (r *accountBalanceRepository) ReverseDeductionWithinTx(ctx context.Context, tx *gorm.DB, customerID string, amount float64) error {
	return tx.WithContext(ctx).
		Model(&model.AccountBalance{}).
		Where("customer_id = ?", customerID).
		Update("held_amount", gorm.Expr("held_amount - ?", amount)).Error
}

func (r *accountBalanceRepository) CommitDeductionWithinTx(ctx context.Context, tx *gorm.DB, customerID string, amount float64) error {
	return tx.WithContext(ctx).
		Model(&model.AccountBalance{}).
		Where("customer_id = ?", customerID).
		Updates(map[string]interface{}{
			"balance":     gorm.Expr("balance - ?", amount),
			"held_amount": gorm.Expr("held_amount - ?", amount),
		}).Error
}
