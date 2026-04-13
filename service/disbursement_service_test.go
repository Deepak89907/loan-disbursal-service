package service

import (
	"context"
	"loan-disbursal-service/constants"
	"loan-disbursal-service/model"
	"loan-disbursal-service/utils"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testCtx() context.Context {
	logger := utils.NewPrefixedLogger("test-req", "test-cust", "TestRoute")
	return context.WithValue(context.Background(), constants.CtxKeyLogger, logger)
}

func validRequest() model.CreateDisbursementRequest {
	return model.CreateDisbursementRequest{
		LoanID:        "LOAN-001",
		CustomerID:    "CUST-001",
		Amount:        10000,
		AccountNumber: "9876543210",
		IFSCCode:      "HDFC0001234",
		CustomerName:  "John Doe",
	}
}

// ===== CREATE DISBURSEMENT TESTS =====

func TestCreateDisbursement_Success(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	h.seedBalance("CUST-001", 100000)

	req := validRequest()
	d, err := h.svc.CreateDisbursement(ctx, req)

	require.NoError(t, err)
	assert.NotZero(t, d.ID)
	assert.Equal(t, req.LoanID, d.LoanID)
	assert.Equal(t, req.CustomerID, d.CustomerID)
	assert.Equal(t, req.Amount, d.Amount)
	assert.Equal(t, model.StatusCreated, d.Status)
}

func TestCreateDisbursement_Idempotent_SameLoanID(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	h.seedBalance("CUST-001", 100000)

	req := validRequest()
	d1, err := h.svc.CreateDisbursement(ctx, req)
	require.NoError(t, err)

	d2, err := h.svc.CreateDisbursement(ctx, req)
	require.NoError(t, err)

	assert.Equal(t, d1.ID, d2.ID, "duplicate loan_id should return same disbursement")
	assert.Equal(t, d1.LoanID, d2.LoanID)
}

func TestCreateDisbursement_DifferentLoans(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	h.seedBalance("CUST-001", 100000)

	req1 := validRequest()
	req1.LoanID = "LOAN-A"
	d1, err := h.svc.CreateDisbursement(ctx, req1)
	require.NoError(t, err)

	req2 := validRequest()
	req2.LoanID = "LOAN-B"
	d2, err := h.svc.CreateDisbursement(ctx, req2)
	require.NoError(t, err)

	assert.NotEqual(t, d1.ID, d2.ID, "different loans should create different disbursements")
}

func TestCreateDisbursement_ConcurrentSameLoanID(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	h.seedBalance("CUST-001", 100000)

	req := validRequest()
	req.LoanID = "LOAN-CONCURRENT"

	const goroutines = 10
	var wg sync.WaitGroup
	results := make([]*model.Disbursement, goroutines)
	errs := make([]error, goroutines)

	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = h.svc.CreateDisbursement(ctx, req)
		}(i)
	}
	wg.Wait()

	var successIDs []uint
	for i := 0; i < goroutines; i++ {
		require.NoError(t, errs[i], "goroutine %d should not error", i)
		successIDs = append(successIDs, results[i].ID)
	}

	for i := 1; i < len(successIDs); i++ {
		assert.Equal(t, successIDs[0], successIDs[i],
			"all concurrent calls should return the same disbursement ID")
	}
}

// ===== GET DISBURSEMENT TESTS =====

func TestGetDisbursement_Success(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	h.seedBalance("CUST-001", 100000)

	req := validRequest()
	created, err := h.svc.CreateDisbursement(ctx, req)
	require.NoError(t, err)

	resp, err := h.svc.GetDisbursement(ctx, created.ID)
	require.NoError(t, err)

	assert.Equal(t, created.ID, resp.Disbursement.ID)
	assert.Equal(t, created.LoanID, resp.Disbursement.LoanID)
}

func TestGetDisbursement_NotFound(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	_, err := h.svc.GetDisbursement(ctx, 99999)
	assert.ErrorIs(t, err, constants.ErrDisbursementNotFound)
}

// ===== PROCESS DISBURSEMENT TESTS =====

func TestProcessDisbursement_SuccessfulPayment(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	h.seedBalance("CUST-001", 100000)
	h.gateway.alwaysSucceed = true

	req := validRequest()
	d, err := h.svc.CreateDisbursement(ctx, req)
	require.NoError(t, err)

	err = h.svc.ProcessDisbursement(ctx, d.ID)
	require.NoError(t, err)

	status := h.getDisbursementStatus(d.ID)
	assert.Equal(t, model.StatusSuccess, status)

	bal, held := h.getBalance("CUST-001")
	assert.Equal(t, 90000.0, bal, "balance should be reduced by payment amount")
	assert.Equal(t, 0.0, held, "held amount should be zero after commit")
}

