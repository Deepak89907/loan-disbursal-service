package service

import (
	"context"
	"errors"
	"fmt"
	"loan-disbursal-service/metrics"
	"loan-disbursal-service/model"
	"loan-disbursal-service/repository"
	"loan-disbursal-service/utils"
	"time"

	"gorm.io/gorm"
)

type ReconciliationService interface {
	Reconcile(ctx context.Context, settlementDate time.Time, records []model.ReconcileRecord) ([]model.Reconciliation, error)
	GetMismatches(ctx context.Context) ([]model.Reconciliation, error)
}

type reconciliationService struct {
	db               *gorm.DB
	reconRepo        repository.ReconciliationRepository
	attemptRepo      repository.PaymentAttemptRepository
	disbursementRepo repository.DisbursementRepository
	balanceRepo      repository.AccountBalanceRepository
}

func NewReconciliationService(
	db *gorm.DB,
	reconRepo repository.ReconciliationRepository,
	attemptRepo repository.PaymentAttemptRepository,
	disbursementRepo repository.DisbursementRepository,
	balanceRepo repository.AccountBalanceRepository,
) ReconciliationService {
	return &reconciliationService{
		db:               db,
		reconRepo:        reconRepo,
		attemptRepo:      attemptRepo,
		disbursementRepo: disbursementRepo,
		balanceRepo:      balanceRepo,
	}
}

func (s *reconciliationService) Reconcile(ctx context.Context, settlementDate time.Time, records []model.ReconcileRecord) ([]model.Reconciliation, error) {
	logger := utils.GetLoggerFromContext(ctx)
	var results []model.Reconciliation

	settlementEnd := settlementDate.Add(24 * time.Hour)

	for _, record := range records {
		attempt, err := s.attemptRepo.FindByExternalReferenceID(ctx, record.ExternalReferenceID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				logger.Warn("external reference not found in system",
					"external_ref", record.ExternalReferenceID,
				)
				continue
			}
			logger.Error("failed to find attempt by external ref", "error", err)
			continue
		}

		if attempt.CreatedAt.After(settlementEnd) {
			logger.Warn("skipping: attempt is newer than settlement date (T+1 policy)",
				"external_ref", record.ExternalReferenceID,
				"attempt_date", attempt.CreatedAt.Format("2006-01-02"),
				"settlement_date", settlementDate.Format("2006-01-02"),
			)
			results = append(results, model.Reconciliation{
				ExternalReferenceID: record.ExternalReferenceID,
				BankStatus:          record.BankStatus,
				SystemStatus:        fmt.Sprintf("skipped: attempt created after settlement date %s", settlementDate.Format("2006-01-02")),
				MismatchFlag:        false,
			})
			continue
		}

		systemStatus := string(attempt.Status)
		mismatch := (record.BankStatus == "success" && systemStatus != string(model.AttemptStatusSuccess)) ||
			(record.BankStatus == "failed" && systemStatus == string(model.AttemptStatusSuccess))

		reconRecord := &model.Reconciliation{
			ExternalReferenceID: record.ExternalReferenceID,
			BankStatus:          record.BankStatus,
			SystemStatus:        systemStatus,
			MismatchFlag:        mismatch,
		}

		if err := s.reconRepo.Create(ctx, reconRecord); err != nil {
			logger.Error("failed to create reconciliation record", "error", err)
			continue
		}

		if mismatch {
			metrics.ReconciliationRecords.WithLabelValues("true").Inc()
		} else {
			metrics.ReconciliationRecords.WithLabelValues("false").Inc()
		}

		if !mismatch {
			results = append(results, *reconRecord)
			continue
		}

		disbursement, dErr := s.disbursementRepo.FindByID(ctx, attempt.DisbursementID)
		if dErr != nil {
			logger.Error("failed to find disbursement for reconciliation fix",
				"disbursement_id", attempt.DisbursementID, "error", dErr,
			)
			results = append(results, *reconRecord)
			continue
		}

		// Bank says success but system shows failed/unknown: commit the held balance
		if record.BankStatus == "success" {
			_ = s.attemptRepo.UpdateStatus(ctx, attempt.ID, model.AttemptStatusSuccess, "")
			_ = s.disbursementRepo.UpdateStatus(ctx, attempt.DisbursementID, model.StatusSuccess, attempt.Channel)

			_ = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
				return s.balanceRepo.CommitDeductionWithinTx(ctx, tx, disbursement.CustomerID, disbursement.Amount)
			})

			logger.Info("reconciliation auto-fix: marked as success, balance committed",
				"disbursement_id", attempt.DisbursementID,
				"external_ref", record.ExternalReferenceID,
			)
		}

		// Bank says failed but system shows success: reverse the balance deduction
		if record.BankStatus == "failed" && systemStatus == string(model.AttemptStatusSuccess) {
			_ = s.attemptRepo.UpdateStatus(ctx, attempt.ID, model.AttemptStatusFailed, "bank confirmed failure via reconciliation")
			_ = s.disbursementRepo.UpdateStatus(ctx, attempt.DisbursementID, model.StatusFailed, attempt.Channel)

			_ = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
				return s.balanceRepo.ReverseDeductionWithinTx(ctx, tx, disbursement.CustomerID, disbursement.Amount)
			})

			logger.Error("reconciliation auto-fix: marked as failed, balance reversed",
				"disbursement_id", attempt.DisbursementID,
				"external_ref", record.ExternalReferenceID,
			)
		}

		results = append(results, *reconRecord)
	}

	logger.Info("reconciliation completed",
		"total_records", len(records),
		"processed", len(results),
	)

	return results, nil
}

func (s *reconciliationService) GetMismatches(ctx context.Context) ([]model.Reconciliation, error) {
	return s.reconRepo.FindMismatches(ctx)
}
