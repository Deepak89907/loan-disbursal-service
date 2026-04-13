package service

import (
	"context"
	"loan-disbursal-service/config"
	"loan-disbursal-service/constants"
	"loan-disbursal-service/metrics"
	"loan-disbursal-service/model"
	"loan-disbursal-service/repository"
	"loan-disbursal-service/utils"
	"math"
	"time"
)

type PaymentWorker struct {
	disbursementRepo repository.DisbursementRepository
	attemptRepo      repository.PaymentAttemptRepository
	disbursementSvc  DisbursementService
	gateway          PaymentGateway
	batchSize        int
	pollInterval     time.Duration
	stopCh           chan struct{}
}

func NewPaymentWorker(
	disbursementRepo repository.DisbursementRepository,
	attemptRepo repository.PaymentAttemptRepository,
	disbursementSvc DisbursementService,
	gateway PaymentGateway,
) *PaymentWorker {
	return &PaymentWorker{
		disbursementRepo: disbursementRepo,
		attemptRepo:      attemptRepo,
		disbursementSvc:  disbursementSvc,
		gateway:          gateway,
		batchSize:        20,
		pollInterval:     5 * time.Second,
		stopCh:           make(chan struct{}),
	}
}

func (w *PaymentWorker) Start() {
	utils.LogStartup("payment worker started")
	go w.run()
}

func (w *PaymentWorker) Stop() {
	close(w.stopCh)
	utils.LogStartup("payment worker stopped")
}

func (w *PaymentWorker) run() {
	for {
		select {
		case <-w.stopCh:
			return
		default:
			w.processBatch()
			w.resolveUnknownPayments()
			time.Sleep(w.pollInterval)
		}
	}
}

func (w *PaymentWorker) processBatch() {
	ctx := context.Background()
	metrics.WorkerPollCycles.Inc()

	statuses := []model.DisbursementStatus{
		model.StatusCreated,
		model.StatusRetrying,
	}

	disbursements, err := w.disbursementRepo.FindByStatusForProcessing(ctx, statuses, w.batchSize)
	if err != nil {
		utils.LogStartup("worker: failed to fetch pending disbursements")
		return
	}

	if len(disbursements) == 0 {
		return
	}

	metrics.WorkerDisbursementsPickedUp.Add(float64(len(disbursements)))

	for _, d := range disbursements {
		select {
		case <-w.stopCh:
			return
		default:
		}

		if d.Status == model.StatusRetrying {
			delay := w.calculateRetryDelay(d.RetryCount)
			if time.Since(d.UpdatedAt) < delay {
				continue
			}
		}

		logger := utils.NewPrefixedLogger("worker", "system", "ProcessDisbursement")
		workerCtx := context.WithValue(ctx, constants.CtxKeyLogger, logger)

		logger.Info("processing disbursement",
			"disbursement_id", d.ID,
			"loan_id", d.LoanID,
			"retry_count", d.RetryCount,
		)

		if err := w.disbursementSvc.ProcessDisbursement(workerCtx, d.ID); err != nil {
			logger.Error("failed to process disbursement",
				"disbursement_id", d.ID,
				"error", err,
			)
		}
	}
}

func (w *PaymentWorker) resolveUnknownPayments() {
	ctx := context.Background()
	logger := utils.NewPrefixedLogger("worker", "system", "ResolveUnknown")
	workerCtx := context.WithValue(ctx, constants.CtxKeyLogger, logger)

	unknownStatuses := []model.DisbursementStatus{model.StatusUnknown}
	disbursements, err := w.disbursementRepo.FindByStatusForProcessing(workerCtx, unknownStatuses, w.batchSize)
	if err != nil || len(disbursements) == 0 {
		return
	}

	for _, d := range disbursements {
		select {
		case <-w.stopCh:
			return
		default:
		}

		attempt, err := w.attemptRepo.FindLastAttempt(workerCtx, d.ID)
		if err != nil || attempt.ExternalReferenceID == "" {
			continue
		}

		logger.Info("polling payment status",
			"disbursement_id", d.ID,
			"external_ref", attempt.ExternalReferenceID,
		)

		resp, pollErr := w.gateway.CheckStatus(workerCtx, attempt.ExternalReferenceID)
		if pollErr != nil {
			logger.Warn("status check failed, will retry later",
				"disbursement_id", d.ID,
				"error", pollErr,
			)
			continue
		}

		if resp.Success {
			_ = w.attemptRepo.UpdateStatus(workerCtx, attempt.ID, model.AttemptStatusSuccess, "")
			_ = w.disbursementRepo.UpdateStatus(workerCtx, d.ID, model.StatusSuccess, attempt.Channel)
			logger.Info("unknown payment resolved as success",
				"disbursement_id", d.ID,
				"external_ref", attempt.ExternalReferenceID,
			)
		} else if resp.FailureReason != "" {
			_ = w.attemptRepo.UpdateStatus(workerCtx, attempt.ID, model.AttemptStatusFailed, resp.FailureReason)
			_ = w.disbursementRepo.UpdateStatus(workerCtx, d.ID, model.StatusRetrying, attempt.Channel)
			logger.Info("unknown payment resolved as failed, queued for retry",
				"disbursement_id", d.ID,
				"reason", resp.FailureReason,
			)
		}
	}
}

func (w *PaymentWorker) calculateRetryDelay(retryCount int) time.Duration {
	baseDelay := time.Duration(config.Env.RetryBaseDelaySeconds) * time.Second
	return baseDelay * time.Duration(math.Pow(2, float64(retryCount)))
}
