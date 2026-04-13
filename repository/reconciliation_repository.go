package repository

import (
	"context"
	"loan-disbursal-service/model"

	"gorm.io/gorm"
)

type ReconciliationRepository interface {
	Create(ctx context.Context, record *model.Reconciliation) error
	FindMismatches(ctx context.Context) ([]model.Reconciliation, error)
	FindByExternalReferenceID(ctx context.Context, refID string) (*model.Reconciliation, error)
}

type reconciliationRepository struct {
	db *gorm.DB
}

func NewReconciliationRepository(db *gorm.DB) ReconciliationRepository {
	return &reconciliationRepository{db: db}
}

func (r *reconciliationRepository) Create(ctx context.Context, record *model.Reconciliation) error {
	return r.db.WithContext(ctx).Create(record).Error
}

func (r *reconciliationRepository) FindMismatches(ctx context.Context) ([]model.Reconciliation, error) {
	var records []model.Reconciliation
	err := r.db.WithContext(ctx).Where("mismatch_flag = ?", true).Find(&records).Error
	return records, err
}

func (r *reconciliationRepository) FindByExternalReferenceID(ctx context.Context, refID string) (*model.Reconciliation, error) {
	var record model.Reconciliation
	err := r.db.WithContext(ctx).Where("external_reference_id = ?", refID).First(&record).Error
	if err != nil {
		return nil, err
	}
	return &record, nil
}
