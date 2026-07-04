-- =============================================================================
-- Sample data skala besar (production-like) untuk database `ecommerce`
-- Dipakai untuk mereproduksi kasus "Query Lambat pada Join Kompleks"
-- (docs/Kompleksitas Algoritma & Database Design - Kasus Nyata.md, bagian 2.2)
--
-- Target volume:
--   categories    50
--   warehouses    20
--   products      5.000
--   customers     100.000
--   orders        300.000
--   order_items   1.000.000
--   payments      300.000
--   shipments     300.000
--
-- Catatan performa:
--   - Recursive CTE (WITH RECURSIVE) terlalu lambat untuk baris > puluhan ribu
--     karena dieksekusi baris-per-baris. Untuk skala besar dipakai teknik
--     "numbers table" via CROSS JOIN, yang jauh lebih cepat (set-based).
--   - FK checks & autocommit dimatikan sementara saat bulk insert lalu
--     dinyalakan lagi di akhir, supaya insert jutaan baris tidak lambat.
-- =============================================================================

USE ecommerce;

SET FOREIGN_KEY_CHECKS = 0;
SET UNIQUE_CHECKS = 0;
SET AUTOCOMMIT = 0;

-- -----------------------------------------------------------------------------
-- Skema tabel (skip jika sudah dibuat di tutorial 2.2.1)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS categories (
    id   INT AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(100) NOT NULL
);

CREATE TABLE IF NOT EXISTS warehouses (
    id   INT AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(100) NOT NULL
);

CREATE TABLE IF NOT EXISTS products (
    id          INT AUTO_INCREMENT PRIMARY KEY,
    category_id INT NOT NULL,
    name        VARCHAR(150) NOT NULL,
    FOREIGN KEY (category_id) REFERENCES categories(id)
);

CREATE TABLE IF NOT EXISTS customers (
    id   INT AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(150) NOT NULL
);

CREATE TABLE IF NOT EXISTS orders (
    id          INT AUTO_INCREMENT PRIMARY KEY,
    customer_id INT NOT NULL,
    created_at  DATETIME NOT NULL,
    FOREIGN KEY (customer_id) REFERENCES customers(id)
);

CREATE TABLE IF NOT EXISTS order_items (
    id         INT AUTO_INCREMENT PRIMARY KEY,
    order_id   INT NOT NULL,
    product_id INT NOT NULL,
    qty        INT NOT NULL,
    price      DECIMAL(10,2) NOT NULL,
    FOREIGN KEY (order_id) REFERENCES orders(id),
    FOREIGN KEY (product_id) REFERENCES products(id)
);

CREATE TABLE IF NOT EXISTS payments (
    id       INT AUTO_INCREMENT PRIMARY KEY,
    order_id INT NOT NULL,
    FOREIGN KEY (order_id) REFERENCES orders(id)
);

CREATE TABLE IF NOT EXISTS shipments (
    id           INT AUTO_INCREMENT PRIMARY KEY,
    order_id     INT NOT NULL,
    warehouse_id INT NOT NULL,
    FOREIGN KEY (order_id) REFERENCES orders(id),
    FOREIGN KEY (warehouse_id) REFERENCES warehouses(id)
);

TRUNCATE TABLE order_items;
TRUNCATE TABLE payments;
TRUNCATE TABLE shipments;
TRUNCATE TABLE orders;
TRUNCATE TABLE products;
TRUNCATE TABLE customers;
TRUNCATE TABLE categories;
TRUNCATE TABLE warehouses;

-- -----------------------------------------------------------------------------
-- Numbers table pembantu: bisa generate sampai 1.000.000 baris via cross join
-- 100 x 100 x 100 = 1.000.000 baris, dibuat sekali & dipakai ulang (DROP di akhir)
-- -----------------------------------------------------------------------------
DROP TABLE IF EXISTS numbers;
CREATE TABLE numbers (n INT PRIMARY KEY);

