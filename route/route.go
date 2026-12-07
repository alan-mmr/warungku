package route

import (
	"time"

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
	adminServices ...service.AdminService,
) {
	api := app.Group("/api/v1")

	api.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"code":      200,
			"status":    "OK",
			"app":       cfg.AppName,
			"version":   "2.0.0",
			"timestamp": time.Now().UTC().Format(time.RFC3339),
		})
	})

	if authService != nil {
		auth := api.Group("/auth")
		auth.Post("/register", authService.RegisterOwner)
		auth.Post("/login", authService.Login)
	}

	protected := api.Group("", middleware.RequireAuth(cfg.JWTSecret))
	if authService != nil {
		protected.Get("/auth/me", authService.GetMe)
		protected.Put("/auth/me", authService.UpdateProfile)
		protected.Post("/auth/refresh", authService.RefreshToken)
		protected.Put("/auth/password", authService.ChangePassword)
	}

	admin := protected.Group("/admin", middleware.RequireRole("admin"))
	if len(adminServices) > 0 && adminServices[0] != nil {
		adminSvc := adminServices[0]
		admin.Get("/overview", adminSvc.GetOverview)
		admin.Get("/businesses", adminSvc.FindAllBusinesses)
		admin.Patch("/businesses/:id/status", adminSvc.ToggleBusinessStatus)
		admin.Get("/users", adminSvc.FindAllUsers)
		admin.Patch("/users/:id/status", adminSvc.ToggleUserStatus)
	}

	owner := protected.Group("/owner", middleware.RequireRole("owner"))
	if businessService != nil {
		owner.Put("/business", businessService.UpdateProfile)
	}
	if employeeService != nil {
		owner.Get("/employees", employeeService.FindAll)
		owner.Post("/employees", employeeService.Create)
		owner.Get("/employees/:id", employeeService.FindByID)
		owner.Put("/employees/:id", employeeService.Update)
		owner.Patch("/employees/:id/reset-password", employeeService.ResetPassword)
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
		owner.Put("/products/:id/variants/:variant_id", productService.UpdateVariant)
		owner.Delete("/products/:id/variants/:variant_id", productService.DeleteVariant)
	}
	if stockService != nil {
		owner.Get("/stock/movements", stockService.GetMovements)
		owner.Get("/stock/low-stock", stockService.GetLowStock)
		owner.Post("/stock/in", stockService.StockIn)
		owner.Post("/stock/out", stockService.StockOut)
		owner.Post("/stock/adjust", stockService.StockAdjust)
	}

	SetupInventoryProRoutes(owner, supplierService, stockPurchaseService, stockOpnameService)

	if customerService != nil {
		owner.Delete("/customers/:id", customerService.Delete)
	}
	if txService != nil {
		owner.Post("/transactions/:id/void", txService.Void)
	}
	if expenseService != nil {
		owner.Get("/expenses/summary", expenseService.GetSummary)
		owner.Get("/expenses", expenseService.FindAll)
		owner.Post("/expenses", expenseService.Create)
		owner.Get("/expenses/:id", expenseService.FindByID)
		owner.Put("/expenses/:id", expenseService.Update)
		owner.Delete("/expenses/:id", expenseService.Delete)
	}
	if reportService != nil {
		owner.Get("/reports/dashboard", reportService.OwnerDashboard)
		owner.Get("/reports/monthly", reportService.MonthlyReport)
		owner.Get("/reports/top-products", reportService.TopProducts)
		owner.Get("/reports/financial", reportService.DynamicFinancialReport)
		owner.Get("/reports/debt-aging", reportService.DebtAgingReport)
		owner.Get("/reports/cashier-performance", reportService.CashierPerformance)
		owner.Get("/reports/payment-methods", reportService.PaymentMethodAnalytics)
		owner.Get("/reports/inventory-valuation", reportService.InventoryValuation)
		owner.Get("/reports/export/csv", reportService.ExportCSV)
		owner.Get("/reports/export/debts-csv", reportService.ExportDebtsCSV)
		owner.Get("/reports/export/expenses-csv", reportService.ExportExpensesCSV)
		owner.Get("/reports/export/inventory-csv", reportService.ExportInventoryCSV)
		owner.Get("/reports/export/purchases-csv", reportService.ExportPurchasesCSV)
	}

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
