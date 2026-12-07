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
	"golang.org/x/crypto/bcrypt"
)

type AuthService interface {
	RegisterOwner(c *fiber.Ctx) error
	Login(c *fiber.Ctx) error
	GetMe(c *fiber.Ctx) error
	UpdateProfile(c *fiber.Ctx) error
	RefreshToken(c *fiber.Ctx) error
	ChangePassword(c *fiber.Ctx) error
}

type authService struct {
	userRepo   repository.UserRepository
	jwtSecret  string
	expMinutes int
}

func NewAuthService(userRepo repository.UserRepository, jwtSecret string, expMinutes int) AuthService {
	return &authService{
		userRepo:   userRepo,
		jwtSecret:  jwtSecret,
		expMinutes: expMinutes,
	}
}

func (s *authService) RegisterOwner(c *fiber.Ctx) error {
	var req model.RegisterOwnerRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	req.Name = strings.TrimSpace(req.Name)
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	req.BusinessName = strings.TrimSpace(req.BusinessName)
	req.BusinessType = strings.TrimSpace(req.BusinessType)
	req.Address = strings.TrimSpace(req.Address)
	req.Phone = strings.TrimSpace(req.Phone)

	if req.Email == "" || req.Password == "" || req.Name == "" || req.BusinessName == "" {
		return helper.TranslateError(c, fmt.Errorf("%w: nama, email, password, dan nama usaha wajib diisi", helper.ErrBadRequest))
	}
	if !strings.Contains(req.Email, "@") {
		return helper.TranslateError(c, fmt.Errorf("%w: format email tidak valid", helper.ErrBadRequest))
	}
	if len(req.Password) < 6 {
		return helper.TranslateError(c, fmt.Errorf("%w: password minimal 6 karakter", helper.ErrBadRequest))
	}
	if req.BusinessType == "" {
		req.BusinessType = "Umum"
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

	user := model.User{
		Name:         req.Name,
		Email:        req.Email,
		PasswordHash: string(hashedPassword),
		Role:         "owner",
		IsActive:     true,
	}

	business := model.Business{
		Name:         req.BusinessName,
		BusinessType: req.BusinessType,
		Address:      req.Address,
		Phone:        req.Phone,
		IsActive:     true,
	}

	if err := s.userRepo.CreateUserWithBusiness(c.Context(), &user, &business); err != nil {
		return helper.TranslateError(c, err)
	}

	token, err := helper.GenerateAccessToken(helper.JWTPayload{
		UserID:     user.ID,
		BusinessID: user.BusinessID,
		Role:       user.Role,
	}, s.jwtSecret, s.expMinutes)
	if err != nil {
		return helper.TranslateError(c, helper.ErrInternalServer)
	}

	return c.Status(fiber.StatusCreated).JSON(helper.CreatedResponse(model.LoginResponse{
		Token: token,
		User:  user,
	}))
}

func (s *authService) Login(c *fiber.Ctx) error {
	var req model.LoginRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Email == "" || req.Password == "" {
		return helper.TranslateError(c, fmt.Errorf("%w: email dan password wajib diisi", helper.ErrBadRequest))
	}

	user, err := s.userRepo.FindByEmail(c.Context(), req.Email)
	if err != nil {
		if errors.Is(err, helper.ErrNotFound) {
			return helper.TranslateError(c, helper.ErrUnauthorized)
		}
		return helper.TranslateError(c, err)
	}

	if !user.IsActive {
		return helper.TranslateError(c, fmt.Errorf("%w: akun dinonaktifkan", helper.ErrForbidden))
	}

	if user.Role != "admin" && user.BusinessID != nil && *user.BusinessID != "" {
		active, err := s.userRepo.IsBusinessActive(c.Context(), *user.BusinessID)
		if err != nil {
			return helper.TranslateError(c, err)
		}
		if !active {
			return helper.TranslateError(c, fmt.Errorf("%w: usaha sedang dinonaktifkan oleh administrator", helper.ErrForbidden))
		}
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	token, err := helper.GenerateAccessToken(helper.JWTPayload{
		UserID:     user.ID,
		BusinessID: user.BusinessID,
		Role:       user.Role,
	}, s.jwtSecret, s.expMinutes)
	if err != nil {
		return helper.TranslateError(c, helper.ErrInternalServer)
	}

	return c.JSON(helper.SuccessResponse(model.LoginResponse{
		Token: token,
		User:  *user,
	}))
}

func (s *authService) GetMe(c *fiber.Ctx) error {
	userID, ok := c.Locals(middleware.CtxUserID).(string)
	if !ok || userID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	user, err := s.userRepo.FindByID(c.Context(), userID)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(user))
}

func (s *authService) UpdateProfile(c *fiber.Ctx) error {
	userID, ok := c.Locals(middleware.CtxUserID).(string)
	if !ok || userID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	var req model.UpdateProfileRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	req.Name = strings.TrimSpace(req.Name)
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Name == "" || req.Email == "" {
		return helper.TranslateError(c, fmt.Errorf("%w: nama dan email wajib diisi", helper.ErrBadRequest))
	}
	if !strings.Contains(req.Email, "@") {
		return helper.TranslateError(c, fmt.Errorf("%w: format email tidak valid", helper.ErrBadRequest))
	}

	existing, err := s.userRepo.FindByEmail(c.Context(), req.Email)
	if err == nil && existing != nil && existing.ID != userID {
		return helper.TranslateError(c, helper.ErrConflict)
	}
	if err != nil && !errors.Is(err, helper.ErrNotFound) {
		return helper.TranslateError(c, err)
	}

	updated, err := s.userRepo.UpdateProfile(c.Context(), userID, req.Name, req.Email)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(updated))
}

