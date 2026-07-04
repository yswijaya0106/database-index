# Kompleksitas Algoritma & Desain Database
### Studi Kasus Nyata: Optimasi Filtering Produk, Concurrency, hingga CQRS, Indexing & Back-of-the-Envelope Estimation

---

## Daftar Isi

1. [Kompleksitas Algoritma itu Penting](#bagian-01--kompleksitas-algoritma-itu-penting)
2. [Best Practice Desain Database (CQRS & Indexing)](#bagian-02--best-practice-desain-database)
3. [Back-of-the-Envelope Estimation](#bagian-03--back-of-the-envelope-estimation)
4. [Key Takeaways](#key-takeaways)

---

## BAGIAN 01 — Kompleksitas Algoritma itu Penting

### 1.1 Kenapa Kompleksitas Algoritma Penting?

Kode yang "jalan" di data kecil, belum tentu "jalan" di data produksi.

| Kompleksitas          | Kategori | Keterangan                                                            |
| --------------------- | -------- | --------------------------------------------------------------------- |
| O(1) / O(log n)       | Ideal    | Waktu nyaris konstan walau data bertambah                             |
| O(n)                  | Wajar    | Tumbuh linear, masih aman untuk data besar                            |
| O(n²) / O(n³) / O(n⁴) | Bahaya   | Nested loop yang gampang lolos code review tapi meledak di production |

> **Studi lapangan:** 80% kasus "API lambat" di produksi berasal dari nested loop / query N+1 yang lolos saat testing dengan data dummy sedikit.

**Ilustrasi pertumbuhan waktu eksekusi vs jumlah data (n):**

| n    | O(n)  | O(n log n) | O(n²)     |
| ---- | ----- | ---------- | --------- |
| 10   | 10    | 33         | 100       |
| 50   | 50    | 282        | 2.500     |
| 100  | 100   | 664        | 10.000    |
| 500  | 500   | 4.482      | 250.000   |
| 1000 | 1.000 | 9.966      | 1.000.000 |

---

### 1.2 Studi Kasus: Fitur Filter Produk E-Commerce

**Kebutuhan bisnis:**
- Katalog memiliki 50.000+ produk aktif
- User bisa filter kombinasi: kategori → brand → range harga → status stok
- Endpoint dipanggil setiap kali user menggeser slider harga (high frequency)

**Pendekatan awal:** 4 nested loop → **O(n⁴)**
Untuk 50.000 produk = 6,25 × 10¹⁸ operasi.

```
for produk in semua_produk
  for kategori in daftar_kategori
    for brand in daftar_brand
      for range_harga in daftar_range
        // cek kecocokan satu-satu
```

> ⚠️ Setiap penambahan filter baru = tambah 1 loop lagi → kompleksitas naik secara eksponensial, bukan linear.

---

### 1.3 ❌ DON'T — Nested Loop untuk Filtering

Kode berikut lolos code review karena "terlihat berfungsi" dengan data testing yang kecil.

```javascript
function filterProduk(produk, kategori, brand, hargaRange) {
  let hasil = [];
  for (let p of produk) {                 // O(n)
    for (let k of kategori) {              // O(k)
      if (p.kategori === k) {
        for (let b of brand) {             // O(b)
          if (p.brand === b) {
            for (let r of hargaRange) {    // O(r)
              if (p.harga >= r.min &&
                  p.harga <= r.max) {
                hasil.push(p);
              }
            }
          }
        }
      }
    }
  }
  return hasil;
}
// Kompleksitas: O(n x k x b x r)  ~ O(n^4)
```

**Kenapa berbahaya:**
- Pencocokan dilakukan satu per satu, bukan lookup
- Kompleksitas naik tajam setiap filter baru ditambah
- Semua data ditarik ke memori dulu baru difilter
- Tidak memanfaatkan index database sama sekali

> Estimasi: 50.000 produk x kombinasi filter → response time bisa > 10 detik atau timeout.

---

### 1.4 ✅ DO — Optimasi dengan Lookup & Query Ter-index

Ubah pencarian linear menjadi lookup O(1) dan serahkan filtering ke database yang sudah di-index.

```javascript
// Opsi A: gunakan Set/Map untuk lookup O(1)
const kategoriSet = new Set(kategori);
const brandSet = new Set(brand);

const hasil = produk.filter(p =>
  kategoriSet.has(p.kategori) &&
  brandSet.has(p.brand) &&
  p.harga >= hargaMin && p.harga <= hargaMax
);
// Kompleksitas: O(n)  -- satu kali scan

// Opsi B (lebih baik): serahkan ke database
SELECT * FROM products
WHERE category_id = ANY($1)
  AND brand_id = ANY($2)
  AND price BETWEEN $3 AND $4
  AND stock_status = 'in_stock';
-- dengan composite index:
-- (category_id, brand_id, price, stock_status)
```

**Kenapa lebih baik:**
- Set/Map mengubah pencarian jadi O(1) per item
- Filtering didorong ke database + index, bukan di aplikasi
- Hanya data yang relevan yang ditarik dari DB (pagination)
- Skalabel — performa stabil walau data terus bertambah

> **Hasil:** kompleksitas turun dari O(n⁴) menjadi O(n) di aplikasi, dan O(log n) di level database dengan index.

---

### 1.5 Dampak Nyata: Sebelum vs Sesudah Optimasi

Benchmark pada katalog 50.000 produk dengan kombinasi 4 filter aktif:

| Metrik               | Sebelum    | Sesudah  |
| -------------------- | ---------- | -------- |
| Response Time        | 12,4 detik | 85 ms    |
| Kompleksitas Efektif | O(n⁴)      | O(log n) |
| Beban Server (CPU)   | 100%       | 8%       |

**Response time (ms) berdasarkan jumlah produk:**

| Jumlah Produk | ❌ Sebelum (Nested Loop) | ✅ Sesudah (Index + Lookup) |
| ------------- | ----------------------- | -------------------------- |
| 1K            | 40 ms                   | 12 ms                      |
| 10K           | 620 ms                  | 35 ms                      |
| 50K           | 12.400 ms               | 85 ms                      |
| 100K          | 48.000 ms               | 110 ms                     |

---

### 1.6 Studi Kasus: Concurrent & Parallel Processing

**Kasus:** Kirim notifikasi promo ke 10.000 pelanggan.

**❌ Sequential (satu per satu):**
Total waktu = 10.000 × 150ms ≈ **25 menit**

**✅ Parallel dengan Worker Pool (batasi concurrency):**
10 worker berjalan bersamaan → total waktu ≈ 25 menit / 10 ≈ **2,5 menit**

**Yang perlu diwaspadai saat paralel:**

| Risiko                  | Penjelasan                                                       |
| ----------------------- | ---------------------------------------------------------------- |
| Race Condition          | Dua proses ubah data yang sama bersamaan → hasil tidak konsisten |
| Connection Pool Habis   | Terlalu banyak koneksi DB dibuka sekaligus → database down       |
| Rate Limit Pihak Ketiga | API notifikasi/email punya batas request per detik               |
| Urutan Tidak Terjamin   | Proses paralel tidak menjamin hasil selesai berurutan            |

---

### 1.7 Do & Don't — Concurrency / Parallel Processing

**❌ DON'T**
- Buka koneksi/thread tanpa batas untuk setiap item (`Promise.all` polos ke 10.000 data)
- Update baris data yang sama dari banyak proses tanpa locking/transaction
- Abaikan retry & error handling saat satu task paralel gagal

**✅ DO**
- Gunakan worker pool / batching dengan batas concurrency (mis. `p-limit`, queue, semaphore)
- Gunakan transaction, optimistic/pessimistic locking, atau antrian (queue) untuk data yang sama
- Terapkan retry dengan backoff + circuit breaker, dan catat kegagalan per item

---

### 1.8 Checklist Best Practice — Kompleksitas & Konkurensi

1. **Ukur dulu, baru optimasi** — profiling & benchmark sebelum refactor, jangan optimasi berdasarkan tebakan
2. **Hindari nested loop > 2 level** — ganti dengan Map/Set, hashing, atau dorong logic ke query database
3. **Manfaatkan index & query planner** — biarkan database yang punya index melakukan filtering, bukan aplikasi
4. **Batasi concurrency** — gunakan worker pool/queue dengan limit, bukan spawn tanpa batas
5. **Amankan data bersama** — transaction & locking untuk resource yang diakses banyak proses
6. **Uji dengan data skala produksi** — testing dengan data dummy besar, bukan hanya 10-20 baris

---

## BAGIAN 02 — Best Practice Desain Database

### 2.1 Studi Kasus: Laporan Penjualan — Join 8 Tabel

Sistem e-commerce dengan jutaan baris transaksi butuh laporan penjualan lintas gudang & kategori.

| Tabel       | Perkiraan Jumlah Baris |
| ----------- | ---------------------- |
| customers   | 2 juta baris           |
| orders      | 15 juta baris          |
| order_items | 42 juta baris          |
| products    | 80 ribu baris          |
| categories  | 500 baris              |
| payments    | 15 juta baris          |
| shipments   | 14 juta baris          |
| warehouses  | 120 baris              |

> Query laporan menggabungkan 8 tabel ini dengan agregasi (SUM, GROUP BY) secara realtime pada dashboard yang diakses ratusan admin setiap hari — total baris hasil JOIN sebelum filter bisa mencapai puluhan juta baris.

---

### 2.2 Masalah: Query Lambat pada Join Kompleks

```sql
SELECT c.name, w.name AS gudang, cat.name,
       SUM(oi.qty * oi.price) AS total
FROM orders o
JOIN customers c   ON c.id = o.customer_id
JOIN order_items oi ON oi.order_id = o.id
JOIN products p     ON p.id = oi.product_id
JOIN categories cat ON cat.id = p.category_id
JOIN payments pay    ON pay.order_id = o.id
JOIN shipments s     ON s.order_id = o.id
JOIN warehouses w    ON w.id = s.warehouse_id
WHERE o.created_at BETWEEN $1 AND $2
GROUP BY c.name, w.name, cat.name;

-- Tanpa index yang tepat:
-- > Sequential scan di tabel 42 juta baris
-- > Waktu eksekusi: 8,5 detik - 20 detik
-- > Menghabiskan resource DB saat jam sibuk
```

**Akar masalah:**
- Full table scan karena kolom JOIN/WHERE tidak ter-index
- Query analitik berat dijalankan langsung ke DB transaksional (OLTP)
- Tidak ada pemisahan antara beban baca (report) dan tulis (transaksi)
- Query N+1 saat data ditampilkan per baris di aplikasi

> **Dampak:** dashboard timeout, transaksi user ikut melambat.

---

### 2.2.1 Tutorial Praktik: Reproduksi dengan 5.000 Sample Data (MySQL)

Bagian ini men-simulasikan skenario di 2.2 dalam skala kecil (**MySQL 8+**, sesuai server MCP `mysql-store` di [`.vscode/mcp.json`](../.vscode/mcp.json) yang mengarah ke database `ecommerce`) supaya bisa dicoba sendiri — cukup 5.000 baris di tabel terbesar (`order_items`), tapi pola lambatnya tetap terlihat jelas lewat `EXPLAIN ANALYZE`.

**Skala data tutorial:**

| Tabel        | Jumlah Baris (Tutorial) | Peran                        |
| ------------ | ----------------------- | ----------------------------- |
| categories   | 10                      | Master data                   |
| warehouses   | 5                       | Master data                   |
| products     | 200                     | Master data                   |
| customers    | 500                     | Master data                   |
| orders       | 1.500                   | Transaksi                     |
| order_items  | 5.000                   | Detail transaksi (tabel terbesar) |
| payments     | 1.500                   | 1:1 dengan orders              |
| shipments    | 1.500                   | 1:1 dengan orders              |

**Langkah 1 — Buat skema tabel**

```sql
USE ecommerce;

CREATE TABLE categories (
    id   INT AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(100) NOT NULL
);

CREATE TABLE warehouses (
    id   INT AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(100) NOT NULL
);

CREATE TABLE products (
    id          INT AUTO_INCREMENT PRIMARY KEY,
    category_id INT NOT NULL,
    name        VARCHAR(150) NOT NULL,
    FOREIGN KEY (category_id) REFERENCES categories(id)
);

CREATE TABLE customers (
    id   INT AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(150) NOT NULL
);

CREATE TABLE orders (
    id          INT AUTO_INCREMENT PRIMARY KEY,
    customer_id INT NOT NULL,
    created_at  DATETIME NOT NULL,
    FOREIGN KEY (customer_id) REFERENCES customers(id)
);

CREATE TABLE order_items (
    id         INT AUTO_INCREMENT PRIMARY KEY,
    order_id   INT NOT NULL,
    product_id INT NOT NULL,
    qty        INT NOT NULL,
    price      DECIMAL(10,2) NOT NULL,
    FOREIGN KEY (order_id) REFERENCES orders(id),
    FOREIGN KEY (product_id) REFERENCES products(id)
);

CREATE TABLE payments (
    id       INT AUTO_INCREMENT PRIMARY KEY,
    order_id INT NOT NULL,
    FOREIGN KEY (order_id) REFERENCES orders(id)
);

CREATE TABLE shipments (
    id           INT AUTO_INCREMENT PRIMARY KEY,
    order_id     INT NOT NULL,
    warehouse_id INT NOT NULL,
    FOREIGN KEY (order_id) REFERENCES orders(id),
    FOREIGN KEY (warehouse_id) REFERENCES warehouses(id)
);
```

**Langkah 2 — Generate 5.000 sample data (`WITH RECURSIVE`, tanpa perlu file CSV)**

MySQL tidak punya `generate_series` seperti PostgreSQL, jadi angka 1..N dibuat pakai CTE rekursif. Naikkan dulu batas rekursi (default cuma 1.000):

```sql
SET SESSION cte_max_recursion_depth = 6000;

-- Master data
INSERT INTO categories (name)
WITH RECURSIVE seq AS (
    SELECT 1 AS n
    UNION ALL SELECT n + 1 FROM seq WHERE n < 10
)
SELECT CONCAT('Kategori ', n) FROM seq;

INSERT INTO warehouses (name)
WITH RECURSIVE seq AS (
    SELECT 1 AS n
    UNION ALL SELECT n + 1 FROM seq WHERE n < 5
)
SELECT CONCAT('Gudang ', n) FROM seq;

INSERT INTO products (category_id, name)
WITH RECURSIVE seq AS (
    SELECT 1 AS n
    UNION ALL SELECT n + 1 FROM seq WHERE n < 200
)
SELECT (n % 10) + 1, CONCAT('Produk ', n) FROM seq;

INSERT INTO customers (name)
WITH RECURSIVE seq AS (
    SELECT 1 AS n
    UNION ALL SELECT n + 1 FROM seq WHERE n < 500
)
SELECT CONCAT('Customer ', n) FROM seq;

-- Transaksi
INSERT INTO orders (customer_id, created_at)
WITH RECURSIVE seq AS (
    SELECT 1 AS n
    UNION ALL SELECT n + 1 FROM seq WHERE n < 1500
)
SELECT (n % 500) + 1,
       DATE_SUB(NOW(), INTERVAL FLOOR(RAND() * 365) DAY)
FROM seq;

INSERT INTO order_items (order_id, product_id, qty, price)
WITH RECURSIVE seq AS (
    SELECT 1 AS n
    UNION ALL SELECT n + 1 FROM seq WHERE n < 5000
)
SELECT (n % 1500) + 1,
       (n % 200) + 1,
       FLOOR(RAND() * 5 + 1),
       ROUND(RAND() * 500000 + 10000, 2)
FROM seq;

INSERT INTO payments (order_id)
WITH RECURSIVE seq AS (
    SELECT 1 AS n
    UNION ALL SELECT n + 1 FROM seq WHERE n < 1500
)
SELECT n FROM seq;

INSERT INTO shipments (order_id, warehouse_id)
WITH RECURSIVE seq AS (
    SELECT 1 AS n
    UNION ALL SELECT n + 1 FROM seq WHERE n < 1500
)
SELECT n, (n % 5) + 1 FROM seq;
```

> Urutan INSERT mengikuti urutan FK (master data dulu, baru transaksi) supaya tidak kena error `foreign key constraint fails`.

**Langkah 3 — Jalankan query 8-join TANPA index tambahan**

```sql
EXPLAIN ANALYZE
SELECT c.name, w.name AS gudang, cat.name,
       SUM(oi.qty * oi.price) AS total
FROM orders o
JOIN customers c    ON c.id = o.customer_id
JOIN order_items oi  ON oi.order_id = o.id
JOIN products p      ON p.id = oi.product_id
JOIN categories cat  ON cat.id = p.category_id
JOIN payments pay    ON pay.order_id = o.id
JOIN shipments s     ON s.order_id = o.id
JOIN warehouses w    ON w.id = s.warehouse_id
WHERE o.created_at BETWEEN DATE_SUB(NOW(), INTERVAL 90 DAY) AND NOW()
GROUP BY c.name, w.name, cat.name;
```

Hasil `EXPLAIN ANALYZE` (format MySQL 8) yang tipikal muncul di 5.000 baris (kolom `created_at`, `customer_id`, `order_id`, `product_id`, `category_id`, `warehouse_id` belum di-index selain PK):

```
-> Table scan on order_items  (cost=... rows=5000) (actual time=... rows=5000 loops=1)
-> Filter: (o.created_at between ...)
   -> Table scan on orders  (cost=... rows=1500) (actual time=... rows=1500 loops=1)
-> Hash join ...
Execution time: ~11-15 ms
```

Di skala 5.000 baris angkanya masih kecil (belasan ms), **tapi perhatikan `Table scan`-nya** — optimizer terpaksa baca seluruh tabel `order_items` dan `orders` karena tidak ada index di `created_at` maupun kolom FK (index MySQL otomatis hanya dibuat untuk kolom `PRIMARY KEY` dan kolom yang dipakai `FOREIGN KEY` sebagai referensi, bukan kolom FK anak-nya sendiri jika tidak dideklarasikan eksplisit). Inilah pola yang, kalau dibiarkan sampai skala jutaan baris seperti di 2.1, berubah jadi 8-20 detik.

**Langkah 4 — Tambahkan index yang relevan**

```sql
CREATE INDEX idx_orders_created_at    ON orders(created_at);
CREATE INDEX idx_orders_customer_id   ON orders(customer_id);
CREATE INDEX idx_order_items_order_id ON order_items(order_id);
CREATE INDEX idx_order_items_product_id ON order_items(product_id);
CREATE INDEX idx_products_category_id   ON products(category_id);
CREATE INDEX idx_payments_order_id      ON payments(order_id);
CREATE INDEX idx_shipments_order_id     ON shipments(order_id);
CREATE INDEX idx_shipments_warehouse_id ON shipments(warehouse_id);

ANALYZE TABLE orders, order_items, products, payments, shipments; -- refresh statistik optimizer
```

**Langkah 5 — Jalankan ulang query yang sama, bandingkan plan**

```
-> Index range scan on orders using idx_orders_created_at (actual time=... rows=372 loops=1)
-> Index lookup on order_items using idx_order_items_order_id (actual time=... rows=4 loops=372)
-> Nested loop inner join ...
Execution time: ~3-5 ms
```

| Tahap             | Jenis Scan Dominan | Execution Time (5.000 baris) |
| ------------------ | ------------------- | ----------------------------- |
| Sebelum index      | Table scan (full scan) | ~11-15 ms                  |
| Setelah index      | Index range/lookup scan | ~3-5 ms                   |

> Di 5.000 baris, selisihnya "cuma" beberapa milidetik — gampang diabaikan saat dev/testing. Tapi karena kompleksitas *full table scan* tumbuh linear terhadap jumlah baris sementara *index scan* nyaris konstan (mirip pola O(n) vs O(log n) di tabel 1.1), begitu data bertambah ke jutaan baris (skala produksi di 2.1), selisih ini yang meledak jadi detik. **Inilah kenapa index harus dipasang sejak awal, bukan menunggu tabel membesar.**

**Cara verifikasi cepat tanpa index dulu vs sudah:**

```sql
-- Lihat index apa saja yang sudah terpakai optimizer untuk query di atas
EXPLAIN FORMAT=TREE <query di Langkah 3>;

-- Cek index yang sudah ada di tabel
SELECT table_name, index_name, column_name
FROM information_schema.statistics
WHERE table_schema = 'ecommerce'
  AND table_name IN ('orders','order_items','products','payments','shipments');
```

---

### 2.2.2 Skala Besar (Production-like): 1 Juta+ Baris

Untuk melihat efek `Table scan` vs `Index scan` yang jauh lebih nyata (detik, bukan milidetik), gunakan volume data yang lebih besar dan mendekati skala produksi:

| Tabel        | Jumlah Baris (Skala Besar) |
| ------------ | --------------------------- |
| categories   | 50                          |
| warehouses   | 20                          |
| products     | 5.000                       |
| customers    | 100.000                     |
| orders       | 300.000                     |
| order_items  | 1.000.000                   |
| payments     | 300.000                     |
| shipments    | 300.000                     |

`WITH RECURSIVE` dari 2.2.1 **tidak dipakai lagi di skala ini** karena dieksekusi baris-per-baris dan jadi sangat lambat begitu N mencapai ratusan ribu. Sebagai gantinya dipakai teknik **numbers table via CROSS JOIN** (set-based, jauh lebih cepat untuk bulk insert).

Skrip lengkapnya ada di [`scripts/mysql_large_sample_data.sql`](../scripts/mysql_large_sample_data.sql) — tinggal jalankan:

```bash
mysql -u root -p ecommerce < scripts/mysql_large_sample_data.sql
```

Isi skrip secara garis besar:

1. Buat tabel `numbers` berisi 1.000.000 baris angka via 3× cross join 10×10 (10×10×10×10×10×10 = 1.000.000) — jauh lebih cepat daripada CTE rekursif untuk N besar
2. Matikan `FOREIGN_KEY_CHECKS`, `UNIQUE_CHECKS`, dan `AUTOCOMMIT` sementara supaya bulk insert jutaan baris tidak lambat karena overhead validasi & commit per baris
3. Isi master data (`categories`, `warehouses`, `products`, `customers`) dari tabel `numbers`
4. Isi transaksi (`orders`, `order_items`, `payments`, `shipments`) dengan `n % <total_referensi>` supaya FK tetap valid meski di-generate massal
5. Nyalakan lagi `FOREIGN_KEY_CHECKS`/`UNIQUE_CHECKS`/`AUTOCOMMIT`, lalu `DROP TABLE numbers`
6. Query verifikasi jumlah baris per tabel di akhir skrip

**Alternatif: seeder pakai Go**

Selain skrip SQL murni, tersedia juga seeder [`cmd/seed/main.go`](../cmd/seed/main.go) yang melakukan hal yang sama dari sisi aplikasi (Go + `database/sql` + driver `go-sql-driver/mysql`): buat skema, lalu insert data dalam batch multi-row (`INSERT ... VALUES (...),(...),...`), dengan insert `order_items` (tabel terbesar) dipecah ke beberapa goroutine paralel (worker pool) agar lebih cepat.

```bash
go mod tidy
go run ./cmd/seed -orders=300000 -order-items=1000000 -customers=100000
```

Flag yang tersedia (semua opsional, default sudah sesuai skala di tabel atas):

| Flag             | Default   | Keterangan                                   |
| ---------------- | --------- | --------------------------------------------- |
| `-dsn`            | `root:@tcp(127.0.0.1:3306)/ecommerce?parseTime=true&multiStatements=true` | DSN MySQL, samakan dengan `.vscode/mcp.json` |
| `-categories`     | 50        | jumlah baris categories                       |
| `-warehouses`     | 20        | jumlah baris warehouses                       |
| `-products`       | 5000      | jumlah baris products                         |
| `-customers`      | 100000    | jumlah baris customers                        |
| `-orders`         | 300000    | jumlah baris orders (juga dipakai payments & shipments, 1:1) |
| `-order-items`    | 1000000   | jumlah baris order_items                      |
| `-batch-size`     | 1000      | jumlah baris per statement INSERT             |
| `-workers`        | 8         | jumlah goroutine paralel untuk insert order_items |

Untuk kembali ke skala tutorial 5.000 baris di 2.2.1, cukup jalankan dengan flag lebih kecil, misalnya:

```bash
go run ./cmd/seed -categories=10 -warehouses=5 -products=200 -customers=500 -orders=1500 -order-items=5000 -workers=2
```

**Perbandingan hasil yang diharapkan di skala ini (order_items 1 juta baris):**

| Tahap          | Jenis Scan Dominan       | Execution Time (perkiraan) |
| -------------- | ------------------------- | ---------------------------- |
| Sebelum index  | Table scan (full scan)    | ~2-5 detik                   |
| Setelah index  | Index range/lookup scan   | ~50-150 ms                   |

Jalankan `EXPLAIN ANALYZE` dari Langkah 3 & 5 di 2.2.1 dengan data hasil skrip ini — perbedaan `Table scan` vs `Index scan` akan jauh lebih terasa dibanding versi 5.000 baris, dan lebih mendekati kondisi nyata di 2.1 (8,5-20 detik pada 42 juta baris).

> **Catatan:** menjalankan skrip ini butuh waktu (insert 1 juta baris + generate `numbers` table) dan memori/disk lebih besar dari versi 5.000 baris. Jalankan di database development/tutorial, bukan database produksi.

---

### 2.3 Solusi: CQRS — Pisahkan Model Baca & Tulis

**Command Query Responsibility Segregation**: transaksi tetap normal (write), laporan pakai data yang sudah didenormalisasi (read).

**COMMAND SIDE (Write)**
- 8 tabel ternormalisasi (3NF): `orders`, `order_items`, `payments`, `shipments`, dst.
- Optimal untuk insert/update transaksi
- Konsisten & bebas anomali data
- Beban ringan karena hanya proses transaksi

**⇄ Event/CDC Sync Async**

**QUERY SIDE (Read)**
- Materialized view / read-replica / tabel ringkasan yang sudah didenormalisasi:
```
sales_summary(customer, gudang, kategori, tanggal, total)
```
- Sudah di-agregasi (SUM per hari) — tidak perlu JOIN 8 tabel saat dibaca
- Refresh berkala (mis. tiap 5-15 menit) atau via event streaming
- Query dashboard turun dari 8,5 detik menjadi puluhan milidetik

---

### 2.4 Best Practice Indexing Database

**❌ DON'T**
- Index di semua kolom "jaga-jaga" — memperlambat write & boros storage
- Index kolom dengan cardinality rendah sendirian (mis. status boolean)
- Urutan kolom composite index asal-asalan, tidak sesuai pola query
- Pakai `SELECT *` lalu filter di aplikasi, bukan di `WHERE` query

**✅ DO**
- Index kolom yang sering dipakai di `WHERE`, `JOIN`, dan `ORDER BY`
- Composite index: urutan kolom ikuti pola query paling sering (equality dulu, baru range)
- Covering index agar query cukup dibaca dari index, tanpa akses tabel
- Pantau query plan (`EXPLAIN ANALYZE`) & index yang tidak terpakai, lalu bersihkan

**Extension berguna — `pg_trgm` (PostgreSQL):**
- Mengubah `LIKE`/`ILIKE '%keyword%'` agar bisa memakai index (GIN/GiST), bukan full table scan
- Mendukung fuzzy/similarity search untuk toleransi typo
- Cocok untuk fitur autocomplete/search suggestion
- Trade-off: index GIN lebih besar & sedikit lebih lambat saat write dibanding B-tree biasa

---

### 2.5 Dampak Nyata: CQRS + Indexing pada Query Laporan

| Metrik                   | Sebelum           | Sesudah      |
| ------------------------ | ----------------- | ------------ |
| Waktu Query Dashboard    | 8,5 detik         | 45 ms        |
| Strategi Akses Data      | Full Table Scan   | Index Seek   |
| Isolasi Beban Baca/Tulis | Beban di DB Utama | Read Replica |

**Waktu eksekusi query (ms) berdasarkan jumlah baris data:**

| Jumlah Baris | Tanpa Index (JOIN 8 tabel) | Dengan Index + CQRS |
| ------------ | -------------------------- | ------------------- |
| 100 ribu     | 320 ms                     | 8 ms                |
| 1 juta       | 2.100 ms                   | 15 ms               |
| 10 juta      | 6.800 ms                   | 28 ms               |
| 42 juta      | 8.500 ms                   | 45 ms               |

---

## BAGIAN 03 — Back-of-the-Envelope Estimation

*Teknik estimasi cepat untuk memperkirakan kapasitas & performa sistem — bekal wajib technical interview (ref: [ByteByteGo](https://bytebytego.com/courses/system-design-interview/back-of-the-envelope-estimation))*

### 3.1 Apa itu Back-of-the-Envelope Estimation?

Estimasi cepat dan kasar untuk menguji apakah sebuah desain sistem masuk akal — sebelum dibangun.

> Istilah ini dipopulerkan oleh Jeff Dean (Google Senior Fellow): menggabungkan eksperimen pemikiran sederhana dengan angka-angka performa umum untuk melihat desain mana yang paling masuk akal, tanpa perlu membangun sistem nyata terlebih dahulu.

**3 fondasi yang wajib dikuasai:**
1. **Power of Two** — satuan volume data (KB, MB, GB, TB, PB)
2. **Angka Latency** — kecepatan relatif operasi memori, disk, jaringan
3. **Angka Availability** — makna di balik "99.9%" hingga "99.999%" uptime

**Kapan dipakai?**
- Menaksir kebutuhan server, storage, bandwidth sejak awal desain
- Membandingkan beberapa opsi arsitektur secara cepat
- Menjawab pertanyaan "apakah desain ini realistis untuk skala X?"
- Standar pertanyaan di technical/system design interview

---

### 3.2 Fondasi 1: Power of Two (Satuan Data)

| Pangkat | Nilai Perkiraan | Nama Lengkap | Singkatan |
| ------- | --------------- | ------------ | --------- |
| 2^10    | ~1 Ribu         | Kilobyte     | 1 KB      |
| 2^20    | ~1 Juta         | Megabyte     | 1 MB      |
| 2^30    | ~1 Miliar       | Gigabyte     | 1 GB      |
| 2^40    | ~1 Triliun      | Terabyte     | 1 TB      |
| 2^50    | ~1 Kuadriliun   | Petabyte     | 1 PB      |

**Contoh praktis:**
```
1 juta baris data user, tiap baris ±1 KB
= 1.000.000 x 1 KB
= ~1 GB (2^30 bytes)
```

> **Tips:** saat interview/perhitungan cepat, bulatkan angka. `99987 / 9.1` cukup didekati menjadi `100.000 / 10` — presisi bukan tujuan utama.

---

### 3.3 Fondasi 2: Angka Latency yang Wajib Diketahui

*Referensi klasik Jeff Dean (Google) — angka pasti berubah seiring hardware baru, tapi rasio kecepatannya tetap relevan.*

| Operasi                  | Perkiraan Waktu |
| ------------------------ | --------------- |
| L1 cache reference       | 0.5 ns          |
| L2 cache reference       | 7 ns            |
| Mutex lock/unlock        | 100 ns          |
| Baca 1 MB dari memori    | 250 µs          |
| Round trip 1 data center | 500 µs          |
| Disk seek                | 10 ms           |
| Baca 1 MB dari jaringan  | 10 ms           |
| Baca 1 MB dari disk      | 30 ms           |
| Round trip antar benua   | 150 ms          |

*(ns = nanodetik, µs = mikrodetik, ms = milidetik → 1 ms = 1.000 µs = 1.000.000 ns)*

**Kesimpulan praktis:**
- Memori sangat cepat, disk jauh lebih lambat — hindari disk seek bila bisa
- Kompresi data ringan itu cepat — kompres sebelum kirim lewat jaringan
- Data center berbeda lokasi = ada biaya waktu kirim data antar region
- Round trip dalam 1 data center jauh lebih murah daripada antar benua

---

### 3.4 Fondasi 3: Angka Availability ("Nines")

Semakin banyak angka 9, semakin sedikit downtime yang ditoleransi — dasar penentuan SLA.

| Availability | Downtime / Hari | Downtime / Minggu | Downtime / Tahun |
| ------------ | --------------- | ----------------- | ---------------- |
| 99%          | 14,4 menit      | 1,68 jam          | 3,65 hari        |
| 99,99%       | 8,64 detik      | 4,38 menit        | 52,6 menit       |
| 99,999%      | 864 ms          | 26,3 detik        | 5,26 menit       |
| 99,9999%     | 86,4 ms         | 2,63 detik        | 31,56 detik      |

> Service Level Agreement (SLA) dari penyedia cloud besar umumnya dipatok di 99.9% ke atas. Kenaikan dari 99% ke 99.99% terdengar kecil di atas kertas, tapi bedanya adalah 3,65 hari downtime per tahun vs kurang dari 1 jam — perbedaan yang sangat signifikan untuk bisnis kritikal.

---

### 3.5 Praktik: Estimasi QPS & Storage ala Twitter

*Contoh latihan sederhana — angka ilustratif, bukan data resmi Twitter.*

**1. Asumsi awal:**
- 300 juta pengguna aktif bulanan
- 50% aktif harian → 150 juta DAU
- Rata-rata 2 tweet/hari per user
- 10% tweet berisi media
- Data disimpan selama 5 tahun

**2. Hitung QPS:**
```
DAU = 300jt x 50% = 150 juta

QPS = 150jt x 2 tweet / 24 jam / 3600 detik
    ≈ 3.500 tweet/detik

Peak QPS = 2 x QPS ≈ 7.000 tweet/detik
```

**3. Hitung storage media (5 tahun):**

Asumsi ukuran rata-rata: tweet_id 64 byte, teks 140 byte, 1 media ≈ 1 MB

```
Storage media / hari = 150 juta x 2 tweet x 10% x 1 MB = 30 TB/hari
Storage media 5 tahun = 30 TB x 365 hari x 5 tahun ≈ 55 PB
```

---

### 3.6 Tips Praktis Saat Melakukan Estimasi

*Yang dinilai adalah cara berpikir, bukan ketepatan angka hingga desimal.*

1. **Bulatkan Angka** — `99987 / 9.1` cukup didekati `100.000 / 10`, hindari hitungan rumit yang buang waktu
2. **Tulis Semua Asumsi** — catat setiap asumsi (jumlah user, rasio aktif, dll) agar bisa dirujuk ulang saat pembahasan
3. **Beri Label Satuan** — tulis "5 MB", bukan cuma "5", hindari ambiguitas KB/MB/GB di tengah perhitungan
4. **Kuasai Topik Umum** — QPS, peak QPS, storage, cache, jumlah server adalah yang paling sering ditanyakan

---

## Key Takeaways

1. **Kompleksitas bukan teori kelas kuliah** — nested loop 4 tingkat pada filter produk nyata bisa jadi O(n⁴) dan meledak di production
2. **Batasi & ukur concurrency** — paralel mempercepat proses, tapi tanpa batas & locking yang tepat justru membuat sistem tidak stabil
3. **CQRS memisahkan tanggung jawab** — beban baca (laporan) dan tulis (transaksi) dipisah agar keduanya tetap cepat & stabil
4. **Index yang tepat, bukan index yang banyak** — rancang index berdasarkan pola query nyata, bukan asal ditambahkan ke semua kolom
5. **Estimasi dulu sebelum membangun** — power of two, angka latency, dan availability membantu menilai desain sejak di atas kertas
6. **Proses lebih penting dari presisi** — bulatkan angka, tulis asumsi, dan beri label satuan, itu yang dinilai saat estimasi cepat

---

*Berpikir kompleksitas & desain data sejak awal — bukan setelah production down.*