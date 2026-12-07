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

type fakeStockOpnameRepo struct {
	opnames     map[string]*model.StockOpname
	systemStock float64
	counter     int
}

func newFakeStockOpnameRepo(systemStock float64) *fakeStockOpnameRepo {
	return &fakeStockOpnameRepo{
		opnames:     make(map[string]*model.StockOpname),
		systemStock: systemStock,
	}
}

func (f *fakeStockOpnameRepo) GetProductStock(_ context.Context, _, _ string) (float64, error) {
	return f.systemStock, nil
}

func (f *fakeStockOpnameRepo) Create(_ context.Context, businessID string, req model.CreateStockOpnameRequest, systemStock, difference float64, createdBy string) (*model.StockOpname, error) {
	f.counter++
	so := &model.StockOpname{
		ID:            fmt.Sprintf("opn-%03d", f.counter),
		BusinessID:    businessID,
		ProductID:     req.ProductID,
		ProductName:   "Produk Test",
		SystemStock:   systemStock,
		PhysicalStock: req.PhysicalStock,
		Difference:    difference,
		Reason:        req.Reason,
		Notes:         req.Notes,
		CreatedBy:     &createdBy,
		CreatedAt:     time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC),
	}
	f.opnames[so.ID] = so
	copied := *so
	return &copied, nil
}

func (f *fakeStockOpnameRepo) FindByID(_ context.Context, businessID, id string) (*model.StockOpname, error) {
	so, ok := f.opnames[id]
	if !ok || so.BusinessID != businessID {
		return nil, helper.ErrNotFound
	}
	copied := *so
	return &copied, nil
}

func (f *fakeStockOpnameRepo) FindAllByBusiness(_ context.Context, businessID string) ([]model.StockOpname, error) {
	var list []model.StockOpname
	for _, so := range f.opnames {
		if so.BusinessID != businessID {
			continue
		}
		list = append(list, *so)
	}
	return list, nil
}

func (f *fakeStockOpnameRepo) FindFiltered(ctx context.Context, businessID, productID, reason string) ([]model.StockOpname, error) {
	all, err := f.FindAllByBusiness(ctx, businessID)
	if err != nil {
		return nil, err
	}
	var filtered []model.StockOpname
	for _, so := range all {
		if productID != "" && so.ProductID != productID {
			continue
		}
		if reason != "" && so.Reason != reason {
			continue
		}
		filtered = append(filtered, so)
	}
	return filtered, nil
}

func (f *fakeStockOpnameRepo) GetSummary(_ context.Context, _ string) (*model.StockOpnameSummary, error) {
	return &model.StockOpnameSummary{
		TotalOpnames: len(f.opnames),
		ByReason:     []model.OpnameReasonBreakdown{},
	}, nil
}

type fakeStockRepoForOpname struct {
	lastAdjust *model.StockAdjustRequest
}

func (f *fakeStockRepoForOpname) StockIn(_ context.Context, _ string, _ model.StockInRequest, _ string) error {
	return nil
}

func (f *fakeStockRepoForOpname) StockOut(_ context.Context, _ string, _ model.StockOutRequest, _ string) error {
	return nil
}

func (f *fakeStockRepoForOpname) StockAdjust(_ context.Context, _ string, req model.StockAdjustRequest, _ string) error {
	copied := req
	f.lastAdjust = &copied
	return nil
}

func (f *fakeStockRepoForOpname) GetMovements(_ context.Context, _, _ string) ([]model.StockMovement, error) {
	return nil, nil
}

func (f *fakeStockRepoForOpname) GetMovementsFiltered(_ context.Context, _ string, _ model.StockMovementFilter) ([]model.StockMovement, error) {
	return nil, nil
}

func (f *fakeStockRepoForOpname) GetLowStock(_ context.Context, _ string) ([]model.Product, error) {
	return nil, nil
}

