package metaldogs_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/akarso/shopanda/internal/application/composition"
	"github.com/akarso/shopanda/internal/domain/catalog"
	"github.com/akarso/shopanda/internal/domain/shared"
	"github.com/akarso/shopanda/internal/domain/store"
	"github.com/akarso/shopanda/internal/domain/tax"
	"github.com/akarso/shopanda/internal/infrastructure/postgres"
	httpshared "github.com/akarso/shopanda/internal/interfaces/http/shared"
	"github.com/akarso/shopanda/internal/interfaces/http/storefront"
	"github.com/akarso/shopanda/internal/platform/cli"
	"github.com/akarso/shopanda/internal/platform/id"
	"github.com/akarso/shopanda/internal/platform/logger"
	"github.com/akarso/shopanda/internal/platform/plugin"
	"github.com/akarso/shopanda/pkg/pluginsdk"
	"github.com/akarso/shopanda/plugins/metaldogs"
	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/testutil"
)

const catalogPLNHost = "pl.metal-dogs.test"

func TestCatalogSeed_StorefrontHappyPath(t *testing.T) {
	db := testutil.OpenIsolatedWithCore(t, "catalog_seed")
	runCatalogSeed(t, db, repoCatalogDir(t))

	srv := newCatalogStorefront(t, db)
	if products := listCatalogProducts(t, srv); len(products) != 0 {
		t.Fatalf("draft catalog visible: %d products", len(products))
	}
	if status := catalogGET(t, srv, "/api/v1/products/mdogs-tee"); status != http.StatusNotFound {
		t.Fatalf("draft product status = %d, want 404", status)
	}

	publishCatalogProduct(t, db)

	products := listCatalogProducts(t, srv)
	if len(products) != 1 {
		t.Fatalf("products = %d, want 1", len(products))
	}
	product := products[0]
	if product.Name != "Metal Dogs custom tee" || product.Slug != "mdogs-tee" || product.Type != "configurable" || product.Status != "active" {
		t.Fatalf("product = %+v", product)
	}
	if product.Attributes["parent_sku"] != "MDOGS-TEE" {
		t.Fatalf("parent_sku = %#v", product.Attributes["parent_sku"])
	}

	before := listCatalogVariants(t, srv, product.ID)
	assertTeeVariants(t, before, 8049)

	runCatalogSeed(t, db, repoCatalogDir(t))

	afterProducts := listCatalogProducts(t, srv)
	if len(afterProducts) != 1 || afterProducts[0].ID != product.ID || afterProducts[0].Status != "active" {
		t.Fatalf("after second run = %+v", afterProducts)
	}
	if product.UpdatedAt == "" || afterProducts[0].UpdatedAt != product.UpdatedAt {
		t.Fatalf("product UpdatedAt = %q, want %q", afterProducts[0].UpdatedAt, product.UpdatedAt)
	}
	after := listCatalogVariants(t, srv, product.ID)
	if len(after.byID) != len(before.byID) {
		t.Fatalf("variants = %d, want %d", len(after.byID), len(before.byID))
	}
	for id, variant := range before.byID {
		got, ok := after.byID[id]
		if !ok || got.SKU != variant.SKU {
			t.Fatalf("variant %s changed: %+v", id, got)
		}
		if got.UpdatedAt == "" || got.UpdatedAt != variant.UpdatedAt {
			t.Fatalf("variant %s UpdatedAt = %q, want %q", id, got.UpdatedAt, variant.UpdatedAt)
		}
		if after.offers[id] != before.offers[id] {
			t.Fatalf("offer %s = %+v, want %+v", id, after.offers[id], before.offers[id])
		}
	}
}

