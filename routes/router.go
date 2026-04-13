package routes

import (
	"loan-disbursal-service/constants"
	"loan-disbursal-service/controller"
	"loan-disbursal-service/middleware"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func SetupRouter(
	disbursementCtrl *controller.DisbursementController,
	reconCtrl *controller.ReconciliationController,
	healthCtrl *controller.HealthController,
) *gin.Engine {
	router := gin.New()

	router.Use(middleware.PanicRecoveryMiddleware())
	router.Use(middleware.MetricsMiddleware())
	router.Use(middleware.RateLimiterMiddleware())

	router.GET("/health",
		middleware.RequestContextMiddleware(constants.RouteHealthCheck),
		healthCtrl.HealthCheck,
	)

	router.GET("/metrics", gin.WrapH(promhttp.Handler()))

	api := router.Group("/api/v1")
	api.Use(middleware.AuthMiddleware())
	api.Use(middleware.RequireDatabaseMiddleware())
	{
		disburse := api.Group("/disburse")
		{
			disburse.POST("",
				middleware.RequestContextMiddleware(constants.RouteCreateDisbursement),
				disbursementCtrl.Create,
			)

			disburse.GET("/:id",
				middleware.RequestContextMiddleware(constants.RouteGetDisbursement),
				disbursementCtrl.GetByID,
			)

			disburse.POST("/:id/retry",
				middleware.RequestContextMiddleware(constants.RouteRetryDisbursement),
				disbursementCtrl.Retry,
			)
		}

		reconcile := api.Group("/reconcile")
		{
			reconcile.POST("",
				middleware.RequestContextMiddleware(constants.RouteReconcile),
				reconCtrl.Reconcile,
			)

			reconcile.GET("/mismatches",
				middleware.RequestContextMiddleware(constants.RouteGetMismatches),
				reconCtrl.GetMismatches,
			)
		}
	}

	return router
}
