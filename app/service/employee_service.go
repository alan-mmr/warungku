package service

import (
	"errors"
	"fmt"
	"strings"

	"warungku/app/model"
	"warungku/app/repository"
	"warungku/helper"

	"github.com/gofiber/fiber/v2"
	"golang.org/x/crypto/bcrypt"
)

type EmployeeService interface {
	FindAll(c *fiber.Ctx) error
	FindByID(c *fiber.Ctx) error
	Create(c *fiber.Ctx) error
	Update(c *fiber.Ctx) error
	ResetPassword(c *fiber.Ctx) error
	ToggleStatus(c *fiber.Ctx) error
}

type employeeService struct {
	userRepo repository.UserRepository
}

func NewEmployeeService(userRepo repository.UserRepository) EmployeeService {
	return &employeeService{userRepo: userRepo}
}

func ValidateEmployeeInput(req *model.CreateEmployeeRequest) error {
	req.Name = strings.TrimSpace(req.Name)
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))

	if req.Name == "" || req.Email == "" || req.Password == "" {
		return fmt.Errorf("%w: nama, email, dan password pegawai wajib diisi", helper.ErrBadRequest)
	}
	if !strings.Contains(req.Email, "@") {
		return fmt.Errorf("%w: format email pegawai tidak valid", helper.ErrBadRequest)
	}
	if len(req.Password) < 6 {
		return fmt.Errorf("%w: password pegawai minimal 6 karakter", helper.ErrBadRequest)
	}
	return nil
}

func (s *employeeService) FindAll(c *fiber.Ctx) error {
	businessID, ok := extractBusinessID(c)
	if !ok {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	employees, err := s.userRepo.FindEmployeesByBusiness(c.Context(), businessID)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if employees == nil {
		employees = []model.User{}
	}

	return c.JSON(helper.SuccessResponse(employees))
}

func (s *employeeService) FindByID(c *fiber.Ctx) error {
	businessID, ok := extractBusinessID(c)
	if !ok {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, fmt.Errorf("%w: id pegawai wajib diisi", helper.ErrBadRequest))
	}

	employee, err := s.userRepo.FindEmployeeByID(c.Context(), businessID, id)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(employee))
}

func (s *employeeService) Create(c *fiber.Ctx) error {
	businessID, ok := extractBusinessID(c)
	if !ok {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	var req model.CreateEmployeeRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	if err := ValidateEmployeeInput(&req); err != nil {
		return helper.TranslateError(c, err)
	}

	existing, err := s.userRepo.FindByEmail(c.Context(), req.Email)
	if err == nil && existing != nil {
		return helper.TranslateError(c, helper.ErrConflict)
	}
	if err != nil && !errors.Is(err, helper.ErrNotFound) {
		return helper.TranslateError(c, err)
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return helper.TranslateError(c, helper.ErrInternalServer)
	}

	employee := model.User{
		BusinessID:   &businessID,
		Name:         req.Name,
		Email:        req.Email,
		PasswordHash: string(hashedPassword),
		Role:         "cashier",
		IsActive:     true,
	}

	if err := s.userRepo.CreateEmployee(c.Context(), &employee); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.Status(fiber.StatusCreated).JSON(helper.CreatedResponse(employee))
}

func (s *employeeService) Update(c *fiber.Ctx) error {
	businessID, ok := extractBusinessID(c)
	if !ok {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, fmt.Errorf("%w: id pegawai wajib diisi", helper.ErrBadRequest))
	}

	var req model.UpdateEmployeeRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	req.Name = strings.TrimSpace(req.Name)
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Name == "" || req.Email == "" {
		return helper.TranslateError(c, fmt.Errorf("%w: nama dan email pegawai wajib diisi", helper.ErrBadRequest))
	}
	if !strings.Contains(req.Email, "@") {
		return helper.TranslateError(c, fmt.Errorf("%w: format email pegawai tidak valid", helper.ErrBadRequest))
	}

	existing, err := s.userRepo.FindByEmail(c.Context(), req.Email)
	if err == nil && existing != nil && existing.ID != id {
		return helper.TranslateError(c, helper.ErrConflict)
	}
	if err != nil && !errors.Is(err, helper.ErrNotFound) {
		return helper.TranslateError(c, err)
	}

	updated, err := s.userRepo.UpdateEmployee(c.Context(), businessID, id, req.Name, req.Email)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(updated))
}

func (s *employeeService) ResetPassword(c *fiber.Ctx) error {
	businessID, ok := extractBusinessID(c)
	if !ok {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, fmt.Errorf("%w: id pegawai wajib diisi", helper.ErrBadRequest))
	}

	var req model.ResetEmployeePasswordRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	if len(req.NewPassword) < 6 {
		return helper.TranslateError(c, fmt.Errorf("%w: password baru pegawai minimal 6 karakter", helper.ErrBadRequest))
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return helper.TranslateError(c, helper.ErrInternalServer)
	}

	if err := s.userRepo.ResetEmployeePassword(c.Context(), businessID, id, string(hashedPassword)); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(fiber.Map{
		"id":      id,
		"message": "password pegawai berhasil direset",
	}))
}

func (s *employeeService) ToggleStatus(c *fiber.Ctx) error {
	businessID, ok := extractBusinessID(c)
	if !ok {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, fmt.Errorf("%w: id pegawai wajib diisi", helper.ErrBadRequest))
	}

	var req model.UpdateEmployeeStatusRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	if err := s.userRepo.UpdateEmployeeStatus(c.Context(), businessID, id, req.IsActive); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(fiber.Map{
		"id":        id,
		"is_active": req.IsActive,
	}))
}
