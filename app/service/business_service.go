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

type BusinessService interface {
	GetProfile(c *fiber.Ctx) error
	UpdateProfile(c *fiber.Ctx) error
}

type businessService struct {
	businessRepo repository.BusinessRepository
}

func NewBusinessService(businessRepo repository.BusinessRepository) BusinessService {
	return &businessService{businessRepo: businessRepo}
}

func extractBusinessID(c *fiber.Ctx) (string, bool) {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || strings.TrimSpace(businessID) == "" {
		return "", false
	}
	return businessID, true
}

func (s *businessService) GetProfile(c *fiber.Ctx) error {
	businessID, ok := extractBusinessID(c)
	if !ok {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	business, err := s.businessRepo.FindByID(c.Context(), businessID)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(business))
}

func (s *businessService) UpdateProfile(c *fiber.Ctx) error {
	businessID, ok := extractBusinessID(c)
	if !ok {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	var req model.UpdateBusinessRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	req.Name = strings.TrimSpace(req.Name)
	req.BusinessType = strings.TrimSpace(req.BusinessType)
	req.Address = strings.TrimSpace(req.Address)
	req.Phone = strings.TrimSpace(req.Phone)

	if req.Name == "" || req.BusinessType == "" {
		return helper.TranslateError(c, fmt.Errorf("%w: nama usaha dan jenis usaha wajib diisi", helper.ErrBadRequest))
	}

	business := model.Business{
		ID:           businessID,
		Name:         req.Name,
		BusinessType: req.BusinessType,
		Address:      req.Address,
		Phone:        req.Phone,
	}

	if err := s.businessRepo.Update(c.Context(), &business); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(business))
}
