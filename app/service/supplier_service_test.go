package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"warungku/app/model"
	"warungku/app/service"
	"warungku/helper"
	"warungku/middleware"

	"github.com/gofiber/fiber/v2"
)

type fakeSupplierRepo struct {
	suppliers map[string]*model.Supplier
	counter   int
}

func newFakeSupplierRepo() *fakeSupplierRepo {
	return &fakeSupplierRepo{suppliers: make(map[string]*model.Supplier)}
}

func (f *fakeSupplierRepo) Create(_ context.Context, businessID string, req model.CreateSupplierRequest) (*model.Supplier, error) {
	f.counter++
	s := &model.Supplier{
		ID:         fmt.Sprintf("sup-%03d", f.counter),
		BusinessID: businessID,
		Name:       req.Name,
		Phone:      req.Phone,
		Address:    req.Address,
		CreatedAt:  time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC),
		UpdatedAt:  time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC),
	}
	f.suppliers[s.ID] = s
	copied := *s
	return &copied, nil
}

func (f *fakeSupplierRepo) FindByID(_ context.Context, businessID, id string) (*model.Supplier, error) {
	s, ok := f.suppliers[id]
	if !ok || s.BusinessID != businessID {
		return nil, helper.ErrNotFound
	}
	copied := *s
	return &copied, nil
}

func (f *fakeSupplierRepo) FindAllByBusiness(_ context.Context, businessID string) ([]model.Supplier, error) {
	var list []model.Supplier
	for _, s := range f.suppliers {
		if s.BusinessID != businessID {
			continue
		}
		list = append(list, *s)
	}
	return list, nil
}

func (f *fakeSupplierRepo) SearchByBusiness(ctx context.Context, businessID, _ string) ([]model.Supplier, error) {
	return f.FindAllByBusiness(ctx, businessID)
}

func (f *fakeSupplierRepo) GetSummary(ctx context.Context, businessID, id string) (*model.SupplierSummary, error) {
	s, err := f.FindByID(ctx, businessID, id)
	if err != nil {
		return nil, err
	}
	return &model.SupplierSummary{
		Supplier:        *s,
		RecentPurchases: []model.StockPurchase{},
	}, nil
}

func (f *fakeSupplierRepo) Update(_ context.Context, businessID, id string, req model.UpdateSupplierRequest) (*model.Supplier, error) {
	existing, ok := f.suppliers[id]
	if !ok || existing.BusinessID != businessID {
		return nil, helper.ErrNotFound
	}
	existing.Name = req.Name
	existing.Phone = req.Phone
	existing.Address = req.Address
	existing.UpdatedAt = time.Date(2026, 12, 8, 11, 0, 0, 0, time.UTC)
	copied := *existing
	return &copied, nil
}

func (f *fakeSupplierRepo) Delete(_ context.Context, businessID, id string) error {
	existing, ok := f.suppliers[id]
	if !ok || existing.BusinessID != businessID {
		return helper.ErrNotFound
	}
	delete(f.suppliers, id)
	return nil
}

func newSupplierTestApp(jwtSecret, bizID, ownerID string, repo *fakeSupplierRepo) (*fiber.App, string) {
	supplierService := service.NewSupplierService(repo)

	app := fiber.New()
	protected := app.Group("/api/v1", middleware.RequireAuth(jwtSecret))
	owner := protected.Group("/owner", middleware.RequireRole("owner"))
	owner.Get("/suppliers", supplierService.FindAll)
	owner.Post("/suppliers", supplierService.Create)
	owner.Get("/suppliers/:id", supplierService.FindByID)
	owner.Put("/suppliers/:id", supplierService.Update)
	owner.Delete("/suppliers/:id", supplierService.Delete)

	token, err := helper.GenerateAccessToken(helper.JWTPayload{
		UserID:     ownerID,
		BusinessID: &bizID,
		Role:       "owner",
	}, jwtSecret, 60)
	if err != nil {
		panic(fmt.Sprintf("failed generating token: %v", err))
	}
	return app, token
}

func TestSupplierCreate_Success(t *testing.T) {
	const jwtSecret = "supplier_test_secret"
	bizID := "biz-sup-001"
	ownerID := "owner-sup-001"

	repo := newFakeSupplierRepo()
	app, token := newSupplierTestApp(jwtSecret, bizID, ownerID, repo)

	body, _ := json.Marshal(model.CreateSupplierRequest{Name: "Supplier Tepung"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/owner/suppliers", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", resp.StatusCode)
	}

	var created struct {
		Data model.Supplier `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("failed decoding response: %v", err)
	}
	if created.Data.ID == "" || created.Data.Name != "Supplier Tepung" {
		t.Errorf("unexpected supplier payload: %+v", created.Data)
	}
	if created.Data.BusinessID != bizID {
		t.Errorf("expected business_id %q, got %q", bizID, created.Data.BusinessID)
	}
}

func TestSupplierCreate_EmptyName(t *testing.T) {
	const jwtSecret = "supplier_test_secret"
	bizID := "biz-sup-001"
	ownerID := "owner-sup-001"

	repo := newFakeSupplierRepo()
	app, token := newSupplierTestApp(jwtSecret, bizID, ownerID, repo)

	body, _ := json.Marshal(model.CreateSupplierRequest{Name: "   "})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/owner/suppliers", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400 for empty name, got %d", resp.StatusCode)
	}
	if len(repo.suppliers) != 0 {
		t.Errorf("expected no supplier persisted, got %d", len(repo.suppliers))
	}
}

func TestSupplierFindByID_NotFound(t *testing.T) {
	const jwtSecret = "supplier_test_secret"
	bizID := "biz-sup-001"
	ownerID := "owner-sup-001"

	repo := newFakeSupplierRepo()
	app, token := newSupplierTestApp(jwtSecret, bizID, ownerID, repo)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/owner/suppliers/sup-missing", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 for missing supplier, got %d", resp.StatusCode)
	}
}

func TestSupplierFindAll_Empty(t *testing.T) {
	const jwtSecret = "supplier_test_secret"
	bizID := "biz-sup-001"
	ownerID := "owner-sup-001"

	repo := newFakeSupplierRepo()
	app, token := newSupplierTestApp(jwtSecret, bizID, ownerID, repo)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/owner/suppliers", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var payload struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("failed decoding response: %v", err)
	}
	if string(payload.Data) != "[]" {
		t.Errorf("expected data to be [] (empty array), got %s", string(payload.Data))
	}
}
