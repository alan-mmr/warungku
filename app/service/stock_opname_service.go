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
	FindByID(c *fiber.Ctx) error
	GetSummary(c *fiber.Ctx) error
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
	req.Notes = normalizeOptionalString(req.Notes)
	if req.ProductID == "" {
		return helper.TranslateError(c, fmt.Errorf("%w: product_id wajib diisi", helper.ErrBadRequest))
	}
	if isInvalidNonNegativeNumber(req.PhysicalStock) {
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
	adjustNote := fmt.Sprintf("Stock opname (%s)", req.Reason)
	if req.Notes != nil && *req.Notes != "" {
		adjustNote = fmt.Sprintf("%s: %s", adjustNote, *req.Notes)
	}

	if err := s.stockRepo.StockAdjust(c.Context(), businessID, model.StockAdjustRequest{
		ProductID:   req.ProductID,
		ActualStock: req.PhysicalStock,
		Note:        adjustNote,
	}, userID); err != nil {
		return helper.TranslateError(c, err)
	}

	opname, err := s.opnameRepo.Create(c.Context(), businessID, req, systemStock, difference, userID)
	if err != nil {
		_ = s.stockRepo.StockAdjust(c.Context(), businessID, model.StockAdjustRequest{
			ProductID:   req.ProductID,
			ActualStock: systemStock,
			Note:        "Rollback stock opname gagal",
		}, userID)
		return helper.TranslateError(c, err)
	}

	return c.Status(fiber.StatusCreated).JSON(helper.CreatedResponse(opname))
}

func (s *stockOpnameService) FindAll(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	productID := strings.TrimSpace(c.Query("product_id"))
	reason := strings.ToLower(strings.TrimSpace(c.Query("reason")))
	if reason != "" && !isValidOpnameReason(reason) {
		return helper.TranslateError(c, fmt.Errorf("%w: reason harus salah satu dari damaged, expired, lost, other", helper.ErrBadRequest))
	}

	var list []model.StockOpname
	var err error
	if productID != "" || reason != "" {
		list, err = s.opnameRepo.FindFiltered(c.Context(), businessID, productID, reason)
	} else {
		list, err = s.opnameRepo.FindAllByBusiness(c.Context(), businessID)
	}
	if err != nil {
		return helper.TranslateError(c, err)
	}
	if list == nil {
		list = []model.StockOpname{}
	}
	return c.JSON(helper.SuccessResponse(list))
}

func (s *stockOpnameService) FindByID(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	opname, err := s.opnameRepo.FindByID(c.Context(), businessID, id)
	if err != nil {
		return helper.TranslateError(c, err)
	}
	return c.JSON(helper.SuccessResponse(opname))
}

func (s *stockOpnameService) GetSummary(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	summary, err := s.opnameRepo.GetSummary(c.Context(), businessID)
	if err != nil {
		return helper.TranslateError(c, err)
	}
	if summary.ByReason == nil {
		summary.ByReason = []model.OpnameReasonBreakdown{}
	}
	return c.JSON(helper.SuccessResponse(summary))
}
