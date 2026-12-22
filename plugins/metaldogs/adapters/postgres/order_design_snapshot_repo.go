package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/ports"
)

// OrderDesignSnapshotRepo is a Postgres adapter for ports.OrderDesignSnapshotRepository.
type OrderDesignSnapshotRepo struct {
	db *sql.DB
}

// NewOrderDesignSnapshotRepo returns a repo backed by db.
func NewOrderDesignSnapshotRepo(db *sql.DB) *OrderDesignSnapshotRepo {
	return &OrderDesignSnapshotRepo{db: db}
}

var _ ports.OrderDesignSnapshotRepository = (*OrderDesignSnapshotRepo)(nil)

const orderDesignSnapshotColumns = `
	order_id, variant_id, design_id, design_version_id, sku,
	template_slug, template_version, texts, provider, model, prompt_version,
	artwork_asset_id, artwork_checksum, mockup_asset_id, thumbnail_asset_id,
	production_asset_id, production_checksum, created_at, tee_colour
`

type snapshotExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func (r *OrderDesignSnapshotRepo) Insert(ctx context.Context, s domain.OrderDesignSnapshot) (bool, error) {
	return insertOrderDesignSnapshot(ctx, r.db, s)
}

// CommitOrder writes every snapshot and moves approved designs to ordered together.
// A failed insert or status check leaves designs and snapshots unchanged.
func (r *OrderDesignSnapshotRepo) CommitOrder(ctx context.Context, snapshots []domain.OrderDesignSnapshot, thumbnails []domain.Asset, at time.Time) ([]bool, []bool, error) {
	if len(snapshots) == 0 {
		return nil, nil, nil
	}
	if len(thumbnails) != 0 && len(thumbnails) != len(snapshots) {
		return nil, nil, fmt.Errorf("metaldogs order_design_snapshots commit: thumbnail count")
	}
	if at.IsZero() {
		return nil, nil, fmt.Errorf("metaldogs order_design_snapshots commit: updated_at required")
	}
	for _, s := range snapshots {
		if err := s.Validate(); err != nil {
			return nil, nil, snapshotDesignErr(s.DesignID, err)
		}
		if err := requireUUIDOrderID(s.OrderID); err != nil {
			return nil, nil, snapshotDesignErr(s.DesignID, err)
		}
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("metaldogs order_design_snapshots begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	ids := designIDs(snapshots)
	sort.Strings(ids)
	at = at.UTC()
	for _, id := range ids {
		var status string
		err := tx.QueryRowContext(ctx, `
			SELECT status FROM metaldogs_designs WHERE id = $1 FOR UPDATE
		`, id).Scan(&status)
		if err == sql.ErrNoRows {
			return nil, nil, snapshotDesignErr(id, fmt.Errorf("metaldogs snapshot: design %s not found", id))
		}
		if err != nil {
			return nil, nil, snapshotDesignErr(id, fmt.Errorf("metaldogs snapshot: lock design %s: %w", id, err))
		}
		switch status {
		case domain.DesignApproved:
			res, err := tx.ExecContext(ctx, `
				UPDATE metaldogs_designs
				SET status = $1, updated_at = $2
				WHERE id = $3 AND status = $4
			`, domain.DesignOrdered, at, id, domain.DesignApproved)
			if err != nil {
				return nil, nil, snapshotDesignErr(id, fmt.Errorf("metaldogs snapshot: order design %s: %w", id, err))
			}
			n, err := res.RowsAffected()
			if err != nil {
				return nil, nil, snapshotDesignErr(id, err)
			}
			if n != 1 {
				return nil, nil, snapshotDesignErr(id, fmt.Errorf("metaldogs snapshot: design %s status changed", id))
			}
		case domain.DesignOrdered:
		default:
			return nil, nil, snapshotDesignErr(id, fmt.Errorf("metaldogs snapshot: design %s status %s", id, status))
		}
	}
	if err := lockLiveSnapshotAssets(ctx, tx, snapshots); err != nil {
		return nil, nil, err
	}

	written := make([]bool, len(snapshots))
	dropped := make([]bool, len(snapshots))
	for i, s := range snapshots {
		var thumb domain.Asset
		if i < len(thumbnails) {
			thumb = thumbnails[i]
		}
		var drop bool
		s, drop, err = attachSnapshotThumbnail(ctx, tx, s, thumb)
		if err != nil {
			return nil, nil, snapshotDesignErr(s.DesignID, err)
		}
		ok, err := insertOrderDesignSnapshot(ctx, tx, s)
		if err != nil {
			return nil, nil, snapshotDesignErr(s.DesignID, err)
		}
		written[i] = ok
		dropped[i] = drop
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, fmt.Errorf("metaldogs order_design_snapshots commit: %w", err)
	}
	return written, dropped, nil
}

// A missing mockup or a failed thumbnail insert must not roll back the snapshot; that line keeps both ids NULL.
func attachSnapshotThumbnail(ctx context.Context, tx *sql.Tx, s domain.OrderDesignSnapshot, thumb domain.Asset) (domain.OrderDesignSnapshot, bool, error) {
	if thumb.ID == "" {
		return s, false, nil
	}
	if _, err := tx.ExecContext(ctx, "SAVEPOINT metaldogs_thumb"); err != nil {
		return s, false, fmt.Errorf("metaldogs order_design_snapshots thumbnail: %w", err)
	}
	release := func() {
		_, _ = tx.ExecContext(ctx, "RELEASE SAVEPOINT metaldogs_thumb")
	}
	drop := func() (domain.OrderDesignSnapshot, bool) {
		_, _ = tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT metaldogs_thumb")
		release()
		s.MockupAssetID = ""
		s.ThumbnailAssetID = ""
		return s, true
	}
	if err := lockLiveAssetIDs(ctx, tx, []string{s.MockupAssetID}); err != nil {
		var missing errAssetNotLive
		if errors.As(err, &missing) {
			snapped, dropped := drop()
			return snapped, dropped, nil
		}
		_, _ = tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT metaldogs_thumb")
		release()
		return s, false, err
	}
	if err := insertAsset(ctx, tx, thumb); err != nil {
		snapped, dropped := drop()
		return snapped, dropped, nil
	}
	release()
	return s, false, nil
}

func snapshotDesignErr(designID string, err error) error {
	if err == nil {
		return nil
	}
	return &ports.SnapshotDesignError{DesignID: designID, Err: err}
}

func designIDs(snapshots []domain.OrderDesignSnapshot) []string {
	seen := make(map[string]struct{}, len(snapshots))
	ids := make([]string, 0, len(snapshots))
	for _, s := range snapshots {
		if _, ok := seen[s.DesignID]; ok {
			continue
		}
		seen[s.DesignID] = struct{}{}
		ids = append(ids, s.DesignID)
	}
	return ids
}

func insertOrderDesignSnapshot(ctx context.Context, db snapshotExecer, s domain.OrderDesignSnapshot) (bool, error) {
	if err := s.Validate(); err != nil {
		return false, err
	}
	texts, err := json.Marshal(s.Texts)
	if err != nil {
		return false, err
	}
	if s.Texts == nil {
		texts = []byte("{}")
	}
	var prodAsset, prodChecksum, mockupAsset, thumbAsset any
	if s.ProductionAssetID != "" {
		prodAsset = s.ProductionAssetID
		prodChecksum = s.ProductionChecksum
	}
	if s.MockupAssetID != "" {
		mockupAsset = s.MockupAssetID
		thumbAsset = s.ThumbnailAssetID
	}
	res, err := db.ExecContext(ctx, `
		INSERT INTO metaldogs_order_design_snapshots (
			order_id, variant_id, design_id, design_version_id, sku,
			template_slug, template_version, texts, provider, model, prompt_version,
			artwork_asset_id, artwork_checksum, mockup_asset_id, thumbnail_asset_id,
			production_asset_id, production_checksum, created_at, tee_colour
		) VALUES (
			$1,$2,$3,$4,$5,
			$6,$7,$8::jsonb,$9,$10,$11,
			$12,$13,$14,$15,
			$16,$17,$18,$19
		)
		ON CONFLICT (order_id, variant_id) DO NOTHING
	`, s.OrderID, s.VariantID, s.DesignID, s.DesignVersionID, s.SKU,
		s.TemplateSlug, s.TemplateVersion, texts, s.Provider, s.Model, s.PromptVersion,
		s.ArtworkAssetID, s.ArtworkChecksum, mockupAsset, thumbAsset,
		prodAsset, prodChecksum, s.CreatedAt.UTC(), nullIfEmpty(s.TeeColour),
	)
	if err != nil {
		return false, fmt.Errorf("metaldogs order_design_snapshots insert: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

func (r *OrderDesignSnapshotRepo) Get(ctx context.Context, orderID, variantID string) (domain.OrderDesignSnapshot, bool, error) {
	if orderID == "" || variantID == "" {
		return domain.OrderDesignSnapshot{}, false, nil
	}
	if err := requireUUIDOrderID(orderID); err != nil {
		return domain.OrderDesignSnapshot{}, false, err
	}
	row := r.db.QueryRowContext(ctx, `
		SELECT `+orderDesignSnapshotColumns+`
		FROM metaldogs_order_design_snapshots
		WHERE order_id = $1 AND variant_id = $2
	`, orderID, variantID)
	return scanOrderDesignSnapshot(row)
}

func (r *OrderDesignSnapshotRepo) ListByOrder(ctx context.Context, orderID string) ([]domain.OrderDesignSnapshot, error) {
	if orderID == "" {
		return nil, nil
	}
	if err := requireUUIDOrderID(orderID); err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+orderDesignSnapshotColumns+`
		FROM metaldogs_order_design_snapshots
		WHERE order_id = $1
		ORDER BY variant_id
	`, orderID)
	if err != nil {
		return nil, fmt.Errorf("metaldogs order_design_snapshots list: %w", err)
	}
	defer rows.Close()
	var out []domain.OrderDesignSnapshot
	for rows.Next() {
		s, ok, err := scanOrderDesignSnapshot(rows)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("metaldogs order_design_snapshots list: %w", err)
	}
	return out, nil
}

func (r *OrderDesignSnapshotRepo) ListUnfilledProduction(ctx context.Context, designVersionID string) ([]domain.OrderDesignSnapshot, error) {
	designVersionID = strings.TrimSpace(designVersionID)
	if designVersionID == "" {
		return nil, nil
	}
	parsed, err := uuid.Parse(designVersionID)
	if err != nil {
		return nil, fmt.Errorf("metaldogs order_design_snapshots unfilled production: %w", err)
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+orderDesignSnapshotColumns+`
		FROM metaldogs_order_design_snapshots
		WHERE design_version_id = $1
		  AND production_asset_id IS NULL
		  AND production_checksum IS NULL
		ORDER BY order_id, variant_id
	`, parsed.String())
	if err != nil {
		return nil, fmt.Errorf("metaldogs order_design_snapshots unfilled production: %w", err)
	}
	defer rows.Close()
	var out []domain.OrderDesignSnapshot
	for rows.Next() {
		s, ok, err := scanOrderDesignSnapshot(rows)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("metaldogs order_design_snapshots unfilled production: %w", err)
	}
	return out, nil
}

func (r *OrderDesignSnapshotRepo) FillProduction(ctx context.Context, orderID, variantID, assetID, checksum string) error {
	got, ok, err := r.Get(ctx, orderID, variantID)
	if err != nil {
		return err
	}
	if !ok {
		return ports.ErrSnapshotNotFound
	}
	next, err := got.FillProduction(assetID, checksum)
	if err != nil {
		return err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("metaldogs order_design_snapshots fill production begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockLiveAssetIDs(ctx, tx, []string{next.ProductionAssetID}); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE metaldogs_order_design_snapshots
		SET production_asset_id = $3, production_checksum = $4
		WHERE order_id = $1 AND variant_id = $2
		  AND production_asset_id IS NULL
		  AND production_checksum IS NULL
	`, orderID, variantID, next.ProductionAssetID, next.ProductionChecksum)
	if err != nil {
		return fmt.Errorf("metaldogs order_design_snapshots fill production: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return domain.ErrProductionAlreadySet
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("metaldogs order_design_snapshots fill production commit: %w", err)
	}
	return nil
}

func lockLiveSnapshotAssets(ctx context.Context, q dbSession, snapshots []domain.OrderDesignSnapshot) error {
	var ids []string
	for _, s := range snapshots {
		ids = append(ids, s.ArtworkAssetID)
		if s.ProductionAssetID != "" {
			ids = append(ids, s.ProductionAssetID)
		}
	}
	if err := lockLiveAssetIDs(ctx, q, ids); err != nil {
		var missing errAssetNotLive
		if errors.As(err, &missing) {
			for _, s := range snapshots {
				if assetIDMatches(s.ArtworkAssetID, missing.ID) || assetIDMatches(s.ProductionAssetID, missing.ID) {
					return snapshotDesignErr(s.DesignID, err)
				}
			}
		}
		return err
	}
	return nil
}

// FOR SHARE blocks retention's FOR UPDATE until this transaction commits.
func lockLiveAssetIDs(ctx context.Context, q dbSession, assetIDs []string) error {
	raw := uniqueStrings(assetIDs)
	for _, id := range raw {
		if _, ok := canonicalUUID(id); !ok {
			return errAssetNotLive{ID: id}
		}
	}
	ids := canonicalUUIDs(raw)
	if len(ids) == 0 {
		return nil
	}
	sort.Strings(ids)
	found, err := queryIDs(ctx, q, `
		SELECT id::text FROM metaldogs_assets
		WHERE id = ANY($1::uuid[]) AND deleted_at IS NULL
		ORDER BY id
		FOR SHARE
	`, ids)
	if err != nil {
		return fmt.Errorf("metaldogs snapshot: lock assets: %w", err)
	}
	have := make(map[string]struct{}, len(found))
	for _, id := range found {
		if canon, ok := canonicalUUID(id); ok {
			have[canon] = struct{}{}
		}
	}
	for _, id := range ids {
		if _, ok := have[id]; !ok {
			return errAssetNotLive{ID: id}
		}
	}
	return nil
}

type errAssetNotLive struct {
	ID string
}

func (e errAssetNotLive) Error() string {
	return fmt.Sprintf("metaldogs snapshot: asset %s missing or deleted", e.ID)
}

func assetIDMatches(id, missing string) bool {
	if id == "" || missing == "" {
		return false
	}
	canon, ok := canonicalUUID(id)
	want, ok2 := canonicalUUID(missing)
	return ok && ok2 && canon == want
}

func requireUUIDOrderID(orderID string) error {
	parsed, err := uuid.Parse(orderID)
	if err != nil || parsed.String() != strings.ToLower(orderID) {
		return ports.ErrInvalidOrderID
	}
	return nil
}

func scanOrderDesignSnapshot(row designScanner) (domain.OrderDesignSnapshot, bool, error) {
	var s domain.OrderDesignSnapshot
	var texts []byte
	var mockupAsset, thumbAsset, prodAsset, prodChecksum, tee sql.NullString
	err := row.Scan(
		&s.OrderID, &s.VariantID, &s.DesignID, &s.DesignVersionID, &s.SKU,
		&s.TemplateSlug, &s.TemplateVersion, &texts, &s.Provider, &s.Model, &s.PromptVersion,
		&s.ArtworkAssetID, &s.ArtworkChecksum, &mockupAsset, &thumbAsset,
		&prodAsset, &prodChecksum, &s.CreatedAt, &tee,
	)
	if err == sql.ErrNoRows {
		return domain.OrderDesignSnapshot{}, false, nil
	}
	if err != nil {
		return domain.OrderDesignSnapshot{}, false, fmt.Errorf("metaldogs order_design_snapshots scan: %w", err)
	}
	s.TeeColour = tee.String
	s.Texts = map[string]string{}
	if len(texts) > 0 {
		if err := json.Unmarshal(texts, &s.Texts); err != nil {
			return domain.OrderDesignSnapshot{}, false, fmt.Errorf("metaldogs order_design_snapshots texts: %w", err)
		}
	}
	if mockupAsset.Valid {
		s.MockupAssetID = mockupAsset.String
	}
	if thumbAsset.Valid {
		s.ThumbnailAssetID = thumbAsset.String
	}
	if prodAsset.Valid {
		s.ProductionAssetID = prodAsset.String
	}
	if prodChecksum.Valid {
		s.ProductionChecksum = prodChecksum.String
	}
	s.CreatedAt = s.CreatedAt.UTC()
	return s, true, nil
}
