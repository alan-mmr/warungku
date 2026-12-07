package service

import (
	"fmt"
	"math"
	"strings"
	"time"

	"warungku/app/model"
	"warungku/app/repository"
	"warungku/helper"
	"warungku/middleware"

	"github.com/gofiber/fiber/v2"
)

type StockService interface {
	StockIn(c *fiber.Ctx) error
	StockOut(c *fiber.Ctx) error
	StockAdjust(c *fiber.Ctx) error
	GetMovements(c *fiber.Ctx) error
	GetLowStock(c *fiber.Ctx) error
}

type stockService struct {
	stockRepo repository.StockRepository
}

func NewStockService(stockRepo repository.StockRepository) StockService {
	return &stockService{stockRepo: stockRepo}
}

func (s *stockService) StockIn(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}
	userID, ok := c.Locals(middleware.CtxUserID).(string)
	if !ok || userID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	var req model.StockInRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	req.ProductID = strings.TrimSpace(req.ProductID)
	req.Note = strings.TrimSpace(req.Note)
	if req.ProductID == "" || math.IsNaN(req.Qty) || math.IsInf(req.Qty, 0) || req.Qty <= 0 {
		return helper.TranslateError(c, fmt.Errorf("%w: product_id dan kuantitas valid (> 0) wajib diisi", helper.ErrBadRequest))
	}
	if req.CostPrice != nil && isInvalidNonNegativeNumber(*req.CostPrice) {
		return helper.TranslateError(c, fmt.Errorf("%w: cost_price tidak boleh negatif", helper.ErrBadRequest))
	}

	if err := s.stockRepo.StockIn(c.Context(), businessID, req, userID); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(fiber.Map{
		"message":    "stok masuk berhasil dicatat",
		"product_id": req.ProductID,
		"qty":        req.Qty,
	}))
}

func (s *stockService) StockOut(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}
	userID, ok := c.Locals(middleware.CtxUserID).(string)
	if !ok || userID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	var req model.StockOutRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	req.ProductID = strings.TrimSpace(req.ProductID)
	req.Note = strings.TrimSpace(req.Note)
	if req.ProductID == "" || math.IsNaN(req.Qty) || math.IsInf(req.Qty, 0) || req.Qty <= 0 {
		return helper.TranslateError(c, fmt.Errorf("%w: product_id dan kuantitas keluar valid (> 0) wajib diisi", helper.ErrBadRequest))
	}

	if err := s.stockRepo.StockOut(c.Context(), businessID, req, userID); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(fiber.Map{
		"message":    "stok keluar berhasil dicatat",
		"product_id": req.ProductID,
		"qty":        req.Qty,
	}))
}

func (s *stockService) StockAdjust(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}
	userID, ok := c.Locals(middleware.CtxUserID).(string)
	if !ok || userID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	var req model.StockAdjustRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	req.ProductID = strings.TrimSpace(req.ProductID)
	req.Note = strings.TrimSpace(req.Note)
	if req.ProductID == "" || isInvalidNonNegativeNumber(req.ActualStock) {
		return helper.TranslateError(c, fmt.Errorf("%w: product_id dan actual_stock (>= 0) wajib diisi", helper.ErrBadRequest))
	}

	if err := s.stockRepo.StockAdjust(c.Context(), businessID, req, userID); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(fiber.Map{
		"message":      "penyesuaian stok opname berhasil",
		"product_id":   req.ProductID,
		"actual_stock": req.ActualStock,
	}))
}

func (s *stockService) GetMovements(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	productID := strings.TrimSpace(c.Query("product_id"))
	mvType := strings.ToLower(strings.TrimSpace(c.Query("type")))
	if mvType != "" && mvType != "in" && mvType != "out" && mvType != "adjust" && mvType != "sale" && mvType != "void_return" {
		return helper.TranslateError(c, fmt.Errorf("%w: parameter type harus in, out, adjust, sale, atau void_return", helper.ErrBadRequest))
	}

	startDate := strings.TrimSpace(c.Query("start_date"))
	endDate := strings.TrimSpace(c.Query("end_date"))
	var startParsed, endParsed time.Time
	var err error
	if startDate != "" {
		startParsed, err = time.Parse("2006-01-02", startDate)
		if err != nil {
			return helper.TranslateError(c, fmt.Errorf("%w: format start_date harus YYYY-MM-DD", helper.ErrBadRequest))
		}
	}
	if endDate != "" {
		endParsed, err = time.Parse("2006-01-02", endDate)
		if err != nil {
			return helper.TranslateError(c, fmt.Errorf("%w: format end_date harus YYYY-MM-DD", helper.ErrBadRequest))
		}
	}
	if startDate != "" && endDate != "" && startParsed.After(endParsed) {
		return helper.TranslateError(c, fmt.Errorf("%w: start_date tidak boleh lebih besar dari end_date", helper.ErrBadRequest))
	}

	var movements []model.StockMovement
	if mvType != "" || startDate != "" || endDate != "" {
		movements, err = s.stockRepo.GetMovementsFiltered(c.Context(), businessID, model.StockMovementFilter{
			ProductID: productID,
			Type:      mvType,
			StartDate: startDate,
			EndDate:   endDate,
		})
	} else {
		movements, err = s.stockRepo.GetMovements(c.Context(), businessID, productID)
	}
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if movements == nil {
		movements = []model.StockMovement{}
	}

	return c.JSON(helper.SuccessResponse(movements))
}

func (s *stockService) GetLowStock(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	lowStocks, err := s.stockRepo.GetLowStock(c.Context(), businessID)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if lowStocks == nil {
		lowStocks = []model.Product{}
	}

	return c.JSON(helper.SuccessResponse(lowStocks))
}
