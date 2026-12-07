package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"warungku/app/model"
	"warungku/app/service"
	"warungku/helper"
	"warungku/middleware"

	"github.com/gofiber/fiber/v2"
	"golang.org/x/crypto/bcrypt"
)

type fakeUserRepo struct {
	users          map[string]*model.User
	employees      []model.User
	inactiveBizIDs map[string]bool
}

func newFakeUserRepo() *fakeUserRepo {
	return &fakeUserRepo{
		users:          make(map[string]*model.User),
		inactiveBizIDs: make(map[string]bool),
	}
}

func (f *fakeUserRepo) CreateUserWithBusiness(_ context.Context, _ *model.User, _ *model.Business) error {
	return nil
}

func (f *fakeUserRepo) FindByEmail(_ context.Context, email string) (*model.User, error) {
	for _, u := range f.users {
		if u.Email == email {
			return u, nil
		}
	}
	return nil, helper.ErrNotFound
}

func (f *fakeUserRepo) FindByID(_ context.Context, id string) (*model.User, error) {
	if u, ok := f.users[id]; ok {
		return u, nil
	}
	return nil, helper.ErrNotFound
}

func (f *fakeUserRepo) IsBusinessActive(_ context.Context, businessID string) (bool, error) {
	if f.inactiveBizIDs != nil && f.inactiveBizIDs[businessID] {
		return false, nil
	}
	return true, nil
}

func (f *fakeUserRepo) UpdateProfile(_ context.Context, id, name, email string) (*model.User, error) {
	u, ok := f.users[id]
	if !ok {
		return nil, helper.ErrNotFound
	}
	u.Name = name
	u.Email = email
	u.UpdatedAt = time.Now()
	copied := *u
	return &copied, nil
}

func (f *fakeUserRepo) UpdatePassword(_ context.Context, id, passwordHash string) error {
	u, ok := f.users[id]
	if !ok {
		return helper.ErrNotFound
	}
	u.PasswordHash = passwordHash
	return nil
}

func (f *fakeUserRepo) CreateEmployee(_ context.Context, u *model.User) error {
	u.ID = "emp-001"
	u.CreatedAt = time.Now()
	u.UpdatedAt = time.Now()
	f.users[u.ID] = u
	f.employees = append(f.employees, *u)
	return nil
}

func (f *fakeUserRepo) FindEmployeesByBusiness(_ context.Context, businessID string) ([]model.User, error) {
	var result []model.User
	for _, emp := range f.employees {
		if emp.BusinessID != nil && *emp.BusinessID == businessID && emp.Role == "cashier" {
			result = append(result, emp)
		}
	}
	return result, nil
}

func (f *fakeUserRepo) FindEmployeeByID(_ context.Context, businessID, id string) (*model.User, error) {
	for _, emp := range f.employees {
		if emp.ID == id && emp.BusinessID != nil && *emp.BusinessID == businessID && emp.Role == "cashier" {
			copied := emp
			return &copied, nil
		}
	}
	return nil, helper.ErrNotFound
}

func (f *fakeUserRepo) UpdateEmployee(_ context.Context, businessID, id, name, email string) (*model.User, error) {
	for i, emp := range f.employees {
		if emp.ID == id && emp.BusinessID != nil && *emp.BusinessID == businessID && emp.Role == "cashier" {
			f.employees[i].Name = name
			f.employees[i].Email = email
			f.employees[i].UpdatedAt = time.Now()
			if u, ok := f.users[id]; ok {
				u.Name = name
				u.Email = email
			}
			copied := f.employees[i]
			return &copied, nil
		}
	}
	return nil, helper.ErrNotFound
}

func (f *fakeUserRepo) ResetEmployeePassword(_ context.Context, businessID, id, passwordHash string) error {
	for i, emp := range f.employees {
		if emp.ID == id && emp.BusinessID != nil && *emp.BusinessID == businessID && emp.Role == "cashier" {
			f.employees[i].PasswordHash = passwordHash
			if u, ok := f.users[id]; ok {
				u.PasswordHash = passwordHash
			}
			return nil
		}
	}
	return helper.ErrNotFound
}

