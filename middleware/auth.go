package middleware

import (
	"loan-disbursal-service/constants"
	"loan-disbursal-service/utils"
	"strings"

	"github.com/gin-gonic/gin"
)

func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := c.GetHeader(constants.HeaderAuthToken)
		if token == "" {
			utils.ErrorResponse(c, 401, "missing authorization header")
			c.Abort()
			return
		}

		token = strings.TrimPrefix(token, "Bearer ")
		if !validateToken(token) {
			utils.ErrorResponse(c, 401, "invalid or expired token")
			c.Abort()
			return
		}

		c.Next()
	}
}

// Placeholder: replace with actual JWT/token validation.
func validateToken(token string) bool {
	return token != ""
}
