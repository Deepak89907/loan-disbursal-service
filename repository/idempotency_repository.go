package repository

import (
	"context"
	"loan-disbursal-service/model"

	"gorm.io/gorm"
)

type IdempotencyRepository interface {
	Create(ctx context.Context, record *model.Idempotency) error
	FindByKey(ctx context.Context, key string) (*model.Idempotency, error)
}

type idempotencyRepository struct {
	db *gorm.DB
}

func NewIdempotencyRepository(db *gorm.DB) IdempotencyRepository {
	return &idempotencyRepository{db: db}
}

func (r *idempotencyRepository) Create(ctx context.Context, record *model.Idempotency) error {
	return r.db.WithContext(ctx).Create(record).Error
}

func (r *idempotencyRepository) FindByKey(ctx context.Context, key string) (*model.Idempotency, error) {
	var record model.Idempotency
	err := r.db.WithContext(ctx).Where("idempotency_key = ?", key).First(&record).Error
	if err != nil {
		return nil, err
	}
	return &record, nil
}
