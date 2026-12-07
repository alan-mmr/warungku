# WarungKu — Backend API (Multi-Tenant POS & Management UMKM)

> **Sistem Manajemen Usaha untuk UMKM:** Kasir (POS), Manajemen Stok Otomatis, Utang/Kasbon Pelanggan, Pengeluaran, dan Laporan Keuangan Dinamis dalam Satu Sistem Multi-Tenant.

---

## 📌 1. Identitas & Latar Belakang Sistem

**WarungKu** adalah platform backend API yang dirancang khusus untuk memfasilitasi kebutuhan operasional UMKM skala kecil dan menengah (1 pemilik + 1 sampai 3 pegawai). Sistem ini bersifat **multi-tenant** fleksibel: pemilik usaha dapat mendaftarkan bisnisnya sendiri (warung kopi, toko kelontong, katering, kios pakaian, dsb.), lalu mengelola kategori produk, satuan kuantitas (pcs, kg, cup, porsi), serta varian harga secara mandiri.

### Masalah Nyata yang Diselesaikan:
1. **Pencatatan Penjualan Rentan Hilang**: Menggantikan nota manual/kertas dengan pencatatan digital transaksi kasir atomik.
2. **Kebutaan Stok (*Stock Blindness*)**: Mengurangi stok secara otomatis saat checkout penjualan dan memperingatkan stok yang mendekati ambang batas minimum (*min_stock*).
3. **Kasbon/Utang Pelanggan Terlupakan**: Mencatat otomatis piutang pelanggan dari transaksi belum lunas beserta riwayat cicilan pelunasannya.
4. **Biaya Operasional Tidak Terpantau**: Rekap pengeluaran (belanja bahan, listrik, sewa, gaji) untuk mengkalkulasi laba kotor dan laba bersih riil.

---

## 🏛️ 2. Arsitektur Sistem (Go Clean Architecture)

Sistem dibangun menggunakan **Go (Golang)** dengan pola **Clean Architecture** sesuai standar modul perkuliahan:
* **`app/model/`**: Entitas bisnis dan DTO (Data Transfer Object) request/response bertipe kuat.
* **`app/repository/`**: Layer akses data (PostgreSQL `pgxpool`), transaksi atomik (`dbtx`), dan query SQL terisolasi per `business_id`.
* **`app/service/`**: Layer logika bisnis, validasi multi-tenant, dan handler HTTP Fiber (tanpa folder controller/handler terpisah).
* **`route/`**: Registrasi rute endpoint dan pengelompokan middleware.
* **`middleware/`**: Autentikasi JWT Bearer token, ekstraksi multi-tenant context (`business_id`), dan role-based access control (RBAC).
* **`migrations/`**: Script DDL migrasi SQL skema 12 tabel.

```
warungku/
├── app/
│   ├── model/             # Entitas & DTO Request/Response
│   │   ├── user.go
│   │   ├── business.go
│   │   ├── category.go
│   │   ├── product.go
│   │   ├── transaction.go
│   │   ├── debt.go
│   │   ├── expense.go
│   │   ├── report.go
│   │   ├── supplier.go
│   │   ├── stock_purchase.go
│   │   └── stock_opname.go
│   ├── repository/        # Data Access Layer (PostgreSQL)
│   │   ├── dbtx.go
│   │   ├── user_repository.go
│   │   ├── supplier_repository.go
│   │   ├── stock_purchase_repository.go
│   │   └── stock_opname_repository.go
│   └── service/           # Business Logic & Endpoint Delivery
│       ├── auth_service.go
│       ├── supplier_service.go
│       ├── stock_purchase_service.go
│       └── stock_opname_service.go
├── config/                # Environment & Database Pool Loader
│   ├── config.go
│   └── database.go
├── helper/                # Standard Response, Custom Errors, JWT
│   ├── errors.go
│   ├── jwt.go
│   └── web_response.go
├── middleware/            # Auth Guard, Role Guard, Business Scope
│   └── auth_middleware.go
│   ├── migrations/            # SQL DDL Database
│   ├── 001_init_schema.sql
│   ├── 002_pos_finance_pro.sql
│   └── 003_inventory_pro.sql
├── route/                 # Router Setup
│   ├── route.go
│   └── inventory_pro_route.go
├── .env.example
├── .gitignore
├── go.mod
├── go.sum
├── main.go                # Application Bootstrapper
└── README.md
```

