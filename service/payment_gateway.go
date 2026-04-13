package service

import (
	"context"
	"fmt"
	"math/rand"
	"regexp"
	"sync"
	"time"
)

type PaymentGatewayResponse struct {
	Success             bool
	ExternalReferenceID string
	FailureReason       string
	IsPermanentFailure  bool
}

type PaymentGateway interface {
	SendPayment(ctx context.Context, channel string, accountNumber string, ifscCode string, amount float64, customerName string) (*PaymentGatewayResponse, error)
	CheckStatus(ctx context.Context, externalReferenceID string) (*PaymentGatewayResponse, error)
}

// channelProfile defines realistic per-channel behavior matching the assignment spec.
//
//	Channel | Speed          | Success Rate | Cost | Max Amount
//	IMPS    | Instant        | 94%          | ₹7   | ₹5,00,000
//	NEFT    | 30 min–2 hours | 99.5%        | ₹3   | No limit
//	UPI     | Instant        | 91%          | ₹0   | ₹1,00,000
type channelProfile struct {
	successRate      float64
	timeoutRate      float64
	permanentRate    float64
	latency          time.Duration
	maxLatencyJitter time.Duration
}

var channelProfiles = map[string]channelProfile{
	"IMPS": {
		successRate:      0.94,
		timeoutRate:      0.02,
		permanentRate:    0.01,
		latency:          50 * time.Millisecond,
		maxLatencyJitter: 30 * time.Millisecond,
	},
	"NEFT": {
		successRate:      0.995,
		timeoutRate:      0.001,
		permanentRate:    0.002,
		latency:          200 * time.Millisecond,
		maxLatencyJitter: 100 * time.Millisecond,
	},
	"UPI": {
		successRate:      0.91,
		timeoutRate:      0.03,
		permanentRate:    0.02,
		latency:          40 * time.Millisecond,
		maxLatencyJitter: 20 * time.Millisecond,
	},
}

var ifscPattern = regexp.MustCompile(`^[A-Z]{4}0[A-Z0-9]{6}$`)

type mockPaymentGateway struct {
	mu             sync.Mutex
	sentRefIDs     map[string]bool
	refIDOutcomes  map[string]bool
}

func NewPaymentGateway() PaymentGateway {
	return &mockPaymentGateway{
		sentRefIDs:    make(map[string]bool),
		refIDOutcomes: make(map[string]bool),
	}
}

func (g *mockPaymentGateway) SendPayment(ctx context.Context, channel string, accountNumber string, ifscCode string, amount float64, customerName string) (*PaymentGatewayResponse, error) {
	refID := fmt.Sprintf("%s-%d-%d", channel, time.Now().UnixNano(), rand.Intn(10000))

	if !ifscPattern.MatchString(ifscCode) {
		return &PaymentGatewayResponse{
			Success:             false,
			ExternalReferenceID: refID,
			FailureReason:       "permanent: invalid IFSC code format",
			IsPermanentFailure:  true,
		}, nil
	}

	g.mu.Lock()
	if g.sentRefIDs[refID] {
		g.mu.Unlock()
		return &PaymentGatewayResponse{
			Success:             false,
			ExternalReferenceID: refID,
			FailureReason:       "permanent: duplicate reference ID rejected",
			IsPermanentFailure:  true,
		}, nil
	}
	g.sentRefIDs[refID] = true
	g.mu.Unlock()

	profile, ok := channelProfiles[channel]
	if !ok {
		profile = channelProfiles["IMPS"]
	}

	jitter := time.Duration(rand.Int63n(int64(profile.maxLatencyJitter)))
	time.Sleep(profile.latency + jitter)

	r := rand.Float64()

	if r < profile.timeoutRate {
		return nil, fmt.Errorf("gateway timeout: %s did not respond within deadline", channel)
	}

	if r < profile.timeoutRate+profile.permanentRate {
		return &PaymentGatewayResponse{
			Success:             false,
			ExternalReferenceID: refID,
			FailureReason:       fmt.Sprintf("permanent: %s rejected — account closed or invalid", channel),
			IsPermanentFailure:  true,
		}, nil
	}

	if r < (1 - profile.successRate + profile.timeoutRate + profile.permanentRate) {
		return &PaymentGatewayResponse{
			Success:             false,
			ExternalReferenceID: refID,
			FailureReason:       fmt.Sprintf("temporary: %s bank service unavailable", channel),
			IsPermanentFailure:  false,
		}, nil
	}

	g.mu.Lock()
	g.refIDOutcomes[refID] = true
	g.mu.Unlock()

	return &PaymentGatewayResponse{
		Success:             true,
		ExternalReferenceID: refID,
	}, nil
}

func (g *mockPaymentGateway) CheckStatus(ctx context.Context, externalReferenceID string) (*PaymentGatewayResponse, error) {
	jitter := time.Duration(rand.Int63n(int64(50 * time.Millisecond)))
	time.Sleep(30*time.Millisecond + jitter)

	g.mu.Lock()
	success, found := g.refIDOutcomes[externalReferenceID]
	g.mu.Unlock()

	if !found {
		if rand.Float64() < 0.3 {
			return nil, fmt.Errorf("gateway timeout: status check for %s timed out", externalReferenceID)
		}
		return &PaymentGatewayResponse{
			Success:             false,
			ExternalReferenceID: externalReferenceID,
			FailureReason:       "payment not found at bank",
		}, nil
	}

	return &PaymentGatewayResponse{
		Success:             success,
		ExternalReferenceID: externalReferenceID,
	}, nil
}
