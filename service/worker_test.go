package service

import (
	"context"
	"loan-disbursal-service/config"
	"loan-disbursal-service/constants"
	"loan-disbursal-service/model"
	"loan-disbursal-service/repository"
	"loan-disbursal-service/utils"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type workerTestHarness struct {
	db          *gorm.DB
	disbRepo    repository.DisbursementRepository
	attemptRepo repository.PaymentAttemptRepository
	balanceRepo repository.AccountBalanceRepository
	channelRepo repository.ChannelRepository
	gateway     *mockGateway
	svc         DisbursementService
	worker      *PaymentWorker
}

func newWorkerTestHarness() *workerTestHarness {
	utils.InitLogger()
	config.Env = &config.EnvConfig{
		MaxRetryAttempts:      3,
		RetryBaseDelaySeconds: 1,
	}

	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared&_busy_timeout=5000"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		panic(err)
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

	seedTestChannels(db)

	disbRepo := repository.NewDisbursementRepository(db)
	attemptRepo := repository.NewPaymentAttemptRepository(db)
	idempRepo := repository.NewIdempotencyRepository(db)
	balanceRepo := repository.NewAccountBalanceRepository(db)
	channelRepo := repository.NewChannelRepository(db)

	channelSvc := NewChannelService(channelRepo)
	gw := newMockGateway()
	lockMgr := NewDisbursementLockManager()

	svc := NewDisbursementService(db, disbRepo, attemptRepo, idempRepo, balanceRepo, channelSvc, gw, lockMgr)
	worker := NewPaymentWorker(disbRepo, attemptRepo, svc, gw)

	return &workerTestHarness{
		db:          db,
		disbRepo:    disbRepo,
		attemptRepo: attemptRepo,
		balanceRepo: balanceRepo,
		channelRepo: channelRepo,
		gateway:     gw,
		svc:         svc,
		worker:      worker,
	}
}

func (h *workerTestHarness) cleanup() {
	h.db.Exec("DELETE FROM payment_attempts")
	h.db.Exec("DELETE FROM idempotency_keys")
	h.db.Exec("DELETE FROM disbursements")
	h.db.Exec("DELETE FROM reconciliations")
	h.db.Exec("DELETE FROM account_balances")
}

func workerCtx() context.Context {
	l := utils.NewPrefixedLogger("test-worker", "system", "WorkerTest")
	return context.WithValue(context.Background(), constants.CtxKeyLogger, l)
}

func TestWorker_ProcessesPendingDisbursements(t *testing.T) {
	h := newWorkerTestHarness()
	defer h.cleanup()
	ctx := workerCtx()

	h.db.Create(&model.AccountBalance{CustomerID: "C1", Balance: 100000, Currency: "INR"})
	h.gateway.alwaysSucceed = true

	d, err := h.svc.CreateDisbursement(ctx, model.CreateDisbursementRequest{
		LoanID: "WL-1", CustomerID: "C1", Amount: 5000,
		AccountNumber: "123", IFSCCode: "HDFC0001234", CustomerName: "Worker Test",
	})
	require.NoError(t, err)
	assert.Equal(t, model.StatusCreated, d.Status)

	h.worker.processBatch()

	var updated model.Disbursement
	h.db.First(&updated, "id = ?", d.ID)
	assert.Equal(t, model.StatusSuccess, updated.Status)
}

func TestWorker_RespectsRetryDelay(t *testing.T) {
	h := newWorkerTestHarness()
	defer h.cleanup()
	ctx := workerCtx()

	h.db.Create(&model.AccountBalance{CustomerID: "C1", Balance: 100000, Currency: "INR"})

	d, err := h.svc.CreateDisbursement(ctx, model.CreateDisbursementRequest{
		LoanID: "WL-2", CustomerID: "C1", Amount: 5000,
		AccountNumber: "123", IFSCCode: "HDFC0001234", CustomerName: "Retry Delay",
	})
	require.NoError(t, err)

	h.db.Model(&model.Disbursement{}).Where("id = ?", d.ID).Updates(map[string]interface{}{
		"status":      model.StatusRetrying,
		"retry_count": 1,
		"updated_at":  time.Now(),
	})

	callsBefore := h.gateway.GetCallCount()
	h.worker.processBatch()
	callsAfter := h.gateway.GetCallCount()

	assert.Equal(t, callsBefore, callsAfter, "should skip retrying disbursements within delay window")
}

func TestWorker_ProcessesRetryingAfterDelay(t *testing.T) {
	h := newWorkerTestHarness()
	defer h.cleanup()
	ctx := workerCtx()

	h.db.Create(&model.AccountBalance{CustomerID: "C1", Balance: 100000, Currency: "INR"})
	h.gateway.alwaysSucceed = true

	d, err := h.svc.CreateDisbursement(ctx, model.CreateDisbursementRequest{
		LoanID: "WL-3", CustomerID: "C1", Amount: 5000,
		AccountNumber: "123", IFSCCode: "HDFC0001234", CustomerName: "Past Delay",
	})
	require.NoError(t, err)

	h.db.Model(&model.Disbursement{}).Where("id = ?", d.ID).Updates(map[string]interface{}{
		"status":      model.StatusRetrying,
		"retry_count": 0,
		"updated_at":  time.Now().Add(-10 * time.Second),
	})

	h.worker.processBatch()

	var updated model.Disbursement
	h.db.First(&updated, "id = ?", d.ID)
	assert.Equal(t, model.StatusSuccess, updated.Status)
}

func TestWorker_MultiplePendingDisbursements(t *testing.T) {
	h := newWorkerTestHarness()
	defer h.cleanup()
	ctx := workerCtx()

	h.db.Create(&model.AccountBalance{CustomerID: "C1", Balance: 100000, Currency: "INR"})
	h.gateway.alwaysSucceed = true

	for i := 0; i < 3; i++ {
		_, err := h.svc.CreateDisbursement(ctx, model.CreateDisbursementRequest{
			LoanID: fmt.Sprintf("WL-BATCH-%d", i), CustomerID: "C1", Amount: 1000,
			AccountNumber: "123", IFSCCode: "HDFC0001234", CustomerName: "Batch",
		})
		require.NoError(t, err)
	}

	h.worker.processBatch()

	var count int64
	h.db.Model(&model.Disbursement{}).Where("status = ?", model.StatusSuccess).Count(&count)
	assert.Equal(t, int64(3), count)
}

func TestWorker_StartStop(t *testing.T) {
	h := newWorkerTestHarness()
	defer h.cleanup()

	h.worker.Start()
	time.Sleep(100 * time.Millisecond)
	h.worker.Stop()
}
