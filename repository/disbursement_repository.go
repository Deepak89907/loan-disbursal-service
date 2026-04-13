package repository

import (
	"context"
	"loan-disbursal-service/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type DisbursementRepository interface {
	Create(ctx context.Context, disbursement *model.Disbursement) error
	FindByID(ctx context.Context, id uint) (*model.Disbursement, error)
	FindByLoanID(ctx context.Context, loanID string) (*model.Disbursement, error)
	UpdateStatus(ctx context.Context, id uint, status model.DisbursementStatus, channel string) error
	IncrementRetryCount(ctx context.Context, id uint) error
	FindByStatusForProcessing(ctx context.Context, statuses []model.DisbursementStatus, limit int) ([]model.Disbursement, error)
	FindByIDForUpdate(ctx context.Context, tx *gorm.DB, id uint) (*model.Disbursement, error)
}

type disbursementRepository struct {
	db *gorm.DB
}

func NewDisbursementRepository(db *gorm.DB) DisbursementRepository {
	return &disbursementRepository{db: db}
}

func (r *disbursementRepository) Create(ctx context.Context, disbursement *model.Disbursement) error {
	return r.db.WithContext(ctx).Create(disbursement).Error
}

func (r *disbursementRepository) FindByID(ctx context.Context, id uint) (*model.Disbursement, error) {
	var d model.Disbursement
	err := r.db.WithContext(ctx).Preload("PaymentAttempts").First(&d, "id = ?", id).Error
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *disbursementRepository) FindByLoanID(ctx context.Context, loanID string) (*model.Disbursement, error) {
	var d model.Disbursement
	err := r.db.WithContext(ctx).Where("loan_id = ?", loanID).First(&d).Error
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *disbursementRepository) UpdateStatus(ctx context.Context, id uint, status model.DisbursementStatus, channel string) error {
	updates := map[string]interface{}{
		"status": status,
	}
	if channel != "" {
		updates["selected_channel"] = channel
	}
	return r.db.WithContext(ctx).Model(&model.Disbursement{}).Where("id = ?", id).Updates(updates).Error
}

func (r *disbursementRepository) IncrementRetryCount(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).Model(&model.Disbursement{}).
		Where("id = ?", id).
		Update("retry_count", gorm.Expr("retry_count + 1")).Error
}

func (r *disbursementRepository) FindByStatusForProcessing(ctx context.Context, statuses []model.DisbursementStatus, limit int) ([]model.Disbursement, error) {
	var disbursements []model.Disbursement
	err := r.db.WithContext(ctx).
		Where("status IN ?", statuses).
		Order("created_at ASC").
		Limit(limit).
		Find(&disbursements).Error
	return disbursements, err
}

func (r *disbursementRepository) FindByIDForUpdate(ctx context.Context, tx *gorm.DB, id uint) (*model.Disbursement, error) {
	var d model.Disbursement

	query := tx.WithContext(ctx)
	// SQLite doesn't support FOR UPDATE; only apply locking on databases that do
	if tx.Dialector.Name() != "sqlite" {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}

	if err := query.First(&d, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &d, nil
}
