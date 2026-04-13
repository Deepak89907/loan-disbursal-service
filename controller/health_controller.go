package controller

import (
	"loan-disbursal-service/config"
	"loan-disbursal-service/model"
	"net/http"

	"github.com/gin-gonic/gin"
)

type HealthController struct{}

func NewHealthController() *HealthController {
	return &HealthController{}
}

func (ctrl *HealthController) HealthCheck(c *gin.Context) {
	health := map[string]interface{}{
		"status": "healthy",
	}

	sqlDB, err := config.DB.DB()
	if err != nil || sqlDB.Ping() != nil {
		health["database"] = "unhealthy"
		health["status"] = "degraded"
	} else {
		health["database"] = "healthy"
	}

	if config.RedisClient != nil {
		if err := config.RedisClient.Ping(c.Request.Context()).Err(); err != nil {
			health["redis"] = "unhealthy"
			health["status"] = "degraded"
		} else {
			health["redis"] = "healthy"
		}
	}

	statusCode := http.StatusOK
	message := "service is healthy"
	if health["status"] == "degraded" {
		statusCode = http.StatusServiceUnavailable
		message = "service is degraded"
	}

	c.JSON(statusCode, model.APIResponse{
		Success: health["status"] == "healthy",
		Message: message,
		Data:    health,
	})
}