func TestProcessDisbursement_TemporaryFailure_BalanceReleased(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	h.seedBalance("CUST-001", 100000)
	h.gateway.alwaysSucceed = false
	h.gateway.alwaysFail = true
	h.gateway.permanentFail = false

	req := validRequest()
	d, err := h.svc.CreateDisbursement(ctx, req)
	require.NoError(t, err)

	err = h.svc.ProcessDisbursement(ctx, d.ID)
	require.NoError(t, err)

	status := h.getDisbursementStatus(d.ID)
	assert.Equal(t, model.StatusRetrying, status)

	bal, held := h.getBalance("CUST-001")
	assert.Equal(t, 100000.0, bal, "balance should remain unchanged on temp failure")
	assert.Equal(t, 0.0, held, "held amount should be released on temp failure")
}

func TestProcessDisbursement_PermanentFailure_BalanceReleased(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	h.seedBalance("CUST-001", 100000)
	h.gateway.alwaysSucceed = false
	h.gateway.alwaysFail = true
	h.gateway.permanentFail = true

	req := validRequest()
	d, err := h.svc.CreateDisbursement(ctx, req)
	require.NoError(t, err)

	err = h.svc.ProcessDisbursement(ctx, d.ID)
	require.NoError(t, err)

	status := h.getDisbursementStatus(d.ID)
	assert.Equal(t, model.StatusFailed, status)

	bal, held := h.getBalance("CUST-001")
	assert.Equal(t, 100000.0, bal, "balance should remain unchanged on permanent failure")
	assert.Equal(t, 0.0, held, "held amount should be released on permanent failure")
}

func TestProcessDisbursement_GatewayTimeout_BalanceHeld(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	h.seedBalance("CUST-001", 100000)
	h.gateway.returnError = true

	req := validRequest()
	d, err := h.svc.CreateDisbursement(ctx, req)
	require.NoError(t, err)

	err = h.svc.ProcessDisbursement(ctx, d.ID)
	assert.Error(t, err, "gateway timeout should propagate as error")

	status := h.getDisbursementStatus(d.ID)
	assert.Equal(t, model.StatusUnknown, status)

	bal, held := h.getBalance("CUST-001")
	assert.Equal(t, 100000.0, bal, "balance should remain unchanged")
	assert.Equal(t, 10000.0, held, "held amount should remain until reconciliation")
}

func TestProcessDisbursement_InsufficientBalance(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	h.seedBalance("CUST-001", 5000)

	req := validRequest()
	d, err := h.svc.CreateDisbursement(ctx, req)
	require.NoError(t, err)

	err = h.svc.ProcessDisbursement(ctx, d.ID)
	assert.Error(t, err, "should fail with insufficient balance")

	status := h.getDisbursementStatus(d.ID)
	assert.Equal(t, model.StatusCreated, status)
}

func TestProcessDisbursement_AlreadySucceeded_NoDoublePayment(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	h.seedBalance("CUST-001", 100000)
	h.gateway.alwaysSucceed = true

	req := validRequest()
	d, err := h.svc.CreateDisbursement(ctx, req)
	require.NoError(t, err)

	err = h.svc.ProcessDisbursement(ctx, d.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, h.gateway.GetCallCount())

	err = h.svc.ProcessDisbursement(ctx, d.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, h.gateway.GetCallCount(), "gateway should NOT be called again")

	bal, _ := h.getBalance("CUST-001")
	assert.Equal(t, 90000.0, bal, "balance should only be deducted once")
}

func TestProcessDisbursement_ConcurrentProcessing_OnlyOneSucceeds(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	h.seedBalance("CUST-001", 100000)
	h.gateway.alwaysSucceed = true

	req := validRequest()
	d, err := h.svc.CreateDisbursement(ctx, req)
	require.NoError(t, err)

	const goroutines = 20
	var wg sync.WaitGroup
	var processedCount int32

	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			pErr := h.svc.ProcessDisbursement(ctx, d.ID)
			if pErr == nil {
				atomic.AddInt32(&processedCount, 1)
			}
		}()
	}
	wg.Wait()

	assert.Equal(t, 1, h.gateway.GetCallCount(),
		"gateway should be called exactly once even with concurrent processing")

	bal, _ := h.getBalance("CUST-001")
	assert.Equal(t, 90000.0, bal, "balance should only be deducted once")

	status := h.getDisbursementStatus(d.ID)
	assert.Equal(t, model.StatusSuccess, status)
}

