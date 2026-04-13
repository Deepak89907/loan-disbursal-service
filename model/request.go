package model

type CreateDisbursementRequest struct {
	LoanID        string  `json:"loan_id" binding:"required"`
	CustomerID    string  `json:"customer_id" binding:"required"`
	Amount        float64 `json:"amount" binding:"required,gt=0"`
	AccountNumber string  `json:"account_number" binding:"required"`
	IFSCCode      string  `json:"ifsc_code" binding:"required"`
	CustomerName  string  `json:"customer_name" binding:"required"`
}

type ReconcileRequest struct {
	SettlementDate string            `json:"settlement_date" binding:"required"`
	Records        []ReconcileRecord `json:"records" binding:"required,dive"`
}

type ReconcileRecord struct {
	ExternalReferenceID string `json:"external_reference_id" binding:"required"`
	BankStatus          string `json:"bank_status" binding:"required"`
}
