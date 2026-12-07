package service_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"warungku/app/model"
	"warungku/app/service"
	"warungku/config"
	"warungku/helper"
	"warungku/route"

	"github.com/gofiber/fiber/v2"
	"golang.org/x/crypto/bcrypt"
)

type fakeAdminRepo struct {
	overview   model.AdminOverviewResponse
	businesses map[string]*model.AdminBusinessItem
	users      map[string]*model.User
}

func (f *fakeAdminRepo) GetOverview(_ context.Context) (*model.AdminOverviewResponse, error) {
	copied := f.overview
	return &copied, nil
}

func (f *fakeAdminRepo) FindAllBusinesses(_ context.Context, filter model.AdminBusinessFilter) ([]model.AdminBusinessItem, error) {
	var list []model.AdminBusinessItem
	for _, b := range f.businesses {
		if filter.Active != nil && b.IsActive != *filter.Active {
			continue
		}
		if filter.Search != "" && !strings.Contains(strings.ToLower(b.Name), strings.ToLower(filter.Search)) {
			continue
		}
		list = append(list, *b)
	}
	return list, nil
}

func (f *fakeAdminRepo) UpdateBusinessStatus(_ context.Context, businessID string, isActive bool) error {
	b, ok := f.businesses[businessID]
	if !ok {
		return helper.ErrNotFound
	}
	b.IsActive = isActive
	return nil
}

func (f *fakeAdminRepo) FindAllUsers(_ context.Context, filter model.AdminUserFilter) ([]model.User, error) {
	var list []model.User
	for _, u := range f.users {
		if filter.Role != "" && u.Role != filter.Role {
			continue
		}
		if filter.Active != nil && u.IsActive != *filter.Active {
			continue
		}
		list = append(list, *u)
	}
	return list, nil
}

func (f *fakeAdminRepo) UpdateUserStatus(_ context.Context, userID string, isActive bool) error {
	u, ok := f.users[userID]
	if !ok || u.Role == "admin" {
		return helper.ErrNotFound
	}
	u.IsActive = isActive
	return nil
}

type fakeStockPurchaseRepo struct {
	purchases map[string]*model.StockPurchase
	counter   int
}

func newFakeStockPurchaseRepo() *fakeStockPurchaseRepo {
	return &fakeStockPurchaseRepo{
		purchases: make(map[string]*model.StockPurchase),
	}
}

func (f *fakeStockPurchaseRepo) Create(_ context.Context, businessID string, req model.CreateStockPurchaseRequest, totalPrice float64, createdBy string) (*model.StockPurchase, error) {
	f.counter++
	sp := &model.StockPurchase{
		ID:            fmt.Sprintf("pur-%03d", f.counter),
		BusinessID:    businessID,
		SupplierID:    req.SupplierID,
		SupplierName:  "Supplier Tepung",
		ProductID:     req.ProductID,
		ProductName:   "Tepung Terigu",
		Qty:           req.Qty,
		PurchasePrice: req.PurchasePrice,
		TotalPrice:    totalPrice,
		Note:          req.Note,
		CreatedBy:     &createdBy,
		CreatedAt:     time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC),
	}
	f.purchases[sp.ID] = sp
	copied := *sp
	return &copied, nil
}

func (f *fakeStockPurchaseRepo) FindByID(_ context.Context, businessID, id string) (*model.StockPurchase, error) {
	p, ok := f.purchases[id]
	if !ok || p.BusinessID != businessID {
		return nil, helper.ErrNotFound
	}
	copied := *p
	return &copied, nil
}

func (f *fakeStockPurchaseRepo) FindAllByBusiness(_ context.Context, businessID string) ([]model.StockPurchase, error) {
	var list []model.StockPurchase
	for _, p := range f.purchases {
		if p.BusinessID == businessID {
			list = append(list, *p)
		}
	}
	return list, nil
}