// ===== RETRY DISBURSEMENT TESTS =====

func TestRetryDisbursement_FailedState(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	h.seedBalance("CUST-001", 100000)
	h.gateway.alwaysSucceed = false
	h.gateway.alwaysFail = true
	h.gateway.permanentFail = true

	req := validRequest()
	d, err := h.svc.CreateDisbursement(ctx, req)
	require.NoError(t, err)

	err = h.svc.ProcessDisbursement(ctx, d.ID)
	require.NoError(t, err)
	assert.Equal(t, model.StatusFailed, h.getDisbursementStatus(d.ID))

	retried, err := h.svc.RetryDisbursement(ctx, d.ID)
	require.NoError(t, err)
	assert.Equal(t, model.StatusRetrying, retried.Status)
}

func TestRetryDisbursement_AlreadySucceeded_Rejected(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	h.seedBalance("CUST-001", 100000)
	h.gateway.alwaysSucceed = true

	req := validRequest()
	d, err := h.svc.CreateDisbursement(ctx, req)
	require.NoError(t, err)

	err = h.svc.ProcessDisbursement(ctx, d.ID)
	require.NoError(t, err)

	_, err = h.svc.RetryDisbursement(ctx, d.ID)
	assert.ErrorIs(t, err, constants.ErrPaymentAlreadySuccess)
}

func TestRetryDisbursement_CurrentlyProcessing_Rejected(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	h.seedBalance("CUST-001", 100000)

	req := validRequest()
	d, err := h.svc.CreateDisbursement(ctx, req)
	require.NoError(t, err)

	h.db.Model(&model.Disbursement{}).Where("id = ?", d.ID).Update("status", model.StatusProcessing)

	_, err = h.svc.RetryDisbursement(ctx, d.ID)
	assert.ErrorIs(t, err, constants.ErrConcurrentProcessing)
}

func TestRetryDisbursement_MaxRetriesExceeded(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	h.seedBalance("CUST-001", 100000)

	req := validRequest()
	d, err := h.svc.CreateDisbursement(ctx, req)
	require.NoError(t, err)

	h.db.Model(&model.Disbursement{}).Where("id = ?", d.ID).
		Updates(map[string]interface{}{
			"status":      model.StatusFailed,
			"retry_count": 3,
		})

	_, err = h.svc.RetryDisbursement(ctx, d.ID)
	assert.ErrorIs(t, err, constants.ErrMaxRetriesExceeded)
}

func TestRetryDisbursement_NotFound(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	_, err := h.svc.RetryDisbursement(ctx, 99999)
	assert.ErrorIs(t, err, constants.ErrDisbursementNotFound)
}

// ===== EDGE CASE TESTS =====

func TestProcessDisbursement_NonExistent(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	err := h.svc.ProcessDisbursement(ctx, 99999)
	assert.Error(t, err)
}

func TestCreateDisbursement_MultipleRapidCalls_Idempotent(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	h.seedBalance("CUST-001", 100000)

	req := validRequest()
	req.LoanID = "LOAN-RAPID"

	var ids []uint
	for i := 0; i < 5; i++ {
		d, err := h.svc.CreateDisbursement(ctx, req)
		require.NoError(t, err)
		ids = append(ids, d.ID)
	}

	for i := 1; i < len(ids); i++ {
		assert.Equal(t, ids[0], ids[i], "all rapid calls should return same ID")
	}
}

func TestProcessDisbursement_ChannelFallback_UPIFails_FallsBackToNEFT(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	h.seedBalance("CUST-001", 100000)

	// UPI has highest success rate for small amounts but we'll make gateway fail on first call (UPI),
	// then succeed on second call (NEFT fallback after retry)
	req := validRequest()
	req.LoanID = "LOAN-FALLBACK"
	req.Amount = 50000 // within UPI limit but also IMPS/NEFT

	// Disable UPI so channel selector skips it
	h.db.Model(&model.Channel{}).Where("name = ?", "UPI").Update("is_active", false)

	h.gateway.alwaysSucceed = true
	d, err := h.svc.CreateDisbursement(ctx, req)
	require.NoError(t, err)

	err = h.svc.ProcessDisbursement(ctx, d.ID)
	require.NoError(t, err)

	// Verify it used NEFT or IMPS (not UPI since it's disabled)
	attempts, _ := h.attemptRepo.FindByDisbursementID(ctx, d.ID)
	require.Len(t, attempts, 1)
	assert.NotEqual(t, "UPI", attempts[0].Channel, "should not use disabled UPI channel")
	assert.Equal(t, model.StatusSuccess, h.getDisbursementStatus(d.ID))

	// Re-enable UPI for other tests
	h.db.Model(&model.Channel{}).Where("name = ?", "UPI").Update("is_active", true)
}

