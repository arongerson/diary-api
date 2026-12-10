// storage-audit is deliberately read-only. Run with uploads paused for a consistent report.
package main

import (
	"context"
	"diary-api/internal/platform/config"
	"diary-api/internal/platform/database"
	"diary-api/internal/platform/storage"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	mc, err := config.LoadMediaConfig()
	if err != nil {
		return err
	}
	db, err := database.New(ctx, cfg.Database)
	if err != nil {
		return err
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, `SELECT storage_key, size_bytes, deleted_at IS NULL FROM entry_attachments`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type record struct {
		size   int64
		active bool
	}
	records := map[string]record{}
	for rows.Next() {
		var key string
		var rec record
		if err := rows.Scan(&key, &rec.size, &rec.active); err != nil {
			return err
		}
		if err := storage.ValidateKey(key); err != nil {
			return err
		}
		records[key] = rec
	}
	if err := rows.Err(); err != nil {
		return err
	}
	files, err := os.ReadDir(mc.StorageRoot)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	issues := 0
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		key := f.Name()
		if storage.ValidateKey(key) != nil {
			fmt.Printf("unrecognized %s\n", key)
			issues++
			continue
		}
		info, err := os.Lstat(filepath.Join(mc.StorageRoot, key))
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			fmt.Printf("nonregular %s\n", key)
			issues++
			continue
		}
		seen[key] = true
		rec, ok := records[key]
		switch {
		case !ok:
			fmt.Printf("orphan %s\n", key)
			issues++
		case !rec.active:
			fmt.Printf("retained deleted %s\n", key)
		case rec.size != info.Size():
			fmt.Printf("size mismatch %s\n", key)
			issues++
		}
	}
	for key, rec := range records {
		if rec.active && !seen[key] {
			fmt.Printf("missing %s\n", key)
			issues++
		}
	}
	fmt.Printf("audit complete: %d issues; no files changed\n", issues)
	if issues > 0 {
		return fmt.Errorf("storage audit found issues")
	}
	return nil
}
