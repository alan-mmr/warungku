package route

import (
	"warungku/app/service"

	"github.com/gofiber/fiber/v2"
)

// SetupInventoryProRoutes mendaftarkan endpoint Inventory Pro (Aditya)
// pada group owner yang sudah dibuat di dalam SetupRoutes.
func SetupInventoryProRoutes(owner fiber.Router, supplierSvc service.SupplierService, purchaseSvc service.StockPurchaseService, opnameSvc service.StockOpnameService) {
	// === Inventory Pro (Aditya) ===
	owner.Get("/suppliers", supplierSvc.FindAll)
	owner.Post("/suppliers", supplierSvc.Create)
	owner.Get("/suppliers/:id", supplierSvc.FindByID)
	owner.Put("/suppliers/:id", supplierSvc.Update)
	owner.Delete("/suppliers/:id", supplierSvc.Delete)
	owner.Post("/stock/purchases", purchaseSvc.Create)
	owner.Get("/stock/purchases", purchaseSvc.FindAll)
	owner.Post("/stock/opname", opnameSvc.Create)
	owner.Get("/stock/opnames", opnameSvc.FindAll)
}
