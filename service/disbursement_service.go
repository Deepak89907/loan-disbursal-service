package service

import (
	"context"
	"errors"
	"loan-disbursal-service/config"
	"loan-disbursal-service/constants"
	"loan-disbursal-service/metrics"
	"loan-disbursal-service/model"
	"loan-disbursal-service/repository"
	"loan-disbursal-service/utils"
	"strings"
	"time"

	"gorm.io/gorm"
)

type DisbursementService interface {
	CreateDisbursement(ctx context.Context, req model.CreateDisbursementRequest) (*model.Disbursement, error)
	GetDisbursement(ctx context.Context, id uint) (*model.DisbursementStatusResponse, error)
	RetryDisbursement(ctx context.Context, id uint) (*model.Disbursement, error)
	ProcessDisbursement(ctx context.Context, id uint) error
}

type disbursementService struct {
	db               *gorm.DB
	disbursementRepo repository.DisbursementRepository
	attemptRepo      repository.PaymentAttemptRepository
	idempotencyRepo  repository.IdempotencyRepository
	balanceRepo      repository.AccountBalanceRepository
	channelSvc       ChannelService
	gateway          PaymentGateway
	lockMgr          *DisbursementLockManager
}

func NewDisbursementService(
	db *gorm.DB,
	disbursementRepo repository.DisbursementRepository,
	attemptRepo repository.PaymentAttemptRepository,
	idempotencyRepo repository.IdempotencyRepository,
	balanceRepo repository.AccountBalanceRepository,
	channelSvc ChannelService,
	gateway PaymentGateway,
	lockMgr *DisbursementLockManager,
) DisbursementService {
	return &disbursementService{
		db:               db,
		disbursementRepo: disbursementRepo,
		attemptRepo:      attemptRepo,
		idempotencyRepo:  idempotencyRepo,
		balanceRepo:      balanceRepo,
		channelSvc:       channelSvc,
		gateway:          gateway,
		lockMgr:          lockMgr,
	}
}

func (s *disbursementService) CreateDisbursement(ctx context.Context, req model.CreateDisbursementRequest) (*model.Disbursement, error) {
	logger := utils.GetLoggerFromContext(ctx)

	existing, err := s.disbursementRepo.FindByLoanID(ctx, req.LoanID)
	if err == nil && existing != nil {
		logger.Info("duplicate loan_id detected, returning existing disbursement",
			"loan_id", req.LoanID,
			"disbursement_id", existing.ID,
		)
		return existing, nil
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		logger.Error("failed to check existing disbursement", "error", err)
		return nil, err
	}

	disbursement := &model.Disbursement{
		LoanID:        req.LoanID,
		CustomerID:    req.CustomerID,
		Amount:        req.Amount,
		AccountNumber: req.AccountNumber,
		IFSCCode:      req.IFSCCode,
		CustomerName:  req.CustomerName,
		Status:        model.StatusCreated,
	}

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(disbursement).Error; err != nil {
			return err
		}

		idempRecord := &model.Idempotency{
			IdempotencyKey: req.LoanID,
			DisbursementID: disbursement.ID,
		}
		return tx.Create(idempRecord).Error
	})

	if err != nil {
		if isUniqueViolation(err) {
			existing, findErr := s.disbursementRepo.FindByLoanID(ctx, req.LoanID)
			if findErr == nil && existing != nil {
				logger.Info("concurrent duplicate resolved, returning existing disbursement",
					"loan_id", req.LoanID,
				)
				return existing, nil
			}
		}
		logger.Error("failed to create disbursement", "error", err)
		return nil, err
	}

	metrics.DisbursementsCreated.Inc()
	metrics.ActiveDisbursements.WithLabelValues(string(model.StatusCreated)).Inc()

	logger.Info("disbursement created",
		"disbursement_id", disbursement.ID,
		"loan_id", req.LoanID,
		"amount", req.Amount,
	)

	return disbursement, nil
}

func (s *disbursementService) GetDisbursement(ctx context.Context, id uint) (*model.DisbursementStatusResponse, error) {
	logger := utils.GetLoggerFromContext(ctx)

	d, err := s.disbursementRepo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, constants.ErrDisbursementNotFound
		}
		logger.Error("failed to get disbursement", "error", err)
		return nil, err
	}

	attempts, err := s.attemptRepo.FindByDisbursementID(ctx, id)
	if err != nil {
		logger.Error("failed to get payment attempts", "error", err)
		return nil, err
	}

	return &model.DisbursementStatusResponse{
		Disbursement:    *d,
		PaymentAttempts: attempts,
	}, nil
}

