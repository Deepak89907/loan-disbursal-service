package service

import (
	"context"
	"loan-disbursal-service/constants"
	"loan-disbursal-service/model"
	"loan-disbursal-service/repository"
	"loan-disbursal-service/utils"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type reconTestHarness struct {
	db          *gorm.DB
	reconSvc    ReconciliationService
	attemptRepo repository.PaymentAttemptRepository
	disbRepo    repository.DisbursementRepository
	balanceRepo repository.AccountBalanceRepository
}

func newReconTestHarness() *reconTestHarness {
	utils.InitLogger()

	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared&_busy_timeout=5000"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		panic("failed to open test db: " + err.Error())
	}

	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)

	_ = db.AutoMigrate(
		&model.Disbursement{},
		&model.PaymentAttempt{},
		&model.Channel{},
		&model.Idempotency{},
		&model.Reconciliation{},
		&model.AccountBalance{},
	)

	reconRepo := repository.NewReconciliationRepository(db)
	attemptRepo := repository.NewPaymentAttemptRepository(db)
	disbRepo := repository.NewDisbursementRepository(db)
	balanceRepo := repository.NewAccountBalanceRepository(db)

	reconSvc := NewReconciliationService(db, reconRepo, attemptRepo, disbRepo, balanceRepo)

	return &reconTestHarness{
		db:          db,
		reconSvc:    reconSvc,
		attemptRepo: attemptRepo,
		disbRepo:    disbRepo,
		balanceRepo: balanceRepo,
	}
}

func reconCtx() context.Context {
	l := utils.NewPrefixedLogger("test-recon", "system", "Reconcile")
	return context.WithValue(context.Background(), constants.CtxKeyLogger, l)
}

func (h *reconTestHarness) cleanup() {
	h.db.Exec("DELETE FROM reconciliations")
	h.db.Exec("DELETE FROM payment_attempts")
	h.db.Exec("DELETE FROM disbursements")
	h.db.Exec("DELETE FROM account_balances")
}

func yesterday() time.Time {
	return time.Now().AddDate(0, 0, -1).Truncate(24 * time.Hour)
}

func backdateAttempt(h *reconTestHarness, attemptID uint) {
	h.db.Model(&model.PaymentAttempt{}).Where("id = ?", attemptID).
		Update("created_at", time.Now().AddDate(0, 0, -2))
}

func TestReconcile_NoMismatch(t *testing.T) {
	h := newReconTestHarness()
	defer h.cleanup()
	ctx := reconCtx()

	disb := &model.Disbursement{LoanID: "L1", CustomerID: "C1", Amount: 1000, AccountNumber: "123", IFSCCode: "HDFC0001234", CustomerName: "Test", Status: model.StatusSuccess}
	h.db.Create(disb)

	attempt := &model.PaymentAttempt{DisbursementID: disb.ID, Channel: "IMPS", Status: model.AttemptStatusSuccess, AttemptNumber: 1, ExternalReferenceID: "EXT-001"}
	h.db.Create(attempt)
	backdateAttempt(h, attempt.ID)

	records := []model.ReconcileRecord{{ExternalReferenceID: "EXT-001", BankStatus: "success"}}
	results, err := h.reconSvc.Reconcile(ctx, yesterday(), records)

	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.False(t, results[0].MismatchFlag)
}

func TestReconcile_BankSuccessSystemFailed_AutoFix(t *testing.T) {
	h := newReconTestHarness()
	defer h.cleanup()
	ctx := reconCtx()

	h.db.Create(&model.AccountBalance{CustomerID: "C1", Balance: 100000, HeldAmount: 5000, Currency: "INR"})

	disb := &model.Disbursement{LoanID: "L2", CustomerID: "C1", Amount: 5000, AccountNumber: "123", IFSCCode: "HDFC0001234", CustomerName: "Test", Status: model.StatusUnknown}
	h.db.Create(disb)

	attempt := &model.PaymentAttempt{DisbursementID: disb.ID, Channel: "IMPS", Status: model.AttemptStatusUnknown, AttemptNumber: 1, ExternalReferenceID: "EXT-002"}
	h.db.Create(attempt)
	backdateAttempt(h, attempt.ID)

	records := []model.ReconcileRecord{{ExternalReferenceID: "EXT-002", BankStatus: "success"}}
	results, err := h.reconSvc.Reconcile(ctx, yesterday(), records)

	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.True(t, results[0].MismatchFlag)

	var updatedAttempt model.PaymentAttempt
	h.db.First(&updatedAttempt, "id = ?", attempt.ID)
	assert.Equal(t, model.AttemptStatusSuccess, updatedAttempt.Status)

	var updatedDisb model.Disbursement
	h.db.First(&updatedDisb, "id = ?", disb.ID)
	assert.Equal(t, model.StatusSuccess, updatedDisb.Status)
}

