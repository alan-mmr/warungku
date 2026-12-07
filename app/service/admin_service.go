package service

import (
	"fmt"
	"strconv"
	"strings"

	"warungku/app/model"
	"warungku/app/repository"
	"warungku/helper"
	"warungku/middleware"

	"github.com/gofiber/fiber/v2"
)

type AdminService interface {
	GetOverview(c *fiber.Ctx) error
	FindAllBusinesses(c *fiber.Ctx) error
	ToggleBusinessStatus(c *fiber.Ctx) error
	FindAllUsers(c *fiber.Ctx) error
	ToggleUserStatus(c *fiber.Ctx) error
}

type adminService struct {
	adminRepo repository.AdminRepository
}

func NewAdminService(adminRepo repository.AdminRepository) AdminService {
	return &adminService{adminRepo: adminRepo}
}

func parseOptionalBoolQuery(raw, fieldName string) (*bool, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	parsed, err := strconv.ParseBool(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%w: parameter %s harus true atau false", helper.ErrBadRequest, fieldName)
	}
	return &parsed, nil
}

func (s *adminService) GetOverview(c *fiber.Ctx) error {
	overview, err := s.adminRepo.GetOverview(c.Context())
	if err != nil {
		return helper.TranslateError(c, err)
	}
	return c.JSON(helper.SuccessResponse(overview))
}

func (s *adminService) FindAllBusinesses(c *fiber.Ctx) error {
	active, err := parseOptionalBoolQuery(c.Query("active"), "active")
	if err != nil {
		return helper.TranslateError(c, err)
	}

	filter := model.AdminBusinessFilter{
		Active: active,
		Search: strings.TrimSpace(c.Query("search")),
	}

	list, err := s.adminRepo.FindAllBusinesses(c.Context(), filter)
	if err != nil {
		return helper.TranslateError(c, err)
	}
	if list == nil {
		list = []model.AdminBusinessItem{}
	}
	return c.JSON(helper.SuccessResponse(list))
}

func (s *adminService) ToggleBusinessStatus(c *fiber.Ctx) error {
	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	var req model.AdminUpdateStatusRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	if err := s.adminRepo.UpdateBusinessStatus(c.Context(), id, req.IsActive); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(fiber.Map{
		"id":        id,
		"is_active": req.IsActive,
	}))
}

func (s *adminService) FindAllUsers(c *fiber.Ctx) error {
	active, err := parseOptionalBoolQuery(c.Query("active"), "active")
	if err != nil {
		return helper.TranslateError(c, err)
	}

	role := strings.ToLower(strings.TrimSpace(c.Query("role")))
	if role != "" && role != "owner" && role != "cashier" {
		return helper.TranslateError(c, fmt.Errorf("%w: parameter role harus owner atau cashier", helper.ErrBadRequest))
	}

	filter := model.AdminUserFilter{
		Role:   role,
		Active: active,
		Search: strings.TrimSpace(c.Query("search")),
	}

	list, err := s.adminRepo.FindAllUsers(c.Context(), filter)
	if err != nil {
		return helper.TranslateError(c, err)
	}
	if list == nil {
		list = []model.User{}
	}
	return c.JSON(helper.SuccessResponse(list))
}

func (s *adminService) ToggleUserStatus(c *fiber.Ctx) error {
	adminID, _ := c.Locals(middleware.CtxUserID).(string)
	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}
	if id == adminID {
		return helper.TranslateError(c, fmt.Errorf("%w: admin tidak dapat mengubah status akunnya sendiri", helper.ErrBadRequest))
	}

	var req model.AdminUpdateStatusRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	if err := s.adminRepo.UpdateUserStatus(c.Context(), id, req.IsActive); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(fiber.Map{
		"id":        id,
		"is_active": req.IsActive,
	}))
}
