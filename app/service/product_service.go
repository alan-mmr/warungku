package service

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"warungku/app/model"
	"warungku/app/repository"
	"warungku/helper"
	"warungku/middleware"

	"github.com/gofiber/fiber/v2"
)

type ProductService interface {
	Create(c *fiber.Ctx) error
	FindAll(c *fiber.Ctx) error
	FindByID(c *fiber.Ctx) error
	Update(c *fiber.Ctx) error
	Delete(c *fiber.Ctx) error
	CreateVariant(c *fiber.Ctx) error
	UpdateVariant(c *fiber.Ctx) error
	DeleteVariant(c *fiber.Ctx) error
}

type productService struct {
	productRepo repository.ProductRepository
}

func NewProductService(productRepo repository.ProductRepository) ProductService {
	return &productService{productRepo: productRepo}
}

func isInvalidNonNegativeNumber(v float64) bool {
	return math.IsNaN(v) || math.IsInf(v, 0) || v < 0
}

func (s *productService) Create(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	var req model.CreateProductRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return helper.TranslateError(c, fmt.Errorf("%w: nama produk wajib diisi", helper.ErrBadRequest))
	}
	if isInvalidNonNegativeNumber(req.Price) || isInvalidNonNegativeNumber(req.CostPrice) {
		return helper.TranslateError(c, fmt.Errorf("%w: harga jual dan modal tidak boleh negatif", helper.ErrBadRequest))
	}
	if isInvalidNonNegativeNumber(req.Stock) || isInvalidNonNegativeNumber(req.MinStock) {
		return helper.TranslateError(c, fmt.Errorf("%w: stok dan batas minimum stok tidak boleh negatif", helper.ErrBadRequest))
	}

	req.Unit = strings.TrimSpace(req.Unit)
	if req.Unit == "" {
		req.Unit = "pcs"
	}

	product := model.Product{
		BusinessID: businessID,
		CategoryID: normalizeOptionalString(req.CategoryID),
		Name:       req.Name,
		SKU:        normalizeOptionalString(req.SKU),
		Unit:       req.Unit,
		Price:      req.Price,
		CostPrice:  req.CostPrice,
		TrackStock: req.TrackStock,
		Stock:      req.Stock,
		MinStock:   req.MinStock,
	}

	if err := s.productRepo.Create(c.Context(), &product); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.Status(fiber.StatusCreated).JSON(helper.CreatedResponse(product))
}

func (s *productService) FindAll(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	categoryID := strings.TrimSpace(c.Query("category_id"))
	search := strings.TrimSpace(c.Query("search"))
	lowStockRaw := strings.TrimSpace(c.Query("low_stock"))

	var lowStockOnly bool
	if lowStockRaw != "" {
		parsed, err := strconv.ParseBool(lowStockRaw)
		if err != nil {
			return helper.TranslateError(c, fmt.Errorf("%w: parameter low_stock harus true atau false", helper.ErrBadRequest))
		}
		lowStockOnly = parsed
	}

	var products []model.Product
	var err error
	if lowStockOnly {
		products, err = s.productRepo.FindLowStockFiltered(c.Context(), businessID, categoryID, search)
	} else {
		products, err = s.productRepo.FindAll(c.Context(), businessID, categoryID, search)
	}
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if products == nil {
		products = []model.Product{}
	}

	return c.JSON(helper.SuccessResponse(products))
}

func (s *productService) FindByID(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	product, err := s.productRepo.FindByID(c.Context(), businessID, id)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if product.Variants == nil {
		product.Variants = []model.ProductVariant{}
	}

	return c.JSON(helper.SuccessResponse(product))
}

func (s *productService) Update(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	var req model.UpdateProductRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return helper.TranslateError(c, fmt.Errorf("%w: nama produk wajib diisi", helper.ErrBadRequest))
	}
	if isInvalidNonNegativeNumber(req.Price) || isInvalidNonNegativeNumber(req.CostPrice) {
		return helper.TranslateError(c, fmt.Errorf("%w: harga jual dan modal tidak boleh negatif", helper.ErrBadRequest))
	}
	if isInvalidNonNegativeNumber(req.MinStock) {
		return helper.TranslateError(c, fmt.Errorf("%w: batas minimum stok tidak boleh negatif", helper.ErrBadRequest))
	}

	req.Unit = strings.TrimSpace(req.Unit)
	if req.Unit == "" {
		req.Unit = "pcs"
	}

	product := model.Product{
		ID:         id,
		BusinessID: businessID,
		CategoryID: normalizeOptionalString(req.CategoryID),
		Name:       req.Name,
		SKU:        normalizeOptionalString(req.SKU),
		Unit:       req.Unit,
		Price:      req.Price,
		CostPrice:  req.CostPrice,
		TrackStock: req.TrackStock,
		MinStock:   req.MinStock,
	}

	if err := s.productRepo.Update(c.Context(), &product); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(product))
}

func (s *productService) Delete(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	if err := s.productRepo.DeleteSoft(c.Context(), businessID, id); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(fiber.Map{
		"message": "produk berhasil dinonaktifkan",
		"id":      id,
	}))
}

func (s *productService) CreateVariant(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	productID := strings.TrimSpace(c.Params("id"))
	if productID == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	var req model.CreateVariantRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return helper.TranslateError(c, fmt.Errorf("%w: nama varian wajib diisi", helper.ErrBadRequest))
	}
	if isInvalidNonNegativeNumber(req.ExtraPrice) {
		return helper.TranslateError(c, fmt.Errorf("%w: extra_price tidak boleh negatif", helper.ErrBadRequest))
	}

	variant := model.ProductVariant{
		ProductID:  productID,
		Name:       req.Name,
		ExtraPrice: req.ExtraPrice,
	}

	if err := s.productRepo.CreateVariant(c.Context(), businessID, &variant); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.Status(fiber.StatusCreated).JSON(helper.CreatedResponse(variant))
}

func (s *productService) UpdateVariant(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	productID := strings.TrimSpace(c.Params("id"))
	variantID := strings.TrimSpace(c.Params("variant_id"))
	if productID == "" || variantID == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	var req model.CreateVariantRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return helper.TranslateError(c, fmt.Errorf("%w: nama varian wajib diisi", helper.ErrBadRequest))
	}
	if isInvalidNonNegativeNumber(req.ExtraPrice) {
		return helper.TranslateError(c, fmt.Errorf("%w: extra_price tidak boleh negatif", helper.ErrBadRequest))
	}

	variant := model.ProductVariant{
		Name:       req.Name,
		ExtraPrice: req.ExtraPrice,
	}

	if err := s.productRepo.UpdateVariant(c.Context(), businessID, productID, variantID, &variant); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(variant))
}

func (s *productService) DeleteVariant(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	productID := strings.TrimSpace(c.Params("id"))
	variantID := strings.TrimSpace(c.Params("variant_id"))
	if productID == "" || variantID == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	if err := s.productRepo.DeleteVariantSoft(c.Context(), businessID, productID, variantID); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(fiber.Map{
		"message":    "varian produk berhasil dinonaktifkan",
		"product_id": productID,
		"variant_id": variantID,
	}))
}
