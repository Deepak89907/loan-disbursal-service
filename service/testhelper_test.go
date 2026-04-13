package service

import (
	"loan-disbursal-service/config"
	"loan-disbursal-service/model"
	"loan-disbursal-service/repository"
	"loan-disbursal-service/utils"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type testHarness struct {
	db              *gorm.DB
	disbursementRepo repository.DisbursementRepository
	attemptRepo     repository.PaymentAttemptRepository
	idempotencyRepo repository.IdempotencyRepository
	balanceRepo     repository.AccountBalanceRepository
	channelRepo     repository.ChannelRepository
	reconRepo       repository.ReconciliationRepository
	channelSvc      ChannelService
	gateway         *mockGateway
	lockMgr         *DisbursementLockManager
	svc             DisbursementService
}

func newTestHarness() *testHarness {
	utils.InitLogger()

	config.Env = &config.EnvConfig{
		MaxRetryAttempts:      3,
		RetryBaseDelaySeconds: 1,
	}

	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared&_busy_timeout=5000"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		panic("failed to open test sqlite db: " + err.Error())
	}

	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)

	err = db.AutoMigrate(
		&model.Disbursement{},
		&model.PaymentAttempt{},
		&model.Channel{},
		&model.Idempotency{},
		&model.Reconciliation{},
		&model.AccountBalance{},
	)
	if err != nil {
		panic("failed to migrate test db: " + err.Error())
	}

	seedTestChannels(db)

	disbursementRepo := repository.NewDisbursementRepository(db)
	attemptRepo := repository.NewPaymentAttemptRepository(db)
	idempotencyRepo := repository.NewIdempotencyRepository(db)
	balanceRepo := repository.NewAccountBalanceRepository(db)
	channelRepo := repository.NewChannelRepository(db)
	reconRepo := repository.NewReconciliationRepository(db)

	channelSvc := NewChannelService(channelRepo)
	gw := newMockGateway()
	lockMgr := NewDisbursementLockManager()

	svc := NewDisbursementService(db, disbursementRepo, attemptRepo, idempotencyRepo, balanceRepo, channelSvc, gw, lockMgr)

	return &testHarness{
		db:              db,
		disbursementRepo: disbursementRepo,
		attemptRepo:     attemptRepo,
		idempotencyRepo: idempotencyRepo,
		balanceRepo:     balanceRepo,
		channelRepo:     channelRepo,
		reconRepo:       reconRepo,
		channelSvc:      channelSvc,
		gateway:         gw,
		lockMgr:         lockMgr,
		svc:             svc,
	}
}

func (h *testHarness) seedBalance(customerID string, amount float64) {
	ab := &model.AccountBalance{
		CustomerID: customerID,
		Balance:    amount,
		Currency:   "INR",
	}
	h.db.Create(ab)
}

func (h *testHarness) getBalance(customerID string) (balance, held float64) {
	var ab model.AccountBalance
	h.db.Where("customer_id = ?", customerID).First(&ab)
	return ab.Balance, ab.HeldAmount
}

func (h *testHarness) getDisbursementStatus(id uint) model.DisbursementStatus {
	var d model.Disbursement
	h.db.First(&d, "id = ?", id)
	return d.Status
}

func (h *testHarness) cleanup() {
	h.db.Exec("DELETE FROM payment_attempts")
	h.db.Exec("DELETE FROM idempotency_keys")
	h.db.Exec("DELETE FROM disbursements")
	h.db.Exec("DELETE FROM reconciliations")
	h.db.Exec("DELETE FROM account_balances")
}

func seedTestChannels(db *gorm.DB) {
	channels := []model.Channel{
		{Name: "IMPS", MaxLimit: 500000, SuccessRate: 0.95, Cost: 5.0, IsActive: true},
		{Name: "NEFT", MaxLimit: 10000000, SuccessRate: 0.98, Cost: 2.5, IsActive: true},
		{Name: "UPI", MaxLimit: 100000, SuccessRate: 0.92, Cost: 0.0, IsActive: true},
	}
	for _, ch := range channels {
		var existing model.Channel
		if db.Where("name = ?", ch.Name).First(&existing).Error != nil {
			db.Create(&ch)
		}
	}
}