func (s *disbursementService) RetryDisbursement(ctx context.Context, id uint) (*model.Disbursement, error) {
	logger := utils.GetLoggerFromContext(ctx)

	d, err := s.disbursementRepo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, constants.ErrDisbursementNotFound
		}
		return nil, err
	}

	if d.Status == model.StatusSuccess {
		logger.Warn("cannot retry: payment already succeeded", "disbursement_id", id)
		return d, constants.ErrPaymentAlreadySuccess
	}

	if d.Status == model.StatusProcessing {
		logger.Warn("cannot retry: payment is currently processing", "disbursement_id", id)
		return d, constants.ErrConcurrentProcessing
	}

	if d.Status != model.StatusFailed && d.Status != model.StatusUnknown {
		logger.Warn("cannot retry: invalid status for retry",
			"disbursement_id", id,
			"current_status", d.Status,
		)
		return d, constants.ErrRetryNotAllowed
	}

	if d.RetryCount >= config.Env.MaxRetryAttempts {
		logger.Warn("max retries exceeded", "disbursement_id", id, "retries", d.RetryCount)
		return d, constants.ErrMaxRetriesExceeded
	}

	if err := s.disbursementRepo.IncrementRetryCount(ctx, id); err != nil {
		return nil, err
	}

	if err := s.disbursementRepo.UpdateStatus(ctx, id, model.StatusRetrying, ""); err != nil {
		return nil, err
	}

	d.Status = model.StatusRetrying
	d.RetryCount++

	logger.Info("disbursement marked for retry",
		"disbursement_id", id,
		"retry_count", d.RetryCount,
	)

	return d, nil
}

