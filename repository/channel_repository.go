package repository

import (
	"context"
	"loan-disbursal-service/model"

	"gorm.io/gorm"
)

type ChannelRepository interface {
	FindAll(ctx context.Context) ([]model.Channel, error)
	FindActiveByMaxLimit(ctx context.Context, amount float64) ([]model.Channel, error)
	FindByName(ctx context.Context, name string) (*model.Channel, error)
	UpdateSuccessRate(ctx context.Context, id uint, rate float64) error
}

type channelRepository struct {
	db *gorm.DB
}

func NewChannelRepository(db *gorm.DB) ChannelRepository {
	return &channelRepository{db: db}
}

func (r *channelRepository) FindAll(ctx context.Context) ([]model.Channel, error) {
	var channels []model.Channel
	err := r.db.WithContext(ctx).Find(&channels).Error
	return channels, err
}

func (r *channelRepository) FindActiveByMaxLimit(ctx context.Context, amount float64) ([]model.Channel, error) {
	var channels []model.Channel
	err := r.db.WithContext(ctx).
		Where("is_active = ? AND max_limit >= ?", true, amount).
		Order("success_rate DESC, cost ASC").
		Find(&channels).Error
	return channels, err
}

func (r *channelRepository) FindByName(ctx context.Context, name string) (*model.Channel, error) {
	var channel model.Channel
	err := r.db.WithContext(ctx).Where("name = ?", name).First(&channel).Error
	if err != nil {
		return nil, err
	}
	return &channel, nil
}

func (r *channelRepository) UpdateSuccessRate(ctx context.Context, id uint, rate float64) error {
	return r.db.WithContext(ctx).Model(&model.Channel{}).
		Where("id = ?", id).
		Update("success_rate", rate).Error
}