func (s *authService) RefreshToken(c *fiber.Ctx) error {
	userID, ok := c.Locals(middleware.CtxUserID).(string)
	if !ok || userID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	user, err := s.userRepo.FindByID(c.Context(), userID)
	if err != nil {
		return helper.TranslateError(c, err)
	}
	if !user.IsActive {
		return helper.TranslateError(c, fmt.Errorf("%w: akun dinonaktifkan", helper.ErrForbidden))
	}
	if user.Role != "admin" && user.BusinessID != nil && *user.BusinessID != "" {
		active, err := s.userRepo.IsBusinessActive(c.Context(), *user.BusinessID)
		if err != nil {
			return helper.TranslateError(c, err)
		}
		if !active {
			return helper.TranslateError(c, fmt.Errorf("%w: usaha sedang dinonaktifkan oleh administrator", helper.ErrForbidden))
		}
	}

	token, err := helper.GenerateAccessToken(helper.JWTPayload{
		UserID:     user.ID,
		BusinessID: user.BusinessID,
		Role:       user.Role,
	}, s.jwtSecret, s.expMinutes)
	if err != nil {
		return helper.TranslateError(c, helper.ErrInternalServer)
	}

	return c.JSON(helper.SuccessResponse(model.LoginResponse{
		Token: token,
		User:  *user,
	}))
}

func ValidatePasswordChange(req model.ChangePasswordRequest) error {
	if req.OldPassword == "" || req.NewPassword == "" {
		return fmt.Errorf("%w: password lama dan password baru wajib diisi", helper.ErrBadRequest)
	}
	if len(req.NewPassword) < 6 {
		return fmt.Errorf("%w: password baru minimal 6 karakter", helper.ErrBadRequest)
	}
	if req.OldPassword == req.NewPassword {
		return fmt.Errorf("%w: password baru tidak boleh sama dengan password lama", helper.ErrBadRequest)
	}
	return nil
}

func (s *authService) ChangePassword(c *fiber.Ctx) error {
	userID, ok := c.Locals(middleware.CtxUserID).(string)
	if !ok || userID == "" {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	var req model.ChangePasswordRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.TranslateError(c, helper.ErrBadRequest)
	}

	if err := ValidatePasswordChange(req); err != nil {
		return helper.TranslateError(c, err)
	}

	user, err := s.userRepo.FindByID(c.Context(), userID)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.OldPassword)); err != nil {
		return helper.TranslateError(c, helper.ErrUnauthorized)
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return helper.TranslateError(c, helper.ErrInternalServer)
	}

	if err := s.userRepo.UpdatePassword(c.Context(), userID, string(hashedPassword)); err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(fiber.Map{
		"message": "password berhasil diperbarui",
	}))
}
