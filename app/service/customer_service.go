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

type CustomerService interface {
	Create(c *fiber.Ctx) error
	FindAll(c *fiber.Ctx) error
	FindByID(c *fiber.Ctx) error
	Update(c *fiber.Ctx) error
	Delete(c *fiber.Ctx) error
	GetSummary(c *fiber.Ctx) error
}

type customerService struct {
	customerRepo repository.CustomerRepository
}

func NewCustomerService(customerRepo repository.CustomerRepository) CustomerService {
	return &customerService{customerRepo: customerRepo}
}

func normalizeOptionalString(val *string) *string {
	if val == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*val)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func (s *customerService) Create(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	var req model.CreateCustomerRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return helper.TranslateError(c, fmt.Errorf("%w: nama pelanggan wajib diisi", helper.ErrBadRequest))
	}

	customer := model.Customer{
		BusinessID: businessID,
		Name:       req.Name,
		Phone:      normalizeOptionalString(req.Phone),
		Note:       normalizeOptionalString(req.Note),
	}

	if err := s.customerRepo.Create(c.Context(), &customer); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.Status(fiber.StatusCreated).JSON(helper.CreatedResponse(customer))
}

func (s *customerService) FindAll(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	search := strings.TrimSpace(c.Query("search"))
	customers, err := s.customerRepo.FindAll(c.Context(), businessID, search)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if customers == nil {
		customers = []model.Customer{}
	}

	return c.JSON(helper.SuccessResponse(customers))
}

func (s *customerService) FindByID(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	customer, err := s.customerRepo.FindByID(c.Context(), businessID, id)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(customer))
}

func (s *customerService) Update(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	var req model.UpdateCustomerRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return helper.TranslateError(c, fmt.Errorf("%w: nama pelanggan wajib diisi", helper.ErrBadRequest))
	}

	customer := model.Customer{
		ID:         id,
		BusinessID: businessID,
		Name:       req.Name,
		Phone:      normalizeOptionalString(req.Phone),
		Note:       normalizeOptionalString(req.Note),
	}

	if err := s.customerRepo.Update(c.Context(), &customer); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(customer))
}

func (s *customerService) Delete(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	if err := s.customerRepo.Delete(c.Context(), businessID, id); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(fiber.Map{
		"message": "pelanggan berhasil dihapus",
		"id":      id,
	}))
}

func (s *customerService) GetSummary(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	summary, err := s.customerRepo.GetSummary(c.Context(), businessID, id)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if summary.RecentTransactions == nil {
		summary.RecentTransactions = []model.Transaction{}
	}
	if summary.ActiveDebts == nil {
		summary.ActiveDebts = []model.Debt{}
	}

	return c.JSON(helper.SuccessResponse(summary))
}
