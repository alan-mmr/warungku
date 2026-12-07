package service

import (
	"errors"
	"fmt"
	"strings"

	"warungku/app/model"
	"warungku/app/repository"
	"warungku/helper"
	"warungku/middleware"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgconn"
)

type SupplierService interface {
	FindAll(c *fiber.Ctx) error
	FindByID(c *fiber.Ctx) error
	Create(c *fiber.Ctx) error
	Update(c *fiber.Ctx) error
	Delete(c *fiber.Ctx) error
}

type supplierService struct {
	supplierRepo repository.SupplierRepository
}

func NewSupplierService(supplierRepo repository.SupplierRepository) SupplierService {
	return &supplierService{supplierRepo: supplierRepo}
}

func (s *supplierService) resolveScope(c *fiber.Ctx) (businessID, userID string, err error) {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return "", "", helper.ErrUnauthorized
	}
	userID, _ = c.Locals(middleware.CtxUserID).(string)
	return businessID, userID, nil
}

func (s *supplierService) FindAll(c *fiber.Ctx) error {
	businessID, _, err := s.resolveScope(c)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	list, err := s.supplierRepo.FindAllByBusiness(c.Context(), businessID)
	if err != nil {
		return helper.TranslateError(c, err)
	}
	if list == nil {
		list = []model.Supplier{}
	}
	return c.JSON(helper.SuccessResponse(list))
}

func (s *supplierService) FindByID(c *fiber.Ctx) error {
	businessID, _, err := s.resolveScope(c)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	supplier, err := s.supplierRepo.FindByID(c.Context(), businessID, c.Params("id"))
	if err != nil {
		return helper.TranslateError(c, err)
	}
	return c.JSON(helper.SuccessResponse(supplier))
}

func (s *supplierService) Create(c *fiber.Ctx) error {
	businessID, _, err := s.resolveScope(c)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	var req model.CreateSupplierRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	supplier, err := s.supplierRepo.Create(c.Context(), businessID, req)
	if err != nil {
		return helper.TranslateError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(helper.CreatedResponse(supplier))
}

func (s *supplierService) Update(c *fiber.Ctx) error {
	businessID, _, err := s.resolveScope(c)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	var req model.UpdateSupplierRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	supplier, err := s.supplierRepo.Update(c.Context(), businessID, c.Params("id"), req)
	if err != nil {
		return helper.TranslateError(c, err)
	}
	return c.JSON(helper.SuccessResponse(supplier))
}

func (s *supplierService) Delete(c *fiber.Ctx) error {
	businessID, _, err := s.resolveScope(c)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if err := s.supplierRepo.Delete(c.Context(), businessID, c.Params("id")); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return helper.TranslateError(c, fmt.Errorf("%w: supplier tidak bisa dihapus karena sudah memiliki riwayat pembelian", helper.ErrBadRequest))
		}
		return helper.TranslateError(c, err)
	}
	return c.JSON(helper.SuccessResponse(fiber.Map{
		"message": "supplier berhasil dihapus",
	}))
}
