package route

import (
	"warungku/app/service"
	"warungku/config"
	"warungku/middleware"

	"github.com/gofiber/fiber/v2"
)

func SetupRoutes(
	app *fiber.App,
	cfg *config.Config,
	authService service.AuthService,
	businessService service.BusinessService,
	employeeService service.EmployeeService,
	categoryService service.CategoryService,
	productService service.ProductService,
	stockService service.StockService,
	customerService service.CustomerService,
	txService service.TransactionService,
	debtService service.DebtService,
	expenseService service.ExpenseService,
	reportService service.ReportService,
	supplierService service.SupplierService,
	stockPurchaseService service.StockPurchaseService,
	stockOpnameService service.StockOpnameService,
) {
	api := app.Group("/api/v1")

	// Public Health Check
	api.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"code":    200,
			"status":  "OK",
			"app":     cfg.AppName,
			"version": "1.0.0",
		})
	})

	// Public Auth Endpoints
	auth := api.Group("/auth")
	auth.Post("/register", authService.RegisterOwner)
	auth.Post("/login", authService.Login)

	// Protected Endpoints
	protected := api.Group("", middleware.RequireAuth(cfg.JWTSecret))
	protected.Get("/auth/me", authService.GetMe)
	protected.Put("/auth/password", authService.ChangePassword)

	// Admin Platform Endpoints (Role Guard: admin only)
	_ = protected.Group("/admin", middleware.RequireRole("admin"))

	// Owner Only Endpoints (Role Guard: owner only)
	owner := protected.Group("/owner", middleware.RequireRole("owner"))
	if businessService != nil {
		owner.Put("/business", businessService.UpdateProfile)
	}
	if employeeService != nil {
		owner.Get("/employees", employeeService.FindAll)
		owner.Post("/employees", employeeService.Create)
		owner.Patch("/employees/:id/status", employeeService.ToggleStatus)
	}
	if categoryService != nil {
		owner.Post("/categories", categoryService.Create)
		owner.Put("/categories/:id", categoryService.Update)
		owner.Delete("/categories/:id", categoryService.Delete)
	}
	if productService != nil {
		owner.Post("/products", productService.Create)
		owner.Put("/products/:id", productService.Update)
		owner.Delete("/products/:id", productService.Delete)
		owner.Post("/products/:id/variants", productService.CreateVariant)
	}
	if stockService != nil {
		owner.Get("/stock/movements", stockService.GetMovements)
		owner.Get("/stock/low-stock", stockService.GetLowStock)
	}

	// === Inventory Pro (Aditya) ===
	if supplierService != nil {
		SetupInventoryProRoutes(owner, supplierService, stockPurchaseService, stockOpnameService)
	}
	if txService != nil {
		owner.Post("/transactions/:id/void", txService.Void)
	}
	if expenseService != nil {
		owner.Get("/expenses", expenseService.FindAll)
		owner.Post("/expenses", expenseService.Create)
		owner.Get("/expenses/:id", expenseService.FindByID)
		owner.Put("/expenses/:id", expenseService.Update)
		owner.Delete("/expenses/:id", expenseService.Delete)
	}
	if reportService != nil {
		owner.Get("/reports/monthly", reportService.MonthlyReport)
		owner.Get("/reports/top-products", reportService.TopProducts)
		owner.Get("/reports/financial", reportService.DynamicFinancialReport)
		owner.Get("/reports/debt-aging", reportService.DebtAgingReport)
		owner.Get("/reports/cashier-performance", reportService.CashierPerformance)
		owner.Get("/reports/payment-methods", reportService.PaymentMethodAnalytics)
		owner.Get("/reports/export/csv", reportService.ExportCSV)
		owner.Get("/reports/export/debts-csv", reportService.ExportDebtsCSV)
		owner.Get("/reports/export/expenses-csv", reportService.ExportExpensesCSV)
	}

	// Business Scoped Endpoints (Role Guard: owner & cashier)
	pos := protected.Group("/pos", middleware.RequireRole("owner", "cashier"))
	if businessService != nil {
		pos.Get("/business", businessService.GetProfile)
	}
	if categoryService != nil {
		pos.Get("/categories", categoryService.FindAll)
		pos.Get("/categories/:id", categoryService.FindByID)
	}
	if productService != nil {
		pos.Get("/products", productService.FindAll)
		pos.Get("/products/:id", productService.FindByID)
	}
	if stockService != nil {
		pos.Get("/stock/low", stockService.GetLowStock)
	}
	if customerService != nil {
		pos.Get("/customers", customerService.FindAll)
		pos.Post("/customers", customerService.Create)
		pos.Get("/customers/:id", customerService.FindByID)
		pos.Put("/customers/:id", customerService.Update)
		pos.Get("/customers/:id/summary", customerService.GetSummary)
	}
	if txService != nil {
		pos.Post("/transactions/preview", txService.Preview)
		pos.Post("/transactions", txService.Create)
		pos.Get("/transactions", txService.FindAll)
		pos.Get("/transactions/:id", txService.FindByID)
		pos.Get("/transactions/:id/receipt", txService.GetReceipt)
		pos.Get("/transactions/:id/payments", txService.GetPayments)
		pos.Post("/shifts/open", txService.OpenShift)
		pos.Get("/shifts/current", txService.GetCurrentShift)
		pos.Post("/shifts/close", txService.CloseShift)
		pos.Get("/shifts", txService.FindShifts)
	}
	if debtService != nil {
		pos.Get("/debts", debtService.FindAll)
		pos.Get("/debts/summary", debtService.GetSummary)
		pos.Get("/debts/overdue", debtService.FindOverdue)
		pos.Get("/debts/:id", debtService.FindByID)
		pos.Get("/debts/:id/reminder", debtService.GetReminder)
		pos.Patch("/debts/:id/due-date", debtService.UpdateDueDate)
		pos.Post("/debts/:id/payments", debtService.Pay)
	}
	if reportService != nil {
		pos.Get("/reports/daily", reportService.DailyReport)
		pos.Get("/reports/cashier-summary", reportService.CashierSummary)
	}
}
