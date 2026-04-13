package utils

import (
	"loan-disbursal-service/model"
	"net/http"

	"github.com/gin-gonic/gin"
)

func SuccessResponse(c *gin.Context, statusCode int, message string, data interface{}) {
	c.JSON(statusCode, model.APIResponse{
		Success: true,
		Message: message,
		Data:    data,
	})
}

func ErrorResponse(c *gin.Context, statusCode int, err string) {
	c.JSON(statusCode, model.APIResponse{
		Success: false,
		Error:   err,
	})
}

func Created(c *gin.Context, message string, data interface{}) {
	SuccessResponse(c, http.StatusCreated, message, data)
}

func OK(c *gin.Context, message string, data interface{}) {
	SuccessResponse(c, http.StatusOK, message, data)
}

func BadRequest(c *gin.Context, err string) {
	ErrorResponse(c, http.StatusBadRequest, err)
}

func NotFound(c *gin.Context, err string) {
	ErrorResponse(c, http.StatusNotFound, err)
}

func Conflict(c *gin.Context, err string) {
	ErrorResponse(c, http.StatusConflict, err)
}

func ConflictWithData(c *gin.Context, err string, data interface{}) {
	c.JSON(http.StatusConflict, model.APIResponse{
		Success: false,
		Error:   err,
		Data:    data,
	})
}

func InternalError(c *gin.Context, err string) {
	ErrorResponse(c, http.StatusInternalServerError, err)
}

func TooManyRequests(c *gin.Context, err string) {
	ErrorResponse(c, http.StatusTooManyRequests, err)
}