func TestReconcile_BankFailedSystemSuccess_AutoFix(t *testing.T) {
	h := newReconTestHarness()
	defer h.cleanup()
	ctx := reconCtx()

	h.db.Create(&model.AccountBalance{CustomerID: "C1", Balance: 95000, HeldAmount: 0, Currency: "INR"})

	disb := &model.Disbursement{LoanID: "L3", CustomerID: "C1", Amount: 5000, AccountNumber: "123", IFSCCode: "HDFC0001234", CustomerName: "Test", Status: model.StatusSuccess}
	h.db.Create(disb)

	attempt := &model.PaymentAttempt{DisbursementID: disb.ID, Channel: "NEFT", Status: model.AttemptStatusSuccess, AttemptNumber: 1, ExternalReferenceID: "EXT-003"}
	h.db.Create(attempt)
	backdateAttempt(h, attempt.ID)

	records := []model.ReconcileRecord{{ExternalReferenceID: "EXT-003", BankStatus: "failed"}}
	results, err := h.reconSvc.Reconcile(ctx, yesterday(), records)

	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.True(t, results[0].MismatchFlag)

	var updatedAttempt model.PaymentAttempt
	h.db.First(&updatedAttempt, "id = ?", attempt.ID)
	assert.Equal(t, model.AttemptStatusFailed, updatedAttempt.Status)

	var updatedDisb model.Disbursement
	h.db.First(&updatedDisb, "id = ?", disb.ID)
	assert.Equal(t, model.StatusFailed, updatedDisb.Status)
}

func TestReconcile_UnknownExternalRef_Skipped(t *testing.T) {
	h := newReconTestHarness()
	defer h.cleanup()
	ctx := reconCtx()

	records := []model.ReconcileRecord{{ExternalReferenceID: "NONEXISTENT", BankStatus: "success"}}
	results, err := h.reconSvc.Reconcile(ctx, yesterday(), records)

	require.NoError(t, err)
	assert.Empty(t, results)
}

func TestReconcile_MultipleRecords_MixedResults(t *testing.T) {
	h := newReconTestHarness()
	defer h.cleanup()
	ctx := reconCtx()

	h.db.Create(&model.AccountBalance{CustomerID: "C1", Balance: 100000, HeldAmount: 0, Currency: "INR"})

	disb1 := &model.Disbursement{LoanID: "L10", CustomerID: "C1", Amount: 1000, AccountNumber: "123", IFSCCode: "HDFC0001234", CustomerName: "Test", Status: model.StatusSuccess}
	h.db.Create(disb1)
	att1 := &model.PaymentAttempt{DisbursementID: disb1.ID, Channel: "IMPS", Status: model.AttemptStatusSuccess, AttemptNumber: 1, ExternalReferenceID: "MULTI-001"}
	h.db.Create(att1)
	backdateAttempt(h, att1.ID)

	disb2 := &model.Disbursement{LoanID: "L11", CustomerID: "C1", Amount: 2000, AccountNumber: "123", IFSCCode: "HDFC0001234", CustomerName: "Test", Status: model.StatusUnknown}
	h.db.Create(disb2)
	att2 := &model.PaymentAttempt{DisbursementID: disb2.ID, Channel: "UPI", Status: model.AttemptStatusUnknown, AttemptNumber: 1, ExternalReferenceID: "MULTI-002"}
	h.db.Create(att2)
	backdateAttempt(h, att2.ID)

	records := []model.ReconcileRecord{
		{ExternalReferenceID: "MULTI-001", BankStatus: "success"},
		{ExternalReferenceID: "MULTI-002", BankStatus: "success"},
		{ExternalReferenceID: "MULTI-MISSING", BankStatus: "failed"},
	}

	results, err := h.reconSvc.Reconcile(ctx, yesterday(), records)
	require.NoError(t, err)
	assert.Len(t, results, 2)

	matchCount := 0
	mismatchCount := 0
	for _, r := range results {
		if r.MismatchFlag {
			mismatchCount++
		} else {
			matchCount++
		}
	}
	assert.Equal(t, 1, matchCount)
	assert.Equal(t, 1, mismatchCount)
}

func TestReconcile_T1_SkipsFutureAttempts(t *testing.T) {
	h := newReconTestHarness()
	defer h.cleanup()
	ctx := reconCtx()

	disb := &model.Disbursement{LoanID: "L-T1", CustomerID: "C1", Amount: 1000, AccountNumber: "123", IFSCCode: "HDFC0001234", CustomerName: "Test", Status: model.StatusSuccess}
	h.db.Create(disb)

	attempt := &model.PaymentAttempt{DisbursementID: disb.ID, Channel: "IMPS", Status: model.AttemptStatusSuccess, AttemptNumber: 1, ExternalReferenceID: "EXT-T1"}
	h.db.Create(attempt)

	twoDaysAgo := time.Now().AddDate(0, 0, -2).Truncate(24 * time.Hour)
	records := []model.ReconcileRecord{{ExternalReferenceID: "EXT-T1", BankStatus: "success"}}
	results, err := h.reconSvc.Reconcile(ctx, twoDaysAgo, records)

	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Contains(t, results[0].SystemStatus, "skipped")
}

func TestGetMismatches(t *testing.T) {
	h := newReconTestHarness()
	defer h.cleanup()
	ctx := reconCtx()

	h.db.Create(&model.Reconciliation{ExternalReferenceID: "R1", BankStatus: "success", SystemStatus: "success", MismatchFlag: false})
	h.db.Create(&model.Reconciliation{ExternalReferenceID: "R2", BankStatus: "success", SystemStatus: "failed", MismatchFlag: true})
	h.db.Create(&model.Reconciliation{ExternalReferenceID: "R3", BankStatus: "failed", SystemStatus: "success", MismatchFlag: true})

	mismatches, err := h.reconSvc.GetMismatches(ctx)
	require.NoError(t, err)
	assert.Len(t, mismatches, 2)
}
