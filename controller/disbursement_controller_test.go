package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"loan-disbursal-service/constants"
	"loan-disbursal-service/model"
	"loan-disbursal-service/utils"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- Stub DisbursementService for controller tests ---

type stubDisbursementService struct {
	mu            sync.Mutex
	disbursements map[uint]*model.Disbursement
	createCount   int
	nextID        uint32
}

func newStubService() *stubDisbursementService {
	return &stubDisbursementService{
		disbursements: make(map[uint]*model.Disbursement),
	}
}

func (s *stubDisbursementService) CreateDisbursement(ctx context.Context, req model.CreateDisbursementRequest) (*model.Disbursement, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, d := range s.disbursements {
		if d.LoanID == req.LoanID {
			return d, nil
		}
	}

	s.createCount++
	id := uint(atomic.AddUint32(&s.nextID, 1))
	d := &model.Disbursement{
		ID:            id,
		LoanID:        req.LoanID,
		CustomerID:    req.CustomerID,
		Amount:        req.Amount,
		AccountNumber: req.AccountNumber,
		IFSCCode:      req.IFSCCode,
		CustomerName:  req.CustomerName,
		Status:        model.StatusCreated,
	}
	s.disbursements[d.ID] = d
	return d, nil
}

func (s *stubDisbursementService) GetDisbursement(ctx context.Context, id uint) (*model.DisbursementStatusResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.disbursements[id]
	if !ok {
		return nil, constants.ErrDisbursementNotFound
	}
	return &model.DisbursementStatusResponse{
		Disbursement:    *d,
		PaymentAttempts: nil,
	}, nil
}

func (s *stubDisbursementService) RetryDisbursement(ctx context.Context, id uint) (*model.Disbursement, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.disbursements[id]
	if !ok {
		return nil, constants.ErrDisbursementNotFound
	}
	if d.Status == model.StatusSuccess {
		return nil, constants.ErrPaymentAlreadySuccess
	}
	if d.Status == model.StatusProcessing {
		return nil, constants.ErrConcurrentProcessing
	}
	d.Status = model.StatusRetrying
	return d, nil
}

func (s *stubDisbursementService) ProcessDisbursement(ctx context.Context, id uint) error {
	return nil
}

// --- Router setup for tests ---

func setupTestRouter(ctrl *DisbursementController) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	r.Use(func(c *gin.Context) {
		logger := utils.NewPrefixedLogger("test-req", "test-cust", "TestRoute")
		ctx := context.WithValue(c.Request.Context(), constants.CtxKeyLogger, logger)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})

	r.POST("/api/v1/disburse", ctrl.Create)
	r.GET("/api/v1/disburse/:id", ctrl.GetByID)
	r.POST("/api/v1/disburse/:id/retry", ctrl.Retry)

	return r
}

func init() {
	utils.InitLogger()
}

// ===== API TESTS =====

func TestAPI_CreateDisbursement_Success(t *testing.T) {
	svc := newStubService()
	ctrl := NewDisbursementController(svc)
	router := setupTestRouter(ctrl)

	body := map[string]interface{}{
		"loan_id":        "LOAN-API-1",
		"customer_id":    "CUST-API-1",
		"amount":         50000,
		"account_number": "1234567890",
		"ifsc_code":      "HDFC0001234",
		"customer_name":  "Jane Doe",
	}
	jsonBody, _ := json.Marshal(body)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/api/v1/disburse", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)

	var resp model.APIResponse
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.Equal(t, "disbursement created successfully", resp.Message)
}

func TestAPI_CreateDisbursement_InvalidBody(t *testing.T) {
	svc := newStubService()
	ctrl := NewDisbursementController(svc)
	router := setupTestRouter(ctrl)

	body := map[string]interface{}{
		"loan_id": "LOAN-INVALID",
	}
	jsonBody, _ := json.Marshal(body)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/api/v1/disburse", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestAPI_CreateDisbursement_DuplicateLoanID_Idempotent(t *testing.T) {
	svc := newStubService()
	ctrl := NewDisbursementController(svc)
	router := setupTestRouter(ctrl)

	body := map[string]interface{}{
		"loan_id":        "LOAN-DUP",
		"customer_id":    "CUST-DUP",
		"amount":         25000,
		"account_number": "9876543210",
		"ifsc_code":      "ICIC0001234",
		"customer_name":  "Bob",
	}
	jsonBody, _ := json.Marshal(body)

	w1 := httptest.NewRecorder()
	req1, _ := http.NewRequest("POST", "/api/v1/disburse", bytes.NewBuffer(jsonBody))
	req1.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w1, req1)
	assert.Equal(t, http.StatusCreated, w1.Code)

	var resp1 model.APIResponse
	_ = json.Unmarshal(w1.Body.Bytes(), &resp1)

	w2 := httptest.NewRecorder()
	req2, _ := http.NewRequest("POST", "/api/v1/disburse", bytes.NewBuffer(jsonBody))
	req2.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w2, req2)
	assert.Equal(t, http.StatusCreated, w2.Code)

	var resp2 model.APIResponse
	_ = json.Unmarshal(w2.Body.Bytes(), &resp2)

	data1, _ := json.Marshal(resp1.Data)
	data2, _ := json.Marshal(resp2.Data)
	assert.Equal(t, string(data1), string(data2),
		"duplicate calls should return the same disbursement")
}