func TestCatalogSeed_ParentSKUMismatch(t *testing.T) {
	db := testutil.OpenIsolatedWithCore(t, "catalog_seed_parent")
	dir := repoCatalogDir(t)
	runCatalogSeed(t, db, dir)

	repo, err := postgres.NewProductRepo(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := catalog.WithOperatorProductReadScope(context.Background())
	product, err := repo.FindBySlug(ctx, "mdogs-tee")
	if err != nil {
		t.Fatal(err)
	}
	if product == nil {
		t.Fatal("product mdogs-tee missing")
	}
	product.Attributes["parent_sku"] = "OTHER"
	if err := repo.Update(ctx, product); err != nil {
		t.Fatal(err)
	}

	err = runCatalogSeedErr(t, db, dir)
	if err == nil || !strings.Contains(err.Error(), "mdogs-tee") || !strings.Contains(err.Error(), "parent_sku") || !strings.Contains(err.Error(), "OTHER") || !strings.Contains(err.Error(), "MDOGS-TEE") {
		t.Fatalf("err = %v", err)
	}

	publishCatalogProduct(t, db)
	srv := newCatalogStorefront(t, db)
	products := listCatalogProducts(t, srv)
	if len(products) != 1 || products[0].Attributes["parent_sku"] != "OTHER" {
		t.Fatalf("parent_sku after mismatch = %+v", products)
	}
}

func TestCatalogSeed_DotDecimal(t *testing.T) {
	db := testutil.OpenIsolatedWithCore(t, "catalog_seed_dot")
	dir := copyCatalogDir(t, repoCatalogDir(t))
	prices := filepath.Join(dir, "prices.csv")
	body, err := os.ReadFile(prices)
	if err != nil {
		t.Fatal(err)
	}
	replaced := strings.ReplaceAll(string(body), `"80,49"`, "80.49")
	if replaced == string(body) {
		t.Fatal("prices.csv has no quoted 80,49 placeholder")
	}
	if err := os.WriteFile(prices, []byte(replaced), 0o644); err != nil {
		t.Fatal(err)
	}
	runCatalogSeed(t, db, dir)
	publishCatalogProduct(t, db)
	srv := newCatalogStorefront(t, db)
	products := listCatalogProducts(t, srv)
	if len(products) != 1 {
		t.Fatalf("products = %d, want 1", len(products))
	}
	assertTeeVariants(t, listCatalogVariants(t, srv, products[0].ID), 8049)
}

func TestCatalogSeed_UnboundPortWritesNothing(t *testing.T) {
	db := testutil.OpenIsolatedWithCore(t, "catalog_seed_notx")
	err := runCatalogSeedBound(t, db, repoCatalogDir(t), false)
	if err == nil || !strings.Contains(err.Error(), "catalog seed port is not configured") {
		t.Fatalf("err = %v", err)
	}

	activateCatalogProduct(t, db)
	srv := newCatalogStorefront(t, db)
	if products := listCatalogProducts(t, srv); len(products) != 0 {
		t.Fatalf("import without WithTx visible: %+v", products)
	}
	if status := catalogGET(t, srv, "/api/v1/products/mdogs-tee"); status != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", status)
	}
}

func TestCatalogSeed_MissingParentSKUDoesNotBackfill(t *testing.T) {
	db := testutil.OpenIsolatedWithCore(t, "catalog_seed_parent_existing")
	dir := repoCatalogDir(t)
	runCatalogSeed(t, db, dir)

	repo, err := postgres.NewProductRepo(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := catalog.WithOperatorProductReadScope(context.Background())
	product, err := repo.FindBySlug(ctx, "mdogs-tee")
	if err != nil {
		t.Fatal(err)
	}
	if product == nil {
		t.Fatal("product mdogs-tee missing")
	}
	delete(product.Attributes, "parent_sku")
	if err := repo.Update(ctx, product); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM variants WHERE sku = $1`, "MDOGS-TEE-BLK-XXL"); err != nil {
		t.Fatal(err)
	}

	err = runCatalogSeedErr(t, db, dir)
	if err == nil || !strings.Contains(err.Error(), "mdogs-tee") || !strings.Contains(err.Error(), "parent_sku") || !strings.Contains(err.Error(), "stored=<missing>") || !strings.Contains(err.Error(), "MDOGS-TEE") {
		t.Fatalf("err = %v", err)
	}

	product, err = repo.FindBySlug(ctx, "mdogs-tee")
	if err != nil {
		t.Fatal(err)
	}
	if product == nil || product.Attributes["parent_sku"] != nil {
		t.Fatalf("parent_sku = %#v", product.Attributes)
	}
	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM variants WHERE sku = $1`, "MDOGS-TEE-BLK-XXL").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("XXL variants = %d, want 0", n)
	}
}

