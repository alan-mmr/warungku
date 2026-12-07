package service

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"warungku/app/model"
	"warungku/app/repository"
	"warungku/helper"
	"warungku/middleware"

	"github.com/gofiber/fiber/v2"
)

type TransactionService interface {
	Create(c *fiber.Ctx) error
	Preview(c *fiber.Ctx) error
	FindAll(c *fiber.Ctx) error
	FindByID(c *fiber.Ctx) error
	GetReceipt(c *fiber.Ctx) error
	GetPayments(c *fiber.Ctx) error
	Void(c *fiber.Ctx) error
	OpenShift(c *fiber.Ctx) error
	GetCurrentShift(c *fiber.Ctx) error
	CloseShift(c *fiber.Ctx) error
	FindShifts(c *fiber.Ctx) error
}

type transactionService struct {
	txRepo repository.TransactionRepository
}

func NewTransactionService(txRepo repository.TransactionRepository) TransactionService {
	return &transactionService{txRepo: txRepo}
}

func isValidSplitPaymentMethod(method string) bool {
	return method == "cash" || method == "qris" || method == "transfer"
}

func isValidTransactionPaymentMethod(method string) bool {
	return method == "cash" || method == "qris" || method == "transfer" || method == "debt"
}

func NormalizeAndValidateTransactionPayments(req model.CreateTransactionRequest) (string, float64, []model.TransactionPayment, error) {
	if math.IsNaN(req.Discount) || math.IsInf(req.Discount, 0) || req.Discount < 0 {
		return "", 0, nil, fmt.Errorf("%w: diskon tidak boleh bernilai negatif", helper.ErrBadRequest)
	}
	if math.IsNaN(req.DiscountPercent) || math.IsInf(req.DiscountPercent, 0) || req.DiscountPercent < 0 || req.DiscountPercent > 100 {
		return "", 0, nil, fmt.Errorf("%w: discount_percent harus antara 0 sampai 100", helper.ErrBadRequest)
	}
	if req.Discount > 0 && req.DiscountPercent > 0 {
		return "", 0, nil, fmt.Errorf("%w: pilih salah satu antara discount nominal atau discount_percent", helper.ErrBadRequest)
	}
	if math.IsNaN(req.PaidAmount) || math.IsInf(req.PaidAmount, 0) || req.PaidAmount < 0 {
		return "", 0, nil, fmt.Errorf("%w: nominal pembayaran tidak boleh bernilai negatif", helper.ErrBadRequest)
	}

	if len(req.Payments) > 0 {
		payments := make([]model.TransactionPayment, 0, len(req.Payments))
		var totalPaid float64

		for _, p := range req.Payments {
			method := strings.ToLower(strings.TrimSpace(p.Method))
			if !isValidSplitPaymentMethod(method) {
				return "", 0, nil, fmt.Errorf("%w: metode pembayaran dalam split payment harus cash, qris, atau transfer", helper.ErrBadRequest)
			}
			if math.IsNaN(p.Amount) || math.IsInf(p.Amount, 0) || p.Amount <= 0 {
				return "", 0, nil, fmt.Errorf("%w: nominal setiap metode pembayaran harus lebih dari 0", helper.ErrBadRequest)
			}

			totalPaid += p.Amount
			payments = append(payments, model.TransactionPayment{
				Method:      method,
				Amount:      p.Amount,
				ReferenceNo: strings.TrimSpace(p.ReferenceNo),
				Note:        strings.TrimSpace(p.Note),
			})
		}

		if req.PaidAmount > 0 && math.Abs(req.PaidAmount-totalPaid) > 0.01 {
			return "", 0, nil, fmt.Errorf("%w: paid_amount tidak sesuai dengan total rincian payments", helper.ErrBadRequest)
		}

		paymentMethod := payments[0].Method
		if len(payments) > 1 {
			paymentMethod = "split"
		}

		return paymentMethod, totalPaid, payments, nil
	}

	method := strings.ToLower(strings.TrimSpace(req.PaymentMethod))
	if method == "" {
		method = "cash"
	}
	if method == "split" {
		return "", 0, nil, fmt.Errorf("%w: metode split memerlukan daftar rincian payments", helper.ErrBadRequest)
	}
	if !isValidTransactionPaymentMethod(method) {
		return "", 0, nil, fmt.Errorf("%w: metode pembayaran harus cash, qris, transfer, atau debt", helper.ErrBadRequest)
	}

	var payments []model.TransactionPayment
	if req.PaidAmount > 0 {
		recordMethod := method
		if recordMethod == "debt" {
			recordMethod = "cash"
		}
		payments = append(payments, model.TransactionPayment{
			Method: recordMethod,
			Amount: req.PaidAmount,
		})
	}

	return method, req.PaidAmount, payments, nil
}

func ValidateOptionalDate(dateStr *string) (*string, error) {
	if dateStr == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*dateStr)
	if trimmed == "" {
		return nil, nil
	}
	if _, err := time.Parse("2006-01-02", trimmed); err != nil {
		return nil, fmt.Errorf("%w: format tanggal harus YYYY-MM-DD", helper.ErrBadRequest)
	}
	return &trimmed, nil
}

