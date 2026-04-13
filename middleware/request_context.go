package middleware

import (
	"context"
	"loan-disbursal-service/constants"
	"loan-disbursal-service/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func RequestContextMiddleware(routeName string) gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := c.GetHeader(constants.HeaderRequestID)
		if requestID == "" {
			requestID = uuid.New().String()
		}

		customerID := c.GetHeader(constants.HeaderCustomerID)
		if customerID == "" {
			customerID = "anonymous"
		}

		logger := utils.NewPrefixedLogger(requestID, customerID, routeName)

		ctx := context.WithValue(c.Request.Context(), constants.CtxKeyRequestID, requestID)
		ctx = context.WithValue(ctx, constants.CtxKeyCustomerID, customerID)
		ctx = context.WithValue(ctx, constants.CtxKeyRouteName, routeName)
		ctx = context.WithValue(ctx, constants.CtxKeyLogger, logger)

		c.Request = c.Request.WithContext(ctx)

		c.Set(constants.CtxKeyRequestID, requestID)
		c.Set(constants.CtxKeyCustomerID, customerID)
		c.Set(constants.CtxKeyLogger, logger)

		logger.Info("request started",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
		)

		c.Next()

		logger.Info("request completed",
			"status", c.Writer.Status(),
		)
	}
}
