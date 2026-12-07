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

type StockOpnameService interface {
	Create(c *fiber.Ctx) error
	FindAll(c *fiber.Ctx) error
}

type stockOpnameService struct {
	opnameRepo repository.StockOpnameRepository
	stockRepo  repository.StockRepository
}

func NewStockOpnameService(opnameRepo repository.StockOpnameRepository, stockRepo repository.StockRepository) StockOpnameService {
	return &stockOpnameService{
		opnameRepo: opnameRepo,
		stockRepo:  stockRepo,
	}
}

func isValidOpnameReason(reason string) bool {
	switch reason {
	case "damaged", "expired", "lost", "other":
		return true
	}
	return false
}

func (s *stockOpnameService) Create(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}
	userID, _ := c.Locals(middleware.CtxUserID).(string)

	var req model.CreateStockOpnameRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	req.ProductID = strings.TrimSpace(req.ProductID)
	req.Reason = strings.ToLower(strings.TrimSpace(req.Reason))
	if req.ProductID == "" {
		return helper.TranslateError(c, fmt.Errorf("%w: product_id wajib diisi", helper.ErrBadRequest))
	}
	if req.PhysicalStock < 0 {
		return helper.TranslateError(c, fmt.Errorf("%w: physical_stock tidak boleh negatif", helper.ErrBadRequest))
	}
	if !isValidOpnameReason(req.Reason) {
		return helper.TranslateError(c, fmt.Errorf("%w: reason harus salah satu dari damaged, expired, lost, other", helper.ErrBadRequest))
	}

	systemStock, err := s.opnameRepo.GetProductStock(c.Context(), businessID, req.ProductID)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	difference := req.PhysicalStock - systemStock

	if err := s.stockRepo.StockAdjust(c.Context(), businessID, model.StockAdjustRequest{
		ProductID:   req.ProductID,
		ActualStock: req.PhysicalStock,
		Note:        "",
	}, userID); err != nil {
		return helper.TranslateError(c, err)
	}

	opname, err := s.opnameRepo.Create(c.Context(), businessID, req, systemStock, difference, userID)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	return c.Status(fiber.StatusCreated).JSON(helper.CreatedResponse(opname))
}

func (s *stockOpnameService) FindAll(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	list, err := s.opnameRepo.FindAllByBusiness(c.Context(), businessID)
	if err != nil {
		return helper.TranslateError(c, err)
	}
	if list == nil {
		list = []model.StockOpname{}
	}
	return c.JSON(helper.SuccessResponse(list))
}