func ParseTransactionFilter(status, dateQuery, startDate, endDate, paymentMethod, search, customerID, cashierID, pageStr, limitStr string) (model.TransactionFilter, error) {
	filter := model.TransactionFilter{
		Status:        strings.ToLower(strings.TrimSpace(status)),
		Date:          strings.TrimSpace(dateQuery),
		StartDate:     strings.TrimSpace(startDate),
		EndDate:       strings.TrimSpace(endDate),
		PaymentMethod: strings.ToLower(strings.TrimSpace(paymentMethod)),
		Search:        strings.TrimSpace(search),
		CustomerID:    strings.TrimSpace(customerID),
		CashierID:     strings.TrimSpace(cashierID),
		Page:          1,
		Limit:         50,
	}

	if filter.Status != "" && filter.Status != "paid" && filter.Status != "partial" && filter.Status != "debt" && filter.Status != "void" {
		return filter, fmt.Errorf("%w: status transaksi tidak valid", helper.ErrBadRequest)
	}

	if filter.Date != "" {
		if _, err := time.Parse("2006-01-02", filter.Date); err != nil {
			return filter, fmt.Errorf("%w: format query date harus YYYY-MM-DD", helper.ErrBadRequest)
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

	if filter.PaymentMethod != "" && filter.PaymentMethod != "cash" && filter.PaymentMethod != "qris" && filter.PaymentMethod != "transfer" && filter.PaymentMethod != "debt" && filter.PaymentMethod != "split" {
		return filter, fmt.Errorf("%w: payment_method tidak valid", helper.ErrBadRequest)
	}

	if rawPage := strings.TrimSpace(pageStr); rawPage != "" {
		p, err := strconv.Atoi(rawPage)
		if err != nil || p <= 0 {
			return filter, fmt.Errorf("%w: parameter page harus bilangan bulat positif", helper.ErrBadRequest)
		}
		filter.Page = p
	}

	if rawLimit := strings.TrimSpace(limitStr); rawLimit != "" {
		l, err := strconv.Atoi(rawLimit)
		if err != nil || l <= 0 || l > 100 {
			return filter, fmt.Errorf("%w: parameter limit harus antara 1 sampai 100", helper.ErrBadRequest)
		}
		filter.Limit = l
	}

	return filter, nil
}

func buildTransactionFromRequest(businessID, userID string, req model.CreateTransactionRequest) (model.Transaction, *string, error) {
	if len(req.Items) == 0 {
		return model.Transaction{}, nil, fmt.Errorf("%w: daftar item transaksi tidak boleh kosong", helper.ErrBadRequest)
	}

	paymentMethod, paidAmount, payments, err := NormalizeAndValidateTransactionPayments(req)
	if err != nil {
		return model.Transaction{}, nil, err
	}

	dueDate, err := ValidateOptionalDate(req.DueDate)
	if err != nil {
		return model.Transaction{}, nil, err
	}

	var customerID *string
	if req.CustomerID != nil {
		trimmed := strings.TrimSpace(*req.CustomerID)
		if trimmed != "" {
			customerID = &trimmed
		}
	}

	items := make([]model.TransactionItem, 0, len(req.Items))
	for _, it := range req.Items {
		if it.ProductID == nil || strings.TrimSpace(*it.ProductID) == "" {
			return model.Transaction{}, nil, fmt.Errorf("%w: product_id wajib diisi pada setiap item", helper.ErrBadRequest)
		}
		if math.IsNaN(it.Qty) || math.IsInf(it.Qty, 0) || it.Qty <= 0 {
			return model.Transaction{}, nil, fmt.Errorf("%w: kuantitas item harus lebih dari 0", helper.ErrBadRequest)
		}
		pid := strings.TrimSpace(*it.ProductID)
		var vid *string
		if it.VariantID != nil {
			vTrimmed := strings.TrimSpace(*it.VariantID)
			if vTrimmed != "" {
				vid = &vTrimmed
			}
		}
		items = append(items, model.TransactionItem{
			ProductID: &pid,
			VariantID: vid,
			Qty:       it.Qty,
		})
	}

	tx := model.Transaction{
		BusinessID:      businessID,
		CashierID:       &userID,
		CustomerID:      customerID,
		Discount:        req.Discount,
		DiscountPercent: req.DiscountPercent,
		PaidAmount:      paidAmount,
		PaymentMethod:   paymentMethod,
		Note:            strings.TrimSpace(req.Note),
		Items:           items,
		Payments:        payments,
	}

	return tx, dueDate, nil
}

func (s *transactionService) Create(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}
	userID, ok := c.Locals(middleware.CtxUserID).(string)
	if !ok || userID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	var req model.CreateTransactionRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	tx, dueDate, err := buildTransactionFromRequest(businessID, userID, req)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if err := s.txRepo.CreateTransactionAtomic(c.Context(), &tx, dueDate); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.Status(fiber.StatusCreated).JSON(helper.CreatedResponse(tx))
}

func (s *transactionService) Preview(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}
	userID, ok := c.Locals(middleware.CtxUserID).(string)
	if !ok || userID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	var req model.CreateTransactionRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	tx, _, err := buildTransactionFromRequest(businessID, userID, req)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	preview, err := s.txRepo.PreviewTransaction(c.Context(), &tx)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(preview))
}

