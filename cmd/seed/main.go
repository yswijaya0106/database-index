// Command seed mengisi database `ecommerce` (MySQL) dengan sample data skala besar
// untuk mereproduksi kasus "Query Lambat pada Join Kompleks" — lihat
// docs/Kompleksitas Algoritma & Database Design - Kasus Nyata.md, bagian 2.2.
//
// Build & run:
//
//	go mod tidy
//	go run ./cmd/seed -orders=300000 -order-items=1000000 -customers=100000
//
// DSN default cocok dengan konfigurasi server MCP mysql-store di .vscode/mcp.json.
package main

import (
	"database/sql"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

type config struct {
	dsn         string
	categories  int
	warehouses  int
	products    int
	customers   int
	orders      int
	orderItems  int
	batchSize   int
	workers     int
}

func main() {
	cfg := config{}
	flag.StringVar(&cfg.dsn, "dsn", "root:@tcp(127.0.0.1:3306)/ecommerce?parseTime=true&multiStatements=true", "MySQL DSN")
	flag.IntVar(&cfg.categories, "categories", 50, "jumlah baris categories")
	flag.IntVar(&cfg.warehouses, "warehouses", 20, "jumlah baris warehouses")
	flag.IntVar(&cfg.products, "products", 5000, "jumlah baris products")
	flag.IntVar(&cfg.customers, "customers", 100_000, "jumlah baris customers")
	flag.IntVar(&cfg.orders, "orders", 300_000, "jumlah baris orders (juga dipakai untuk payments & shipments, 1:1)")
	flag.IntVar(&cfg.orderItems, "order-items", 1_000_000, "jumlah baris order_items")
	flag.IntVar(&cfg.batchSize, "batch-size", 1000, "jumlah baris per statement INSERT")
	flag.IntVar(&cfg.workers, "workers", 8, "jumlah goroutine paralel untuk insert order_items")
	flag.Parse()

	db, err := sql.Open("mysql", cfg.dsn)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(cfg.workers + 2)

	if err := db.Ping(); err != nil {
		log.Fatalf("ping db: %v", err)
	}

	start := time.Now()

	mustExec(db, createSchemaSQL)
	log.Println("skema tabel siap")

	truncateAll(db)
	log.Println("tabel dikosongkan")

	seedCategories(db, cfg)
	seedWarehouses(db, cfg)
	seedProducts(db, cfg)
	seedCustomers(db, cfg)
	seedOrders(db, cfg)
	seedOrderItems(db, cfg)
	seedPaymentsAndShipments(db, cfg)

	printCounts(db)

	log.Printf("selesai dalam %s", time.Since(start).Round(time.Millisecond))
}

const createSchemaSQL = `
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
`

// Urutan truncate mengikuti kebalikan dependency FK (anak dulu, baru induk).
var truncateOrder = []string{
	"order_items", "payments", "shipments", "orders", "products", "customers", "categories", "warehouses",
}

func truncateAll(db *sql.DB) {
	mustExec(db, "SET FOREIGN_KEY_CHECKS = 0")
	for _, tbl := range truncateOrder {
		mustExec(db, fmt.Sprintf("TRUNCATE TABLE %s", tbl))
	}
	mustExec(db, "SET FOREIGN_KEY_CHECKS = 1")
}

func seedCategories(db *sql.DB, cfg config) {
	rows := make([][]any, cfg.categories)
	for i := 0; i < cfg.categories; i++ {
		rows[i] = []any{fmt.Sprintf("Kategori %d", i+1)}
	}
	batchInsert(db, "INSERT INTO categories (name) VALUES", 1, rows, cfg.batchSize)
	log.Printf("categories: %d baris", cfg.categories)
}

func seedWarehouses(db *sql.DB, cfg config) {
	rows := make([][]any, cfg.warehouses)
	for i := 0; i < cfg.warehouses; i++ {
		rows[i] = []any{fmt.Sprintf("Gudang %d", i+1)}
	}
	batchInsert(db, "INSERT INTO warehouses (name) VALUES", 1, rows, cfg.batchSize)
	log.Printf("warehouses: %d baris", cfg.warehouses)
}

func seedProducts(db *sql.DB, cfg config) {
	rows := make([][]any, cfg.products)
	for i := 0; i < cfg.products; i++ {
		categoryID := (i % cfg.categories) + 1
		rows[i] = []any{categoryID, fmt.Sprintf("Produk %d", i+1)}
	}
	batchInsert(db, "INSERT INTO products (category_id, name) VALUES", 2, rows, cfg.batchSize)
	log.Printf("products: %d baris", cfg.products)
}

func seedCustomers(db *sql.DB, cfg config) {
	total := cfg.customers
	batch := cfg.batchSize
	for start := 0; start < total; start += batch {
		end := min(start+batch, total)
		rows := make([][]any, 0, end-start)
		for i := start; i < end; i++ {
			rows = append(rows, []any{fmt.Sprintf("Customer %d", i+1)})
		}
		batchInsert(db, "INSERT INTO customers (name) VALUES", 1, rows, batch)
	}
	log.Printf("customers: %d baris", cfg.customers)
}

func seedOrders(db *sql.DB, cfg config) {
	total := cfg.orders
	batch := cfg.batchSize
	now := time.Now()
	for start := 0; start < total; start += batch {
		end := min(start+batch, total)
		rows := make([][]any, 0, end-start)
		for i := start; i < end; i++ {
			customerID := rand.Intn(cfg.customers) + 1
			createdAt := now.Add(-time.Duration(rand.Intn(365)) * 24 * time.Hour)
			rows = append(rows, []any{customerID, createdAt})
		}
		batchInsert(db, "INSERT INTO orders (customer_id, created_at) VALUES", 2, rows, batch)
	}
	log.Printf("orders: %d baris", cfg.orders)
}

// seedOrderItems adalah tabel terbesar, jadi insert-nya dipecah ke beberapa
// goroutine paralel (worker pool) supaya lebih cepat.
func seedOrderItems(db *sql.DB, cfg config) {
	total := cfg.orderItems
	chunk := total / cfg.workers
	resultCh := make(chan error, cfg.workers)

	for w := 0; w < cfg.workers; w++ {
		start := w * chunk
		end := start + chunk
		if w == cfg.workers-1 {
			end = total // worker terakhir menampung sisa pembagian
		}
		go func(start, end int) {
			resultCh <- seedOrderItemsRange(db, cfg, start, end)
		}(start, end)
	}

	for w := 0; w < cfg.workers; w++ {
		if err := <-resultCh; err != nil {
			log.Fatalf("seed order_items: %v", err)
		}
	}
	log.Printf("order_items: %d baris (%d workers)", cfg.orderItems, cfg.workers)
}

func seedOrderItemsRange(db *sql.DB, cfg config, start, end int) error {
	batch := cfg.batchSize
	for s := start; s < end; s += batch {
		e := min(s+batch, end)
		rows := make([][]any, 0, e-s)
		for i := s; i < e; i++ {
			orderID := rand.Intn(cfg.orders) + 1
			productID := rand.Intn(cfg.products) + 1
			qty := rand.Intn(5) + 1
			price := 10_000 + rand.Float64()*500_000
			rows = append(rows, []any{orderID, productID, qty, fmt.Sprintf("%.2f", price)})
		}
		if err := batchInsertErr(db, "INSERT INTO order_items (order_id, product_id, qty, price) VALUES", 4, rows); err != nil {
			return err
		}
	}
	return nil
}

func seedPaymentsAndShipments(db *sql.DB, cfg config) {
	total := cfg.orders
	batch := cfg.batchSize
	for start := 0; start < total; start += batch {
		end := min(start+batch, total)

		paymentRows := make([][]any, 0, end-start)
		shipmentRows := make([][]any, 0, end-start)
		for i := start; i < end; i++ {
			orderID := i + 1
			paymentRows = append(paymentRows, []any{orderID})
			warehouseID := rand.Intn(cfg.warehouses) + 1
			shipmentRows = append(shipmentRows, []any{orderID, warehouseID})
		}
		batchInsert(db, "INSERT INTO payments (order_id) VALUES", 1, paymentRows, batch)
		batchInsert(db, "INSERT INTO shipments (order_id, warehouse_id) VALUES", 2, shipmentRows, batch)
	}
	log.Printf("payments: %d baris, shipments: %d baris", cfg.orders, cfg.orders)
}

// batchInsert menjalankan INSERT multi-row dan menghentikan program jika gagal.
func batchInsert(db *sql.DB, insertPrefix string, colsPerRow int, rows [][]any, _ int) {
	if err := batchInsertErr(db, insertPrefix, colsPerRow, rows); err != nil {
		log.Fatalf("batch insert: %v", err)
	}
}

// batchInsertErr membangun satu statement "INSERT ... VALUES (?,?),(?,?),..."
// dari seluruh baris yang diberikan lalu mengeksekusinya sekali jalan.
func batchInsertErr(db *sql.DB, insertPrefix string, colsPerRow int, rows [][]any) error {
	if len(rows) == 0 {
		return nil
	}

	placeholder := "(" + strings.TrimSuffix(strings.Repeat("?,", colsPerRow), ",") + ")"
	var sb strings.Builder
	sb.WriteString(insertPrefix)
	sb.WriteByte(' ')
	args := make([]any, 0, len(rows)*colsPerRow)
	for i, row := range rows {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(placeholder)
		args = append(args, row...)
	}

	_, err := db.Exec(sb.String(), args...)
	return err
}

func printCounts(db *sql.DB) {
	tables := []string{"categories", "warehouses", "products", "customers", "orders", "order_items", "payments", "shipments"}
	for _, tbl := range tables {
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM " + tbl).Scan(&count); err != nil {
			log.Fatalf("count %s: %v", tbl, err)
		}
		log.Printf("  %-12s %d baris", tbl, count)
	}
}

func mustExec(db *sql.DB, query string) {
	for _, stmt := range strings.Split(query, ";") {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := db.Exec(stmt); err != nil {
			log.Fatalf("exec %q: %v", stmt, err)
		}
	}
}
