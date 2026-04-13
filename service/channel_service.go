package service

import (
	"context"
	"loan-disbursal-service/constants"
	"loan-disbursal-service/model"
	"loan-disbursal-service/repository"
	"loan-disbursal-service/utils"
)

type ChannelService interface {
	SelectChannel(ctx context.Context, amount float64, excludeChannels []string) (*model.Channel, error)
	GetAllChannels(ctx context.Context) ([]model.Channel, error)
}

type channelService struct {
	channelRepo repository.ChannelRepository
}

func NewChannelService(channelRepo repository.ChannelRepository) ChannelService {
	return &channelService{channelRepo: channelRepo}
}

func (s *channelService) SelectChannel(ctx context.Context, amount float64, excludeChannels []string) (*model.Channel, error) {
	logger := utils.GetLoggerFromContext(ctx)

	channels, err := s.channelRepo.FindActiveByMaxLimit(ctx, amount)
	if err != nil {
		logger.Error("failed to fetch channels", "error", err)
		return nil, err
	}

	excludeSet := make(map[string]bool, len(excludeChannels))
	for _, ch := range excludeChannels {
		excludeSet[ch] = true
	}

	for _, ch := range channels {
		if !excludeSet[ch.Name] {
			logger.Info("channel selected",
				"channel", ch.Name,
				"success_rate", ch.SuccessRate,
				"cost", ch.Cost,
			)
			return &ch, nil
		}
	}

	logger.Warn("no suitable channel found",
		"amount", amount,
		"excluded", excludeChannels,
	)
	return nil, constants.ErrNoActiveChannel
}

func (s *channelService) GetAllChannels(ctx context.Context) ([]model.Channel, error) {
	return s.channelRepo.FindAll(ctx)
}
