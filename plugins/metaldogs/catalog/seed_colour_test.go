package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const productsHeader = "name,slug,parent_sku,sku,type,status,variant_name,size,tee_colour\n"

func writeProductsCSV(t *testing.T, rows ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), productsFile)
	body := productsHeader + strings.Join(rows, "\n") + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadProducts_TeeColour(t *testing.T) {
	path := writeProductsCSV(t,
		"Metal Dogs custom tee,mdogs-tee,MDOGS-TEE,MDOGS-TEE-BLK-S,configurable,draft,Black S,S,black",
		"Metal Dogs custom tee,mdogs-tee,MDOGS-TEE,MDOGS-TEE-WHT-S,configurable,draft,White S,S,white",
	)
	rows, err := loadProducts(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].teeColour != "black" || rows[1].teeColour != "white" {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestLoadProducts_TeeColourRefused(t *testing.T) {
	cases := []struct {
		name, row, column string
	}{
		{name: "empty colour", row: "Metal Dogs custom tee,mdogs-tee,MDOGS-TEE,MDOGS-TEE-BLK-S,configurable,draft,Black S,S,", column: "tee_colour"},
		{name: "unknown colour", row: "Metal Dogs custom tee,mdogs-tee,MDOGS-TEE,MDOGS-TEE-BLK-S,configurable,draft,Red S,S,red", column: "tee_colour"},
		{name: "size-only sku", row: "Metal Dogs custom tee,mdogs-tee,MDOGS-TEE,MDOGS-TEE-S,configurable,draft,Black S,S,black", column: "sku"},
		{name: "colour disagrees", row: "Metal Dogs custom tee,mdogs-tee,MDOGS-TEE,MDOGS-TEE-WHT-S,configurable,draft,Black S,S,black", column: "sku"},
		{name: "lower-case size", row: "Metal Dogs custom tee,mdogs-tee,MDOGS-TEE,MDOGS-TEE-BLK-xl,configurable,draft,Czarna xl,xl,black", column: "size"},
		{name: "other parent sku", row: "Metal Dogs custom tee,mdogs-tee,MDOGS-TEE2,MDOGS-TEE2-BLK-S,configurable,draft,Czarna S,S,black", column: "parent_sku"},
		{name: "size disagrees", row: "Metal Dogs custom tee,mdogs-tee,MDOGS-TEE,MDOGS-TEE-BLK-M,configurable,draft,Black S,S,black", column: "sku"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadProducts(writeProductsCSV(t, tc.row))
			if err == nil || !strings.Contains(err.Error(), "column "+tc.column+":") {
				t.Fatalf("err = %v, want column %s", err, tc.column)
			}
		})
	}
}

func TestLoadProducts_MissingTeeColourColumn(t *testing.T) {
	path := filepath.Join(t.TempDir(), productsFile)
	body := "name,slug,parent_sku,sku,type,status,variant_name,size\nMetal Dogs custom tee,mdogs-tee,MDOGS-TEE,MDOGS-TEE-BLK-S,configurable,draft,Black S,S\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadProducts(path); err == nil || !strings.Contains(err.Error(), `missing column "tee_colour"`) {
		t.Fatalf("err = %v", err)
	}
}