func (f *fakeUserRepo) UpdateEmployeeStatus(_ context.Context, businessID, id string, isActive bool) error {
	for i, emp := range f.employees {
		if emp.ID == id && emp.BusinessID != nil && *emp.BusinessID == businessID && emp.Role == "cashier" {
			f.employees[i].IsActive = isActive
			return nil
		}
	}
	return helper.ErrNotFound
}

type fakeBusinessRepo struct {
	businesses map[string]*model.Business
}

func (f *fakeBusinessRepo) FindByID(_ context.Context, id string) (*model.Business, error) {
	if b, ok := f.businesses[id]; ok && b.IsActive {
		return b, nil
	}
	return nil, helper.ErrNotFound
}

func (f *fakeBusinessRepo) Update(_ context.Context, b *model.Business) error {
	existing, ok := f.businesses[b.ID]
	if !ok || !existing.IsActive {
		return helper.ErrNotFound
	}
	b.OwnerID = existing.OwnerID
	b.IsActive = existing.IsActive
	b.CreatedAt = existing.CreatedAt
	b.UpdatedAt = time.Now()
	f.businesses[b.ID] = b
	return nil
}

func TestValidatePasswordChange(t *testing.T) {
	tests := []struct {
		name    string
		req     model.ChangePasswordRequest
		wantErr bool
	}{
		{
			name:    "valid change",
			req:     model.ChangePasswordRequest{OldPassword: "oldpass123", NewPassword: "newpass123"},
			wantErr: false,
		},
		{
			name:    "empty old password",
			req:     model.ChangePasswordRequest{OldPassword: "", NewPassword: "newpass123"},
			wantErr: true,
		},
		{
			name:    "new password too short",
			req:     model.ChangePasswordRequest{OldPassword: "oldpass123", NewPassword: "123"},
			wantErr: true,
		},
		{
			name:    "same as old password",
			req:     model.ChangePasswordRequest{OldPassword: "samepass", NewPassword: "samepass"},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := service.ValidatePasswordChange(tc.req)
			if (err != nil) != tc.wantErr {
				t.Fatalf("expected error=%v, got err=%v", tc.wantErr, err)
			}
			if tc.wantErr && !errors.Is(err, helper.ErrBadRequest) {
				t.Fatalf("expected ErrBadRequest, got %v", err)
			}
		})
	}
}

func TestValidateEmployeeInput(t *testing.T) {
	req := model.CreateEmployeeRequest{
		Name:     "  Budi Kasir  ",
		Email:    "  Budi.Kasir@Warung.ID ",
		Password: "secret123",
	}

	if err := service.ValidateEmployeeInput(&req); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
	if req.Name != "Budi Kasir" {
		t.Errorf("expected trimmed name 'Budi Kasir', got %q", req.Name)
	}
	if req.Email != "budi.kasir@warung.id" {
		t.Errorf("expected normalized email 'budi.kasir@warung.id', got %q", req.Email)
	}

	badReq := model.CreateEmployeeRequest{Name: "Siti", Email: "invalid-email", Password: "secret123"}
	if err := service.ValidateEmployeeInput(&badReq); !errors.Is(err, helper.ErrBadRequest) {
		t.Errorf("expected ErrBadRequest for invalid email, got %v", err)
	}
}