func (f *fakeStockPurchaseRepo) FindFiltered(ctx context.Context, businessID, supplierID, productID string) ([]model.StockPurchase, error) {
	all, err := f.FindAllByBusiness(ctx, businessID)
	if err != nil {
		return nil, err
	}
	var list []model.StockPurchase
	for _, p := range all {
		if supplierID != "" && p.SupplierID != supplierID {
			continue
		}
		if productID != "" && p.ProductID != productID {
			continue
		}
		list = append(list, p)
	}
	return list, nil
}

func (f *fakeStockPurchaseRepo) Delete(_ context.Context, businessID, id string) error {
	p, ok := f.purchases[id]
	if !ok || p.BusinessID != businessID {
		return helper.ErrNotFound
	}
	delete(f.purchases, id)
	return nil
}

type fakeStockRepoRecording struct {
	lastStockIn  *model.StockInRequest
	lastStockOut *model.StockOutRequest
	lastAdjust   *model.StockAdjustRequest
	stockInErr   error
}

func (f *fakeStockRepoRecording) StockIn(_ context.Context, _ string, req model.StockInRequest, _ string) error {
	if f.stockInErr != nil {
		return f.stockInErr
	}
	copied := req
	f.lastStockIn = &copied
	return nil
}

func (f *fakeStockRepoRecording) StockOut(_ context.Context, _ string, req model.StockOutRequest, _ string) error {
	copied := req
	f.lastStockOut = &copied
	return nil
}

func (f *fakeStockRepoRecording) StockAdjust(_ context.Context, _ string, req model.StockAdjustRequest, _ string) error {
	copied := req
	f.lastAdjust = &copied
	return nil
}

func (f *fakeStockRepoRecording) GetMovements(_ context.Context, _, _ string) ([]model.StockMovement, error) {
	return []model.StockMovement{}, nil
}

func (f *fakeStockRepoRecording) GetMovementsFiltered(_ context.Context, _ string, _ model.StockMovementFilter) ([]model.StockMovement, error) {
	return []model.StockMovement{}, nil
}

func (f *fakeStockRepoRecording) GetLowStock(_ context.Context, _ string) ([]model.Product, error) {
	return []model.Product{}, nil
}

type fakeCategoryRepoForPolish struct{}

func (f *fakeCategoryRepoForPolish) Create(_ context.Context, _ *model.Category) error { return nil }
func (f *fakeCategoryRepoForPolish) FindAll(_ context.Context, _ string) ([]model.Category, error) {
	return []model.Category{}, nil
}
func (f *fakeCategoryRepoForPolish) SearchByBusiness(_ context.Context, _, _ string) ([]model.Category, error) {
	return []model.Category{}, nil
}
func (f *fakeCategoryRepoForPolish) FindByID(_ context.Context, _, _ string) (*model.Category, error) {
	return nil, helper.ErrNotFound
}
func (f *fakeCategoryRepoForPolish) Update(_ context.Context, _ *model.Category) error { return nil }
func (f *fakeCategoryRepoForPolish) DeleteSoft(_ context.Context, _, _ string) error   { return nil }

type fakeProductRepoForPolish struct{}

func (f *fakeProductRepoForPolish) Create(_ context.Context, _ *model.Product) error { return nil }
func (f *fakeProductRepoForPolish) FindAll(_ context.Context, _, _, _ string) ([]model.Product, error) {
	return []model.Product{}, nil
}
func (f *fakeProductRepoForPolish) FindLowStockFiltered(_ context.Context, _, _, _ string) ([]model.Product, error) {
	return []model.Product{}, nil
}
func (f *fakeProductRepoForPolish) FindByID(_ context.Context, _, _ string) (*model.Product, error) {
	return nil, helper.ErrNotFound
}
func (f *fakeProductRepoForPolish) Update(_ context.Context, _ *model.Product) error { return nil }
func (f *fakeProductRepoForPolish) DeleteSoft(_ context.Context, _, _ string) error  { return nil }
func (f *fakeProductRepoForPolish) CreateVariant(_ context.Context, _ string, _ *model.ProductVariant) error {
	return nil
}
func (f *fakeProductRepoForPolish) UpdateVariant(_ context.Context, _, productID, variantID string, v *model.ProductVariant) error {
	v.ID = variantID
	v.ProductID = productID
	v.IsActive = true
	return nil
}
func (f *fakeProductRepoForPolish) DeleteVariantSoft(_ context.Context, _, _, _ string) error {
	return nil
}

