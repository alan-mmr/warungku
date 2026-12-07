package service

import (
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"warungku/app/model"
	"warungku/app/repository"
	"warungku/helper"
	"warungku/middleware"

	"github.com/gofiber/fiber/v2"
)

type DebtService interface {
	FindAll(c *fiber.Ctx) error
	FindOverdue(c *fiber.Ctx) error
	GetSummary(c *fiber.Ctx) error
	FindByID(c *fiber.Ctx) error
	GetReminder(c *fiber.Ctx) error
	UpdateDueDate(c *fiber.Ctx) error
	Pay(c *fiber.Ctx) error
}

type debtService struct {
	debtRepo repository.DebtRepository
}

func NewDebtService(debtRepo repository.DebtRepository) DebtService {
	return &debtService{debtRepo: debtRepo}
}

func ComputeDebtOverdueStatus(status string, dueDate *string, now time.Time) (bool, int) {
	if status != "open" || dueDate == nil || strings.TrimSpace(*dueDate) == "" {
		return false, 0
	}
	parsed, err := time.Parse("2006-01-02", strings.TrimSpace(*dueDate))
	if err != nil {
		return false, 0
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	dueDay := time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.UTC)
	if !dueDay.Before(today) {
		return false, 0
	}
	days := int(today.Sub(dueDay).Hours() / 24)
	return true, days
}

func FormatWhatsAppNumber(phone string) string {
	var digits strings.Builder
	for _, r := range phone {
		if unicode.IsDigit(r) {
			digits.WriteRune(r)
		}
	}
	cleaned := digits.String()
	if cleaned == "" {
		return ""
	}
	if strings.HasPrefix(cleaned, "0") {
		return "62" + cleaned[1:]
	}
	return cleaned
}

func BuildDebtReminderMessage(businessName string, debt *model.Debt) (string, string) {
	store := strings.TrimSpace(businessName)
	if store == "" {
		store = "WarungKu"
	}
	customer := strings.TrimSpace(debt.CustomerName)
	if customer == "" {
		customer = "Pelanggan"
	}

	dueText := ""
	if debt.DueDate != nil && strings.TrimSpace(*debt.DueDate) != "" {
		if debt.IsOverdue {
			dueText = fmt.Sprintf(" dengan jatuh tempo %s (terlambat %d hari)", *debt.DueDate, debt.DaysOverdue)
		} else {
			dueText = fmt.Sprintf(" dengan jatuh tempo %s", *debt.DueDate)
		}
	}

	invoicePart := ""
	if strings.TrimSpace(debt.InvoiceNo) != "" {
		invoicePart = fmt.Sprintf(" untuk nota %s", debt.InvoiceNo)
	}

	message := fmt.Sprintf(
		"Halo %s, ini pengingat ramah dari %s. Sisa tagihan kasbon Anda%s sebesar Rp %.2f%s. Terima kasih atas kerja samanya.",
		customer,
		store,
		invoicePart,
		debt.Remaining,
		dueText,
	)

	waNumber := FormatWhatsAppNumber(debt.CustomerPhone)
	waURL := ""
	if waNumber != "" {
		waURL = fmt.Sprintf("https://wa.me/%s?text=%s", waNumber, url.QueryEscape(message))
	}

	return message, waURL
}

func ParseDebtFilter(status, customerID, overdueParam, dueBefore, dueAfter string) (model.DebtFilter, error) {
	filter := model.DebtFilter{
		Status:     strings.ToLower(strings.TrimSpace(status)),
		CustomerID: strings.TrimSpace(customerID),
		DueBefore:  strings.TrimSpace(dueBefore),
		DueAfter:   strings.TrimSpace(dueAfter),
	}

	if filter.Status != "" && filter.Status != "open" && filter.Status != "paid" && filter.Status != "cancelled" {
		return filter, fmt.Errorf("%w: status utang harus open, paid, atau cancelled", helper.ErrBadRequest)
	}

	trimmedOverdue := strings.TrimSpace(overdueParam)
	if trimmedOverdue != "" {
		parsedOverdue, err := strconv.ParseBool(trimmedOverdue)
		if err != nil {
			return filter, fmt.Errorf("%w: parameter overdue harus true atau false", helper.ErrBadRequest)
		}
		filter.OverdueOnly = parsedOverdue
	}

	var beforeTime, afterTime time.Time
	var err error
	if filter.DueBefore != "" {
		beforeTime, err = time.Parse("2006-01-02", filter.DueBefore)
		if err != nil {
			return filter, fmt.Errorf("%w: format due_before harus YYYY-MM-DD", helper.ErrBadRequest)
		}
	}
	if filter.DueAfter != "" {
		afterTime, err = time.Parse("2006-01-02", filter.DueAfter)
		if err != nil {
			return filter, fmt.Errorf("%w: format due_after harus YYYY-MM-DD", helper.ErrBadRequest)
		}
	}
	if filter.DueBefore != "" && filter.DueAfter != "" && afterTime.After(beforeTime) {
		return filter, fmt.Errorf("%w: due_after tidak boleh lebih besar dari due_before", helper.ErrBadRequest)
	}

	return filter, nil
}

