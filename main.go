package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"warungku/app/repository"
	"warungku/app/service"
	"warungku/config"
	"warungku/route"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
)

func main() {
	cfg := config.LoadConfig()

	dbPool, err := config.NewDatabasePool(cfg.DatabaseURL)
	if err != nil {
		log.Printf("[WARN] Database connection failed: %v", err)
		log.Println("[INFO] Pastikan PostgreSQL aktif dan database 'warungku_db' sudah dibuat.")
	} else {
		defer dbPool.Close()
		log.Println("[OK] Database connection pool established successfully.")
	}

	userRepo := repository.NewUserRepository(dbPool)
	businessRepo := repository.NewBusinessRepository(dbPool)
	categoryRepo := repository.NewCategoryRepository(dbPool)
	productRepo := repository.NewProductRepository(dbPool)
	stockRepo := repository.NewStockRepository(dbPool)
	customerRepo := repository.NewCustomerRepository(dbPool)
	txRepo := repository.NewTransactionRepository(dbPool)
	debtRepo := repository.NewDebtRepository(dbPool)
	expenseRepo := repository.NewExpenseRepository(dbPool)
	reportRepo := repository.NewReportRepository(dbPool)
	supplierRepo := repository.NewSupplierRepository(dbPool)
	stockPurchaseRepo := repository.NewStockPurchaseRepository(dbPool)
	stockOpnameRepo := repository.NewStockOpnameRepository(dbPool)
	adminRepo := repository.NewAdminRepository(dbPool)

	authService := service.NewAuthService(userRepo, cfg.JWTSecret, cfg.JWTAccessExpMinutes)
	businessService := service.NewBusinessService(businessRepo)
	employeeService := service.NewEmployeeService(userRepo)
	categoryService := service.NewCategoryService(categoryRepo)
	productService := service.NewProductService(productRepo)
	stockService := service.NewStockService(stockRepo)
	customerService := service.NewCustomerService(customerRepo)
	txService := service.NewTransactionService(txRepo)
	debtService := service.NewDebtService(debtRepo)
	expenseService := service.NewExpenseService(expenseRepo)
	reportService := service.NewReportService(reportRepo)
	supplierService := service.NewSupplierService(supplierRepo)
	stockPurchaseService := service.NewStockPurchaseService(stockPurchaseRepo, supplierRepo, stockRepo)
	stockOpnameService := service.NewStockOpnameService(stockOpnameRepo, stockRepo)
	adminService := service.NewAdminService(adminRepo)

	app := fiber.New(fiber.Config{
		AppName:      cfg.AppName,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	})

	app.Use(logger.New())
	app.Use(recover.New())
	app.Use(cors.New())

	route.SetupRoutes(
		app,
		cfg,
		authService,
		businessService,
		employeeService,
		categoryService,
		productService,
		stockService,
		customerService,
		txService,
		debtService,
		expenseService,
		reportService,
		supplierService,
		stockPurchaseService,
		stockOpnameService,
		adminService,
	)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-quit
		log.Println("[INFO] Shutting down server gracefully...")
		if err := app.ShutdownWithTimeout(10 * time.Second); err != nil {
			log.Printf("[WARN] Graceful shutdown error: %v", err)
		}
	}()

	log.Printf("[READY] %s backend running on port :%s\n", cfg.AppName, cfg.AppPort)
	if err := app.Listen(":" + cfg.AppPort); err != nil {
		log.Fatalf("[FATAL] Server failed to start: %v", err)
	}
}
