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

type ExpenseService interface {
	Create(c *fiber.Ctx) error
	FindAll(c *fiber.Ctx) error
	FindByID(c *fiber.Ctx) error
	Update(c *fiber.Ctx) error
	Delete(c *fiber.Ctx) error
	GetSummary(c *fiber.Ctx) error
}

type expenseService struct {
	expenseRepo repository.ExpenseRepository
}

func NewExpenseService(expenseRepo repository.ExpenseRepository) ExpenseService {
	return &expenseService{expenseRepo: expenseRepo}
}

func isValidExpenseCategory(category string) bool {
	return category == "bahan" || category == "listrik" || category == "gaji" || category == "sewa" || category == "lainnya"
}

func ValidateExpenseRequest(req *model.CreateExpenseRequest, defaultCategory bool) (time.Time, error) {
	if math.IsNaN(req.Amount) || math.IsInf(req.Amount, 0) || req.Amount <= 0 {
		return time.Time{}, fmt.Errorf("%w: nominal pengeluaran harus lebih dari 0", helper.ErrBadRequest)
	}

	req.Category = strings.ToLower(strings.TrimSpace(req.Category))
	if req.Category == "" && defaultCategory {
		req.Category = "lainnya"
	}
	if !isValidExpenseCategory(req.Category) {
		return time.Time{}, fmt.Errorf("%w: kategori pengeluaran harus bahan, listrik, gaji, sewa, atau lainnya", helper.ErrBadRequest)
	}

	req.Note = strings.TrimSpace(req.Note)

	spentTime := time.Now()
	if req.SpentAt != nil {
		raw := strings.TrimSpace(*req.SpentAt)
		if raw != "" {
			if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
				spentTime = parsed
			} else if parsed, err := time.Parse("2006-01-02", raw); err == nil {
				spentTime = parsed
			} else {
				return time.Time{}, fmt.Errorf("%w: format spent_at harus YYYY-MM-DD atau RFC3339", helper.ErrBadRequest)
			}
		}
	}

	return spentTime, nil
}

func ParseExpenseFilter(category, date, month, startDate, endDate string) (model.ExpenseFilter, error) {
	filter := model.ExpenseFilter{
		Category:  strings.ToLower(strings.TrimSpace(category)),
		Date:      strings.TrimSpace(date),
		Month:     strings.TrimSpace(month),
		StartDate: strings.TrimSpace(startDate),
		EndDate:   strings.TrimSpace(endDate),
	}

	if filter.Category != "" && !isValidExpenseCategory(filter.Category) {
		return filter, fmt.Errorf("%w: kategori pengeluaran harus bahan, listrik, gaji, sewa, atau lainnya", helper.ErrBadRequest)
	}

	if filter.Date != "" {
		if _, err := time.Parse("2006-01-02", filter.Date); err != nil {
			return filter, fmt.Errorf("%w: format date harus YYYY-MM-DD", helper.ErrBadRequest)
		}
	}

	if filter.Month != "" {
		if _, err := time.Parse("2006-01", filter.Month); err != nil {
			return filter, fmt.Errorf("%w: format month harus YYYY-MM", helper.ErrBadRequest)
		}
	}

	var startParsed, endParsed time.Time
	var err error
	if filter.StartDate != "" {
		startParsed, err = time.Parse("2006-01-02", filter.StartDate)
		if err != nil {
			return filter, fmt.Errorf("%w: format start_date harus YYYY-MM-DD", helper.ErrBadRequest)
		}
	}
	if filter.EndDate != "" {
		endParsed, err = time.Parse("2006-01-02", filter.EndDate)
		if err != nil {
			return filter, fmt.Errorf("%w: format end_date harus YYYY-MM-DD", helper.ErrBadRequest)
		}
	}
	if filter.StartDate != "" && filter.EndDate != "" && startParsed.After(endParsed) {
		return filter, fmt.Errorf("%w: start_date tidak boleh lebih besar dari end_date", helper.ErrBadRequest)
	}

	return filter, nil
}

func (s *expenseService) Create(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}
	userID, ok := c.Locals(middleware.CtxUserID).(string)
	if !ok || userID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	var req model.CreateExpenseRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	spentTime, err := ValidateExpenseRequest(&req, true)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	expense := model.Expense{
		BusinessID: businessID,
		Category:   req.Category,
		Amount:     req.Amount,
		Note:       req.Note,
		SpentAt:    spentTime,
		CreatedBy:  &userID,
	}

	if err := s.expenseRepo.Create(c.Context(), &expense); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.Status(fiber.StatusCreated).JSON(helper.CreatedResponse(expense))
}

func (s *expenseService) FindAll(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	filter, err := ParseExpenseFilter(
		c.Query("category"),
		c.Query("date"),
		c.Query("month"),
		c.Query("start_date"),
		c.Query("end_date"),
	)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	expenses, err := s.expenseRepo.FindAll(c.Context(), businessID, filter)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if expenses == nil {
		expenses = []model.Expense{}
	}

	return c.JSON(helper.SuccessResponse(expenses))
}

func (s *expenseService) FindByID(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	expense, err := s.expenseRepo.FindByID(c.Context(), businessID, id)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(expense))
}

func (s *expenseService) Update(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	var req model.CreateExpenseRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	spentTime, err := ValidateExpenseRequest(&req, false)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	expense := model.Expense{
		ID:         id,
		BusinessID: businessID,
		Category:   req.Category,
		Amount:     req.Amount,
		Note:       req.Note,
		SpentAt:    spentTime,
	}

	if err := s.expenseRepo.Update(c.Context(), &expense); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(expense))
}

func (s *expenseService) Delete(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	if err := s.expenseRepo.Delete(c.Context(), businessID, id); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(fiber.Map{
		"message": "pengeluaran berhasil dihapus",
		"id":      id,
	}))
}

func (s *expenseService) GetSummary(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	startDate, endDate, err := ResolveExportDateRange(
		c.Query("start_date"),
		c.Query("end_date"),
		c.Query("month"),
		c.Query("date"),
		time.Now(),
	)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	summary, err := s.expenseRepo.GetSummary(c.Context(), businessID, startDate, endDate)
	if err != nil {
		return helper.TranslateError(c, err)
	}
	if summary.ByCategory == nil {
		summary.ByCategory = []model.ExpenseCategorySummaryItem{}
	}

	return c.JSON(helper.SuccessResponse(summary))
}
