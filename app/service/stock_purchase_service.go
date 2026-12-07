package service

import (
	"fmt"
	"strings"

	"warungku/app/model"
	"warungku/app/repository"
	"warungku/helper"
	"warungku/middleware"

	"github.com/gofiber/fiber/v2"
)

type StockPurchaseService interface {
	Create(c *fiber.Ctx) error
	FindAll(c *fiber.Ctx) error
}

type stockPurchaseService struct {
	purchaseRepo repository.StockPurchaseRepository
	supplierRepo repository.SupplierRepository
	stockRepo    repository.StockRepository
}

func NewStockPurchaseService(purchaseRepo repository.StockPurchaseRepository, supplierRepo repository.SupplierRepository, stockRepo repository.StockRepository) StockPurchaseService {
	return &stockPurchaseService{
		purchaseRepo: purchaseRepo,
		supplierRepo: supplierRepo,
		stockRepo:    stockRepo,
	}
}

func (s *stockPurchaseService) Create(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}
	userID, _ := c.Locals(middleware.CtxUserID).(string)

	var req model.CreateStockPurchaseRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	req.SupplierID = strings.TrimSpace(req.SupplierID)
	req.ProductID = strings.TrimSpace(req.ProductID)
	if req.SupplierID == "" || req.ProductID == "" {
		return helper.TranslateError(c, fmt.Errorf("%w: supplier_id dan product_id wajib diisi", helper.ErrBadRequest))
	}
	if req.Qty <= 0 {
		return helper.TranslateError(c, fmt.Errorf("%w: qty harus lebih dari 0", helper.ErrBadRequest))
	}
	if req.PurchasePrice <= 0 {
		return helper.TranslateError(c, fmt.Errorf("%w: purchase_price harus lebih dari 0", helper.ErrBadRequest))
	}

	// Validasi supplier milik business_id yang sama (FindByID sudah filter business_id)
	if _, err := s.supplierRepo.FindByID(c.Context(), businessID, req.SupplierID); err != nil {
		return helper.TranslateError(c, err)
	}

	totalPrice := req.Qty * req.PurchasePrice

	purchase, err := s.purchaseRepo.Create(c.Context(), businessID, req, totalPrice, userID)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	// best-effort compensation: StockIn punya tx sendiri, tidak bisa dibungkus dalam tx yang sama
	stockNote := ""
	if req.Note != nil {
		stockNote = *req.Note
	}
	if err := s.stockRepo.StockIn(c.Context(), businessID, model.StockInRequest{
		ProductID: req.ProductID,
		Qty:       req.Qty,
		Note:      stockNote,
	}, userID); err != nil {
		_ = s.purchaseRepo.Delete(c.Context(), businessID, purchase.ID)
		return helper.TranslateError(c, err)
	}

	return c.Status(fiber.StatusCreated).JSON(helper.CreatedResponse(purchase))
}

func (s *stockPurchaseService) FindAll(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	list, err := s.purchaseRepo.FindAllByBusiness(c.Context(), businessID)
	if err != nil {
		return helper.TranslateError(c, err)
	}
	if list == nil {
		list = []model.StockPurchase{}
	}
	return c.JSON(helper.SuccessResponse(list))
}
