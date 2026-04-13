package model

type APIResponse struct {
	Success bool        `json:"success"`
	Message string      `json:"message,omitempty"`
	Data    interface{} `json:"data,omitempty"`
	Error   string      `json:"error,omitempty"`
}

type DisbursementStatusResponse struct {
	Disbursement    Disbursement     `json:"disbursement"`
	PaymentAttempts []PaymentAttempt `json:"payment_attempts"`
}
