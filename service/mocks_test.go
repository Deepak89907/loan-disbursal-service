package service

import (
	"context"
	"fmt"
	"sync/atomic"
)

// mockGateway is a controllable stand-in for the external payment provider.
type mockGateway struct {
	alwaysSucceed bool
	alwaysFail    bool
	permanentFail bool
	returnError   bool
	callCount     int32
}

func newMockGateway() *mockGateway {
	return &mockGateway{alwaysSucceed: true}
}

func (g *mockGateway) SendPayment(ctx context.Context, channel, accountNumber, ifscCode string, amount float64, customerName string) (*PaymentGatewayResponse, error) {
	count := atomic.AddInt32(&g.callCount, 1)

	if g.returnError {
		return nil, fmt.Errorf("gateway timeout")
	}

	refID := fmt.Sprintf("%s-ref-%d", channel, count)

	if g.alwaysFail {
		return &PaymentGatewayResponse{
			Success:             false,
			ExternalReferenceID: refID,
			FailureReason:       "bank service unavailable",
			IsPermanentFailure:  g.permanentFail,
		}, nil
	}

	return &PaymentGatewayResponse{
		Success:             true,
		ExternalReferenceID: refID,
	}, nil
}

func (g *mockGateway) CheckStatus(ctx context.Context, externalReferenceID string) (*PaymentGatewayResponse, error) {
	return &PaymentGatewayResponse{
		Success:             true,
		ExternalReferenceID: externalReferenceID,
	}, nil
}

func (g *mockGateway) GetCallCount() int {
	return int(atomic.LoadInt32(&g.callCount))
}

func (g *mockGateway) Reset() {
	atomic.StoreInt32(&g.callCount, 0)
	g.alwaysSucceed = true
	g.alwaysFail = false
	g.permanentFail = false
	g.returnError = false
}
