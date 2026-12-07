package service

import (
	"fmt"
	"math"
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
	FindByID(c *fiber.Ctx) error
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
	req.Note = normalizeOptionalString(req.Note)
	if req.SupplierID == "" || req.ProductID == "" {
		return helper.TranslateError(c, fmt.Errorf("%w: supplier_id dan product_id wajib diisi", helper.ErrBadRequest))
	}
	if math.IsNaN(req.Qty) || math.IsInf(req.Qty, 0) || req.Qty <= 0 {
		return helper.TranslateError(c, fmt.Errorf("%w: qty harus lebih dari 0", helper.ErrBadRequest))
	}
	if math.IsNaN(req.PurchasePrice) || math.IsInf(req.PurchasePrice, 0) || req.PurchasePrice <= 0 {
		return helper.TranslateError(c, fmt.Errorf("%w: purchase_price harus lebih dari 0", helper.ErrBadRequest))
	}

	supplier, err := s.supplierRepo.FindByID(c.Context(), businessID, req.SupplierID)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	totalPrice := math.Round((req.Qty*req.PurchasePrice)*100) / 100

	purchase, err := s.purchaseRepo.Create(c.Context(), businessID, req, totalPrice, userID)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	stockNote := fmt.Sprintf("Restock dari supplier %s", supplier.Name)
	if req.Note != nil && *req.Note != "" {
		stockNote = fmt.Sprintf("%s: %s", stockNote, *req.Note)
	}
	purchasePrice := req.PurchasePrice
	if err := s.stockRepo.StockIn(c.Context(), businessID, model.StockInRequest{
		ProductID: req.ProductID,
		Qty:       req.Qty,
		CostPrice: &purchasePrice,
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

	supplierID := strings.TrimSpace(c.Query("supplier_id"))
	productID := strings.TrimSpace(c.Query("product_id"))

	var list []model.StockPurchase
	var err error
	if supplierID != "" || productID != "" {
		list, err = s.purchaseRepo.FindFiltered(c.Context(), businessID, supplierID, productID)
	} else {
		list, err = s.purchaseRepo.FindAllByBusiness(c.Context(), businessID)
	}
	if err != nil {
		return helper.TranslateError(c, err)
	}
	if list == nil {
		list = []model.StockPurchase{}
	}
	return c.JSON(helper.SuccessResponse(list))
}

func (s *stockPurchaseService) FindByID(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	purchase, err := s.purchaseRepo.FindByID(c.Context(), businessID, id)
	if err != nil {
		return helper.TranslateError(c, err)
	}
	return c.JSON(helper.SuccessResponse(purchase))
}