func (s *transactionService) FindAll(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	filter, err := ParseTransactionFilter(
		c.Query("status"),
		c.Query("date"),
		c.Query("start_date"),
		c.Query("end_date"),
		c.Query("payment_method"),
		c.Query("search"),
		c.Query("customer_id"),
		c.Query("cashier_id"),
		c.Query("page"),
		c.Query("limit"),
	)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	result, err := s.txRepo.FindAll(c.Context(), businessID, filter)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	transactions := result.Transactions
	if transactions == nil {
		transactions = []model.Transaction{}
	}

	totalPages := 0
	if result.Limit > 0 && result.TotalCount > 0 {
		totalPages = (result.TotalCount + result.Limit - 1) / result.Limit
	}

	c.Set("X-Page", strconv.Itoa(result.Page))
	c.Set("X-Limit", strconv.Itoa(result.Limit))
	c.Set("X-Total-Count", strconv.Itoa(result.TotalCount))
	c.Set("X-Total-Pages", strconv.Itoa(totalPages))

	return c.JSON(helper.SuccessResponse(transactions))
}

func (s *transactionService) FindByID(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	tx, err := s.txRepo.FindByID(c.Context(), businessID, id)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if tx.Items == nil {
		tx.Items = []model.TransactionItem{}
	}
	if tx.Payments == nil {
		tx.Payments = []model.TransactionPayment{}
	}

	return c.JSON(helper.SuccessResponse(tx))
}

func (s *transactionService) GetReceipt(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	receipt, err := s.txRepo.GetReceipt(c.Context(), businessID, id)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if receipt.Items == nil {
		receipt.Items = []model.TransactionItem{}
	}
	if receipt.Payments == nil {
		receipt.Payments = []model.TransactionPayment{}
	}

	return c.JSON(helper.SuccessResponse(receipt))
}

func (s *transactionService) GetPayments(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	payments, err := s.txRepo.FindPaymentsByTransactionID(c.Context(), businessID, id)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if payments == nil {
		payments = []model.TransactionPayment{}
	}

	return c.JSON(helper.SuccessResponse(payments))
}

func (s *transactionService) Void(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}
	userID, ok := c.Locals(middleware.CtxUserID).(string)
	if !ok || userID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	if err := s.txRepo.VoidTransaction(c.Context(), businessID, id, userID); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(fiber.Map{
		"message": "transaksi berhasil dibatalkan dan stok dikembalikan",
		"id":      id,
	}))
}

func (s *transactionService) OpenShift(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}
	userID, ok := c.Locals(middleware.CtxUserID).(string)
	if !ok || userID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	var req model.OpenShiftRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	if math.IsNaN(req.OpeningCash) || math.IsInf(req.OpeningCash, 0) || req.OpeningCash < 0 {
		return helper.TranslateError(c, fmt.Errorf("%w: opening_cash tidak boleh bernilai negatif", helper.ErrBadRequest))
	}

	shift, err := s.txRepo.OpenShift(c.Context(), businessID, userID, req.OpeningCash, strings.TrimSpace(req.Note))
	if err != nil {
		return helper.TranslateError(c, err)
	}

	return c.Status(fiber.StatusCreated).JSON(helper.CreatedResponse(shift))
}

func (s *transactionService) GetCurrentShift(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}
	userID, ok := c.Locals(middleware.CtxUserID).(string)
	if !ok || userID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	shift, err := s.txRepo.GetCurrentShift(c.Context(), businessID, userID)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(shift))
}

func (s *transactionService) CloseShift(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}
	userID, ok := c.Locals(middleware.CtxUserID).(string)
	if !ok || userID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	var req model.CloseShiftRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	if math.IsNaN(req.ActualCash) || math.IsInf(req.ActualCash, 0) || req.ActualCash < 0 {
		return helper.TranslateError(c, fmt.Errorf("%w: actual_cash tidak boleh bernilai negatif", helper.ErrBadRequest))
	}

	shift, err := s.txRepo.CloseShift(c.Context(), businessID, userID, req.ActualCash, strings.TrimSpace(req.Note))
	if err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(shift))
}

func (s *transactionService) FindShifts(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	status := strings.ToLower(strings.TrimSpace(c.Query("status")))
	if status != "" && status != "open" && status != "closed" {
		return helper.TranslateError(c, fmt.Errorf("%w: status shift harus open atau closed", helper.ErrBadRequest))
	}

	filter := model.ShiftFilter{
		Status:    status,
		CashierID: strings.TrimSpace(c.Query("cashier_id")),
	}

	shifts, err := s.txRepo.FindShifts(c.Context(), businessID, filter)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if shifts == nil {
		shifts = []model.CashierShift{}
	}

	return c.JSON(helper.SuccessResponse(shifts))
}