func (s *debtService) FindAll(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	filter, err := ParseDebtFilter(
		c.Query("status"),
		c.Query("customer_id"),
		c.Query("overdue"),
		c.Query("due_before"),
		c.Query("due_after"),
	)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	debts, err := s.debtRepo.FindAll(c.Context(), businessID, filter)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if debts == nil {
		debts = []model.Debt{}
	}

	return c.JSON(helper.SuccessResponse(debts))
}

func (s *debtService) FindOverdue(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	debts, err := s.debtRepo.FindOverdue(c.Context(), businessID)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if debts == nil {
		debts = []model.Debt{}
	}

	return c.JSON(helper.SuccessResponse(debts))
}

func (s *debtService) GetSummary(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	dueWithinDays := 7
	if rawDays := strings.TrimSpace(c.Query("due_within_days")); rawDays != "" {
		parsed, err := strconv.Atoi(rawDays)
		if err != nil || parsed <= 0 || parsed > 90 {
			return helper.TranslateError(c, fmt.Errorf("%w: parameter due_within_days harus antara 1 sampai 90", helper.ErrBadRequest))
		}
		dueWithinDays = parsed
	}

	summary, err := s.debtRepo.GetSummary(c.Context(), businessID, dueWithinDays)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if summary.UpcomingDueDebts == nil {
		summary.UpcomingDueDebts = []model.Debt{}
	}

	return c.JSON(helper.SuccessResponse(summary))
}

func (s *debtService) FindByID(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	debt, err := s.debtRepo.FindByID(c.Context(), businessID, id)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if debt.Payments == nil {
		debt.Payments = []model.DebtPayment{}
	}

	return c.JSON(helper.SuccessResponse(debt))
}

func (s *debtService) GetReminder(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	businessName, debt, err := s.debtRepo.GetReminderData(c.Context(), businessID, id)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if debt.Status != "open" {
		return helper.TranslateError(c, fmt.Errorf("%w: pengingat hanya tersedia untuk utang yang masih terbuka", helper.ErrBadRequest))
	}

	message, waURL := BuildDebtReminderMessage(businessName, debt)

	reminder := model.DebtReminder{
		DebtID:        debt.ID,
		InvoiceNo:     debt.InvoiceNo,
		BusinessName:  businessName,
		CustomerName:  debt.CustomerName,
		CustomerPhone: debt.CustomerPhone,
		Remaining:     debt.Remaining,
		DueDate:       debt.DueDate,
		IsOverdue:     debt.IsOverdue,
		DaysOverdue:   debt.DaysOverdue,
		Status:        debt.Status,
		Message:       message,
		WhatsAppURL:   waURL,
	}

	return c.JSON(helper.SuccessResponse(reminder))
}

func (s *debtService) UpdateDueDate(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	var req model.UpdateDebtDueDateRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	if req.DueDate == nil || strings.TrimSpace(*req.DueDate) == "" {
		return helper.TranslateError(c, fmt.Errorf("%w: due_date wajib diisi dengan format YYYY-MM-DD", helper.ErrBadRequest))
	}

	dueDate, err := ValidateOptionalDate(req.DueDate)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	debt, err := s.debtRepo.UpdateDueDate(c.Context(), businessID, id, dueDate)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if debt.Payments == nil {
		debt.Payments = []model.DebtPayment{}
	}

	return c.JSON(helper.SuccessResponse(debt))
}

func (s *debtService) Pay(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}
	userID, ok := c.Locals(middleware.CtxUserID).(string)
	if !ok || userID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	debtID := strings.TrimSpace(c.Params("id"))
	if debtID == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	var req model.PayDebtRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	if math.IsNaN(req.Amount) || math.IsInf(req.Amount, 0) || req.Amount <= 0 {
		return helper.TranslateError(c, fmt.Errorf("%w: nominal pembayaran harus lebih dari 0", helper.ErrBadRequest))
	}

	method := strings.ToLower(strings.TrimSpace(req.Method))
	if method == "" {
		method = "cash"
	}
	if method != "cash" && method != "qris" && method != "transfer" {
		return helper.TranslateError(c, fmt.Errorf("%w: metode pembayaran utang harus cash, qris, atau transfer", helper.ErrBadRequest))
	}

	payment := model.DebtPayment{
		Amount:     req.Amount,
		Method:     method,
		Note:       strings.TrimSpace(req.Note),
		ReceivedBy: &userID,
	}

	if err := s.debtRepo.PayDebt(c.Context(), businessID, debtID, &payment); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(payment))
}
