package constants

import "errors"

var (
	ErrDisbursementNotFound  = errors.New("disbursement not found")
	ErrNoActiveChannel       = errors.New("no active payment channel available")
	ErrMaxRetriesExceeded    = errors.New("maximum retry attempts exceeded")
	ErrPaymentAlreadySuccess = errors.New("payment already succeeded")
	ErrConcurrentProcessing  = errors.New("disbursement is currently being processed")
	ErrInsufficientBalance   = errors.New("insufficient account balance")
	ErrRetryNotAllowed       = errors.New("retry is only allowed for failed or unknown disbursements")
)