---

## 🗄️ 3. Rancangan Database (12 Tabel Relasional)

```mermaid
erDiagram
    USERS ||--o{ BUSINESSES : "owns"
    BUSINESSES ||--o{ USERS : "employs"
    BUSINESSES ||--o{ CATEGORIES : has
    BUSINESSES ||--o{ PRODUCTS : has
    CATEGORIES ||--o{ PRODUCTS : groups
    PRODUCTS ||--o{ PRODUCT_VARIANTS : has
    PRODUCTS ||--o{ STOCK_MOVEMENTS : tracks
    BUSINESSES ||--o{ CUSTOMERS : has
    BUSINESSES ||--o{ TRANSACTIONS : records
    USERS ||--o{ TRANSACTIONS : "created by"
    CUSTOMERS ||--o{ TRANSACTIONS : "optional"
    TRANSACTIONS ||--|{ TRANSACTION_ITEMS : contains
    PRODUCTS ||--o{ TRANSACTION_ITEMS : sold
    TRANSACTIONS ||--o| DEBTS : "may create"
    CUSTOMERS ||--o{ DEBTS : owes
    DEBTS ||--o{ DEBT_PAYMENTS : "paid by"
    BUSINESSES ||--o{ EXPENSES : spends
    USERS ||--o{ EXPENSES : "recorded by"
```

---

## 🛡️ 4. Role & Hak Akses

| Role | Deskripsi | Hak Akses Utama |
|---|---|---|
| **`admin`** | Administrator Platform | Melihat daftar seluruh bisnis, statistik agregat platform, aktivasi/deaktivasi akun. |
| **`owner`** | Pemilik Usaha | Kelola usaha, produk, kategori, pegawai (kasir), stok, pengeluaran, utang, void transaksi, dan seluruh laporan finansial. |
| **`cashier`** | Pegawai / Kasir | Buat transaksi penjualan, lihat produk dan stok, catat pelunasan utang, dan lihat laporan ringkasan harian. |

---

## 🚀 5. Panduan Instalasi & Menjalankan

### Prasyarat:
* Go versi 1.22 atau lebih baru
* PostgreSQL 14+ aktif di `localhost:5432`

### Langkah Menjalankan:
1. **Clone Repository:**
   ```bash
   git clone https://github.com/alan-mmr/warungku.git
   cd warungku
   ```

2. **Setup Database:**
   Buat database di PostgreSQL:
   ```bash
   psql -U postgres -c "CREATE DATABASE warungku_db;"
   ```
   Eksekusi migrasi skema tabel secara berurutan:
   ```bash
   psql -U postgres -d warungku_db -f migrations/001_init_schema.sql
   psql -U postgres -d warungku_db -f migrations/002_pos_finance_pro.sql
   psql -U postgres -d warungku_db -f migrations/003_inventory_pro.sql
   ```

3. **Konfigurasi Environment:**
   Salin file template `.env.example` menjadi `.env`:
   ```bash
   cp .env.example .env
   ```
   Sesuaikan `DATABASE_URL` dengan user dan password PostgreSQL lokal Anda.

4. **Jalankan Aplikasi:**
   ```bash
   go run main.go
   ```
   Aplikasi akan menyala pada `http://localhost:3000`.

---

## Auth, Business & Employee Endpoints (Alan)

| Method | Path | Role | Deskripsi |
|---|---|---|---|
| POST | `/api/v1/auth/register` | public | Registrasi akun owner & usaha baru |
| POST | `/api/v1/auth/login` | public | Login JWT (cek akun & usaha aktif) |
| GET | `/api/v1/auth/me` | authenticated | Lihat profil akun aktif |
| PUT | `/api/v1/auth/me` | authenticated | Update nama & email profil sendiri |
| POST | `/api/v1/auth/refresh` | authenticated | Perbarui token JWT sebelum kedaluwarsa |
| PUT | `/api/v1/auth/password` | authenticated | Ubah password akun |
| GET | `/api/v1/pos/business` | owner, cashier | Lihat profil usaha |
| PUT | `/api/v1/owner/business` | owner | Update profil usaha |
| GET | `/api/v1/owner/employees` | owner | Daftar kasir usaha |
| POST | `/api/v1/owner/employees` | owner | Tambah kasir baru |
| GET | `/api/v1/owner/employees/:id` | owner | Detail kasir |
| PUT | `/api/v1/owner/employees/:id` | owner | Update nama & email kasir |
| PATCH | `/api/v1/owner/employees/:id/reset-password` | owner | Reset password kasir |
| PATCH | `/api/v1/owner/employees/:id/status` | owner | Aktivasi / deaktivasi kasir |