func TestCatalogSeed_LateVariantConflictRollsBack(t *testing.T) {
	db := testutil.OpenIsolatedWithCore(t, "catalog_seed_rollback")
	products, err := postgres.NewProductRepo(db)
	if err != nil {
		t.Fatal(err)
	}
	variants, err := postgres.NewVariantRepo(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := catalog.WithOperatorProductReadScope(context.Background())
	other, err := catalog.NewProduct(id.New(), "Other tee", "other-tee")
	if err != nil {
		t.Fatal(err)
	}
	if err := products.Create(ctx, &other); err != nil {
		t.Fatal(err)
	}
	// White XXL is the last products.csv row, so earlier rows are inserted in this Import before the SKU conflict.
	held, err := catalog.NewVariant(id.New(), other.ID, "MDOGS-TEE-WHT-XXL")
	if err != nil {
		t.Fatal(err)
	}
	if err := variants.Create(ctx, &held); err != nil {
		t.Fatal(err)
	}

	err = runCatalogSeedErr(t, db, repoCatalogDir(t))
	if err == nil || !strings.Contains(err.Error(), "MDOGS-TEE-WHT-XXL") {
		t.Fatalf("err = %v", err)
	}

	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM products WHERE slug = 'mdogs-tee'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("mdogs-tee products = %d, want 0", n)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM variants WHERE sku LIKE 'MDOGS-TEE-%' AND sku <> 'MDOGS-TEE-WHT-XXL'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("variants written before the white XXL conflict = %d, want 0", n)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM variants WHERE sku = 'MDOGS-TEE-WHT-XXL' AND product_id = $1`, other.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("pre-existing XXL variants = %d, want 1", n)
	}
}

func TestCatalogSeed_ParentSKUWrittenWithProduct(t *testing.T) {
	db := testutil.OpenIsolatedWithCore(t, "catalog_seed_parent_insert")
	runCatalogSeed(t, db, repoCatalogDir(t))
	activateCatalogProduct(t, db)

	srv := newCatalogStorefront(t, db)
	products := listCatalogProducts(t, srv)
	if len(products) != 1 || products[0].Attributes["parent_sku"] != "MDOGS-TEE" {
		t.Fatalf("product = %+v", products)
	}
	if products[0].CreatedAt == "" || products[0].CreatedAt != products[0].UpdatedAt {
		t.Fatalf("parent_sku written after insert: created %s updated %s", products[0].CreatedAt, products[0].UpdatedAt)
	}
}

func TestCatalogSeed_ThousandsPrices(t *testing.T) {
	for _, amount := range []string{"1.234,56", "1,234.56"} {
		t.Run(amount, func(t *testing.T) {
			db := testutil.OpenIsolatedWithCore(t, "catalog_seed_thousands")
			dir := copyCatalogDir(t, repoCatalogDir(t))
			setCatalogAmounts(t, dir, func(string) (string, bool) { return amount, true })
			runCatalogSeed(t, db, dir)
			publishCatalogProduct(t, db)
			srv := newCatalogStorefront(t, db)
			products := listCatalogProducts(t, srv)
			if len(products) != 1 || products[0].Attributes["parent_sku"] != "MDOGS-TEE" {
				t.Fatalf("product = %+v", products)
			}
			assertTeeVariants(t, listCatalogVariants(t, srv, products[0].ID), 123456)
		})
	}
}

func TestCatalogSeed_BadPriceWritesNothing(t *testing.T) {
	db := testutil.OpenIsolatedWithCore(t, "catalog_seed_bad_price")
	seeded := copyCatalogDir(t, repoCatalogDir(t))
	setCatalogAmounts(t, seeded, func(string) (string, bool) { return "90,00", true })
	runCatalogSeed(t, db, seeded)
	publishCatalogProduct(t, db)
	srv := newCatalogStorefront(t, db)
	beforeProducts := listCatalogProducts(t, srv)
	if len(beforeProducts) != 1 {
		t.Fatalf("products = %d, want 1", len(beforeProducts))
	}
	before := listCatalogVariants(t, srv, beforeProducts[0].ID)
	assertTeeVariants(t, before, 9000)

	const sku = "MDOGS-TEE-BLK-L"
	for _, amount := range []string{"80,499", "80 zł", "80 PLN", "-5", "0", "0,00", "", "abc", "1.234"} {
		t.Run(amount, func(t *testing.T) {
			dir := copyCatalogDir(t, repoCatalogDir(t))
			setCatalogAmounts(t, dir, func(rowSKU string) (string, bool) {
				if rowSKU == sku {
					return amount, true
				}
				return "", false
			})
			err := runCatalogSeedErr(t, db, dir)
			if err == nil {
				t.Fatal("expected non-zero command result")
			}
			msg := err.Error()
			quoted := amount
			if amount == "" {
				quoted = `invalid amount ""`
			}
			for _, part := range []string{"prices.csv", "row 4", "column amount", quoted} {
				if !strings.Contains(msg, part) {
					t.Fatalf("error %q missing %q", msg, part)
				}
			}
			afterProducts := listCatalogProducts(t, srv)
			if len(afterProducts) != 1 || afterProducts[0].ID != beforeProducts[0].ID || afterProducts[0].UpdatedAt != beforeProducts[0].UpdatedAt {
				t.Fatalf("product changed: %+v", afterProducts)
			}
			if afterProducts[0].Attributes["parent_sku"] != "MDOGS-TEE" {
				t.Fatalf("parent_sku = %#v", afterProducts[0].Attributes["parent_sku"])
			}
			after := listCatalogVariants(t, srv, beforeProducts[0].ID)
			if len(after.byID) != len(before.byID) {
				t.Fatalf("variants = %d, want %d", len(after.byID), len(before.byID))
			}
			for id, variant := range before.byID {
				got, ok := after.byID[id]
				if !ok || got.SKU != variant.SKU || got.UpdatedAt != variant.UpdatedAt {
					t.Fatalf("variant %s changed: %+v", id, got)
				}
				if after.offers[id] != before.offers[id] {
					t.Fatalf("offer %s = %+v, want %+v", id, after.offers[id], before.offers[id])
				}
			}
		})
	}
}

func TestCatalogSeed_BadPriceOnEmptyDBWritesNothing(t *testing.T) {
	db := testutil.OpenIsolatedWithCore(t, "catalog_seed_bad_empty")
	dir := copyCatalogDir(t, repoCatalogDir(t))
	setCatalogAmounts(t, dir, func(rowSKU string) (string, bool) {
		if rowSKU == "MDOGS-TEE-BLK-L" {
			return "80,499", true
		}
		return "", false
	})
	err := runCatalogSeedErr(t, db, dir)
	if err == nil {
		t.Fatal("expected non-zero command result")
	}
	msg := err.Error()
	for _, part := range []string{"prices.csv", "row 4", "column amount", "80,499"} {
		if !strings.Contains(msg, part) {
			t.Fatalf("error %q missing %q", msg, part)
		}
	}

	activateCatalogProduct(t, db)
	srv := newCatalogStorefront(t, db)
	if products := listCatalogProducts(t, srv); len(products) != 0 {
		t.Fatalf("failed import visible: %+v", products)
	}
	if status := catalogGET(t, srv, "/api/v1/products/mdogs-tee"); status != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", status)
	}

	good := copyCatalogDir(t, repoCatalogDir(t))
	setCatalogAmounts(t, good, func(string) (string, bool) { return "90,00", true })
	runCatalogSeed(t, db, good)
	activateCatalogProduct(t, db)

	products := listCatalogProducts(t, srv)
	if len(products) != 1 || products[0].Attributes["parent_sku"] != "MDOGS-TEE" {
		t.Fatalf("product = %+v", products)
	}
	if products[0].CreatedAt == "" || products[0].CreatedAt != products[0].UpdatedAt {
		t.Fatalf("product existed before the good seed: created %s updated %s", products[0].CreatedAt, products[0].UpdatedAt)
	}
	assertTeeVariants(t, listCatalogVariants(t, srv, products[0].ID), 9000)
}

func TestCatalogSeed_PriceUpdateWritesHistory(t *testing.T) {
	db := testutil.OpenIsolatedWithCore(t, "catalog_seed_price_update")
	dir := copyCatalogDir(t, repoCatalogDir(t))
	setCatalogAmounts(t, dir, func(string) (string, bool) { return "90,00", true })
	runCatalogSeed(t, db, dir)
	before := priceHistoryCount(t, db)

	setCatalogAmounts(t, dir, func(sku string) (string, bool) {
		if sku == "MDOGS-TEE-BLK-L" {
			return "100,00", true
		}
		return "", false
	})
	runCatalogSeed(t, db, dir)
	after := priceHistoryCount(t, db)
	if after != before+1 {
		t.Fatalf("price_history = %d, want %d", after, before+1)
	}

	publishCatalogProduct(t, db)
	srv := newCatalogStorefront(t, db)
	products := listCatalogProducts(t, srv)
	if len(products) != 1 || products[0].Status != "active" {
		t.Fatalf("product = %+v", products)
	}
	page := listCatalogVariants(t, srv, products[0].ID)
	for id, variant := range page.byID {
		want := int64(9000)
		if variant.SKU == "MDOGS-TEE-BLK-L" {
			want = 10000
		}
		if page.offers[id].Amount != want {
			t.Fatalf("sku %s amount = %d, want %d", variant.SKU, page.offers[id].Amount, want)
		}
	}

	runCatalogSeed(t, db, dir)
	same := priceHistoryCount(t, db)
	if same != after {
		t.Fatalf("same amount wrote history: %d, want %d", same, after)
	}
	again := listCatalogProducts(t, srv)
	if len(again) != 1 || again[0].Status != "active" || again[0].UpdatedAt != products[0].UpdatedAt {
		t.Fatalf("active product changed: %+v", again)
	}
}

func priceHistoryCount(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRowContext(context.Background(), `SELECT count(*) FROM price_history`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func runCatalogSeed(t *testing.T, db *sql.DB, dir string) {
	t.Helper()
	if err := runCatalogSeedErr(t, db, dir); err != nil {
		t.Fatal(err)
	}
}

func runCatalogSeedErr(t *testing.T, db *sql.DB, dir string) error {
	t.Helper()
	return runCatalogSeedBound(t, db, dir, true)
}

func runCatalogSeedBound(t *testing.T, db *sql.DB, dir string, bind bool) error {
	t.Helper()
	app := testApp(t, true)
	imports := 0
	if bind {
		bindTestCatalogSeed(t, app, db, &imports)
	}
	reg := plugin.NewRegistry(app.Logger)
	plug := metaldogs.New()
	reg.Register(pluginsdk.Adapt(plug))
	if summary := reg.InitAll(app); summary.Failed > 0 {
		t.Fatalf("InitAll: %+v", summary)
	}
	cmd, found := reg.CLIRegistry().Get(metaldogs.CommandCatalogSeed)
	if !found {
		t.Fatal("metaldogs:catalog-seed not registered")
	}
	if !cmd.RequiresDB {
		t.Fatal("metaldogs:catalog-seed must require a database")
	}
	err := cmd.Run(cli.Context{
		Ctx:    context.Background(),
		DB:     db,
		Logger: app.Logger,
		Config: app.Config,
	}, []string{"-dir", dir})
	if bind && err == nil && imports != 1 {
		t.Fatalf("Import calls = %d, want 1", imports)
	}
	if bind && err != nil && imports > 1 {
		t.Fatalf("Import calls = %d, want at most 1", imports)
	}
	return err
}

type countingSeed struct {
	pluginsdk.CatalogSeedPort
	imports *int
}

func (c countingSeed) Import(ctx context.Context, batch pluginsdk.CatalogSeedBatch) (*pluginsdk.CatalogSeedResult, error) {
	*c.imports++
	return c.CatalogSeedPort.Import(ctx, batch)
}

func bindTestCatalogSeed(t *testing.T, app *plugin.App, db *sql.DB, imports *int) {
	t.Helper()
	products, err := postgres.NewProductRepo(db)
	if err != nil {
		t.Fatal(err)
	}
	variants, err := postgres.NewVariantRepo(db)
	if err != nil {
		t.Fatal(err)
	}
	prices, err := postgres.NewPriceRepo(db)
	if err != nil {
		t.Fatal(err)
	}
	history, err := postgres.NewPriceHistoryRepo(db)
	if err != nil {
		t.Fatal(err)
	}
	stock, err := postgres.NewStockRepo(db)
	if err != nil {
		t.Fatal(err)
	}
	port, err := pluginsdk.NewCatalogSeedPort(products, variants, prices, history, stock, db)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.BindCatalogSeedPort(countingSeed{CatalogSeedPort: port, imports: imports}); err != nil {
		t.Fatal(err)
	}
}

// ProductRepo.Update rewrites updated_at, which would hide a later parent_sku write.
func activateCatalogProduct(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.ExecContext(context.Background(), `UPDATE products SET status = 'active' WHERE slug = $1`, "mdogs-tee"); err != nil {
		t.Fatal(err)
	}
}

func publishCatalogProduct(t *testing.T, db *sql.DB) {
	t.Helper()
	repo, err := postgres.NewProductRepo(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := catalog.WithOperatorProductReadScope(context.Background())
	product, err := repo.FindBySlug(ctx, "mdogs-tee")
	if err != nil {
		t.Fatal(err)
	}
	if product == nil {
		t.Fatal("product mdogs-tee missing")
	}
	product.Status = catalog.StatusActive
	if err := repo.Update(ctx, product); err != nil {
		t.Fatal(err)
	}
}

func newCatalogStorefront(t *testing.T, db *sql.DB) *httptest.Server {
	t.Helper()
	products, err := postgres.NewProductRepo(db)
	if err != nil {
		t.Fatal(err)
	}
	variants, err := postgres.NewVariantRepo(db)
	if err != nil {
		t.Fatal(err)
	}
	prices, err := postgres.NewPriceRepo(db)
	if err != nil {
		t.Fatal(err)
	}
	stock, err := postgres.NewStockRepo(db)
	if err != nil {
		t.Fatal(err)
	}
	components, err := postgres.NewBundleComponentRepo(db)
	if err != nil {
		t.Fatal(err)
	}
	productHandler := storefront.NewProductHandler(
		products,
		composition.NewPipeline[composition.ProductContext](),
		composition.NewPipeline[composition.ListingContext](),
		nil,
	)
	variantHandler := storefront.NewVariantHandler(products, variants, nil).WithOffers(composition.OfferSources{
		Variants:   variants,
		Prices:     prices,
		Stock:      stock,
		Stocks:     stock,
		Products:   products,
		Components: components,
	})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/products", productHandler.List())
	mux.HandleFunc("GET /api/v1/products/{id}", productHandler.Get())
	mux.HandleFunc("GET /api/v1/products/{id}/variants", variantHandler.List())
	stores, err := postgres.NewStoreRepo(db)
	if err != nil {
		t.Fatal(err)
	}
	seedPLNStore(t, stores)
	srv := httptest.NewServer(httpshared.StoreMiddleware(stores, logger.NewWithWriter(io.Discard, "error"))(mux))
	t.Cleanup(srv.Close)
	return srv
}

func ensurePLNStore(t *testing.T, stores *postgres.StoreRepo) {
	t.Helper()
	existing, err := stores.FindByCode(context.Background(), "pl")
	if err != nil {
		t.Fatal(err)
	}
	if existing != nil {
		return
	}
	seedPLNStore(t, stores)
}

func seedPLNStore(t *testing.T, stores *postgres.StoreRepo) {
	t.Helper()
	s, err := store.NewStore(id.New(), "pl", "Poland", "PLN", "PL", "pl", catalogPLNHost)
	if err != nil {
		t.Fatal(err)
	}
	if err := stores.Create(context.Background(), &s); err != nil {
		t.Fatal(err)
	}
}

type catalogProduct struct {
	ID         string
	Name       string
	Slug       string
	Status     string
	Type       string
	CreatedAt  string
	UpdatedAt  string
	Attributes map[string]interface{}
}

type catalogVariant struct {
	SKU        string
	Name       string
	UpdatedAt  string
	Attributes map[string]interface{}
}

type catalogOffer struct {
	Amount   int64
	Currency string
	InStock  bool
}

type catalogVariantPage struct {
	byID   map[string]catalogVariant
	offers map[string]catalogOffer
}

func listCatalogProducts(t *testing.T, srv *httptest.Server) []catalogProduct {
	t.Helper()
	body := catalogBody(t, srv, "/api/v1/products", http.StatusOK)
	var payload struct {
		Products []map[string]interface{} `json:"products"`
	}
	decodeData(t, body, &payload)
	out := make([]catalogProduct, 0, len(payload.Products))
	for _, raw := range payload.Products {
		attrs, _ := raw["Attributes"].(map[string]interface{})
		out = append(out, catalogProduct{
			ID:         stringField(raw, "ID"),
			Name:       stringField(raw, "Name"),
			Slug:       stringField(raw, "Slug"),
			Status:     stringField(raw, "Status"),
			Type:       stringField(raw, "Type"),
			CreatedAt:  stringField(raw, "CreatedAt"),
			UpdatedAt:  stringField(raw, "UpdatedAt"),
			Attributes: attrs,
		})
	}
	return out
}

func listCatalogVariants(t *testing.T, srv *httptest.Server, productID string) catalogVariantPage {
	t.Helper()
	body := catalogBody(t, srv, "/api/v1/products/"+productID+"/variants", http.StatusOK)
	var payload struct {
		Variants []struct {
			ID         string                 `json:"ID"`
			SKU        string                 `json:"SKU"`
			Name       string                 `json:"Name"`
			UpdatedAt  string                 `json:"UpdatedAt"`
			Attributes map[string]interface{} `json:"Attributes"`
		} `json:"variants"`
		Offers map[string]struct {
			Amount   *int64 `json:"amount"`
			Currency string `json:"currency"`
			InStock  bool   `json:"in_stock"`
		} `json:"offers"`
	}
	decodeData(t, body, &payload)
	page := catalogVariantPage{
		byID:   map[string]catalogVariant{},
		offers: map[string]catalogOffer{},
	}
	for _, variant := range payload.Variants {
		page.byID[variant.ID] = catalogVariant{SKU: variant.SKU, Name: variant.Name, UpdatedAt: variant.UpdatedAt, Attributes: variant.Attributes}
		offer := payload.Offers[variant.ID]
		if offer.Amount == nil {
			t.Fatalf("sku %s has no offer amount", variant.SKU)
		}
		page.offers[variant.ID] = catalogOffer{
			Amount:   *offer.Amount,
			Currency: offer.Currency,
			InStock:  offer.InStock,
		}
	}
	return page
}

func assertTeeVariants(t *testing.T, page catalogVariantPage, netMinor int64) {
	t.Helper()
	type teeVariant struct{ size, colour, name string }
	want := map[string]teeVariant{}
	for _, size := range []string{"S", "M", "L", "XL", "XXL"} {
		want["MDOGS-TEE-BLK-"+size] = teeVariant{size: size, colour: "black", name: "Czarna " + size}
		want["MDOGS-TEE-WHT-"+size] = teeVariant{size: size, colour: "white", name: "Biała " + size}
	}
	if len(page.byID) != len(want) {
		t.Fatalf("variants = %d, want %d", len(page.byID), len(want))
	}
	seen := map[string]struct{}{}
	for id, variant := range page.byID {
		tee, ok := want[variant.SKU]
		if !ok {
			t.Fatalf("unexpected sku %s", variant.SKU)
		}
		if variant.Name != tee.name {
			t.Fatalf("sku %s name = %q, want %q", variant.SKU, variant.Name, tee.name)
		}
		if variant.Attributes["size"] != tee.size || variant.Attributes["tee_colour"] != tee.colour {
			t.Fatalf("sku %s attributes = %#v", variant.SKU, variant.Attributes)
		}
		offer := page.offers[id]
		if offer.Amount != netMinor || offer.Currency != "PLN" || offer.InStock {
			t.Fatalf("sku %s offer = %+v", variant.SKU, offer)
		}
		seen[variant.SKU] = struct{}{}
		if netMinor == 8049 {
			assertPlaceholderGross(t, offer.Amount)
		}
	}
	if len(seen) != len(want) {
		t.Fatalf("skus = %v", seen)
	}
}

func assertPlaceholderGross(t *testing.T, netMinor int64) {
	t.Helper()
	net, err := shared.NewMoney(netMinor, "PLN")
	if err != nil {
		t.Fatal(err)
	}
	// Shop seed standard rate is 2300 basis points (23%). Stored amounts are net.
	vat, err := tax.Calculate(net, tax.TaxRate{Class: tax.TaxClassStandard, Rate: 2300}, tax.ModeExclusive)
	if err != nil {
		t.Fatal(err)
	}
	gross := net.Amount() + vat.Amount()
	if gross != 9900 {
		t.Fatalf("gross = %d, want 9900 (net %d)", gross, netMinor)
	}
}

func catalogGET(t *testing.T, srv *httptest.Server, path string) int {
	t.Helper()
	resp, err := catalogRequest(t, srv, path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

func catalogBody(t *testing.T, srv *httptest.Server, path string, want int) []byte {
	t.Helper()
	resp, err := catalogRequest(t, srv, path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != want {
		t.Fatalf("%s status = %d, body = %s", path, resp.StatusCode, body)
	}
	return body
}

func catalogRequest(t *testing.T, srv *httptest.Server, path string) (*http.Response, error) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = catalogPLNHost
	return srv.Client().Do(req)
}

func decodeData(t *testing.T, body []byte, dest interface{}) {
	t.Helper()
	var envelope struct {
		Data  json.RawMessage `json:"data"`
		Error json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("unmarshal: %v body=%s", err, body)
	}
	if len(envelope.Error) > 0 && string(envelope.Error) != "null" {
		t.Fatalf("error = %s", envelope.Error)
	}
	if err := json.Unmarshal(envelope.Data, dest); err != nil {
		t.Fatalf("data: %v body=%s", err, body)
	}
}

func stringField(raw map[string]interface{}, key string) string {
	v, _ := raw[key].(string)
	return v
}

func repoCatalogDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Join(filepath.Dir(file), "catalog")
}

func setCatalogAmounts(t *testing.T, dir string, amountFor func(sku string) (string, bool)) {
	t.Helper()
	path := filepath.Join(dir, "prices.csv")
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	records, err := csv.NewReader(f).ReadAll()
	_ = f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) == 0 {
		t.Fatal("prices.csv empty")
	}
	col := map[string]int{}
	for i, h := range records[0] {
		col[strings.TrimSpace(strings.ToLower(h))] = i
	}
	skuCol, skuOK := col["sku"]
	amountCol, amountOK := col["amount"]
	if !skuOK || !amountOK {
		t.Fatalf("prices.csv header = %v", records[0])
	}
	for i := 1; i < len(records); i++ {
		if skuCol >= len(records[i]) || amountCol >= len(records[i]) {
			t.Fatalf("short price row %d", i+1)
		}
		amount, ok := amountFor(records[i][skuCol])
		if ok {
			records[i][amountCol] = amount
		}
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.WriteAll(records); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func copyCatalogDir(t *testing.T, src string) string {
	t.Helper()
	dst := t.TempDir()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".csv") {
			continue
		}
		in, err := os.ReadFile(filepath.Join(src, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dst, entry.Name()), in, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

// e1CleanupSQL is the upgrade step in plugins/metaldogs/README.md (Catalog, Upgrading
// from the E1 seed), verbatim; TestCatalogSeed_OverE1SKUs fails if the README differs.
const e1CleanupSQL = `BEGIN;
DELETE FROM cart_items
WHERE variant_id IN (
  SELECT v.id FROM variants v JOIN products p ON p.id = v.product_id
  WHERE p.slug = 'mdogs-tee'
    AND v.sku IN ('MDOGS-TEE-S', 'MDOGS-TEE-M', 'MDOGS-TEE-L', 'MDOGS-TEE-XL', 'MDOGS-TEE-XXL'));
DELETE FROM variants
WHERE product_id = (SELECT id FROM products WHERE slug = 'mdogs-tee')
  AND sku IN ('MDOGS-TEE-S', 'MDOGS-TEE-M', 'MDOGS-TEE-L', 'MDOGS-TEE-XL', 'MDOGS-TEE-XXL');`

// A database seeded at E1 holds five size-only variants (attribute size only,
// names S … XXL). Seeding E7 over it adds the ten colour variants and leaves the
// old rows as they are (create-only by SKU); the sale check cannot read a colour
// from them. The documented cleanup then removes exactly those five.
func TestCatalogSeed_OverE1SKUs(t *testing.T) {
	db := testutil.OpenIsolatedWithCore(t, "catalog_seed_over_e1")
	runCatalogSeed(t, db, repoCatalogDir(t))
	ctx := catalog.WithOperatorProductReadScope(context.Background())
	var productID string
	if err := db.QueryRowContext(ctx, `SELECT id FROM products WHERE slug = 'mdogs-tee'`).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	// Back to the E1 state: the product with its five size-only variants.
	if _, err := db.ExecContext(ctx, `DELETE FROM variants WHERE product_id = $1`, productID); err != nil {
		t.Fatal(err)
	}
	variants, err := postgres.NewVariantRepo(db)
	if err != nil {
		t.Fatal(err)
	}
	e1 := []string{"S", "M", "L", "XL", "XXL"}
	for _, size := range e1 {
		v, err := catalog.NewVariant(id.New(), productID, "MDOGS-TEE-"+size)
		if err != nil {
			t.Fatal(err)
		}
		v.Name = size
		v.Attributes = map[string]interface{}{"size": size}
		if err := variants.Create(ctx, &v); err != nil {
			t.Fatal(err)
		}
	}

	runCatalogSeed(t, db, repoCatalogDir(t))

	got := map[string]string{} // sku -> name
	rows, err := db.QueryContext(ctx, `SELECT sku, name, attributes ? 'tee_colour' FROM variants WHERE product_id = $1`, productID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var sku, name string
		var hasColour bool
		if err := rows.Scan(&sku, &name, &hasColour); err != nil {
			t.Fatal(err)
		}
		got[sku] = name
		_, readable := domain.VariantTeeColour(sku)
		if readable != hasColour {
			t.Fatalf("sku %s: readable colour %v, tee_colour attribute %v", sku, readable, hasColour)
		}
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	if len(got) != 15 {
		t.Fatalf("variants = %d, want 15: %v", len(got), got)
	}
	for _, size := range e1 {
		if name, ok := got["MDOGS-TEE-"+size]; !ok || name != size {
			t.Fatalf("E1 variant %s = %q, %v; want left as it was", size, name, ok)
		}
	}

	readme, err := os.ReadFile(filepath.Join(filepath.Dir(repoCatalogDir(t)), "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readme), "```sql\n"+e1CleanupSQL+"\n```") {
		t.Fatal("plugins/metaldogs/README.md upgrade SQL differs from e1CleanupSQL")
	}
	// A dev cart that held an E1 variant, and one on a colour variant.
	cartID := id.New()
	if _, err := db.ExecContext(ctx, `INSERT INTO carts (id, currency) VALUES ($1, 'PLN')`, cartID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO cart_items (cart_id, variant_id, quantity, currency)
		SELECT $1, id, 1, 'PLN' FROM variants WHERE product_id = $2 AND sku IN ('MDOGS-TEE-M', 'MDOGS-TEE-BLK-M')`, cartID, productID); err != nil {
		t.Fatal(err)
	}

	// The operator checks the count, then commits: same session for both.
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, e1CleanupSQL); err != nil {
		t.Fatal(err)
	}
	var open int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM variants WHERE product_id = $1 AND sku = 'MDOGS-TEE-M'`, productID).Scan(&open); err != nil {
		t.Fatal(err)
	}
	if open != 0 {
		t.Fatalf("E1 M still visible inside the transaction: %d", open)
	}
	if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	var lines int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM cart_items ci JOIN variants v ON v.id = ci.variant_id WHERE ci.cart_id = $1 AND v.sku = 'MDOGS-TEE-BLK-M'`, cartID).Scan(&lines); err != nil {
		t.Fatal(err)
	}
	var all int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM cart_items WHERE cart_id = $1`, cartID).Scan(&all); err != nil {
		t.Fatal(err)
	}
	if lines != 1 || all != 1 {
		t.Fatalf("cart lines after cleanup: colour=%d all=%d, want 1/1", lines, all)
	}
	var left, stocked int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM variants WHERE product_id = $1 AND sku ~ '^MDOGS-TEE-(BLK|WHT)-'`, productID).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM variants v JOIN stock s ON s.variant_id = v.id JOIN prices p ON p.variant_id = v.id WHERE v.product_id = $1`, productID).Scan(&stocked); err != nil {
		t.Fatal(err)
	}
	var total int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM variants WHERE product_id = $1`, productID).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != 10 || left != 10 || stocked != 10 {
		t.Fatalf("after cleanup total=%d colour=%d priced+stocked=%d, want 10/10/10", total, left, stocked)
	}
}