func newStockOpnameTestApp(jwtSecret, bizID, ownerID string, opnameRepo *fakeStockOpnameRepo, stockRepo *fakeStockRepoForOpname) (*fiber.App, string) {
	opnameService := service.NewStockOpnameService(opnameRepo, stockRepo)

	app := fiber.New()
	protected := app.Group("/api/v1", middleware.RequireAuth(jwtSecret))
	owner := protected.Group("/owner", middleware.RequireRole("owner"))
	owner.Post("/stock/opname", opnameService.Create)
	owner.Get("/stock/opnames", opnameService.FindAll)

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

func TestStockOpnameCreate_Success(t *testing.T) {
	const jwtSecret = "opname_test_secret"
	bizID := "biz-opn-001"
	ownerID := "owner-opn-001"

	opnameRepo := newFakeStockOpnameRepo(10)
	stockRepo := &fakeStockRepoForOpname{}
	app, token := newStockOpnameTestApp(jwtSecret, bizID, ownerID, opnameRepo, stockRepo)

	body, _ := json.Marshal(model.CreateStockOpnameRequest{
		ProductID:     "prod-001",
		PhysicalStock: 8,
		Reason:        "damaged",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/owner/stock/opname", bytes.NewReader(body))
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
		Data model.StockOpname `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("failed decoding response: %v", err)
	}
	if created.Data.SystemStock != 10 || created.Data.PhysicalStock != 8 {
		t.Errorf("unexpected stock values: system=%v physical=%v", created.Data.SystemStock, created.Data.PhysicalStock)
	}
	if created.Data.Difference != -2 {
		t.Errorf("expected difference = 8 - 10 = -2, got %v", created.Data.Difference)
	}
	if created.Data.Reason != "damaged" {
		t.Errorf("expected reason damaged, got %q", created.Data.Reason)
	}
	if stockRepo.lastAdjust == nil {
		t.Fatal("expected StockAdjust to be called")
	}
	if stockRepo.lastAdjust.ActualStock != 8 || stockRepo.lastAdjust.ProductID != "prod-001" {
		t.Errorf("unexpected StockAdjust request: %+v", *stockRepo.lastAdjust)
	}
	if len(opnameRepo.opnames) != 1 {
		t.Errorf("expected 1 opname persisted, got %d", len(opnameRepo.opnames))
	}
}

func TestStockOpnameCreate_InvalidReason(t *testing.T) {
	const jwtSecret = "opname_test_secret"
	bizID := "biz-opn-001"
	ownerID := "owner-opn-001"

	opnameRepo := newFakeStockOpnameRepo(10)
	stockRepo := &fakeStockRepoForOpname{}
	app, token := newStockOpnameTestApp(jwtSecret, bizID, ownerID, opnameRepo, stockRepo)

	body, _ := json.Marshal(model.CreateStockOpnameRequest{
		ProductID:     "prod-001",
		PhysicalStock: 8,
		Reason:        "bogus",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/owner/stock/opname", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid reason, got %d", resp.StatusCode)
	}
	if stockRepo.lastAdjust != nil {
		t.Error("StockAdjust should not be called for invalid reason")
	}
}

func TestStockOpnameCreate_NegativePhysical(t *testing.T) {
	const jwtSecret = "opname_test_secret"
	bizID := "biz-opn-001"
	ownerID := "owner-opn-001"

	opnameRepo := newFakeStockOpnameRepo(10)
	stockRepo := &fakeStockRepoForOpname{}
	app, token := newStockOpnameTestApp(jwtSecret, bizID, ownerID, opnameRepo, stockRepo)

	body, _ := json.Marshal(model.CreateStockOpnameRequest{
		ProductID:     "prod-001",
		PhysicalStock: -1,
		Reason:        "lost",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/owner/stock/opname", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400 for negative physical stock, got %d", resp.StatusCode)
	}
	if stockRepo.lastAdjust != nil {
		t.Error("StockAdjust should not be called for negative physical stock")
	}
}

func TestStockOpnameFindAll_Empty(t *testing.T) {
	const jwtSecret = "opname_test_secret"
	bizID := "biz-opn-001"
	ownerID := "owner-opn-001"

	opnameRepo := newFakeStockOpnameRepo(10)
	stockRepo := &fakeStockRepoForOpname{}
	app, token := newStockOpnameTestApp(jwtSecret, bizID, ownerID, opnameRepo, stockRepo)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/owner/stock/opnames", nil)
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