func TestFinalPolishEndpointsAndBugFixes(t *testing.T) {
	const jwtSecret = "final_polish_secret"
	bizID := "biz-final-001"
	ownerID := "owner-final-001"
	adminID := "admin-final-001"

	supplierRepo := newFakeSupplierRepo()
	createdSup, _ := supplierRepo.Create(context.Background(), bizID, model.CreateSupplierRequest{Name: "Supplier Tepung"})
	purchaseRepo := newFakeStockPurchaseRepo()
	opnameRepo := newFakeStockOpnameRepo(15)
	stockRepo := &fakeStockRepoRecording{}

	adminRepo := &fakeAdminRepo{
		overview: model.AdminOverviewResponse{
			TotalBusinesses:   2,
			ActiveBusinesses:  2,
			TotalUsers:        4,
			TotalOwners:       2,
			TotalCashiers:     2,
			TotalTransactions: 10,
			TotalGrossSales:   1500000,
		},
		businesses: map[string]*model.AdminBusinessItem{
			bizID: {
				ID:           bizID,
				OwnerID:      ownerID,
				OwnerName:    "Owner Warung",
				OwnerEmail:   "owner@warungku.id",
				Name:         "Warung Maju",
				BusinessType: "Kelontong",
				IsActive:     true,
			},
		},
		users: map[string]*model.User{
			ownerID: {
				ID:         ownerID,
				BusinessID: &bizID,
				Name:       "Owner Warung",
				Email:      "owner@warungku.id",
				Role:       "owner",
				IsActive:   true,
			},
		},
	}

	reportRepo := &fakeReportRepo{}
	userRepo := newFakeUserRepo()
	hash, _ := bcrypt.GenerateFromPassword([]byte("ownerpass123"), bcrypt.MinCost)
	userRepo.users[ownerID] = &model.User{
		ID:           ownerID,
		BusinessID:   &bizID,
		Name:         "Owner Warung",
		Email:        "owner@warungku.id",
		PasswordHash: string(hash),
		Role:         "owner",
		IsActive:     true,
	}
	inactiveBizID := "biz-inactive"
	userRepo.inactiveBizIDs[inactiveBizID] = true
	userRepo.users["owner-inactive-biz"] = &model.User{
		ID:           "owner-inactive-biz",
		BusinessID:   &inactiveBizID,
		Name:         "Owner Nonaktif",
		Email:        "nonaktif@warungku.id",
		PasswordHash: string(hash),
		Role:         "owner",
		IsActive:     true,
	}
	_ = userRepo.CreateEmployee(context.Background(), &model.User{
		BusinessID:   &bizID,
		Name:         "Kasir Awal",
		Email:        "kasir@warungku.id",
		PasswordHash: string(hash),
		Role:         "cashier",
		IsActive:     true,
	})

	customerRepo := newFakeCustomerRepo()
	customerRepo.customers["cust-del-1"] = &model.Customer{
		ID:         "cust-del-1",
		BusinessID: bizID,
		Name:       "Pelanggan Hapus",
	}
	expenseRepo := newFakeExpenseRepo()

	app := fiber.New()
	cfg := &config.Config{AppName: "WarungKu", JWTSecret: jwtSecret}
	route.SetupRoutes(
		app,
		cfg,
		service.NewAuthService(userRepo, jwtSecret, 60),
		nil,
		service.NewEmployeeService(userRepo),
		service.NewCategoryService(&fakeCategoryRepoForPolish{}),
		service.NewProductService(&fakeProductRepoForPolish{}),
		service.NewStockService(stockRepo),
		service.NewCustomerService(customerRepo),
		nil,
		nil,
		service.NewExpenseService(expenseRepo),
		service.NewReportService(reportRepo),
		service.NewSupplierService(supplierRepo),
		service.NewStockPurchaseService(purchaseRepo, supplierRepo, stockRepo),
		service.NewStockOpnameService(opnameRepo, stockRepo),
		service.NewAdminService(adminRepo),
	)

	ownerToken, _ := helper.GenerateAccessToken(helper.JWTPayload{
		UserID:     ownerID,
		BusinessID: &bizID,
		Role:       "owner",
	}, jwtSecret, 60)

	adminToken, _ := helper.GenerateAccessToken(helper.JWTPayload{
		UserID: adminID,
		Role:   "admin",
	}, jwtSecret, 60)

	reqAdminForbidden := httptest.NewRequest(http.MethodGet, "/api/v1/admin/overview", nil)
	reqAdminForbidden.Header.Set("Authorization", "Bearer "+ownerToken)
	resp, err := app.Test(reqAdminForbidden)
	if err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for owner on admin overview, got %d err=%v", resp.StatusCode, err)
	}

	reqOverview := httptest.NewRequest(http.MethodGet, "/api/v1/admin/overview", nil)
	reqOverview.Header.Set("Authorization", "Bearer "+adminToken)
	resp, err = app.Test(reqOverview)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on admin overview, got %d err=%v", resp.StatusCode, err)
	}

	reqBizList := httptest.NewRequest(http.MethodGet, "/api/v1/admin/businesses?active=true&search=Maju", nil)
	reqBizList.Header.Set("Authorization", "Bearer "+adminToken)
	resp, err = app.Test(reqBizList)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on admin businesses list, got %d err=%v", resp.StatusCode, err)
	}

	toggleBody, _ := json.Marshal(model.AdminUpdateStatusRequest{IsActive: false})
	reqToggleBiz := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/businesses/"+bizID+"/status", bytes.NewReader(toggleBody))
	reqToggleBiz.Header.Set("Authorization", "Bearer "+adminToken)
	reqToggleBiz.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqToggleBiz)
	if err != nil || resp.StatusCode != http.StatusOK || adminRepo.businesses[bizID].IsActive {
		t.Fatalf("expected business deactivated with 200, got %d err=%v", resp.StatusCode, err)
	}

	reqSelfToggle := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/users/"+adminID+"/status", bytes.NewReader(toggleBody))
	reqSelfToggle.Header.Set("Authorization", "Bearer "+adminToken)
	reqSelfToggle.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqSelfToggle)
	if err != nil || resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 when admin toggles self status, got %d err=%v", resp.StatusCode, err)
	}

	reqToggleUser := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/users/"+ownerID+"/status", bytes.NewReader(toggleBody))
	reqToggleUser.Header.Set("Authorization", "Bearer "+adminToken)
	reqToggleUser.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqToggleUser)
	if err != nil || resp.StatusCode != http.StatusOK || adminRepo.users[ownerID].IsActive {
		t.Fatalf("expected user deactivated with 200, got %d err=%v", resp.StatusCode, err)
	}

	purchaseBody, _ := json.Marshal(model.CreateStockPurchaseRequest{
		SupplierID:    createdSup.ID,
		ProductID:     "prod-001",
		Qty:           20,
		PurchasePrice: 12500,
	})
	reqPurchase := httptest.NewRequest(http.MethodPost, "/api/v1/owner/stock/purchases", bytes.NewReader(purchaseBody))
	reqPurchase.Header.Set("Authorization", "Bearer "+ownerToken)
	reqPurchase.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqPurchase)
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on stock purchase, got %d err=%v", resp.StatusCode, err)
	}
	if stockRepo.lastStockIn == nil || stockRepo.lastStockIn.CostPrice == nil || *stockRepo.lastStockIn.CostPrice != 12500 {
		t.Errorf("expected StockIn to update cost_price to 12500, got %+v", stockRepo.lastStockIn)
	}

	reqSupSummary := httptest.NewRequest(http.MethodGet, "/api/v1/owner/suppliers/"+createdSup.ID+"/summary", nil)
	reqSupSummary.Header.Set("Authorization", "Bearer "+ownerToken)
	resp, err = app.Test(reqSupSummary)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on supplier summary, got %d err=%v", resp.StatusCode, err)
	}

	opnameBody, _ := json.Marshal(model.CreateStockOpnameRequest{
		ProductID:     "prod-001",
		PhysicalStock: 12,
		Reason:        "expired",
	})
	reqOpname := httptest.NewRequest(http.MethodPost, "/api/v1/owner/stock/opname", bytes.NewReader(opnameBody))
	reqOpname.Header.Set("Authorization", "Bearer "+ownerToken)
	reqOpname.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqOpname)
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on stock opname, got %d err=%v", resp.StatusCode, err)
	}
	if stockRepo.lastAdjust == nil || !strings.Contains(stockRepo.lastAdjust.Note, "expired") {
		t.Errorf("expected opname reason forwarded to StockAdjust note, got %+v", stockRepo.lastAdjust)
	}

	reqOpnameSummary := httptest.NewRequest(http.MethodGet, "/api/v1/owner/stock/opnames/summary", nil)
	reqOpnameSummary.Header.Set("Authorization", "Bearer "+ownerToken)
	resp, err = app.Test(reqOpnameSummary)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on stock opname summary, got %d err=%v", resp.StatusCode, err)
	}

	stockInBody, _ := json.Marshal(model.StockInRequest{ProductID: "prod-001", Qty: 5})
	reqManualIn := httptest.NewRequest(http.MethodPost, "/api/v1/owner/stock/in", bytes.NewReader(stockInBody))
	reqManualIn.Header.Set("Authorization", "Bearer "+ownerToken)
	reqManualIn.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqManualIn)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected restored /owner/stock/in route to return 200, got %d err=%v", resp.StatusCode, err)
	}

	badCatBody, _ := json.Marshal(model.CreateCategoryRequest{Name: "  "})
	reqBadCat := httptest.NewRequest(http.MethodPost, "/api/v1/owner/categories", bytes.NewReader(badCatBody))
	reqBadCat.Header.Set("Authorization", "Bearer "+ownerToken)
	reqBadCat.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqBadCat)
	if err != nil || resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on empty category name, got %d err=%v", resp.StatusCode, err)
	}

	badProdBody, _ := json.Marshal(model.CreateProductRequest{Name: "Gula", Price: -100})
	reqBadProd := httptest.NewRequest(http.MethodPost, "/api/v1/owner/products", bytes.NewReader(badProdBody))
	reqBadProd.Header.Set("Authorization", "Bearer "+ownerToken)
	reqBadProd.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqBadProd)
	if err != nil || resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on negative product price, got %d err=%v", resp.StatusCode, err)
	}

	reqInvVal := httptest.NewRequest(http.MethodGet, "/api/v1/owner/reports/inventory-valuation", nil)
	reqInvVal.Header.Set("Authorization", "Bearer "+ownerToken)
	resp, err = app.Test(reqInvVal)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on inventory valuation, got %d err=%v", resp.StatusCode, err)
	}

	reqInvCSV := httptest.NewRequest(http.MethodGet, "/api/v1/owner/reports/export/inventory-csv", nil)
	reqInvCSV.Header.Set("Authorization", "Bearer "+ownerToken)
	resp, err = app.Test(reqInvCSV)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on inventory csv export, got %d err=%v", resp.StatusCode, err)
	}
	if !strings.Contains(resp.Header.Get("Content-Type"), "text/csv") {
		t.Errorf("expected text/csv header, got %q", resp.Header.Get("Content-Type"))
	}
	csvBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("failed reading inventory csv: %v", err)
	}
	reader := csv.NewReader(bytes.NewReader(csvBody))
	reader.FieldsPerRecord = -1
	if _, err := reader.ReadAll(); err != nil {
		t.Fatalf("invalid inventory csv output: %v", err)
	}
	if !strings.Contains(string(csvBody), "'=Beras 5kg") {
		t.Errorf("expected CSV injection sanitization on product name, got:\n%s", string(csvBody))
	}

	inactiveLoginBody, _ := json.Marshal(model.LoginRequest{Email: "nonaktif@warungku.id", Password: "ownerpass123"})
	reqInactiveBizLogin := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(inactiveLoginBody))
	reqInactiveBizLogin.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqInactiveBizLogin)
	if err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 when business is deactivated, got %d err=%v", resp.StatusCode, err)
	}

	updProfileBody, _ := json.Marshal(model.UpdateProfileRequest{Name: "Owner Baru", Email: "owner.baru@warungku.id"})
	reqUpdProfile := httptest.NewRequest(http.MethodPut, "/api/v1/auth/me", bytes.NewReader(updProfileBody))
	reqUpdProfile.Header.Set("Authorization", "Bearer "+ownerToken)
	reqUpdProfile.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqUpdProfile)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on update profile, got %d err=%v", resp.StatusCode, err)
	}

	reqRefresh := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	reqRefresh.Header.Set("Authorization", "Bearer "+ownerToken)
	resp, err = app.Test(reqRefresh)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on refresh token, got %d err=%v", resp.StatusCode, err)
	}

	reqEmpDetail := httptest.NewRequest(http.MethodGet, "/api/v1/owner/employees/emp-001", nil)
	reqEmpDetail.Header.Set("Authorization", "Bearer "+ownerToken)
	resp, err = app.Test(reqEmpDetail)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on employee detail, got %d err=%v", resp.StatusCode, err)
	}

	updEmpBody, _ := json.Marshal(model.UpdateEmployeeRequest{Name: "Kasir Baru", Email: "kasir.baru@warungku.id"})
	reqUpdEmp := httptest.NewRequest(http.MethodPut, "/api/v1/owner/employees/emp-001", bytes.NewReader(updEmpBody))
	reqUpdEmp.Header.Set("Authorization", "Bearer "+ownerToken)
	reqUpdEmp.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqUpdEmp)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on employee update, got %d err=%v", resp.StatusCode, err)
	}

	resetPwdBody, _ := json.Marshal(model.ResetEmployeePasswordRequest{NewPassword: "newkasirpass"})
	reqResetEmp := httptest.NewRequest(http.MethodPatch, "/api/v1/owner/employees/emp-001/reset-password", bytes.NewReader(resetPwdBody))
	reqResetEmp.Header.Set("Authorization", "Bearer "+ownerToken)
	reqResetEmp.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqResetEmp)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on employee reset password, got %d err=%v", resp.StatusCode, err)
	}

	updVarBody, _ := json.Marshal(model.CreateVariantRequest{Name: "Jumbo", ExtraPrice: 5000})
	reqUpdVar := httptest.NewRequest(http.MethodPut, "/api/v1/owner/products/prod-001/variants/var-001", bytes.NewReader(updVarBody))
	reqUpdVar.Header.Set("Authorization", "Bearer "+ownerToken)
	reqUpdVar.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqUpdVar)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on variant update, got %d err=%v", resp.StatusCode, err)
	}

	reqDelVar := httptest.NewRequest(http.MethodDelete, "/api/v1/owner/products/prod-001/variants/var-001", nil)
	reqDelVar.Header.Set("Authorization", "Bearer "+ownerToken)
	resp, err = app.Test(reqDelVar)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on variant delete, got %d err=%v", resp.StatusCode, err)
	}

	reqProdLow := httptest.NewRequest(http.MethodGet, "/api/v1/pos/products?low_stock=true", nil)
	reqProdLow.Header.Set("Authorization", "Bearer "+ownerToken)
	resp, err = app.Test(reqProdLow)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on products low_stock filter, got %d err=%v", resp.StatusCode, err)
	}

	reqCatSearch := httptest.NewRequest(http.MethodGet, "/api/v1/pos/categories?search=minuman", nil)
	reqCatSearch.Header.Set("Authorization", "Bearer "+ownerToken)
	resp, err = app.Test(reqCatSearch)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on category search, got %d err=%v", resp.StatusCode, err)
	}

	stockOutBody, _ := json.Marshal(model.StockOutRequest{ProductID: "prod-001", Qty: 3, Note: "Pemakaian dapur"})
	reqStockOut := httptest.NewRequest(http.MethodPost, "/api/v1/owner/stock/out", bytes.NewReader(stockOutBody))
	reqStockOut.Header.Set("Authorization", "Bearer "+ownerToken)
	reqStockOut.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqStockOut)
	if err != nil || resp.StatusCode != http.StatusOK || stockRepo.lastStockOut == nil || stockRepo.lastStockOut.Qty != 3 {
		t.Fatalf("expected 200 on stock out, got %d err=%v", resp.StatusCode, err)
	}

	reqMovements := httptest.NewRequest(http.MethodGet, "/api/v1/owner/stock/movements?type=out&start_date=2026-04-01&end_date=2026-04-30", nil)
	reqMovements.Header.Set("Authorization", "Bearer "+ownerToken)
	resp, err = app.Test(reqMovements)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on filtered stock movements, got %d err=%v", resp.StatusCode, err)
	}

	reqPurDetail := httptest.NewRequest(http.MethodGet, "/api/v1/owner/stock/purchases/pur-001", nil)
	reqPurDetail.Header.Set("Authorization", "Bearer "+ownerToken)
	resp, err = app.Test(reqPurDetail)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on stock purchase detail, got %d err=%v", resp.StatusCode, err)
	}

	reqOpnDetail := httptest.NewRequest(http.MethodGet, "/api/v1/owner/stock/opnames/opn-001", nil)
	reqOpnDetail.Header.Set("Authorization", "Bearer "+ownerToken)
	resp, err = app.Test(reqOpnDetail)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on stock opname detail, got %d err=%v", resp.StatusCode, err)
	}

	reqDelCust := httptest.NewRequest(http.MethodDelete, "/api/v1/owner/customers/cust-del-1", nil)
	reqDelCust.Header.Set("Authorization", "Bearer "+ownerToken)
	resp, err = app.Test(reqDelCust)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on customer delete, got %d err=%v", resp.StatusCode, err)
	}

	reqExpSummary := httptest.NewRequest(http.MethodGet, "/api/v1/owner/expenses/summary?start_date=2026-04-01&end_date=2026-04-30", nil)
	reqExpSummary.Header.Set("Authorization", "Bearer "+ownerToken)
	resp, err = app.Test(reqExpSummary)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on expense summary, got %d err=%v", resp.StatusCode, err)
	}

	reqDash := httptest.NewRequest(http.MethodGet, "/api/v1/owner/reports/dashboard", nil)
	reqDash.Header.Set("Authorization", "Bearer "+ownerToken)
	resp, err = app.Test(reqDash)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on owner dashboard, got %d err=%v", resp.StatusCode, err)
	}

	reqPurCSV := httptest.NewRequest(http.MethodGet, "/api/v1/owner/reports/export/purchases-csv?start_date=2026-04-01&end_date=2026-04-30", nil)
	reqPurCSV.Header.Set("Authorization", "Bearer "+ownerToken)
	resp, err = app.Test(reqPurCSV)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on purchases csv export, got %d err=%v", resp.StatusCode, err)
	}
	purCSVBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("failed reading purchases csv: %v", err)
	}
	if !strings.Contains(string(purCSVBody), "'=Supplier A") || !strings.Contains(string(purCSVBody), "'+nota restock") {
		t.Errorf("expected sanitized purchases csv, got:\n%s", string(purCSVBody))
	}
}
