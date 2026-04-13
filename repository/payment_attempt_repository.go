package repository

import (
	"context"
	"loan-disbursal-service/model"

	"gorm.io/gorm"
)

type PaymentAttemptRepository interface {
	Create(ctx context.Context, attempt *model.PaymentAttempt) error
	FindByDisbursementID(ctx context.Context, disbursementID uint) ([]model.PaymentAttempt, error)
	UpdateStatus(ctx context.Context, id uint, status model.PaymentAttemptStatus, failureReason string) error
	SetExternalReferenceID(ctx context.Context, id uint, refID string) error
	FindByExternalReferenceID(ctx context.Context, refID string) (*model.PaymentAttempt, error)
	CountByDisbursementID(ctx context.Context, disbursementID uint) (int64, error)
	FindLastAttempt(ctx context.Context, disbursementID uint) (*model.PaymentAttempt, error)
}

type paymentAttemptRepository struct {
	db *gorm.DB
}

func NewPaymentAttemptRepository(db *gorm.DB) PaymentAttemptRepository {
	return &paymentAttemptRepository{db: db}
}

func (r *paymentAttemptRepository) Create(ctx context.Context, attempt *model.PaymentAttempt) error {
	return r.db.WithContext(ctx).Create(attempt).Error
}

func (r *paymentAttemptRepository) FindByDisbursementID(ctx context.Context, disbursementID uint) ([]model.PaymentAttempt, error) {
	var attempts []model.PaymentAttempt
	err := r.db.WithContext(ctx).Where("disbursement_id = ?", disbursementID).
		Order("attempt_number ASC").Find(&attempts).Error
	return attempts, err
}

func (r *paymentAttemptRepository) UpdateStatus(ctx context.Context, id uint, status model.PaymentAttemptStatus, failureReason string) error {
	updates := map[string]interface{}{
		"status": status,
	}
	if failureReason != "" {
		updates["failure_reason"] = failureReason
	}
	return r.db.WithContext(ctx).Model(&model.PaymentAttempt{}).Where("id = ?", id).Updates(updates).Error
}

func (r *paymentAttemptRepository) SetExternalReferenceID(ctx context.Context, id uint, refID string) error {
	return r.db.WithContext(ctx).Model(&model.PaymentAttempt{}).
		Where("id = ?", id).
		Update("external_reference_id", refID).Error
}

func (r *paymentAttemptRepository) FindByExternalReferenceID(ctx context.Context, refID string) (*model.PaymentAttempt, error) {
	var attempt model.PaymentAttempt
	err := r.db.WithContext(ctx).Where("external_reference_id = ?", refID).First(&attempt).Error
	if err != nil {
		return nil, err
	}
	return &attempt, nil
}

func (r *paymentAttemptRepository) CountByDisbursementID(ctx context.Context, disbursementID uint) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.PaymentAttempt{}).
		Where("disbursement_id = ?", disbursementID).Count(&count).Error
	return count, err
}

func (r *paymentAttemptRepository) FindLastAttempt(ctx context.Context, disbursementID uint) (*model.PaymentAttempt, error) {
	var attempt model.PaymentAttempt
	err := r.db.WithContext(ctx).
		Where("disbursement_id = ?", disbursementID).
		Order("attempt_number DESC").
		First(&attempt).Error
	if err != nil {
		return nil, err
	}
	return &attempt, nil
}