INSERT INTO numbers (n)
SELECT (a.n * 10000) + (b.n * 100) + c.n + 1 AS n
FROM
    (SELECT t0.n + t1.n*10 AS n FROM
        (SELECT 0 AS n UNION SELECT 1 UNION SELECT 2 UNION SELECT 3 UNION SELECT 4
         UNION SELECT 5 UNION SELECT 6 UNION SELECT 7 UNION SELECT 8 UNION SELECT 9) t0,
        (SELECT 0 AS n UNION SELECT 1 UNION SELECT 2 UNION SELECT 3 UNION SELECT 4
         UNION SELECT 5 UNION SELECT 6 UNION SELECT 7 UNION SELECT 8 UNION SELECT 9) t1
    ) a,
    (SELECT t0.n + t1.n*10 AS n FROM
        (SELECT 0 AS n UNION SELECT 1 UNION SELECT 2 UNION SELECT 3 UNION SELECT 4
         UNION SELECT 5 UNION SELECT 6 UNION SELECT 7 UNION SELECT 8 UNION SELECT 9) t0,
        (SELECT 0 AS n UNION SELECT 1 UNION SELECT 2 UNION SELECT 3 UNION SELECT 4
         UNION SELECT 5 UNION SELECT 6 UNION SELECT 7 UNION SELECT 8 UNION SELECT 9) t1
    ) b,
    (SELECT t0.n + t1.n*10 AS n FROM
        (SELECT 0 AS n UNION SELECT 1 UNION SELECT 2 UNION SELECT 3 UNION SELECT 4
         UNION SELECT 5 UNION SELECT 6 UNION SELECT 7 UNION SELECT 8 UNION SELECT 9) t0,
        (SELECT 0 AS n UNION SELECT 1 UNION SELECT 2 UNION SELECT 3 UNION SELECT 4
         UNION SELECT 5 UNION SELECT 6 UNION SELECT 7 UNION SELECT 8 UNION SELECT 9) t1
    ) c;

COMMIT;

-- -----------------------------------------------------------------------------
-- Master data
-- -----------------------------------------------------------------------------
INSERT INTO categories (name)
SELECT CONCAT('Kategori ', n) FROM numbers WHERE n <= 50;

INSERT INTO warehouses (name)
SELECT CONCAT('Gudang ', n) FROM numbers WHERE n <= 20;

INSERT INTO products (category_id, name)
SELECT (n % 50) + 1, CONCAT('Produk ', n) FROM numbers WHERE n <= 5000;

INSERT INTO customers (name)
SELECT CONCAT('Customer ', n) FROM numbers WHERE n <= 100000;

COMMIT;

-- -----------------------------------------------------------------------------
-- Transaksi (volume besar)
-- -----------------------------------------------------------------------------
INSERT INTO orders (customer_id, created_at)
SELECT (n % 100000) + 1,
       DATE_SUB(NOW(), INTERVAL FLOOR(RAND() * 365) DAY)
FROM numbers WHERE n <= 300000;

COMMIT;

INSERT INTO order_items (order_id, product_id, qty, price)
SELECT (n % 300000) + 1,
       (n % 5000) + 1,
       FLOOR(RAND() * 5 + 1),
       ROUND(RAND() * 500000 + 10000, 2)
FROM numbers WHERE n <= 1000000;

COMMIT;

INSERT INTO payments (order_id)
SELECT n FROM numbers WHERE n <= 300000;

INSERT INTO shipments (order_id, warehouse_id)
SELECT n, (n % 20) + 1 FROM numbers WHERE n <= 300000;

COMMIT;

DROP TABLE numbers;

SET FOREIGN_KEY_CHECKS = 1;
SET UNIQUE_CHECKS = 1;
SET AUTOCOMMIT = 1;

-- -----------------------------------------------------------------------------
-- Verifikasi jumlah baris
-- -----------------------------------------------------------------------------
SELECT 'categories' AS tabel, COUNT(*) AS jumlah FROM categories
UNION ALL SELECT 'warehouses', COUNT(*) FROM warehouses
UNION ALL SELECT 'products', COUNT(*) FROM products
UNION ALL SELECT 'customers', COUNT(*) FROM customers
UNION ALL SELECT 'orders', COUNT(*) FROM orders
UNION ALL SELECT 'order_items', COUNT(*) FROM order_items
UNION ALL SELECT 'payments', COUNT(*) FROM payments
UNION ALL SELECT 'shipments', COUNT(*) FROM shipments;
