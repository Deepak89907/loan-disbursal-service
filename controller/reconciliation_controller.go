package controller

import (
	"loan-disbursal-service/model"
	"loan-disbursal-service/service"
	"loan-disbursal-service/utils"
	"time"

	"github.com/gin-gonic/gin"
)

type ReconciliationController struct {
	reconSvc service.ReconciliationService
}

func NewReconciliationController(reconSvc service.ReconciliationService) *ReconciliationController {
	return &ReconciliationController{reconSvc: reconSvc}
}

func (ctrl *ReconciliationController) Reconcile(c *gin.Context) {
	logger := utils.GetLoggerFromContext(c.Request.Context())

	var req model.ReconcileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Error("invalid reconciliation request", "error", err)
		utils.BadRequest(c, "invalid request: "+err.Error())
		return
	}

	settlementDate, err := time.Parse("2006-01-02", req.SettlementDate)
	if err != nil {
		logger.Error("invalid settlement_date format", "error", err)
		utils.BadRequest(c, "settlement_date must be in YYYY-MM-DD format")
		return
	}

	today := time.Now().Truncate(24 * time.Hour)
	if !settlementDate.Before(today) {
		utils.BadRequest(c, "settlement_date must be before today (T+1 policy: bank statements settle next day)")
		return
	}

	results, err := ctrl.reconSvc.Reconcile(c.Request.Context(), settlementDate, req.Records)
	if err != nil {
		logger.Error("reconciliation failed", "error", err)
		utils.InternalError(c, "reconciliation failed")
		return
	}

	utils.OK(c, "reconciliation completed", results)
}

func (ctrl *ReconciliationController) GetMismatches(c *gin.Context) {
	logger := utils.GetLoggerFromContext(c.Request.Context())

	mismatches, err := ctrl.reconSvc.GetMismatches(c.Request.Context())
	if err != nil {
		logger.Error("failed to get mismatches", "error", err)
		utils.InternalError(c, "failed to get mismatches")
		return
	}

	utils.OK(c, "mismatches retrieved", mismatches)
}