func TestAuthBusinessAndEmployeeEndpoints(t *testing.T) {
	const jwtSecret = "test_secret_key"
	bizID := "biz-001"
	ownerID := "owner-001"

	hash, err := bcrypt.GenerateFromPassword([]byte("oldpass123"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("failed generating hash: %v", err)
	}

	userRepo := newFakeUserRepo()
	userRepo.users[ownerID] = &model.User{
		ID:           ownerID,
		BusinessID:   &bizID,
		Name:         "Alan Owner",
		Email:        "alan@warungku.id",
		PasswordHash: string(hash),
		Role:         "owner",
		IsActive:     true,
	}

	bizRepo := &fakeBusinessRepo{
		businesses: map[string]*model.Business{
			bizID: {
				ID:           bizID,
				OwnerID:      ownerID,
				Name:         "Warung Maju",
				BusinessType: "Kelontong",
				Address:      "Jl. Airlangga No. 1",
				Phone:        "08123456789",
				IsActive:     true,
			},
		},
	}

	authSvc := service.NewAuthService(userRepo, jwtSecret, 60)
	bizSvc := service.NewBusinessService(bizRepo)
	empSvc := service.NewEmployeeService(userRepo)

	app := fiber.New()
	protected := app.Group("/api/v1", middleware.RequireAuth(jwtSecret))
	protected.Put("/auth/password", authSvc.ChangePassword)

	owner := protected.Group("/owner", middleware.RequireRole("owner"))
	owner.Put("/business", bizSvc.UpdateProfile)
	owner.Get("/employees", empSvc.FindAll)
	owner.Post("/employees", empSvc.Create)
	owner.Patch("/employees/:id/status", empSvc.ToggleStatus)

	pos := protected.Group("/pos", middleware.RequireRole("owner", "cashier"))
	pos.Get("/business", bizSvc.GetProfile)

	ownerToken, err := helper.GenerateAccessToken(helper.JWTPayload{
		UserID:     ownerID,
		BusinessID: &bizID,
		Role:       "owner",
	}, jwtSecret, 60)
	if err != nil {
		t.Fatalf("failed generating owner token: %v", err)
	}

	cashierToken, err := helper.GenerateAccessToken(helper.JWTPayload{
		UserID:     "cashier-001",
		BusinessID: &bizID,
		Role:       "cashier",
	}, jwtSecret, 60)
	if err != nil {
		t.Fatalf("failed generating cashier token: %v", err)
	}

	// 1. Cashier cannot access owner-only employee creation (403 Forbidden)
	empBody, _ := json.Marshal(model.CreateEmployeeRequest{Name: "Siti", Email: "siti@warung.id", Password: "password123"})
	reqForbidden := httptest.NewRequest(http.MethodPost, "/api/v1/owner/employees", bytes.NewReader(empBody))
	reqForbidden.Header.Set("Authorization", "Bearer "+cashierToken)
	reqForbidden.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(reqForbidden)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("expected 403 for cashier on owner endpoint, got %d", resp.StatusCode)
	}

	// 2. Owner creates a cashier employee (201 Created)
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/v1/owner/employees", bytes.NewReader(empBody))
	reqCreate.Header.Set("Authorization", "Bearer "+ownerToken)
	reqCreate.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqCreate)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != http.StatusCreated {
		t.Errorf("expected 201 on create employee, got %d", resp.StatusCode)
	}

	// 3. Owner toggles cashier status (200 OK)
	toggleBody, _ := json.Marshal(model.UpdateEmployeeStatusRequest{IsActive: false})
	reqToggle := httptest.NewRequest(http.MethodPatch, "/api/v1/owner/employees/emp-001/status", bytes.NewReader(toggleBody))
	reqToggle.Header.Set("Authorization", "Bearer "+ownerToken)
	reqToggle.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqToggle)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200 on toggle status, got %d", resp.StatusCode)
	}

	// 4. Owner updates business profile and cashier reads it (200 OK)
	bizBody, _ := json.Marshal(model.UpdateBusinessRequest{
		Name:         "Warung Maju Jaya",
		BusinessType: "Minimarket",
		Address:      "Jl. Dharmawangsa No. 10",
		Phone:        "08987654321",
	})
	reqUpdateBiz := httptest.NewRequest(http.MethodPut, "/api/v1/owner/business", bytes.NewReader(bizBody))
	reqUpdateBiz.Header.Set("Authorization", "Bearer "+ownerToken)
	reqUpdateBiz.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqUpdateBiz)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200 on update business, got %d", resp.StatusCode)
	}

	reqGetBiz := httptest.NewRequest(http.MethodGet, "/api/v1/pos/business", nil)
	reqGetBiz.Header.Set("Authorization", "Bearer "+cashierToken)
	resp, err = app.Test(reqGetBiz)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200 on get business profile, got %d", resp.StatusCode)
	}

	// 5. Owner changes password (200 OK)
	pwdBody, _ := json.Marshal(model.ChangePasswordRequest{OldPassword: "oldpass123", NewPassword: "newpass456"})
	reqPwd := httptest.NewRequest(http.MethodPut, "/api/v1/auth/password", bytes.NewReader(pwdBody))
	reqPwd.Header.Set("Authorization", "Bearer "+ownerToken)
	reqPwd.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqPwd)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200 on change password, got %d", resp.StatusCode)
	}
}
