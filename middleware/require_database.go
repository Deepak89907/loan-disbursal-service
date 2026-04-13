package middleware

import (
	"loan-disbursal-service/config"
	"loan-disbursal-service/utils"

	"github.com/gin-gonic/gin"
)

func RequireDatabaseMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if config.DB == nil {
			utils.ErrorResponse(c, 503, "database is not available")
			c.Abort()
			return
		}
		c.Next()
	}
}
