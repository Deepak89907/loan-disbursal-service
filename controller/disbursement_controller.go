package controller

import (
	"loan-disbursal-service/constants"
	"loan-disbursal-service/model"
	"loan-disbursal-service/service"
	"loan-disbursal-service/utils"
	"strconv"

	"errors"

	"github.com/gin-gonic/gin"
)

type DisbursementController struct {
	disbursementSvc service.DisbursementService
}

func NewDisbursementController(disbursementSvc service.DisbursementService) *DisbursementController {
	return &DisbursementController{disbursementSvc: disbursementSvc}
}

func (ctrl *DisbursementController) Create(c *gin.Context) {
	logger := utils.GetLoggerFromContext(c.Request.Context())

	var req model.CreateDisbursementRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Error("invalid request body", "error", err)
		utils.BadRequest(c, "invalid request: "+err.Error())
		return
	}

	disbursement, err := ctrl.disbursementSvc.CreateDisbursement(c.Request.Context(), req)
	if err != nil {
		logger.Error("failed to create disbursement", "error", err)
		utils.InternalError(c, "failed to create disbursement")
		return
	}

	utils.Created(c, "disbursement created successfully", disbursement)
}

func (ctrl *DisbursementController) GetByID(c *gin.Context) {
	logger := utils.GetLoggerFromContext(c.Request.Context())

	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		utils.BadRequest(c, "invalid disbursement id")
		return
	}

	response, err := ctrl.disbursementSvc.GetDisbursement(c.Request.Context(), uint(id))
	if err != nil {
		if errors.Is(err, constants.ErrDisbursementNotFound) {
			utils.NotFound(c, "disbursement not found")
			return
		}
		logger.Error("failed to get disbursement", "error", err)
		utils.InternalError(c, "failed to get disbursement")
		return
	}

	utils.OK(c, "disbursement retrieved", response)
}

func (ctrl *DisbursementController) Retry(c *gin.Context) {
	logger := utils.GetLoggerFromContext(c.Request.Context())

	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		utils.BadRequest(c, "invalid disbursement id")
		return
	}

	disbursement, err := ctrl.disbursementSvc.RetryDisbursement(c.Request.Context(), uint(id))
	if err != nil {
		switch {
		case errors.Is(err, constants.ErrDisbursementNotFound):
			utils.NotFound(c, "disbursement not found")
		case errors.Is(err, constants.ErrPaymentAlreadySuccess):
			utils.ConflictWithData(c, "disbursement already succeeded, retry not allowed", disbursement)
		case errors.Is(err, constants.ErrConcurrentProcessing):
			utils.ConflictWithData(c, "disbursement is currently being processed", disbursement)
		case errors.Is(err, constants.ErrRetryNotAllowed):
			utils.ConflictWithData(c, "retry is only allowed for failed or unknown disbursements", disbursement)
		case errors.Is(err, constants.ErrMaxRetriesExceeded):
			utils.ConflictWithData(c, "maximum retry attempts exceeded", disbursement)
		default:
			logger.Error("failed to retry disbursement", "error", err)
			utils.InternalError(c, "failed to retry disbursement")
		}
		return
	}

	utils.OK(c, "disbursement queued for retry", disbursement)
}