## Inventory & Catalog Pro Endpoints (Aditya)

| Method | Path | Role | Deskripsi |
|---|---|---|---|
| GET | `/api/v1/pos/categories` | owner, cashier | List & cari kategori (`?search=`) |
| GET | `/api/v1/pos/products` | owner, cashier | List produk (`?category_id=`, `?search=`, `?low_stock=true`) |
| POST | `/api/v1/owner/products/:id/variants` | owner | Tambah varian produk |
| PUT | `/api/v1/owner/products/:id/variants/:variant_id` | owner | Update varian produk |
| DELETE | `/api/v1/owner/products/:id/variants/:variant_id` | owner | Nonaktifkan varian produk |
| POST | `/api/v1/owner/stock/in` | owner | Catat stok masuk manual |
| POST | `/api/v1/owner/stock/out` | owner | Catat stok keluar manual |
| POST | `/api/v1/owner/stock/adjust` | owner | Penyesuaian stok manual |
| GET | `/api/v1/owner/stock/movements` | owner | Riwayat mutasi stok (`?product_id=`, `?type=`, `?start_date=`, `?end_date=`) |
| GET | `/api/v1/owner/suppliers` | owner | List & cari supplier (`?search=`) |
| POST | `/api/v1/owner/suppliers` | owner | Tambah supplier |
| GET | `/api/v1/owner/suppliers/:id` | owner | Detail supplier |
| GET | `/api/v1/owner/suppliers/:id/summary` | owner | Ringkasan pembelian per supplier |
| PUT | `/api/v1/owner/suppliers/:id` | owner | Update supplier |
| DELETE | `/api/v1/owner/suppliers/:id` | owner | Hapus supplier |
| POST | `/api/v1/owner/stock/purchases` | owner | Catat stok masuk dari supplier (+ update harga modal) |
| GET | `/api/v1/owner/stock/purchases` | owner | Riwayat stok masuk (`?supplier_id=`, `?product_id=`) |
| GET | `/api/v1/owner/stock/purchases/:id` | owner | Detail pembelian stok |
| POST | `/api/v1/owner/stock/opname` | owner | Catat stock opname (audit selisih) |
| GET | `/api/v1/owner/stock/opnames` | owner | Riwayat stock opname (`?product_id=`, `?reason=`) |
| GET | `/api/v1/owner/stock/opnames/:id` | owner | Detail stock opname |
| GET | `/api/v1/owner/stock/opnames/summary` | owner | Ringkasan audit selisih & estimasi kerugian opname |

## POS & Financial Intelligence Pro Endpoints (Rafi Hariman)