func TestAPI_CreateDisbursement_ConcurrentDuplicates(t *testing.T) {
	svc := newStubService()
	ctrl := NewDisbursementController(svc)
	router := setupTestRouter(ctrl)

	body := map[string]interface{}{
		"loan_id":        "LOAN-RACE",
		"customer_id":    "CUST-RACE",
		"amount":         10000,
		"account_number": "1111111111",
		"ifsc_code":      "SBIN0001234",
		"customer_name":  "Alice",
	}
	jsonBody, _ := json.Marshal(body)

	const goroutines = 20
	var wg sync.WaitGroup
	codes := make([]int, goroutines)

	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func(idx int) {
			defer wg.Done()
			w := httptest.NewRecorder()
			r, _ := http.NewRequest("POST", "/api/v1/disburse", bytes.NewBuffer(jsonBody))
			r.Header.Set("Content-Type", "application/json")
			router.ServeHTTP(w, r)
			codes[idx] = w.Code
		}(i)
	}
	wg.Wait()

	for i, code := range codes {
		assert.Equal(t, http.StatusCreated, code, "goroutine %d should succeed", i)
	}

	assert.Equal(t, 1, svc.createCount, "only one disbursement should be created")
}

func TestAPI_GetDisbursement_Success(t *testing.T) {
	svc := newStubService()
	ctrl := NewDisbursementController(svc)
	router := setupTestRouter(ctrl)

	body := map[string]interface{}{
		"loan_id":        "LOAN-GET",
		"customer_id":    "CUST-GET",
		"amount":         10000,
		"account_number": "1111111111",
		"ifsc_code":      "SBIN0001234",
		"customer_name":  "GetTest",
	}
	jsonBody, _ := json.Marshal(body)
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/api/v1/disburse", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)

	var createResp model.APIResponse
	_ = json.Unmarshal(w.Body.Bytes(), &createResp)
	dataMap := createResp.Data.(map[string]interface{})
	createdID := uint(dataMap["id"].(float64))

	w2 := httptest.NewRecorder()
	req2, _ := http.NewRequest("GET", fmt.Sprintf("/api/v1/disburse/%d", createdID), nil)
	router.ServeHTTP(w2, req2)

	assert.Equal(t, http.StatusOK, w2.Code)
}

func TestAPI_GetDisbursement_NotFound(t *testing.T) {
	svc := newStubService()
	ctrl := NewDisbursementController(svc)
	router := setupTestRouter(ctrl)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/disburse/99999", nil)
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestAPI_GetDisbursement_InvalidID(t *testing.T) {
	svc := newStubService()
	ctrl := NewDisbursementController(svc)
	router := setupTestRouter(ctrl)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/disburse/notanumber", nil)
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestAPI_RetryDisbursement_NotFound(t *testing.T) {
	svc := newStubService()
	ctrl := NewDisbursementController(svc)
	router := setupTestRouter(ctrl)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/api/v1/disburse/99999/retry", nil)
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestAPI_RetryDisbursement_AlreadySucceeded(t *testing.T) {
	svc := newStubService()
	ctrl := NewDisbursementController(svc)
	router := setupTestRouter(ctrl)

	svc.mu.Lock()
	svc.disbursements[1] = &model.Disbursement{
		ID:     1,
		LoanID: "LOAN-SUCCESS",
		Status: model.StatusSuccess,
	}
	svc.mu.Unlock()

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/api/v1/disburse/1/retry", nil)
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusConflict, w.Code)
}

func TestAPI_CreateDisbursement_ZeroAmount(t *testing.T) {
	svc := newStubService()
	ctrl := NewDisbursementController(svc)
	router := setupTestRouter(ctrl)

	body := map[string]interface{}{
		"loan_id":        "LOAN-ZERO",
		"customer_id":    "CUST-ZERO",
		"amount":         0,
		"account_number": "1234567890",
		"ifsc_code":      "HDFC0001234",
		"customer_name":  "Zero Amount",
	}
	jsonBody, _ := json.Marshal(body)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/api/v1/disburse", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code, "zero amount should be rejected")
}

func TestAPI_CreateDisbursement_NegativeAmount(t *testing.T) {
	svc := newStubService()
	ctrl := NewDisbursementController(svc)
	router := setupTestRouter(ctrl)

	body := map[string]interface{}{
		"loan_id":        "LOAN-NEG",
		"customer_id":    "CUST-NEG",
		"amount":         -5000,
		"account_number": "1234567890",
		"ifsc_code":      "HDFC0001234",
		"customer_name":  "Neg Amount",
	}
	jsonBody, _ := json.Marshal(body)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/api/v1/disburse", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code, "negative amount should be rejected")
}
