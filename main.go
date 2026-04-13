package main

import (
	"context"
	"fmt"
	"loan-disbursal-service/config"
	"loan-disbursal-service/controller"
	"loan-disbursal-service/model"
	"loan-disbursal-service/repository"
	"loan-disbursal-service/routes"
	"loan-disbursal-service/service"
	"loan-disbursal-service/utils"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
)

func main() {
	utils.InitLogger()

	utils.LogStartup("loading configuration")
	if err := config.LoadEnv(); err != nil {
		utils.LogStartup(fmt.Sprintf("FATAL: failed to load env: %v", err))
		os.Exit(1)
	}

	if config.Env.EnableDatabase {
		utils.LogStartup("connecting to database")
		if err := config.InitDatabase(); err != nil {
			utils.LogStartup(fmt.Sprintf("FATAL: failed to connect to database: %v", err))
			os.Exit(1)
		}
		utils.LogStartup("connected to database")
	} else {
		utils.LogStartup("database disabled via ENABLE_DATABASE")
	}

	if config.Env.EnableRedis {
		utils.LogStartup("connecting to redis")
		if err := config.InitRedis(); err != nil {
			utils.LogStartup(fmt.Sprintf("WARNING: redis not available: %v", err))
		} else {
			utils.LogStartup("connected to redis")
		}
	} else {
		utils.LogStartup("redis disabled via ENABLE_REDIS")
	}

	if config.Env.EnableKafka {
		utils.LogStartup("connecting to kafka")
		if err := config.InitKafka(); err != nil {
			utils.LogStartup(fmt.Sprintf("WARNING: kafka not available: %v", err))
		} else {
			utils.LogStartup("connected to kafka")
		}
	} else {
		utils.LogStartup("kafka disabled via ENABLE_KAFKA")
	}

	var worker *service.PaymentWorker

	if config.DB != nil {
		utils.LogStartup("seeding payment channels")
		seedChannels()
	}

	// -- Dependency injection --
	disbursementRepo := repository.NewDisbursementRepository(config.DB)
	attemptRepo := repository.NewPaymentAttemptRepository(config.DB)
	channelRepo := repository.NewChannelRepository(config.DB)
	idempotencyRepo := repository.NewIdempotencyRepository(config.DB)
	reconRepo := repository.NewReconciliationRepository(config.DB)
	balanceRepo := repository.NewAccountBalanceRepository(config.DB)

	gateway := service.NewPaymentGateway()
	channelSvc := service.NewChannelService(channelRepo)
	lockMgr := service.NewDisbursementLockManager()

	disbursementSvc := service.NewDisbursementService(
		config.DB, disbursementRepo, attemptRepo, idempotencyRepo, balanceRepo, channelSvc, gateway, lockMgr,
	)

	reconSvc := service.NewReconciliationService(config.DB, reconRepo, attemptRepo, disbursementRepo, balanceRepo)

	disbursementCtrl := controller.NewDisbursementController(disbursementSvc)
	reconCtrl := controller.NewReconciliationController(reconSvc)
	healthCtrl := controller.NewHealthController()

	if config.Env.EnableBackgroundWorker {
		worker = service.NewPaymentWorker(disbursementRepo, attemptRepo, disbursementSvc, gateway)
		worker.Start()
	} else {
		utils.LogStartup("background worker disabled via ENABLE_BACKGROUND_WORKER")
	}

	// -- HTTP server --
	if config.Env.AppEnv != "development" {
		gin.SetMode(gin.ReleaseMode)
	}

	router := routes.SetupRouter(disbursementCtrl, reconCtrl, healthCtrl)

	server := &http.Server{
		Addr:         ":" + config.Env.AppPort,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		utils.LogStartup(fmt.Sprintf("server starting on port %s", config.Env.AppPort))
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			utils.LogStartup(fmt.Sprintf("FATAL: server error: %v", err))
			os.Exit(1)
		}
	}()

	// -- Graceful shutdown --
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	utils.LogStartup("shutting down server")
	if worker != nil {
		worker.Stop()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		utils.LogStartup(fmt.Sprintf("server forced to shutdown: %v", err))
	}

	if config.KafkaProducer != nil {
		_ = config.KafkaProducer.Close()
	}

	utils.LogStartup("server stopped")
}

func seedChannels() {
	channels := []model.Channel{
		{Name: "IMPS", MaxLimit: 500000, SuccessRate: 0.95, Cost: 5.0, IsActive: true},
		{Name: "NEFT", MaxLimit: 10000000, SuccessRate: 0.98, Cost: 2.5, IsActive: true},
		{Name: "UPI", MaxLimit: 100000, SuccessRate: 0.92, Cost: 0.0, IsActive: true},
	}

	for _, ch := range channels {
		var existing model.Channel
		result := config.DB.Where("name = ?", ch.Name).First(&existing)
		if result.Error != nil {
			config.DB.Create(&ch)
		}
	}
}