func (s *disbursementService) ProcessDisbursement(ctx context.Context, id uint) error {
	logger := utils.GetLoggerFromContext(ctx)

	if !s.lockMgr.TryLock(id) {
		logger.Info("skipping: in-memory lock held by another goroutine", "disbursement_id", id)
		return nil
	}
	defer s.lockMgr.Unlock(id)

	var d *model.Disbursement
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var txErr error
		d, txErr = s.disbursementRepo.FindByIDForUpdate(ctx, tx, id)
		if txErr != nil {
			return txErr
		}

		if d.Status == model.StatusSuccess {
			logger.Info("skipping: already succeeded", "disbursement_id", id)
			return constants.ErrPaymentAlreadySuccess
		}

		if d.Status == model.StatusProcessing {
			logger.Info("skipping: already processing", "disbursement_id", id)
			return constants.ErrConcurrentProcessing
		}

		if err := s.balanceRepo.DeductWithinTx(ctx, tx, d.CustomerID, d.Amount); err != nil {
			logger.Error("balance deduction failed", "error", err)
			return err
		}

		d.Status = model.StatusProcessing
		metrics.ActiveDisbursements.WithLabelValues(string(model.StatusCreated)).Dec()
		metrics.ActiveDisbursements.WithLabelValues(string(model.StatusProcessing)).Inc()
		return tx.Model(d).Update("status", model.StatusProcessing).Error
	})

	if err != nil {
		if errors.Is(err, constants.ErrPaymentAlreadySuccess) || errors.Is(err, constants.ErrConcurrentProcessing) {
			return nil
		}
		logger.Error("failed to acquire lock / deduct balance", "error", err)
		return err
	}

	attempts, _ := s.attemptRepo.FindByDisbursementID(ctx, id)
	var failedChannels []string
	for _, a := range attempts {
		if a.Status == model.AttemptStatusFailed {
			failedChannels = append(failedChannels, a.Channel)
		}
	}

	channel, err := s.channelSvc.SelectChannel(ctx, d.Amount, failedChannels)
	if err != nil {
		s.rollbackBalanceHold(ctx, d)
		_ = s.disbursementRepo.UpdateStatus(ctx, id, model.StatusFailed, "")
		logger.Error("no channel available", "error", err)
		return err
	}

	attemptNum := len(attempts) + 1
	attempt := &model.PaymentAttempt{
		DisbursementID: id,
		Channel:        channel.Name,
		Status:         model.AttemptStatusPending,
		AttemptNumber:  attemptNum,
	}
	if err := s.attemptRepo.Create(ctx, attempt); err != nil {
		s.rollbackBalanceHold(ctx, d)
		_ = s.disbursementRepo.UpdateStatus(ctx, id, model.StatusFailed, "")
		return err
	}

	logger.Info("sending payment",
		"disbursement_id", id,
		"channel", channel.Name,
		"attempt", attemptNum,
	)

	_ = s.attemptRepo.UpdateStatus(ctx, attempt.ID, model.AttemptStatusSent, "")

	gatewayStart := time.Now()
	resp, gatewayErr := s.gateway.SendPayment(ctx, channel.Name, d.AccountNumber, d.IFSCCode, d.Amount, d.CustomerName)
	metrics.PaymentDuration.WithLabelValues(channel.Name).Observe(time.Since(gatewayStart).Seconds())

	if gatewayErr != nil {
		metrics.PaymentAttempts.WithLabelValues(channel.Name, "timeout").Inc()
		logger.Error("payment gateway error", "error", gatewayErr)
		_ = s.attemptRepo.UpdateStatus(ctx, attempt.ID, model.AttemptStatusUnknown, gatewayErr.Error())
		_ = s.disbursementRepo.UpdateStatus(ctx, id, model.StatusUnknown, channel.Name)
		return gatewayErr
	}

	_ = s.attemptRepo.SetExternalReferenceID(ctx, attempt.ID, resp.ExternalReferenceID)

	if resp.Success {
		metrics.PaymentAttempts.WithLabelValues(channel.Name, "success").Inc()
		metrics.DisbursementsProcessed.WithLabelValues("success", channel.Name).Inc()
		metrics.ActiveDisbursements.WithLabelValues(string(model.StatusProcessing)).Dec()
		metrics.ActiveDisbursements.WithLabelValues(string(model.StatusSuccess)).Inc()
		s.commitBalanceHold(ctx, d)
		_ = s.attemptRepo.UpdateStatus(ctx, attempt.ID, model.AttemptStatusSuccess, "")
		_ = s.disbursementRepo.UpdateStatus(ctx, id, model.StatusSuccess, channel.Name)
		logger.Info("payment succeeded",
			"disbursement_id", id,
			"external_ref", resp.ExternalReferenceID,
		)
		return nil
	}

	metrics.PaymentAttempts.WithLabelValues(channel.Name, "failed").Inc()
	_ = s.attemptRepo.UpdateStatus(ctx, attempt.ID, model.AttemptStatusFailed, resp.FailureReason)
	_ = s.disbursementRepo.IncrementRetryCount(ctx, id)

	if resp.IsPermanentFailure {
		metrics.DisbursementsProcessed.WithLabelValues("failed_permanent", channel.Name).Inc()
		metrics.ActiveDisbursements.WithLabelValues(string(model.StatusProcessing)).Dec()
		metrics.ActiveDisbursements.WithLabelValues(string(model.StatusFailed)).Inc()
		s.rollbackBalanceHold(ctx, d)
		_ = s.disbursementRepo.UpdateStatus(ctx, id, model.StatusFailed, channel.Name)
		logger.Error("permanent payment failure",
			"disbursement_id", id,
			"reason", resp.FailureReason,
		)
		return nil
	}

	s.rollbackBalanceHold(ctx, d)
	metrics.ActiveDisbursements.WithLabelValues(string(model.StatusProcessing)).Dec()
	metrics.ActiveDisbursements.WithLabelValues(string(model.StatusRetrying)).Inc()
	_ = s.disbursementRepo.UpdateStatus(ctx, id, model.StatusRetrying, channel.Name)
	logger.Warn("temporary payment failure, will retry",
		"disbursement_id", id,
		"reason", resp.FailureReason,
	)

	return nil
}

func (s *disbursementService) rollbackBalanceHold(ctx context.Context, d *model.Disbursement) {
	logger := utils.GetLoggerFromContext(ctx)
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return s.balanceRepo.ReverseDeductionWithinTx(ctx, tx, d.CustomerID, d.Amount)
	})
	if err != nil {
		logger.Error("CRITICAL: failed to reverse balance hold",
			"disbursement_id", d.ID,
			"amount", d.Amount,
			"error", err,
		)
	}
}

func (s *disbursementService) commitBalanceHold(ctx context.Context, d *model.Disbursement) {
	logger := utils.GetLoggerFromContext(ctx)
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return s.balanceRepo.CommitDeductionWithinTx(ctx, tx, d.CustomerID, d.Amount)
	})
	if err != nil {
		logger.Error("CRITICAL: failed to commit balance deduction",
			"disbursement_id", d.ID,
			"amount", d.Amount,
			"error", err,
		)
	}
}

func isUniqueViolation(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint") ||
		strings.Contains(msg, "duplicate key") ||
		strings.Contains(msg, "unique_violation") ||
		strings.Contains(msg, "Duplicate entry")
}