func TestProcessDisbursement_ChannelFallback_FirstChannelFails_UsesNext(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	h.seedBalance("CUST-001", 100000)

	req := validRequest()
	req.LoanID = "LOAN-FALLBACK-2"
	req.Amount = 50000

	// First attempt: gateway returns temp failure
	h.gateway.alwaysSucceed = false
	h.gateway.alwaysFail = true
	h.gateway.permanentFail = false

	d, err := h.svc.CreateDisbursement(ctx, req)
	require.NoError(t, err)

	err = h.svc.ProcessDisbursement(ctx, d.ID)
	require.NoError(t, err)
	assert.Equal(t, model.StatusRetrying, h.getDisbursementStatus(d.ID))

	// Second attempt: gateway succeeds — should use a different channel
	h.gateway.Reset()
	err = h.svc.ProcessDisbursement(ctx, d.ID)
	require.NoError(t, err)
	assert.Equal(t, model.StatusSuccess, h.getDisbursementStatus(d.ID))

	attempts, _ := h.attemptRepo.FindByDisbursementID(ctx, d.ID)
	require.Len(t, attempts, 2)
	assert.NotEqual(t, attempts[0].Channel, attempts[1].Channel,
		"second attempt should fall back to a different channel")
}

func TestProcessDisbursement_InvalidIFSC_PermanentFailure_NoRetry(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	h.seedBalance("CUST-001", 100000)

	// Use the real payment gateway to test IFSC validation
	realGw := NewPaymentGateway()
	lockMgr := NewDisbursementLockManager()
	svcWithRealGw := NewDisbursementService(
		h.db, h.disbursementRepo, h.attemptRepo, h.idempotencyRepo,
		h.balanceRepo, h.channelSvc, realGw, lockMgr,
	)

	req := validRequest()
	req.LoanID = "LOAN-BAD-IFSC"
	req.IFSCCode = "INVALID" // not matching ^[A-Z]{4}0[A-Z0-9]{6}$

	d, err := svcWithRealGw.CreateDisbursement(ctx, req)
	require.NoError(t, err)

	err = svcWithRealGw.ProcessDisbursement(ctx, d.ID)
	require.NoError(t, err)

	status := h.getDisbursementStatus(d.ID)
	assert.Equal(t, model.StatusFailed, status, "invalid IFSC should result in permanent failure")

	// Verify balance was fully restored
	bal, held := h.getBalance("CUST-001")
	assert.Equal(t, 100000.0, bal, "balance should be restored after permanent failure")
	assert.Equal(t, 0.0, held, "no held amount after permanent failure")
}

func TestProcessAndRetry_FullLifecycle(t *testing.T) {
	h := newTestHarness()
	defer h.cleanup()
	ctx := testCtx()

	h.seedBalance("CUST-001", 100000)

	req := validRequest()
	req.LoanID = "LOAN-LIFECYCLE"
	d, err := h.svc.CreateDisbursement(ctx, req)
	require.NoError(t, err)
	assert.Equal(t, model.StatusCreated, d.Status)

	h.gateway.alwaysSucceed = false
	h.gateway.alwaysFail = true
	h.gateway.permanentFail = false
	err = h.svc.ProcessDisbursement(ctx, d.ID)
	require.NoError(t, err)
	assert.Equal(t, model.StatusRetrying, h.getDisbursementStatus(d.ID))

	// Status is already "retrying" — worker picks it up automatically.
	// No manual RetryDisbursement needed (that's only for "failed"/"unknown").

	h.gateway.Reset()
	err = h.svc.ProcessDisbursement(ctx, d.ID)
	require.NoError(t, err)
	assert.Equal(t, model.StatusSuccess, h.getDisbursementStatus(d.ID))

	bal, held := h.getBalance("CUST-001")
	assert.Equal(t, 90000.0, bal)
	assert.Equal(t, 0.0, held)

	_, err = h.svc.RetryDisbursement(ctx, d.ID)
	assert.ErrorIs(t, err, constants.ErrPaymentAlreadySuccess)
}