| Method | Path | Role | Deskripsi |
|---|---|---|---|
| POST | `/api/v1/pos/transactions/preview` | owner, cashier | Simulasi checkout & validasi stok tanpa menyimpan |
| POST | `/api/v1/pos/transactions` | owner, cashier | Checkout kasir (single / split payment, diskon persen/nominal, kasbon) |
| GET | `/api/v1/pos/transactions` | owner, cashier | Riwayat transaksi (search, rentang tanggal, filter, pagination) |
| GET | `/api/v1/pos/transactions/:id/receipt` | owner, cashier | Format struk / nota digital |
| GET | `/api/v1/pos/transactions/:id/payments` | owner, cashier | Rincian split payment transaksi |
| POST | `/api/v1/pos/shifts/open` | owner, cashier | Buka shift kasir & modal awal laci |
| GET | `/api/v1/pos/shifts/current` | owner, cashier | Cek shift aktif & kalkulasi live kas laci |
| POST | `/api/v1/pos/shifts/close` | owner, cashier | Tutup shift kasir & rekonsiliasi selisih kas |
| GET | `/api/v1/pos/shifts` | owner, cashier | Riwayat shift kasir |
| GET | `/api/v1/pos/debts/summary` | owner, cashier | Ringkasan piutang & pengingat jatuh tempo dekat |
| GET | `/api/v1/pos/debts/overdue` | owner, cashier | Filter piutang lewat jatuh tempo |
| GET | `/api/v1/pos/debts/:id/reminder` | owner, cashier | Template pesan tagih kasbon & link WhatsApp |
| PATCH | `/api/v1/pos/debts/:id/due-date` | owner, cashier | Atur / ubah tanggal jatuh tempo kasbon |
| GET | `/api/v1/pos/customers/:id/summary` | owner, cashier | Customer 360 (riwayat belanja & piutang pelanggan) |
| DELETE | `/api/v1/owner/customers/:id` | owner | Hapus pelanggan (aman terhadap piutang aktif) |
| GET | `/api/v1/owner/expenses/summary` | owner | Ringkasan pengeluaran & persentase per kategori |
| GET | `/api/v1/pos/reports/cashier-summary` | owner, cashier | Rekap kas harian per metode pembayaran |
| GET | `/api/v1/owner/reports/dashboard` | owner | Dashboard eksekutif ringkas 1 panggilan |
| GET | `/api/v1/owner/reports/financial` | owner | Laporan keuangan dinamis JSON + breakdown pengeluaran & tren harian |
| GET | `/api/v1/owner/reports/debt-aging` | owner | Analisis umur piutang (aging) & top debtors |
| GET | `/api/v1/owner/reports/cashier-performance` | owner | Analisis performa per kasir |
| GET | `/api/v1/owner/reports/payment-methods` | owner | Analitik distribusi metode pembayaran |
| GET | `/api/v1/owner/reports/inventory-valuation` | owner | Valuasi aset gudang & estimasi kerugian opname |
| GET | `/api/v1/owner/reports/export/csv` | owner | Ekspor laporan laba rugi & transaksi ke CSV |
| GET | `/api/v1/owner/reports/export/debts-csv` | owner | Ekspor laporan piutang / overdue ke CSV |
| GET | `/api/v1/owner/reports/export/expenses-csv` | owner | Ekspor laporan pengeluaran operasional ke CSV |
| GET | `/api/v1/owner/reports/export/inventory-csv` | owner | Ekspor laporan katalog & valuasi stok ke CSV |
| GET | `/api/v1/owner/reports/export/purchases-csv` | owner | Ekspor laporan pembelian / restock supplier ke CSV |

## Admin Platform Endpoints

| Method | Path | Role | Deskripsi |
|---|---|---|---|
| GET | `/api/v1/admin/overview` | admin | Statistik agregat platform seluruh bisnis & transaksi |
| GET | `/api/v1/admin/businesses` | admin | Daftar seluruh bisnis (`?active=`, `?search=`) |
| PATCH | `/api/v1/admin/businesses/:id/status` | admin | Aktivasi / deaktivasi bisnis |
| GET | `/api/v1/admin/users` | admin | Daftar akun owner & kasir (`?role=`, `?active=`, `?search=`) |
| PATCH | `/api/v1/admin/users/:id/status` | admin | Aktivasi / deaktivasi akun pengguna |

---

## 👥 6. Tim Pengembang & Pembagian Modul (3 Anggota)

| No | Nama Anggota | NIM | Branch Git | Tanggung Jawab Modul |
|:--:|---|:--:|---|---|
| 1 | **Muhamad Maulana Rizki** *(Git Master)* | 434241116 | `main` & `feature/auth-employee` | Fondasi Clean Architecture, Auth JWT, Manajemen Usaha & Pegawai, Review & Merge Pull Request. |
| 2 | **Rafi Hariman Priambodo** | 434241112 | `feature/transaction-report` | Transaksi Kasir Atomik (Checkout potong stok), Piutang Pelanggan & Cicilan, Pengeluaran Toko, dan Laporan Keuangan Dinamis. |
| 3 | **Aditya Alif Santoso** | 434241115 | `feature/catalog-stock` | Manajemen Kategori Produk, Master Katalog & Varian Harga, Stok Masuk Belanja, Stok Opname, dan Peringatan Stok Menipis. |

---

## 📜 7. Lisensi
Hak Cipta © 2026 Tim Pengembang WarungKu. Dikembangkan untuk Praktikum Pemrograman Backend Lanjut.
