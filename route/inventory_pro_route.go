package route

import (
	"warungku/app/service"

	"github.com/gofiber/fiber/v2"
)

func SetupInventoryProRoutes(owner fiber.Router, supplierSvc service.SupplierService, purchaseSvc service.StockPurchaseService, opnameSvc service.StockOpnameService) {
	if supplierSvc != nil {
		owner.Get("/suppliers", supplierSvc.FindAll)
		owner.Post("/suppliers", supplierSvc.Create)
		owner.Get("/suppliers/:id", supplierSvc.FindByID)
		owner.Get("/suppliers/:id/summary", supplierSvc.GetSummary)
		owner.Put("/suppliers/:id", supplierSvc.Update)
		owner.Delete("/suppliers/:id", supplierSvc.Delete)
	}
	if purchaseSvc != nil {
		owner.Post("/stock/purchases", purchaseSvc.Create)
		owner.Get("/stock/purchases", purchaseSvc.FindAll)
		owner.Get("/stock/purchases/:id", purchaseSvc.FindByID)
	}
	if opnameSvc != nil {
		owner.Post("/stock/opname", opnameSvc.Create)
		owner.Get("/stock/opnames/summary", opnameSvc.GetSummary)
		owner.Get("/stock/opnames", opnameSvc.FindAll)
		owner.Get("/stock/opnames/:id", opnameSvc.FindByID)
	}
}
