package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/mail"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/SachinD6/upzo/internal/auth"
	"github.com/SachinD6/upzo/internal/model"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound   = errors.New("not found")
	ErrConflict   = errors.New("conflict")
	ErrValidation = errors.New("validation")
	ErrLastAdmin  = errors.New("cannot delete the last admin")
)

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrValidation, fmt.Sprintf(format, args...))
}

var nonSlugChars = regexp.MustCompile(`[^a-z0-9]+`)

var customDomainRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)

func normalizeDomainTarget(raw string) (string, error) {
	d := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(raw), "."))
	if d == "" || len(d) > 253 || !customDomainRe.MatchString(d) || !strings.Contains(d, ".") {
		return "", invalidf("invalid domain target %q", raw)
	}
	return d, nil
}

func normalizeCustomDomain(raw string) (string, error) {
	d := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), ".")
	if d == "" {
		return "", nil
	}
	if len(d) > 253 || !customDomainRe.MatchString(d) {
		return "", invalidf("invalid custom domain %q", raw)
	}
	return d, nil
}

// Store provides PostgreSQL-backed persistence for the Upzo control plane.
type Store struct {
	pool *pgxpool.Pool
}

// New creates a new Store backed by the given pgxpool.Pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Pool exposes the underlying connection pool for background workers.
func (s *Store) Pool() *pgxpool.Pool {
	return s.pool
}

// Ping verifies database connectivity.
func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// APIKey represents API key metadata returned to dashboard users (never includes raw key or hash).
type APIKey struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	Prefix    string     `json:"prefix"`
	UserID    uuid.UUID  `json:"-"`
	LastUsed  *time.Time `json:"last_used"`
	CreatedAt time.Time  `json:"created_at"`
}

// UserWithHash is used internally during login verification.
type UserWithHash struct {
	model.User
	PasswordHash      string
	TOTPSecret        string `json:"-"`
	TOTPPendingSecret string `json:"-"`
	TOTPLastStep      int64  `json:"-"`
}

// MonitorFilter defines query filters for listing monitors.
type MonitorFilter struct {
	Status string
	Tag    string
	Query  string
}

// MonitorDetail bundles full detail view data for a single monitor.
type MonitorDetail struct {
	Monitor       model.Monitor       `json:"monitor"`
	Regions       []model.RegionState `json:"regions"`
	Bars          []model.DailyBar    `json:"bars"`
	Rollups       []model.RollupPoint `json:"rollups"`
	RecentResults []model.CheckResult `json:"recent_results"`
	Incidents     []model.Incident    `json:"incidents"`
}

// OverviewResponse bundles KPI stats, recent incidents, and slowest monitors.
type OverviewResponse struct {
	model.OverviewStats
	RecentIncidents []model.Incident `json:"recent_incidents"`
	SlowestMonitors []model.Monitor  `json:"slowest_monitors"`
}

// StatusPageInput is used to create or update a status page including its groups & monitors.
type StatusPageInput struct {
	Slug         string                 `json:"slug"`
	Title        string                 `json:"title"`
	Description  string                 `json:"description"`
	CustomDomain *string                `json:"custom_domain"`
	LogoURL      string                 `json:"logo_url"`
	AccentColor  string                 `json:"accent_color"`
	Theme        string                 `json:"theme"`
	IsPublic     *bool                  `json:"is_public"`
	Password     *string                `json:"password"`
	ShowLatency  *bool                  `json:"show_latency"`
	Groups       []StatusPageGroupInput `json:"groups"`
}

// StatusPageGroupInput defines a group and its ordered monitor entries.
type StatusPageGroupInput struct {
	Name     string                   `json:"name"`
	Position int                      `json:"position"`
	Items    []StatusPageMonitorInput `json:"items"`
}

// StatusPageMonitorInput attaches a monitor to a status page group.
type StatusPageMonitorInput struct {
	MonitorID   uuid.UUID `json:"monitor_id"`
	DisplayName string    `json:"display_name"`
	Position    int       `json:"position"`
}

// BadgeData holds minimal fields needed to render an SVG uptime badge.
type BadgeData struct {
	Slug      string
	Name      string
	Status    model.MonitorStatus
	Uptime30d float64
}

// Slugify converts an arbitrary display name into a URL-safe slug.
func Slugify(input string) string {
	s := strings.ToLower(strings.TrimSpace(input))
	s = nonSlugChars.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "item-" + uuid.NewString()[:8]
	}
	return s
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if isUniqueViolation(err) {
		return ErrConflict
	}
	return err
}

// ---------------------------------------------------------------------------
// Users & Auth
// ---------------------------------------------------------------------------

func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var count int
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&count)
	return count, err
}

const setupAdvisoryLockID int64 = 7283910423

// SetupAdmin atomically creates the first admin user under a transaction-scoped
// advisory lock so concurrent setup requests cannot create multiple admins.
func (s *Store) SetupAdmin(ctx context.Context, email, name, passwordHash string) (model.User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.User{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, setupAdvisoryLockID); err != nil {
		return model.User{}, err
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return model.User{}, err
	}
	if count > 0 {
		return model.User{}, ErrConflict
	}

	var u model.User
	err = tx.QueryRow(ctx, `
		INSERT INTO users (email, name, password_hash, role)
		VALUES (LOWER($1), $2, $3, 'admin')
		RETURNING id, email, name, role, totp_enabled, created_at
	`, strings.TrimSpace(email), strings.TrimSpace(name), passwordHash).
		Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.TOTPEnabled, &u.CreatedAt)
	if err != nil {
		return model.User{}, mapErr(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return model.User{}, err
	}
	return u, nil
}

func (s *Store) CreateUser(ctx context.Context, email, name, passwordHash, role string) (model.User, error) {
	if role == "" {
		role = "member"
	}
	switch role {
	case "admin", "member", "viewer":
	default:
		return model.User{}, invalidf("invalid role %q", role)
	}
	var u model.User
	err := s.pool.QueryRow(ctx, `
		INSERT INTO users (email, name, password_hash, role)
		VALUES (LOWER($1), $2, $3, $4)
		RETURNING id, email, name, role, totp_enabled, created_at
	`, strings.TrimSpace(email), strings.TrimSpace(name), passwordHash, role).
		Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.TOTPEnabled, &u.CreatedAt)
	if err != nil {
		return model.User{}, mapErr(err)
	}
	return u, nil
}

func (s *Store) ListUsers(ctx context.Context) ([]model.User, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, email, name, role, totp_enabled, created_at
		FROM users ORDER BY created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := make([]model.User, 0)
	for rows.Next() {
		var u model.User
		if err := rows.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.TOTPEnabled, &u.CreatedAt); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

func (s *Store) DeleteUser(ctx context.Context, id uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var role string
	err = tx.QueryRow(ctx, `SELECT role FROM users WHERE id = $1 FOR UPDATE`, id).Scan(&role)
	if err != nil {
		return mapErr(err)
	}
	if role == "admin" {
		// Lock all admin rows in stable order so concurrent DeleteUser calls
		// for different admins cannot both observe COUNT(*) == 2 and delete both.
		rows, err := tx.Query(ctx, `SELECT id FROM users WHERE role = 'admin' ORDER BY id FOR UPDATE`)
		if err != nil {
			return err
		}
		admins := 0
		for rows.Next() {
			var adminID uuid.UUID
			if err := rows.Scan(&adminID); err != nil {
				rows.Close()
				return err
			}
			admins++
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if admins <= 1 {
			return ErrLastAdmin
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) GetUserAuthByID(ctx context.Context, id uuid.UUID) (UserWithHash, error) {
	var u UserWithHash
	err := s.pool.QueryRow(ctx, `
		SELECT id, email, name, role, totp_enabled, password_hash, totp_secret, totp_pending_secret, totp_last_step, created_at
		FROM users WHERE id = $1
	`, id).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.TOTPEnabled, &u.PasswordHash, &u.TOTPSecret, &u.TOTPPendingSecret, &u.TOTPLastStep, &u.CreatedAt)
	if err != nil {
		return UserWithHash{}, mapErr(err)
	}
	return u, nil
}

func (s *Store) SetTOTPPendingSecret(ctx context.Context, userID uuid.UUID, secret string) error {
	ct, err := s.pool.Exec(ctx, `UPDATE users SET totp_pending_secret = $2 WHERE id = $1`, userID, secret)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) EnableTOTP(ctx context.Context, userID uuid.UUID, initialStep int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	ct, err := tx.Exec(ctx, `
		UPDATE users
		SET totp_enabled = true, totp_secret = totp_pending_secret, totp_pending_secret = '', totp_last_step = $2
		WHERE id = $1 AND totp_pending_secret <> ''
	`, userID, initialStep)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `DELETE FROM two_fa_pending_logins WHERE user_id = $1`, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) DisableTOTP(ctx context.Context, userID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE users SET totp_enabled = false, totp_secret = '', totp_pending_secret = '', totp_last_step = 0
		WHERE id = $1
	`, userID)
	return err
}

// ConsumeTOTPStep atomically records step if it is strictly greater than the
// previously accepted step, preventing TOTP code replay within the drift window.
func (s *Store) ConsumeTOTPStep(ctx context.Context, userID uuid.UUID, step int64) (bool, error) {
	ct, err := s.pool.Exec(ctx, `
		UPDATE users SET totp_last_step = $2
		WHERE id = $1 AND totp_last_step < $2
	`, userID, step)
	if err != nil {
		return false, err
	}
	return ct.RowsAffected() == 1, nil
}

func (s *Store) CreatePendingLogin(ctx context.Context, tokenHash []byte, userID uuid.UUID, expiresAt time.Time) error {
	// Opportunistically prune expired pending login rows.
	_, _ = s.pool.Exec(ctx, `DELETE FROM two_fa_pending_logins WHERE expires_at <= now()`)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO two_fa_pending_logins (token_hash, user_id, expires_at)
		VALUES ($1, $2, $3)
	`, tokenHash, userID, expiresAt.UTC())
	return err
}

func (s *Store) GetPendingLoginUser(ctx context.Context, tokenHash []byte) (UserWithHash, error) {
	var u UserWithHash
	err := s.pool.QueryRow(ctx, `
		SELECT u.id, u.email, u.name, u.role, u.totp_enabled, u.password_hash, u.totp_secret, u.totp_pending_secret, u.totp_last_step, u.created_at
		FROM two_fa_pending_logins p
		JOIN users u ON u.id = p.user_id
		WHERE p.token_hash = $1 AND p.expires_at > now() AND p.attempts < 5
	`, tokenHash).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.TOTPEnabled, &u.PasswordHash, &u.TOTPSecret, &u.TOTPPendingSecret, &u.TOTPLastStep, &u.CreatedAt)
	if err != nil {
		return UserWithHash{}, mapErr(err)
	}
	return u, nil
}

// RecordFailedPendingLogin increments the failure counter and deletes the
// pending login once maxAttempts is reached.
func (s *Store) RecordFailedPendingLogin(ctx context.Context, tokenHash []byte, maxAttempts int) error {
	if maxAttempts <= 0 {
		maxAttempts = 5
	}
	var attempts int
	err := s.pool.QueryRow(ctx, `
		UPDATE two_fa_pending_logins
		SET attempts = attempts + 1
		WHERE token_hash = $1
		RETURNING attempts
	`, tokenHash).Scan(&attempts)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	if attempts >= maxAttempts {
		_, _ = s.pool.Exec(ctx, `DELETE FROM two_fa_pending_logins WHERE token_hash = $1`, tokenHash)
	}
	return nil
}

// ConsumePendingLogin atomically deletes the pending login token and advances
// totp_last_step in one transaction so concurrent requests cannot reuse a token
// or replay a code.
func (s *Store) ConsumePendingLogin(ctx context.Context, tokenHash []byte, userID uuid.UUID, step int64) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var deletedUser uuid.UUID
	err = tx.QueryRow(ctx, `
		DELETE FROM two_fa_pending_logins
		WHERE token_hash = $1 AND user_id = $2 AND expires_at > now() AND attempts < 5
		RETURNING user_id
	`, tokenHash, userID).Scan(&deletedUser)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	ct, err := tx.Exec(ctx, `
		UPDATE users SET totp_last_step = $2
		WHERE id = $1 AND totp_last_step < $2
	`, userID, step)
	if err != nil {
		return false, err
	}
	if ct.RowsAffected() == 0 {
		return false, nil
	}
	_, _ = tx.Exec(ctx, `DELETE FROM two_fa_pending_logins WHERE user_id = $1`, userID)
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) DeletePendingLoginsForUser(ctx context.Context, userID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM two_fa_pending_logins WHERE user_id = $1`, userID)
	return err
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (UserWithHash, error) {
	var u UserWithHash
	err := s.pool.QueryRow(ctx, `
		SELECT id, email, name, role, totp_enabled, password_hash, totp_secret, totp_pending_secret, totp_last_step, created_at
		FROM users
		WHERE email = LOWER($1)
	`, strings.TrimSpace(email)).
		Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.TOTPEnabled, &u.PasswordHash, &u.TOTPSecret, &u.TOTPPendingSecret, &u.TOTPLastStep, &u.CreatedAt)
	if err != nil {
		return UserWithHash{}, mapErr(err)
	}
	return u, nil
}

func (s *Store) GetUserByID(ctx context.Context, id uuid.UUID) (model.User, error) {
	var u model.User
	err := s.pool.QueryRow(ctx, `
		SELECT id, email, name, role, totp_enabled, created_at
		FROM users WHERE id = $1
	`, id).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.TOTPEnabled, &u.CreatedAt)
	if err != nil {
		return model.User{}, mapErr(err)
	}
	return u, nil
}

func (s *Store) CreateSession(ctx context.Context, tokenHash []byte, userID uuid.UUID, expiresAt time.Time) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO sessions (token_hash, user_id, expires_at)
		VALUES ($1, $2, $3)
	`, tokenHash, userID, expiresAt.UTC())
	return err
}

func (s *Store) GetUserBySessionHash(ctx context.Context, tokenHash []byte) (model.User, error) {
	var u model.User
	err := s.pool.QueryRow(ctx, `
		SELECT u.id, u.email, u.name, u.role, u.totp_enabled, u.created_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now()
	`, tokenHash).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.TOTPEnabled, &u.CreatedAt)
	if err != nil {
		return model.User{}, mapErr(err)
	}
	return u, nil
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}

// ---------------------------------------------------------------------------
// API Keys
// ---------------------------------------------------------------------------

func (s *Store) ListAPIKeys(ctx context.Context) ([]APIKey, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, prefix, user_id, last_used, created_at
		FROM api_keys
		ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	keys := make([]APIKey, 0)
	for rows.Next() {
		var k APIKey
		if err := rows.Scan(&k.ID, &k.Name, &k.Prefix, &k.UserID, &k.LastUsed, &k.CreatedAt); err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	return keys, rows.Err()
}

func (s *Store) CreateAPIKey(ctx context.Context, userID uuid.UUID, name, prefix string, keyHash []byte) (APIKey, error) {
	var k APIKey
	err := s.pool.QueryRow(ctx, `
		INSERT INTO api_keys (name, prefix, key_hash, user_id)
		VALUES ($1, $2, $3, $4)
		RETURNING id, name, prefix, user_id, last_used, created_at
	`, strings.TrimSpace(name), prefix, keyHash, userID).
		Scan(&k.ID, &k.Name, &k.Prefix, &k.UserID, &k.LastUsed, &k.CreatedAt)
	if err != nil {
		return APIKey{}, mapErr(err)
	}
	return k, nil
}

func (s *Store) VerifyAPIKey(ctx context.Context, keyHash []byte) (model.User, error) {
	var u model.User
	var keyID uuid.UUID
	err := s.pool.QueryRow(ctx, `
		SELECT k.id, u.id, u.email, u.name, u.role, u.totp_enabled, u.created_at
		FROM api_keys k
		JOIN users u ON u.id = k.user_id
		WHERE k.key_hash = $1
	`, keyHash).Scan(&keyID, &u.ID, &u.Email, &u.Name, &u.Role, &u.TOTPEnabled, &u.CreatedAt)
	if err != nil {
		return model.User{}, mapErr(err)
	}
	// Best-effort touch last_used without blocking auth latency on errors.
	_, _ = s.pool.Exec(ctx, `UPDATE api_keys SET last_used = now() WHERE id = $1`, keyID)
	return u, nil
}

func (s *Store) DeleteAPIKey(ctx context.Context, id uuid.UUID) error {
	ct, err := s.pool.Exec(ctx, `DELETE FROM api_keys WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------------------------------------------------------------------
// Probes
// ---------------------------------------------------------------------------

func (s *Store) ListProbes(ctx context.Context) ([]model.ProbeNode, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, region, is_private, version, last_seen_at,
		       COALESCE(last_seen_at > now() - INTERVAL '2 minutes', false) AS online,
		       metadata, created_at
		FROM probes
		ORDER BY region ASC, name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	probes := make([]model.ProbeNode, 0)
	for rows.Next() {
		var p model.ProbeNode
		if err := rows.Scan(&p.ID, &p.Name, &p.Region, &p.IsPrivate, &p.Version, &p.LastSeenAt, &p.Online, &p.Metadata, &p.CreatedAt); err != nil {
			return nil, err
		}
		if len(p.Metadata) == 0 {
			p.Metadata = json.RawMessage("{}")
		}
		probes = append(probes, p)
	}
	return probes, rows.Err()
}

func (s *Store) CreateProbe(ctx context.Context, name, region string, isPrivate bool, tokenHash []byte) (model.ProbeNode, error) {
	if region == "" {
		region = "default"
	}
	var p model.ProbeNode
	err := s.pool.QueryRow(ctx, `
		INSERT INTO probes (name, region, is_private, token_hash)
		VALUES ($1, $2, $3, $4)
		RETURNING id, name, region, is_private, version, last_seen_at, false, metadata, created_at
	`, strings.TrimSpace(name), strings.TrimSpace(region), isPrivate, tokenHash).
		Scan(&p.ID, &p.Name, &p.Region, &p.IsPrivate, &p.Version, &p.LastSeenAt, &p.Online, &p.Metadata, &p.CreatedAt)
	if err != nil {
		return model.ProbeNode{}, mapErr(err)
	}
	if len(p.Metadata) == 0 {
		p.Metadata = json.RawMessage("{}")
	}
	return p, nil
}

func (s *Store) TouchProbe(ctx context.Context, name, region, version string) error {
	if region == "" {
		region = "default"
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO probes (name, region, version, last_seen_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (name) DO UPDATE SET
			region = EXCLUDED.region,
			version = CASE WHEN EXCLUDED.version <> '' THEN EXCLUDED.version ELSE probes.version END,
			last_seen_at = now()
	`, name, region, version)
	return err
}

func (s *Store) DeleteProbe(ctx context.Context, id uuid.UUID) error {
	ct, err := s.pool.Exec(ctx, `DELETE FROM probes WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GetProbeByTokenHash resolves an authenticated probe node by token hash.
func (s *Store) GetProbeByTokenHash(ctx context.Context, hash []byte) (model.ProbeNode, error) {
	var p model.ProbeNode
	var online bool
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, region, is_private, version, last_seen_at,
		       COALESCE(last_seen_at > now() - INTERVAL '2 minutes', false),
		       metadata, created_at
		FROM probes WHERE token_hash = $1
	`, hash).Scan(&p.ID, &p.Name, &p.Region, &p.IsPrivate, &p.Version, &p.LastSeenAt, &online, &p.Metadata, &p.CreatedAt)
	if err != nil {
		return model.ProbeNode{}, mapErr(err)
	}
	p.Online = online
	if len(p.Metadata) == 0 {
		p.Metadata = json.RawMessage("{}")
	}
	return p, nil
}

// TouchProbeByID refreshes a probe's last-seen timestamp and version.
func (s *Store) TouchProbeByID(ctx context.Context, id uuid.UUID, version string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE probes
		SET last_seen_at = now(),
		    version = CASE WHEN $2 <> '' THEN $2 ELSE version END
		WHERE id = $1
	`, id, strings.TrimSpace(version))
	return err
}

// ---------------------------------------------------------------------------
// Monitors
// ---------------------------------------------------------------------------

const monitorSelectCols = `
	m.id, m.slug, m.name, m.type, m.target, m.method, m.headers, m.body,
	m.interval_seconds, m.timeout_ms, m.assertions, m.regions,
	m.quorum_threshold, m.failure_threshold, m.recovery_threshold,
	m.follow_redirects, m.verify_tls, m.dns_record_type, m.dns_expected,
	m.tls_warn_days, m.heartbeat_grace_seconds, m.heartbeat_token, m.tags, m.status, m.paused,
	m.consecutive_failures, m.consecutive_successes,
	m.last_checked_at, m.last_latency_ms, m.last_error, m.last_tls_expiry,
	m.next_run_at, m.created_at, m.updated_at
`

func scanMonitor(row pgx.Row) (model.Monitor, error) {
	var m model.Monitor
	var headersRaw, assertionsRaw []byte
	var mType, mStatus string
	err := row.Scan(
		&m.ID, &m.Slug, &m.Name, &mType, &m.Target, &m.Method, &headersRaw, &m.Body,
		&m.IntervalSeconds, &m.TimeoutMs, &assertionsRaw, &m.Regions,
		&m.QuorumThreshold, &m.FailureThreshold, &m.RecoveryThreshold,
		&m.FollowRedirects, &m.VerifyTLS, &m.DNSRecordType, &m.DNSExpected,
		&m.TLSWarnDays, &m.HeartbeatGraceSeconds, &m.HeartbeatToken, &m.Tags, &mStatus, &m.Paused,
		&m.ConsecutiveFailures, &m.ConsecutiveSuccesses,
		&m.LastCheckedAt, &m.LastLatencyMs, &m.LastError, &m.LastTLSExpiry,
		&m.NextRunAt, &m.CreatedAt, &m.UpdatedAt,
	)
	if err != nil {
		return model.Monitor{}, err
	}
	m.Type = model.MonitorType(mType)
	m.Status = model.MonitorStatus(mStatus)
	m.Headers = map[string]string{}
	if len(headersRaw) > 0 {
		_ = json.Unmarshal(headersRaw, &m.Headers)
	}
	if len(assertionsRaw) > 0 {
		_ = json.Unmarshal(assertionsRaw, &m.Assertions)
	}
	if m.Regions == nil {
		m.Regions = []string{"default"}
	}
	if m.Tags == nil {
		m.Tags = []string{}
	}
	return m, nil
}

func normalizeMonitorDefaults(m *model.Monitor) error {
	if err := normalizeMonitorIdentity(m); err != nil {
		return err
	}
	if err := normalizeMonitorTarget(m); err != nil {
		return err
	}
	if err := normalizeMonitorTiming(m); err != nil {
		return err
	}
	normalizeMonitorThresholds(m)
	return ensureHeartbeatToken(m)
}

func normalizeMonitorIdentity(m *model.Monitor) error {
	m.Name = strings.TrimSpace(m.Name)
	if m.Name == "" {
		return invalidf("monitor name is required")
	}
	if m.Slug == "" {
		m.Slug = Slugify(m.Name)
	} else {
		m.Slug = Slugify(m.Slug)
	}
	if m.Type == "" {
		m.Type = model.MonitorHTTP
	}
	switch m.Type {
	case model.MonitorHTTP, model.MonitorTCP, model.MonitorDNS, model.MonitorTLS, model.MonitorHeartbeat, model.MonitorPing, model.MonitorDomain:
		return nil
	default:
		return invalidf("invalid monitor type %q", m.Type)
	}
}

func normalizeMonitorTarget(m *model.Monitor) error {
	m.Target = strings.TrimSpace(m.Target)
	if m.Type != model.MonitorHeartbeat && m.Target == "" {
		return invalidf("monitor target is required")
	}
	if m.Type == model.MonitorHeartbeat && m.Target == "" {
		m.Target = "heartbeat://" + m.Slug
	}
	if m.Type != model.MonitorDomain {
		return nil
	}
	domain, err := normalizeDomainTarget(m.Target)
	if err != nil {
		return err
	}
	m.Target = domain
	return nil
}

func normalizeMonitorTiming(m *model.Monitor) error {
	if m.Method == "" {
		m.Method = "GET"
	}
	m.Method = strings.ToUpper(m.Method)
	if m.Headers == nil {
		m.Headers = map[string]string{}
	}
	if m.IntervalSeconds == 0 {
		m.IntervalSeconds = 60
	}
	if m.IntervalSeconds < 5 {
		return invalidf("interval_seconds must be >= 5")
	}
	if m.TimeoutMs == 0 {
		m.TimeoutMs = 10000
	}
	if m.TimeoutMs < 500 || m.TimeoutMs > 60000 {
		return invalidf("timeout_ms must be between 500 and 60000")
	}
	if m.HeartbeatGraceSeconds < 0 {
		return invalidf("heartbeat_grace_seconds must be >= 0")
	}
	return nil
}

func normalizeMonitorThresholds(m *model.Monitor) {
	if m.Type == model.MonitorHTTP && len(m.Assertions.StatusCodes) == 0 {
		m.Assertions.StatusCodes = []int{200}
	}
	if len(m.Regions) == 0 {
		m.Regions = []string{"default"}
	}
	if m.QuorumThreshold < 1 {
		m.QuorumThreshold = 1
	}
	if m.QuorumThreshold > len(m.Regions) {
		m.QuorumThreshold = len(m.Regions)
	}
	if m.FailureThreshold < 1 {
		m.FailureThreshold = 2
	}
	if m.RecoveryThreshold < 1 {
		m.RecoveryThreshold = 2
	}
	if m.DNSRecordType == "" {
		m.DNSRecordType = "A"
	}
	if m.TLSWarnDays <= 0 {
		m.TLSWarnDays = 14
	}
	if m.Tags == nil {
		m.Tags = []string{}
	}
}

func ensureHeartbeatToken(m *model.Monitor) error {
	if m.Type != model.MonitorHeartbeat || (m.HeartbeatToken != nil && *m.HeartbeatToken != "") {
		return nil
	}
	tok, err := auth.GenerateHeartbeatToken()
	if err != nil {
		return err
	}
	m.HeartbeatToken = &tok
	return nil
}

func (s *Store) ListMonitors(ctx context.Context, f MonitorFilter) ([]model.Monitor, error) {
	var conds []string
	var args []any
	idx := 1

	if st := strings.TrimSpace(f.Status); st != "" {
		conds = append(conds, fmt.Sprintf("m.status = $%d", idx))
		args = append(args, st)
		idx++
	}
	if tag := strings.TrimSpace(f.Tag); tag != "" {
		conds = append(conds, fmt.Sprintf("$%d = ANY(m.tags)", idx))
		args = append(args, tag)
		idx++
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		conds = append(conds, fmt.Sprintf("(m.name ILIKE $%d OR m.target ILIKE $%d OR m.slug ILIKE $%d)", idx, idx, idx))
		args = append(args, "%"+q+"%")
		idx++
	}

	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	query := fmt.Sprintf(`
		SELECT %s,
		       COALESCE(u24.pct, 0) AS uptime_24h,
		       COALESCE(u30.pct, 0) AS uptime_30d
		FROM monitors m
		LEFT JOIN (
			SELECT monitor_id,
			       CASE WHEN SUM(total_checks) > 0
			            THEN ROUND((SUM(ok_checks)::numeric / SUM(total_checks)::numeric) * 100, 2)::float8
			            ELSE 0 END AS pct
			FROM monitor_hourly_rollups
			WHERE bucket >= now() - INTERVAL '24 hours'
			GROUP BY monitor_id
		) u24 ON u24.monitor_id = m.id
		LEFT JOIN (
			SELECT monitor_id,
			       CASE WHEN SUM(total_checks) > 0
			            THEN ROUND((SUM(ok_checks)::numeric / SUM(total_checks)::numeric) * 100, 2)::float8
			            ELSE 0 END AS pct
			FROM monitor_hourly_rollups
			WHERE bucket >= now() - INTERVAL '30 days'
			GROUP BY monitor_id
		) u30 ON u30.monitor_id = m.id
		%s
		ORDER BY m.created_at ASC
	`, monitorSelectCols, where)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	monitors := make([]model.Monitor, 0)
	for rows.Next() {
		var m model.Monitor
		var headersRaw, assertionsRaw []byte
		var mType, mStatus string
		if err := rows.Scan(
			&m.ID, &m.Slug, &m.Name, &mType, &m.Target, &m.Method, &headersRaw, &m.Body,
			&m.IntervalSeconds, &m.TimeoutMs, &assertionsRaw, &m.Regions,
			&m.QuorumThreshold, &m.FailureThreshold, &m.RecoveryThreshold,
			&m.FollowRedirects, &m.VerifyTLS, &m.DNSRecordType, &m.DNSExpected,
			&m.TLSWarnDays, &m.HeartbeatGraceSeconds, &m.HeartbeatToken, &m.Tags, &mStatus, &m.Paused,
			&m.ConsecutiveFailures, &m.ConsecutiveSuccesses,
			&m.LastCheckedAt, &m.LastLatencyMs, &m.LastError, &m.LastTLSExpiry,
			&m.NextRunAt, &m.CreatedAt, &m.UpdatedAt,
			&m.Uptime24h, &m.Uptime30d,
		); err != nil {
			return nil, err
		}
		m.Type = model.MonitorType(mType)
		m.Status = model.MonitorStatus(mStatus)
		m.Headers = map[string]string{}
		if len(headersRaw) > 0 {
			_ = json.Unmarshal(headersRaw, &m.Headers)
		}
		if len(assertionsRaw) > 0 {
			_ = json.Unmarshal(assertionsRaw, &m.Assertions)
		}
		if m.Regions == nil {
			m.Regions = []string{"default"}
		}
		if m.Tags == nil {
			m.Tags = []string{}
		}
		monitors = append(monitors, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := s.attachMonitorChannelIDs(ctx, monitors); err != nil {
		return nil, err
	}
	return monitors, nil
}

func (s *Store) attachMonitorChannelIDs(ctx context.Context, monitors []model.Monitor) error {
	if len(monitors) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(monitors))
	byID := make(map[uuid.UUID]int, len(monitors))
	for i, m := range monitors {
		ids[i] = m.ID
		byID[m.ID] = i
	}
	rows, err := s.pool.Query(ctx, `
		SELECT monitor_id, channel_id FROM monitor_channels
		WHERE monitor_id = ANY($1)
	`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var mid, cid uuid.UUID
		if err := rows.Scan(&mid, &cid); err != nil {
			return err
		}
		if idx, ok := byID[mid]; ok {
			monitors[idx].ChannelIDs = append(monitors[idx].ChannelIDs, cid)
		}
	}
	return rows.Err()
}

func (s *Store) GetMonitor(ctx context.Context, id uuid.UUID) (model.Monitor, error) {
	query := fmt.Sprintf(`
		SELECT %s,
		       COALESCE((SELECT CASE WHEN SUM(total_checks) > 0 THEN ROUND((SUM(ok_checks)::numeric / SUM(total_checks)::numeric)*100, 2)::float8 ELSE 0 END
		                 FROM monitor_hourly_rollups WHERE monitor_id = m.id AND bucket >= now() - INTERVAL '24 hours'), 0),
		       COALESCE((SELECT CASE WHEN SUM(total_checks) > 0 THEN ROUND((SUM(ok_checks)::numeric / SUM(total_checks)::numeric)*100, 2)::float8 ELSE 0 END
		                 FROM monitor_hourly_rollups WHERE monitor_id = m.id AND bucket >= now() - INTERVAL '30 days'), 0)
		FROM monitors m
		WHERE m.id = $1
	`, monitorSelectCols)

	var m model.Monitor
	var headersRaw, assertionsRaw []byte
	var mType, mStatus string
	err := s.pool.QueryRow(ctx, query, id).Scan(
		&m.ID, &m.Slug, &m.Name, &mType, &m.Target, &m.Method, &headersRaw, &m.Body,
		&m.IntervalSeconds, &m.TimeoutMs, &assertionsRaw, &m.Regions,
		&m.QuorumThreshold, &m.FailureThreshold, &m.RecoveryThreshold,
		&m.FollowRedirects, &m.VerifyTLS, &m.DNSRecordType, &m.DNSExpected,
		&m.TLSWarnDays, &m.HeartbeatGraceSeconds, &m.HeartbeatToken, &m.Tags, &mStatus, &m.Paused,
		&m.ConsecutiveFailures, &m.ConsecutiveSuccesses,
		&m.LastCheckedAt, &m.LastLatencyMs, &m.LastError, &m.LastTLSExpiry,
		&m.NextRunAt, &m.CreatedAt, &m.UpdatedAt,
		&m.Uptime24h, &m.Uptime30d,
	)
	if err != nil {
		return model.Monitor{}, mapErr(err)
	}
	m.Type = model.MonitorType(mType)
	m.Status = model.MonitorStatus(mStatus)
	m.Headers = map[string]string{}
	if len(headersRaw) > 0 {
		_ = json.Unmarshal(headersRaw, &m.Headers)
	}
	if len(assertionsRaw) > 0 {
		_ = json.Unmarshal(assertionsRaw, &m.Assertions)
	}
	if m.Regions == nil {
		m.Regions = []string{"default"}
	}
	if m.Tags == nil {
		m.Tags = []string{}
	}

	rows, err := s.pool.Query(ctx, `SELECT channel_id FROM monitor_channels WHERE monitor_id = $1`, m.ID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var cid uuid.UUID
			if scanErr := rows.Scan(&cid); scanErr == nil {
				m.ChannelIDs = append(m.ChannelIDs, cid)
			}
		}
	}
	return m, nil
}

func (s *Store) GetMonitorBySlug(ctx context.Context, slug string) (model.Monitor, error) {
	var id uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT id FROM monitors WHERE slug = $1`, slug).Scan(&id)
	if err != nil {
		return model.Monitor{}, mapErr(err)
	}
	return s.GetMonitor(ctx, id)
}

func (s *Store) GetBadgeData(ctx context.Context, slug string) (BadgeData, error) {
	var b BadgeData
	var status string
	err := s.pool.QueryRow(ctx, `
		SELECT m.slug, m.name, m.status,
		       COALESCE((SELECT CASE WHEN SUM(total_checks) > 0
		                             THEN ROUND((SUM(ok_checks)::numeric / SUM(total_checks)::numeric)*100, 2)::float8
		                             ELSE 0 END
		                 FROM monitor_hourly_rollups
		                 WHERE monitor_id = m.id AND bucket >= now() - INTERVAL '30 days'), 0)
		FROM monitors m
		WHERE m.slug = $1
	`, slug).Scan(&b.Slug, &b.Name, &status, &b.Uptime30d)
	if err != nil {
		return BadgeData{}, mapErr(err)
	}
	b.Status = model.MonitorStatus(status)
	return b, nil
}

func (s *Store) CreateMonitor(ctx context.Context, input model.Monitor) (model.Monitor, error) {
	if err := normalizeMonitorDefaults(&input); err != nil {
		return model.Monitor{}, err
	}
	headersJSON, _ := json.Marshal(input.Headers)
	assertionsJSON, _ := json.Marshal(input.Assertions)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Monitor{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	status := model.StatusUnknown
	if input.Paused {
		status = model.StatusPaused
	}

	query := fmt.Sprintf(`
		INSERT INTO monitors (
			slug, name, type, target, method, headers, body,
			interval_seconds, timeout_ms, assertions, regions,
			quorum_threshold, failure_threshold, recovery_threshold,
			follow_redirects, verify_tls, dns_record_type, dns_expected,
			tls_warn_days, heartbeat_grace_seconds, heartbeat_token, tags, status, paused, next_run_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7,
			$8, $9, $10, $11,
			$12, $13, $14,
			$15, $16, $17, $18,
			$19, $20, $21, $22, $23, $24, now()
		)
		RETURNING %s
	`, strings.ReplaceAll(monitorSelectCols, "m.", ""))

	created, err := scanMonitor(tx.QueryRow(ctx, query,
		input.Slug, input.Name, string(input.Type), input.Target, input.Method, headersJSON, input.Body,
		input.IntervalSeconds, input.TimeoutMs, assertionsJSON, input.Regions,
		input.QuorumThreshold, input.FailureThreshold, input.RecoveryThreshold,
		input.FollowRedirects, input.VerifyTLS, input.DNSRecordType, input.DNSExpected,
		input.TLSWarnDays, input.HeartbeatGraceSeconds, input.HeartbeatToken, input.Tags, string(status), input.Paused,
	))
	if err != nil {
		return model.Monitor{}, mapErr(err)
	}

	for _, cid := range input.ChannelIDs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO monitor_channels (monitor_id, channel_id)
			VALUES ($1, $2) ON CONFLICT DO NOTHING
		`, created.ID, cid); err != nil {
			return model.Monitor{}, err
		}
	}
	created.ChannelIDs = input.ChannelIDs

	if err := tx.Commit(ctx); err != nil {
		return model.Monitor{}, err
	}
	return created, nil
}

func (s *Store) UpdateMonitor(ctx context.Context, id uuid.UUID, input model.Monitor) (model.Monitor, error) {
	existing, err := s.GetMonitor(ctx, id)
	if err != nil {
		return model.Monitor{}, err
	}
	if input.Slug == "" {
		input.Slug = existing.Slug
	}
	if input.HeartbeatToken == nil {
		input.HeartbeatToken = existing.HeartbeatToken
	}
	if err := normalizeMonitorDefaults(&input); err != nil {
		return model.Monitor{}, err
	}
	headersJSON, _ := json.Marshal(input.Headers)
	assertionsJSON, _ := json.Marshal(input.Assertions)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Monitor{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	newStatus := existing.Status
	if input.Paused {
		newStatus = model.StatusPaused
	} else if existing.Paused {
		newStatus = model.StatusUnknown
	}

	query := fmt.Sprintf(`
		UPDATE monitors SET
			slug = $2, name = $3, type = $4, target = $5, method = $6, headers = $7, body = $8,
			interval_seconds = $9, timeout_ms = $10, assertions = $11, regions = $12,
			quorum_threshold = $13, failure_threshold = $14, recovery_threshold = $15,
			follow_redirects = $16, verify_tls = $17, dns_record_type = $18, dns_expected = $19,
			tls_warn_days = $20, heartbeat_grace_seconds = $21, heartbeat_token = $22, tags = $23, paused = $24, status = $25,
			next_run_at = CASE WHEN $24 THEN next_run_at ELSE now() END,
			updated_at = now()
		WHERE id = $1
		RETURNING %s
	`, strings.ReplaceAll(monitorSelectCols, "m.", ""))

	updated, err := scanMonitor(tx.QueryRow(ctx, query,
		id, input.Slug, input.Name, string(input.Type), input.Target, input.Method, headersJSON, input.Body,
		input.IntervalSeconds, input.TimeoutMs, assertionsJSON, input.Regions,
		input.QuorumThreshold, input.FailureThreshold, input.RecoveryThreshold,
		input.FollowRedirects, input.VerifyTLS, input.DNSRecordType, input.DNSExpected,
		input.TLSWarnDays, input.HeartbeatGraceSeconds, input.HeartbeatToken, input.Tags, input.Paused, string(newStatus),
	))
	if err != nil {
		return model.Monitor{}, mapErr(err)
	}

	if err := pruneMonitorRegions(ctx, tx, id, input); err != nil {
		return model.Monitor{}, err
	}
	if err := replaceMonitorChannels(ctx, tx, id, &updated, existing, input.ChannelIDs); err != nil {
		return model.Monitor{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return model.Monitor{}, err
	}
	return updated, nil
}

func pruneMonitorRegions(ctx context.Context, tx pgx.Tx, id uuid.UUID, input model.Monitor) error {
	if input.Type == model.MonitorHeartbeat {
		return nil
	}
	_, err := tx.Exec(ctx, `
		DELETE FROM monitor_region_state
		WHERE monitor_id = $1 AND NOT (region = ANY($2))
	`, id, input.Regions)
	return err
}

func replaceMonitorChannels(ctx context.Context, tx pgx.Tx, id uuid.UUID, updated *model.Monitor, existing model.Monitor, channelIDs []uuid.UUID) error {
	if channelIDs == nil {
		updated.ChannelIDs = existing.ChannelIDs
		return nil
	}
	if _, err := tx.Exec(ctx, `DELETE FROM monitor_channels WHERE monitor_id = $1`, id); err != nil {
		return err
	}
	for _, cid := range channelIDs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO monitor_channels (monitor_id, channel_id)
			VALUES ($1, $2) ON CONFLICT DO NOTHING
		`, id, cid); err != nil {
			return err
		}
	}
	updated.ChannelIDs = channelIDs
	return nil
}

func (s *Store) UpsertMonitorBySlug(ctx context.Context, input model.Monitor) (model.Monitor, error) {
	existing, err := s.GetMonitorBySlug(ctx, Slugify(input.Slug))
	if err == nil {
		return s.UpdateMonitor(ctx, existing.ID, input)
	}
	if !errors.Is(err, ErrNotFound) {
		return model.Monitor{}, err
	}
	return s.CreateMonitor(ctx, input)
}

func (s *Store) SetMonitorPaused(ctx context.Context, id uuid.UUID, paused bool) (model.Monitor, error) {
	newStatusSQL := `CASE WHEN $2 THEN 'paused' WHEN status = 'paused' THEN 'unknown' ELSE status END`
	query := fmt.Sprintf(`
		UPDATE monitors
		SET paused = $2,
		    status = %s,
		    next_run_at = CASE WHEN NOT $2 THEN now() ELSE next_run_at END,
		    updated_at = now()
		WHERE id = $1
		RETURNING %s
	`, newStatusSQL, strings.ReplaceAll(monitorSelectCols, "m.", ""))

	m, err := scanMonitor(s.pool.QueryRow(ctx, query, id, paused))
	if err != nil {
		return model.Monitor{}, mapErr(err)
	}
	return m, nil
}

func (s *Store) DeleteMonitor(ctx context.Context, id uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Hypertables have no FK cascade to monitors; remove time-series rows explicitly.
	if _, err := tx.Exec(ctx, `DELETE FROM check_results WHERE monitor_id = $1`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM monitor_hourly_rollups WHERE monitor_id = $1`, id); err != nil {
		return err
	}
	ct, err := tx.Exec(ctx, `DELETE FROM monitors WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return tx.Commit(ctx)
}

func (s *Store) GetMonitorDetail(ctx context.Context, id uuid.UUID) (MonitorDetail, error) {
	m, err := s.GetMonitor(ctx, id)
	if err != nil {
		return MonitorDetail{}, err
	}

	regions, err := s.ListRegionStates(ctx, id)
	if err != nil {
		return MonitorDetail{}, err
	}
	bars, _, err := s.BuildDailyBars(ctx, id, 90)
	if err != nil {
		return MonitorDetail{}, err
	}
	rollups, err := s.ListRollups(ctx, id, 24*time.Hour)
	if err != nil {
		return MonitorDetail{}, err
	}
	results, err := s.ListRecentResults(ctx, id, 60)
	if err != nil {
		return MonitorDetail{}, err
	}
	incidents, err := s.ListMonitorIncidents(ctx, id, 20)
	if err != nil {
		return MonitorDetail{}, err
	}

	return MonitorDetail{
		Monitor:       m,
		Regions:       regions,
		Bars:          bars,
		Rollups:       rollups,
		RecentResults: results,
		Incidents:     incidents,
	}, nil
}

func (s *Store) ListRegionStates(ctx context.Context, monitorID uuid.UUID) ([]model.RegionState, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT monitor_id, region, ok, status_code, latency_ms, dns_ms, tcp_ms, tls_ms,
		       ttfb_ms, transfer_ms, tls_expiry, error_message, checked_at
		FROM monitor_region_state
		WHERE monitor_id = $1
		ORDER BY region ASC
	`, monitorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.RegionState, 0)
	for rows.Next() {
		var rs model.RegionState
		if err := rows.Scan(
			&rs.MonitorID, &rs.Region, &rs.Ok, &rs.StatusCode, &rs.LatencyMs,
			&rs.DNSMs, &rs.TCPMs, &rs.TLSMs, &rs.TTFBMs, &rs.TransferMs,
			&rs.TLSExpiry, &rs.ErrorMessage, &rs.CheckedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, rs)
	}
	return out, rows.Err()
}

func (s *Store) ListRollups(ctx context.Context, monitorID uuid.UUID, window time.Duration) ([]model.RollupPoint, error) {
	since := time.Now().UTC().Add(-window)
	rows, err := s.pool.Query(ctx, `
		SELECT bucket, total_checks, ok_checks, avg_latency_ms, p95_latency_ms, min_latency_ms, max_latency_ms
		FROM monitor_hourly_rollups
		WHERE monitor_id = $1 AND bucket >= $2
		ORDER BY bucket ASC
	`, monitorID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.RollupPoint, 0)
	for rows.Next() {
		var rp model.RollupPoint
		if err := rows.Scan(
			&rp.Bucket, &rp.TotalChecks, &rp.OkChecks,
			&rp.AvgLatencyMs, &rp.P95LatencyMs, &rp.MinLatencyMs, &rp.MaxLatencyMs,
		); err != nil {
			return nil, err
		}
		if rp.TotalChecks > 0 {
			rp.UptimePct = round2(float64(rp.OkChecks) / float64(rp.TotalChecks) * 100)
		}
		out = append(out, rp)
	}
	return out, rows.Err()
}

func (s *Store) ListRecentResults(ctx context.Context, monitorID uuid.UUID, limit int) ([]model.CheckResult, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT time, monitor_id, region, ok, status_code, latency_ms, dns_ms, tcp_ms, tls_ms,
		       ttfb_ms, transfer_ms, tls_expiry, error_message, meta
		FROM check_results
		WHERE monitor_id = $1
		ORDER BY time DESC
		LIMIT $2
	`, monitorID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.CheckResult, 0)
	for rows.Next() {
		var cr model.CheckResult
		if err := rows.Scan(
			&cr.Time, &cr.MonitorID, &cr.Region, &cr.Ok, &cr.StatusCode, &cr.LatencyMs,
			&cr.DNSMs, &cr.TCPMs, &cr.TLSMs, &cr.TTFBMs, &cr.TransferMs,
			&cr.TLSExpiry, &cr.ErrorMessage, &cr.Meta,
		); err != nil {
			return nil, err
		}
		out = append(out, cr)
	}
	return out, rows.Err()
}

func (s *Store) BuildDailyBars(ctx context.Context, monitorID uuid.UUID, days int) ([]model.DailyBar, float64, error) {
	if days <= 0 {
		days = 90
	}
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	start := today.AddDate(0, 0, -(days - 1))

	rows, err := s.pool.Query(ctx, `
		SELECT DATE_TRUNC('day', bucket AT TIME ZONE 'UTC')::date AS day,
		       SUM(total_checks)::int,
		       SUM(ok_checks)::int,
		       COALESCE(SUM(avg_latency_ms * total_checks) / NULLIF(SUM(total_checks), 0), 0)::float8
		FROM monitor_hourly_rollups
		WHERE monitor_id = $1 AND bucket >= $2
		GROUP BY 1
		ORDER BY 1 ASC
	`, monitorID, start)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	type dayAgg struct {
		total  int
		ok     int
		avgLat float64
	}
	byDay := make(map[string]dayAgg)
	totalAll := 0
	okAll := 0

	for rows.Next() {
		var d time.Time
		var a dayAgg
		if err := rows.Scan(&d, &a.total, &a.ok, &a.avgLat); err != nil {
			return nil, 0, err
		}
		key := d.Format("2006-01-02")
		byDay[key] = a
		totalAll += a.total
		okAll += a.ok
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	bars := make([]model.DailyBar, 0, days)
	for i := 0; i < days; i++ {
		d := start.AddDate(0, 0, i)
		key := d.Format("2006-01-02")
		agg, exists := byDay[key]
		if !exists || agg.total == 0 {
			bars = append(bars, model.DailyBar{
				Date:   key,
				Status: "no_data",
			})
			continue
		}
		pct := round2(float64(agg.ok) / float64(agg.total) * 100)
		failed := agg.total - agg.ok
		status := "up"
		switch {
		case pct < 95.0:
			status = "down"
		case pct < 99.5 || failed > 0:
			status = "degraded"
		}
		bars = append(bars, model.DailyBar{
			Date:         key,
			Status:       status,
			UptimePct:    pct,
			TotalChecks:  agg.total,
			FailedChecks: failed,
			AvgLatencyMs: round2(agg.avgLat),
		})
	}

	overall := 0.0
	if totalAll > 0 {
		overall = round2(float64(okAll) / float64(totalAll) * 100)
	}
	return bars, overall, nil
}

// RecordHeartbeat handles an inbound heartbeat/cron ping for a heartbeat monitor.
func (s *Store) RecordHeartbeat(ctx context.Context, token string) (model.Monitor, error) {
	if strings.TrimSpace(token) == "" {
		return model.Monitor{}, ErrNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Monitor{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	query := fmt.Sprintf(`
		UPDATE monitors
		SET last_checked_at = now(),
		    last_latency_ms = 0,
		    last_error = '',
		    next_run_at = now() + (interval_seconds * INTERVAL '1 second'),
		    updated_at = now()
		WHERE heartbeat_token = $1
		RETURNING %s
	`, strings.ReplaceAll(monitorSelectCols, "m.", ""))

	m, err := scanMonitor(tx.QueryRow(ctx, query, token))
	if err != nil {
		return model.Monitor{}, mapErr(err)
	}

	now := time.Now().UTC()
	bucket := now.Truncate(time.Hour)
	_, err = tx.Exec(ctx, `
		INSERT INTO check_results (time, monitor_id, region, ok, status_code, latency_ms)
		VALUES ($1, $2, 'inbound', true, 200, 0)
	`, now, m.ID)
	if err != nil {
		return model.Monitor{}, err
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO monitor_region_state (monitor_id, region, ok, status_code, latency_ms, error_message, checked_at)
		VALUES ($1, 'inbound', true, 200, 0, '', $2)
		ON CONFLICT (monitor_id, region) DO UPDATE SET
			ok = true, status_code = 200, latency_ms = 0, error_message = '', checked_at = EXCLUDED.checked_at
	`, m.ID, now)
	if err != nil {
		return model.Monitor{}, err
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO monitor_hourly_rollups (bucket, monitor_id, total_checks, ok_checks, avg_latency_ms, p95_latency_ms, min_latency_ms, max_latency_ms)
		VALUES ($1, $2, 1, 1, 0, 0, 0, 0)
		ON CONFLICT (monitor_id, bucket) DO UPDATE SET
			total_checks = monitor_hourly_rollups.total_checks + 1,
			ok_checks = monitor_hourly_rollups.ok_checks + 1
	`, bucket, m.ID)
	if err != nil {
		return model.Monitor{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return model.Monitor{}, err
	}
	return m, nil
}

// RecordCheckResult persists a single out-of-band check result (e.g. "Check Now" API).
func (s *Store) RecordCheckResult(ctx context.Context, r model.CheckResult) error {
	if r.Time.IsZero() {
		r.Time = time.Now().UTC()
	}
	if r.Region == "" {
		r.Region = "default"
	}
	bucket := r.Time.UTC().Truncate(time.Hour)
	okInt := 0
	if r.Ok {
		okInt = 1
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO check_results (
			time, monitor_id, region, ok, status_code, latency_ms,
			dns_ms, tcp_ms, tls_ms, ttfb_ms, transfer_ms, tls_expiry, error_message, meta
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
	`, r.Time, r.MonitorID, r.Region, r.Ok, r.StatusCode, r.LatencyMs,
		r.DNSMs, r.TCPMs, r.TLSMs, r.TTFBMs, r.TransferMs, r.TLSExpiry, r.ErrorMessage, nullableJSON(r.Meta),
	); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO monitor_region_state (
			monitor_id, region, ok, status_code, latency_ms,
			dns_ms, tcp_ms, tls_ms, ttfb_ms, transfer_ms, tls_expiry, error_message, checked_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		ON CONFLICT (monitor_id, region) DO UPDATE SET
			ok = EXCLUDED.ok,
			status_code = EXCLUDED.status_code,
			latency_ms = EXCLUDED.latency_ms,
			dns_ms = EXCLUDED.dns_ms,
			tcp_ms = EXCLUDED.tcp_ms,
			tls_ms = EXCLUDED.tls_ms,
			ttfb_ms = EXCLUDED.ttfb_ms,
			transfer_ms = EXCLUDED.transfer_ms,
			tls_expiry = EXCLUDED.tls_expiry,
			error_message = EXCLUDED.error_message,
			checked_at = EXCLUDED.checked_at
		WHERE EXCLUDED.checked_at >= monitor_region_state.checked_at
	`, r.MonitorID, r.Region, r.Ok, r.StatusCode, r.LatencyMs,
		r.DNSMs, r.TCPMs, r.TLSMs, r.TTFBMs, r.TransferMs, r.TLSExpiry, r.ErrorMessage, r.Time,
	); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO monitor_hourly_rollups (bucket, monitor_id, total_checks, ok_checks, avg_latency_ms, p95_latency_ms, min_latency_ms, max_latency_ms)
		VALUES ($1, $2, 1, $3, $4::float8, $4::float8, $4::int, $4::int)
		ON CONFLICT (monitor_id, bucket) DO UPDATE SET
			avg_latency_ms = (monitor_hourly_rollups.avg_latency_ms * monitor_hourly_rollups.total_checks + $4::float8) / (monitor_hourly_rollups.total_checks + 1),
			p95_latency_ms = GREATEST(monitor_hourly_rollups.p95_latency_ms, $4::float8),
			min_latency_ms = LEAST(monitor_hourly_rollups.min_latency_ms, $4::int),
			max_latency_ms = GREATEST(monitor_hourly_rollups.max_latency_ms, $4::int),
			total_checks = monitor_hourly_rollups.total_checks + 1,
			ok_checks = monitor_hourly_rollups.ok_checks + $3
	`, bucket, r.MonitorID, okInt, r.LatencyMs); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE monitors
		SET last_checked_at = $2,
		    last_latency_ms = $3,
		    last_error = $4,
		    last_tls_expiry = COALESCE($5, last_tls_expiry),
		    updated_at = now()
		WHERE id = $1
	`, r.MonitorID, r.Time, r.LatencyMs, r.ErrorMessage, r.TLSExpiry); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// ---------------------------------------------------------------------------
// Overview
// ---------------------------------------------------------------------------

func (s *Store) GetOverview(ctx context.Context) (OverviewResponse, error) {
	var resp OverviewResponse

	err := s.pool.QueryRow(ctx, `
		SELECT
			COUNT(*)::int,
			COUNT(*) FILTER (WHERE status = 'up')::int,
			COUNT(*) FILTER (WHERE status = 'degraded')::int,
			COUNT(*) FILTER (WHERE status = 'down')::int,
			COUNT(*) FILTER (WHERE status = 'paused')::int,
			COUNT(*) FILTER (WHERE status = 'maintenance')::int
		FROM monitors
	`).Scan(
		&resp.TotalMonitors,
		&resp.UpCount,
		&resp.DegradedCount,
		&resp.DownCount,
		&resp.PausedCount,
		&resp.MaintenanceCount,
	)
	if err != nil {
		return OverviewResponse{}, err
	}

	_ = s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM incidents WHERE status <> 'resolved'
	`).Scan(&resp.ActiveIncidents)

	_ = s.pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(total_checks), 0)::bigint,
			COALESCE(SUM(avg_latency_ms * total_checks) / NULLIF(SUM(total_checks), 0), 0)::float8,
			COALESCE(ROUND((SUM(ok_checks)::numeric / NULLIF(SUM(total_checks), 0)::numeric) * 100, 2)::float8, 100)
		FROM monitor_hourly_rollups
		WHERE bucket >= now() - INTERVAL '24 hours'
	`).Scan(&resp.ChecksLast24h, &resp.AvgLatencyMs, &resp.GlobalUptime24h)
	resp.AvgLatencyMs = round2(resp.AvgLatencyMs)

	_ = s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM probes WHERE last_seen_at > now() - INTERVAL '2 minutes'
	`).Scan(&resp.OnlineProbes)

	recent, err := s.ListIncidents(ctx, "")
	if err != nil {
		return OverviewResponse{}, err
	}
	if len(recent) > 8 {
		recent = recent[:8]
	}
	resp.RecentIncidents = recent

	allMonitors, err := s.ListMonitors(ctx, MonitorFilter{})
	if err != nil {
		return OverviewResponse{}, err
	}
	slowest := make([]model.Monitor, 0, len(allMonitors))
	for _, m := range allMonitors {
		if m.LastLatencyMs != nil && m.Type != model.MonitorHeartbeat && !m.Paused {
			slowest = append(slowest, m)
		}
	}
	sort.Slice(slowest, func(i, j int) bool {
		return *slowest[i].LastLatencyMs > *slowest[j].LastLatencyMs
	})
	if len(slowest) > 5 {
		slowest = slowest[:5]
	}
	resp.SlowestMonitors = slowest
	return resp, nil
}

// ---------------------------------------------------------------------------
// Incidents & Updates
// ---------------------------------------------------------------------------

func (s *Store) ListIncidents(ctx context.Context, status string) ([]model.Incident, error) {
	var rows pgx.Rows
	var err error
	if strings.TrimSpace(status) != "" {
		rows, err = s.pool.Query(ctx, `
			SELECT i.id, i.monitor_id, COALESCE(m.name, ''), i.title, i.summary, i.status, i.severity,
			       i.source, i.public, i.acknowledged_at, i.acknowledged_by, i.evidence,
			       i.started_at, i.resolved_at, i.created_at, i.updated_at
			FROM incidents i
			LEFT JOIN monitors m ON m.id = i.monitor_id
			WHERE i.status = $1
			ORDER BY i.started_at DESC
			LIMIT 100
		`, strings.TrimSpace(status))
	} else {
		rows, err = s.pool.Query(ctx, `
			SELECT i.id, i.monitor_id, COALESCE(m.name, ''), i.title, i.summary, i.status, i.severity,
			       i.source, i.public, i.acknowledged_at, i.acknowledged_by, i.evidence,
			       i.started_at, i.resolved_at, i.created_at, i.updated_at
			FROM incidents i
			LEFT JOIN monitors m ON m.id = i.monitor_id
			ORDER BY i.started_at DESC
			LIMIT 100
		`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanIncidentsWithUpdates(ctx, s.pool, rows)
}

func (s *Store) ListMonitorIncidents(ctx context.Context, monitorID uuid.UUID, limit int) ([]model.Incident, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		SELECT i.id, i.monitor_id, COALESCE(m.name, ''), i.title, i.summary, i.status, i.severity,
		       i.source, i.public, i.acknowledged_at, i.acknowledged_by, i.evidence,
		       i.started_at, i.resolved_at, i.created_at, i.updated_at
		FROM incidents i
		LEFT JOIN monitors m ON m.id = i.monitor_id
		WHERE i.monitor_id = $1
		ORDER BY i.started_at DESC
		LIMIT $2
	`, monitorID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanIncidentsWithUpdates(ctx, s.pool, rows)
}

func scanIncidentsWithUpdates(ctx context.Context, pool *pgxpool.Pool, rows pgx.Rows) ([]model.Incident, error) {
	list := make([]model.Incident, 0)
	var ids []uuid.UUID
	byID := make(map[uuid.UUID]int)

	for rows.Next() {
		var inc model.Incident
		var st, sev string
		if err := rows.Scan(
			&inc.ID, &inc.MonitorID, &inc.MonitorName, &inc.Title, &inc.Summary,
			&st, &sev, &inc.Source, &inc.Public, &inc.AcknowledgedAt, &inc.AcknowledgedBy,
			&inc.Evidence, &inc.StartedAt, &inc.ResolvedAt, &inc.CreatedAt, &inc.UpdatedAt,
		); err != nil {
			return nil, err
		}
		inc.Status = model.IncidentStatus(st)
		inc.Severity = model.IncidentSeverity(sev)
		if len(inc.Evidence) == 0 {
			inc.Evidence = json.RawMessage("{}")
		}
		inc.Updates = []model.IncidentUpdate{}
		byID[inc.ID] = len(list)
		ids = append(ids, inc.ID)
		list = append(list, inc)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return list, nil
	}

	uRows, err := pool.Query(ctx, `
		SELECT id, incident_id, status, message, author, created_at
		FROM incident_updates
		WHERE incident_id = ANY($1)
		ORDER BY created_at ASC
	`, ids)
	if err != nil {
		return list, nil
	}
	defer uRows.Close()

	for uRows.Next() {
		var u model.IncidentUpdate
		var st string
		if err := uRows.Scan(&u.ID, &u.IncidentID, &st, &u.Message, &u.Author, &u.CreatedAt); err != nil {
			return nil, err
		}
		u.Status = model.IncidentStatus(st)
		if idx, ok := byID[u.IncidentID]; ok {
			list[idx].Updates = append(list[idx].Updates, u)
		}
	}
	return list, uRows.Err()
}

func (s *Store) GetIncident(ctx context.Context, id uuid.UUID) (model.Incident, error) {
	var inc model.Incident
	var st, sev string
	err := s.pool.QueryRow(ctx, `
		SELECT i.id, i.monitor_id, COALESCE(m.name, ''), i.title, i.summary, i.status, i.severity,
		       i.source, i.public, i.acknowledged_at, i.acknowledged_by, i.evidence,
		       i.started_at, i.resolved_at, i.created_at, i.updated_at
		FROM incidents i
		LEFT JOIN monitors m ON m.id = i.monitor_id
		WHERE i.id = $1
	`, id).Scan(
		&inc.ID, &inc.MonitorID, &inc.MonitorName, &inc.Title, &inc.Summary,
		&st, &sev, &inc.Source, &inc.Public, &inc.AcknowledgedAt, &inc.AcknowledgedBy,
		&inc.Evidence, &inc.StartedAt, &inc.ResolvedAt, &inc.CreatedAt, &inc.UpdatedAt,
	)
	if err != nil {
		return model.Incident{}, mapErr(err)
	}
	inc.Status = model.IncidentStatus(st)
	inc.Severity = model.IncidentSeverity(sev)
	if len(inc.Evidence) == 0 {
		inc.Evidence = json.RawMessage("{}")
	}

	uRows, err := s.pool.Query(ctx, `
		SELECT id, incident_id, status, message, author, created_at
		FROM incident_updates
		WHERE incident_id = $1
		ORDER BY created_at ASC
	`, id)
	if err != nil {
		return model.Incident{}, err
	}
	defer uRows.Close()

	inc.Updates = make([]model.IncidentUpdate, 0)
	for uRows.Next() {
		var u model.IncidentUpdate
		var ust string
		if err := uRows.Scan(&u.ID, &u.IncidentID, &ust, &u.Message, &u.Author, &u.CreatedAt); err != nil {
			return model.Incident{}, err
		}
		u.Status = model.IncidentStatus(ust)
		inc.Updates = append(inc.Updates, u)
	}
	return inc, uRows.Err()
}

func (s *Store) CreateIncident(ctx context.Context, input model.Incident, author string) (model.Incident, error) {
	input.Title = strings.TrimSpace(input.Title)
	if input.Title == "" {
		return model.Incident{}, invalidf("incident title is required")
	}
	if input.Status == "" {
		input.Status = model.IncidentInvestigating
	}
	if input.Severity == "" {
		input.Severity = model.SeverityMajor
	}
	if input.Source == "" {
		input.Source = "manual"
	}
	if len(input.Evidence) == 0 {
		input.Evidence = json.RawMessage("{}")
	}
	if author == "" {
		author = "admin"
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Incident{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var resolvedAt *time.Time
	if input.Status == model.IncidentResolved {
		now := time.Now().UTC()
		resolvedAt = &now
	}

	var id uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO incidents (monitor_id, title, summary, status, severity, source, public, evidence, started_at, resolved_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now(), $9)
		RETURNING id
	`, input.MonitorID, input.Title, input.Summary, string(input.Status), string(input.Severity),
		input.Source, input.Public, input.Evidence, resolvedAt).Scan(&id)
	if err != nil {
		return model.Incident{}, mapErr(err)
	}

	msg := strings.TrimSpace(input.Summary)
	if msg == "" {
		msg = "Incident opened."
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO incident_updates (incident_id, status, message, author)
		VALUES ($1, $2, $3, $4)
	`, id, string(input.Status), msg, author); err != nil {
		return model.Incident{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return model.Incident{}, err
	}
	return s.GetIncident(ctx, id)
}

func (s *Store) AddIncidentUpdate(ctx context.Context, incidentID uuid.UUID, status model.IncidentStatus, message, author string) (model.Incident, error) {
	if status == "" {
		status = model.IncidentMonitoring
	}
	switch status {
	case model.IncidentInvestigating, model.IncidentIdentified, model.IncidentMonitoring, model.IncidentResolved:
	default:
		return model.Incident{}, invalidf("invalid incident status %q", status)
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return model.Incident{}, invalidf("update message is required")
	}
	if author == "" {
		author = "admin"
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Incident{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	ct, err := tx.Exec(ctx, `
		UPDATE incidents
		SET status = $2,
		    resolved_at = CASE WHEN $2 = 'resolved' THEN COALESCE(resolved_at, now()) ELSE NULL END,
		    updated_at = now()
		WHERE id = $1
	`, incidentID, string(status))
	if err != nil {
		return model.Incident{}, err
	}
	if ct.RowsAffected() == 0 {
		return model.Incident{}, ErrNotFound
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO incident_updates (incident_id, status, message, author)
		VALUES ($1, $2, $3, $4)
	`, incidentID, string(status), message, author); err != nil {
		return model.Incident{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return model.Incident{}, err
	}
	return s.GetIncident(ctx, incidentID)
}

func (s *Store) AcknowledgeIncident(ctx context.Context, incidentID uuid.UUID, by string) (model.Incident, error) {
	if strings.TrimSpace(by) == "" {
		by = "operator"
	}
	ct, err := s.pool.Exec(ctx, `
		UPDATE incidents
		SET acknowledged_at = COALESCE(acknowledged_at, now()),
		    acknowledged_by = $2,
		    updated_at = now()
		WHERE id = $1
	`, incidentID, strings.TrimSpace(by))
	if err != nil {
		return model.Incident{}, err
	}
	if ct.RowsAffected() == 0 {
		return model.Incident{}, ErrNotFound
	}
	return s.GetIncident(ctx, incidentID)
}

// ---------------------------------------------------------------------------
// Maintenance Windows
// ---------------------------------------------------------------------------

func (s *Store) ListMaintenanceWindows(ctx context.Context) ([]model.MaintenanceWindow, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, title, message, monitor_ids, starts_at, ends_at, recurrence, created_at
		FROM maintenance_windows
		ORDER BY (recurrence <> '') DESC, starts_at DESC
		LIMIT 500
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	now := time.Now().UTC()
	out := make([]model.MaintenanceWindow, 0)
	for rows.Next() {
		var w model.MaintenanceWindow
		if err := rows.Scan(&w.ID, &w.Title, &w.Message, &w.MonitorIDs, &w.StartsAt, &w.EndsAt, &w.Recurrence, &w.CreatedAt); err != nil {
			return nil, err
		}
		if w.MonitorIDs == nil {
			w.MonitorIDs = []uuid.UUID{}
		}
		w.Active = model.MaintenanceWindowActive(w.StartsAt, w.EndsAt, w.Recurrence, now)
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Store) CreateMaintenanceWindow(ctx context.Context, w model.MaintenanceWindow) (model.MaintenanceWindow, error) {
	w.Title = strings.TrimSpace(w.Title)
	if w.Title == "" {
		return model.MaintenanceWindow{}, invalidf("maintenance title is required")
	}
	if !w.EndsAt.After(w.StartsAt) {
		return model.MaintenanceWindow{}, invalidf("ends_at must be after starts_at")
	}
	w.Recurrence = strings.TrimSpace(w.Recurrence)
	if !model.ValidMaintenanceRecurrence(w.Recurrence) {
		return model.MaintenanceWindow{}, invalidf("recurrence must be empty, daily, or weekly")
	}
	if err := validateMaintenanceDuration(w.StartsAt, w.EndsAt, w.Recurrence); err != nil {
		return model.MaintenanceWindow{}, err
	}
	if w.MonitorIDs == nil {
		w.MonitorIDs = []uuid.UUID{}
	}

	var out model.MaintenanceWindow
	err := s.pool.QueryRow(ctx, `
		INSERT INTO maintenance_windows (title, message, monitor_ids, starts_at, ends_at, recurrence)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, title, message, monitor_ids, starts_at, ends_at, recurrence, created_at
	`, w.Title, w.Message, w.MonitorIDs, w.StartsAt.UTC(), w.EndsAt.UTC(), w.Recurrence).
		Scan(&out.ID, &out.Title, &out.Message, &out.MonitorIDs, &out.StartsAt, &out.EndsAt, &out.Recurrence, &out.CreatedAt)
	if err != nil {
		return model.MaintenanceWindow{}, mapErr(err)
	}
	if out.MonitorIDs == nil {
		out.MonitorIDs = []uuid.UUID{}
	}
	out.Active = model.MaintenanceWindowActive(out.StartsAt, out.EndsAt, out.Recurrence, time.Now().UTC())
	return out, nil
}

func validateMaintenanceDuration(startsAt, endsAt time.Time, recurrence string) error {
	duration := endsAt.Sub(startsAt)
	switch recurrence {
	case "daily":
		if duration >= 24*time.Hour {
			return invalidf("daily maintenance must be shorter than 24 hours")
		}
	case "weekly":
		if duration >= 7*24*time.Hour {
			return invalidf("weekly maintenance must be shorter than 7 days")
		}
	}
	return nil
}

func (s *Store) DeleteMaintenanceWindow(ctx context.Context, id uuid.UUID) error {
	ct, err := s.pool.Exec(ctx, `DELETE FROM maintenance_windows WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------------------------------------------------------------------
// Notification Channels
// ---------------------------------------------------------------------------

var secretConfigKeys = map[string]bool{
	"bot_token":       true,
	"token":           true,
	"webhook_url":     true,
	"url":             true,
	"api_url":         true,
	"api_base":        true,
	"secret":          true,
	"signing_secret":  true,
	"password":        true,
	"smtp_pass":       true,
	"api_key":         true,
	"routing_key":     true,
	"integration_key": true,
	"genie_key":       true,
}

var channelEndpointKeys = map[string]bool{
	"webhook_url": true,
	"url":         true,
	"api_url":     true,
	"api_base":    true,
}

const redactedPlaceholder = "••••••••"

// RedactChannelConfig masks secret fields in a channel's JSON config for safe API/YAML export.
func RedactChannelConfig(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("{}")
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return raw
	}
	for k, v := range m {
		if secretConfigKeys[strings.ToLower(k)] {
			if s, ok := v.(string); ok && s != "" {
				m[k] = redactedPlaceholder
			}
		}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return b
}

func mergeChannelConfig(existingRaw, incomingRaw json.RawMessage) json.RawMessage {
	var existing map[string]any
	var incoming map[string]any
	_ = json.Unmarshal(existingRaw, &existing)
	if err := json.Unmarshal(incomingRaw, &incoming); err != nil {
		return existingRaw
	}
	if existing == nil {
		existing = map[string]any{}
	}
	// If any destination URL changes to a different non-empty value, do NOT
	// carry over existing credentials (prevents exfiltrating stored secrets
	// by pointing an admin-created channel at an attacker-controlled host).
	endpointChanged := false
	for k, v := range incoming {
		lk := strings.ToLower(k)
		if !channelEndpointKeys[lk] {
			continue
		}
		s, ok := v.(string)
		if !ok || s == "" || s == redactedPlaceholder {
			continue
		}
		prev, has := existing[k].(string)
		if !has || strings.TrimSpace(prev) != strings.TrimSpace(s) {
			endpointChanged = true
			break
		}
	}
	for k, v := range incoming {
		lk := strings.ToLower(k)
		if secretConfigKeys[lk] {
			if s, ok := v.(string); ok && (s == "" || s == redactedPlaceholder) {
				if endpointChanged && !channelEndpointKeys[lk] {
					delete(incoming, k)
					continue
				}
				if prev, has := existing[k]; has {
					incoming[k] = prev
				}
			}
		}
	}
	b, err := json.Marshal(incoming)
	if err != nil {
		return incomingRaw
	}
	return b
}

func (s *Store) ListChannels(ctx context.Context, redact bool) ([]model.NotificationChannel, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, type, config, events, enabled, created_at, updated_at
		FROM notification_channels
		ORDER BY created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.NotificationChannel, 0)
	for rows.Next() {
		var ch model.NotificationChannel
		var typ string
		if err := rows.Scan(&ch.ID, &ch.Name, &typ, &ch.Config, &ch.Events, &ch.Enabled, &ch.CreatedAt, &ch.UpdatedAt); err != nil {
			return nil, err
		}
		ch.Type = model.ChannelType(typ)
		if ch.Events == nil {
			ch.Events = []string{}
		}
		if redact {
			ch.Config = RedactChannelConfig(ch.Config)
		} else if len(ch.Config) == 0 {
			ch.Config = json.RawMessage("{}")
		}
		out = append(out, ch)
	}
	return out, rows.Err()
}

func (s *Store) GetChannel(ctx context.Context, id uuid.UUID, redact bool) (model.NotificationChannel, error) {
	var ch model.NotificationChannel
	var typ string
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, type, config, events, enabled, created_at, updated_at
		FROM notification_channels WHERE id = $1
	`, id).Scan(&ch.ID, &ch.Name, &typ, &ch.Config, &ch.Events, &ch.Enabled, &ch.CreatedAt, &ch.UpdatedAt)
	if err != nil {
		return model.NotificationChannel{}, mapErr(err)
	}
	ch.Type = model.ChannelType(typ)
	if ch.Events == nil {
		ch.Events = []string{}
	}
	if redact {
		ch.Config = RedactChannelConfig(ch.Config)
	} else if len(ch.Config) == 0 {
		ch.Config = json.RawMessage("{}")
	}
	return ch, nil
}

func (s *Store) CreateChannel(ctx context.Context, ch model.NotificationChannel) (model.NotificationChannel, error) {
	ch.Name = strings.TrimSpace(ch.Name)
	if ch.Name == "" {
		return model.NotificationChannel{}, invalidf("channel name is required")
	}
	if !validChannelType(ch.Type) {
		return model.NotificationChannel{}, invalidf("invalid channel type %q", ch.Type)
	}
	if len(ch.Config) == 0 {
		ch.Config = json.RawMessage("{}")
	}
	if len(ch.Events) == 0 {
		ch.Events = []string{"down", "recovered", "degraded", "tls_expiring", "domain_expiring"}
	}

	var out model.NotificationChannel
	var typ string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO notification_channels (name, type, config, events, enabled)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, name, type, config, events, enabled, created_at, updated_at
	`, ch.Name, string(ch.Type), ch.Config, ch.Events, ch.Enabled).
		Scan(&out.ID, &out.Name, &typ, &out.Config, &out.Events, &out.Enabled, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		return model.NotificationChannel{}, mapErr(err)
	}
	out.Type = model.ChannelType(typ)
	out.Config = RedactChannelConfig(out.Config)
	return out, nil
}

func (s *Store) UpdateChannel(ctx context.Context, id uuid.UUID, ch model.NotificationChannel) (model.NotificationChannel, error) {
	existing, err := s.GetChannel(ctx, id, false)
	if err != nil {
		return model.NotificationChannel{}, err
	}
	name := strings.TrimSpace(ch.Name)
	if name == "" {
		name = existing.Name
	}
	typ := ch.Type
	if typ == "" {
		typ = existing.Type
	}
	if !validChannelType(typ) {
		return model.NotificationChannel{}, invalidf("invalid channel type %q", typ)
	}
	cfg := existing.Config
	if len(ch.Config) > 0 {
		cfg = mergeChannelConfig(existing.Config, ch.Config)
	}
	events := ch.Events
	if len(events) == 0 {
		events = existing.Events
	}

	var out model.NotificationChannel
	var outTyp string
	err = s.pool.QueryRow(ctx, `
		UPDATE notification_channels
		SET name = $2, type = $3, config = $4, events = $5, enabled = $6, updated_at = now()
		WHERE id = $1
		RETURNING id, name, type, config, events, enabled, created_at, updated_at
	`, id, name, string(typ), cfg, events, ch.Enabled).
		Scan(&out.ID, &out.Name, &outTyp, &out.Config, &out.Events, &out.Enabled, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		return model.NotificationChannel{}, mapErr(err)
	}
	out.Type = model.ChannelType(outTyp)
	out.Config = RedactChannelConfig(out.Config)
	return out, nil
}

func validChannelType(t model.ChannelType) bool {
	switch t {
	case model.ChannelTelegram, model.ChannelDiscord, model.ChannelSlack, model.ChannelWebhook, model.ChannelEmail, model.ChannelPagerDuty, model.ChannelOpsgenie:
		return true
	default:
		return false
	}
}

func (s *Store) DeleteChannel(ctx context.Context, id uuid.UUID) error {
	ct, err := s.pool.Exec(ctx, `DELETE FROM notification_channels WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------------------------------------------------------------------
// Status Pages & Public Status Payload
// ---------------------------------------------------------------------------

func (s *Store) ListStatusPages(ctx context.Context) ([]model.StatusPage, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, slug, title, description, custom_domain, logo_url, accent_color,
		       theme, is_public, (password_hash <> ''), show_latency, created_at, updated_at
		FROM status_pages
		ORDER BY created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	pages := make([]model.StatusPage, 0)
	for rows.Next() {
		var p model.StatusPage
		if err := rows.Scan(
			&p.ID, &p.Slug, &p.Title, &p.Description, &p.CustomDomain,
			&p.LogoURL, &p.AccentColor, &p.Theme, &p.IsPublic, &p.HasPassword,
			&p.ShowLatency, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, err
		}
		pages = append(pages, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range pages {
		groups, err := s.loadStatusPageGroups(ctx, pages[i].ID)
		if err == nil {
			pages[i].Groups = groups
		}
	}
	return pages, nil
}

func (s *Store) GetStatusPage(ctx context.Context, id uuid.UUID) (model.StatusPage, error) {
	var p model.StatusPage
	err := s.pool.QueryRow(ctx, `
		SELECT id, slug, title, description, custom_domain, logo_url, accent_color,
		       theme, is_public, (password_hash <> ''), show_latency, created_at, updated_at
		FROM status_pages WHERE id = $1
	`, id).Scan(
		&p.ID, &p.Slug, &p.Title, &p.Description, &p.CustomDomain,
		&p.LogoURL, &p.AccentColor, &p.Theme, &p.IsPublic, &p.HasPassword,
		&p.ShowLatency, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return model.StatusPage{}, mapErr(err)
	}
	groups, err := s.loadStatusPageGroups(ctx, p.ID)
	if err != nil {
		return model.StatusPage{}, err
	}
	p.Groups = groups
	return p, nil
}

func (s *Store) GetStatusPageBySlug(ctx context.Context, slug string) (model.StatusPage, error) {
	var id uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT id FROM status_pages WHERE slug = $1`, slug).Scan(&id)
	if err != nil {
		return model.StatusPage{}, mapErr(err)
	}
	return s.GetStatusPage(ctx, id)
}

func (s *Store) loadStatusPageGroups(ctx context.Context, pageID uuid.UUID) ([]model.StatusPageGroup, error) {
	gRows, err := s.pool.Query(ctx, `
		SELECT id, name, position
		FROM status_page_groups
		WHERE status_page_id = $1
		ORDER BY position ASC, name ASC
	`, pageID)
	if err != nil {
		return nil, err
	}
	defer gRows.Close()

	groups := make([]model.StatusPageGroup, 0)
	byID := make(map[uuid.UUID]int)
	for gRows.Next() {
		var g model.StatusPageGroup
		if err := gRows.Scan(&g.ID, &g.Name, &g.Position); err != nil {
			return nil, err
		}
		g.Items = []model.StatusPageMonitor{}
		byID[g.ID] = len(groups)
		groups = append(groups, g)
	}
	if err := gRows.Err(); err != nil {
		return nil, err
	}

	mRows, err := s.pool.Query(ctx, `
		SELECT spm.group_id, spm.monitor_id,
		       CASE WHEN spm.display_name <> '' THEN spm.display_name ELSE m.name END,
		       spm.position, m.status, m.last_checked_at
		FROM status_page_monitors spm
		JOIN monitors m ON m.id = spm.monitor_id
		WHERE spm.status_page_id = $1
		ORDER BY spm.position ASC
	`, pageID)
	if err != nil {
		return nil, err
	}
	defer mRows.Close()

	var ungrouped []model.StatusPageMonitor
	for mRows.Next() {
		var gid *uuid.UUID
		var item model.StatusPageMonitor
		var status string
		if err := mRows.Scan(&gid, &item.MonitorID, &item.DisplayName, &item.Position, &status, &item.LastCheck); err != nil {
			return nil, err
		}
		item.Status = model.MonitorStatus(status)
		if gid != nil {
			if idx, ok := byID[*gid]; ok {
				groups[idx].Items = append(groups[idx].Items, item)
				continue
			}
		}
		ungrouped = append(ungrouped, item)
	}
	if err := mRows.Err(); err != nil {
		return nil, err
	}
	if len(ungrouped) > 0 {
		groups = append(groups, model.StatusPageGroup{
			ID:       uuid.Nil,
			Name:     "Services",
			Position: len(groups),
			Items:    ungrouped,
		})
	}
	return groups, nil
}

func (s *Store) GetPublicStatusSlugByCustomDomain(ctx context.Context, domain string) (string, error) {
	d := strings.ToLower(strings.TrimSpace(domain))
	if d == "" {
		return "", ErrNotFound
	}
	var slug string
	err := s.pool.QueryRow(ctx, `
		SELECT slug FROM status_pages
		WHERE LOWER(custom_domain) = $1 AND is_public = true
		LIMIT 1
	`, d).Scan(&slug)
	if err != nil {
		return "", mapErr(err)
	}
	return slug, nil
}

func (s *Store) CreateStatusPage(ctx context.Context, in StatusPageInput) (model.StatusPage, error) {
	if strings.TrimSpace(in.Title) == "" {
		return model.StatusPage{}, invalidf("status page title is required")
	}
	slug := Slugify(in.Slug)
	if in.Slug == "" {
		slug = Slugify(in.Title)
	}
	accent := strings.TrimSpace(in.AccentColor)
	if accent == "" {
		accent = "#0D9488"
	}
	theme := strings.TrimSpace(in.Theme)
	if theme == "" {
		theme = "system"
	}
	isPublic := true
	if in.IsPublic != nil {
		isPublic = *in.IsPublic
	}
	showLatency := true
	if in.ShowLatency != nil {
		showLatency = *in.ShowLatency
	}
	pwHash := ""
	if in.Password != nil && *in.Password != "" {
		var err error
		pwHash, err = auth.HashPassword(*in.Password)
		if err != nil {
			return model.StatusPage{}, err
		}
	}

	var customDomain *string
	if in.CustomDomain != nil && strings.TrimSpace(*in.CustomDomain) != "" {
		cd, err := normalizeCustomDomain(*in.CustomDomain)
		if err != nil {
			return model.StatusPage{}, err
		}
		customDomain = &cd
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.StatusPage{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var id uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO status_pages (slug, title, description, custom_domain, logo_url, accent_color, theme, is_public, password_hash, show_latency)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id
	`, slug, strings.TrimSpace(in.Title), in.Description, customDomain, in.LogoURL, accent, theme, isPublic, pwHash, showLatency).
		Scan(&id)
	if err != nil {
		return model.StatusPage{}, mapErr(err)
	}

	if err := replaceStatusPageGroupsTx(ctx, tx, id, in.Groups); err != nil {
		return model.StatusPage{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return model.StatusPage{}, err
	}
	return s.GetStatusPage(ctx, id)
}

func (s *Store) UpdateStatusPage(ctx context.Context, id uuid.UUID, in StatusPageInput) (model.StatusPage, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.StatusPage{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var slug, title, desc, logo, accent, theme, pwHash string
	var customDomain *string
	var isPublic, showLatency bool
	err = tx.QueryRow(ctx, `
		SELECT slug, title, description, custom_domain, logo_url, accent_color, theme, is_public, password_hash, show_latency
		FROM status_pages WHERE id = $1
	`, id).Scan(&slug, &title, &desc, &customDomain, &logo, &accent, &theme, &isPublic, &pwHash, &showLatency)
	if err != nil {
		return model.StatusPage{}, mapErr(err)
	}

	if strings.TrimSpace(in.Slug) != "" {
		slug = Slugify(in.Slug)
	}
	if strings.TrimSpace(in.Title) != "" {
		title = strings.TrimSpace(in.Title)
	}
	// Description is always replaced on update so the dashboard can clear it.
	desc = in.Description
	if in.CustomDomain != nil {
		if strings.TrimSpace(*in.CustomDomain) == "" {
			customDomain = nil
		} else {
			cd, normErr := normalizeCustomDomain(*in.CustomDomain)
			if normErr != nil {
				return model.StatusPage{}, normErr
			}
			customDomain = &cd
		}
	}
	logo = strings.TrimSpace(in.LogoURL)
	if strings.TrimSpace(in.AccentColor) != "" {
		accent = strings.TrimSpace(in.AccentColor)
	}
	if strings.TrimSpace(in.Theme) != "" {
		theme = strings.TrimSpace(in.Theme)
	}
	if in.IsPublic != nil {
		isPublic = *in.IsPublic
	}
	if in.ShowLatency != nil {
		showLatency = *in.ShowLatency
	}
	if in.Password != nil {
		if *in.Password == "" {
			pwHash = ""
		} else {
			pwHash, err = auth.HashPassword(*in.Password)
			if err != nil {
				return model.StatusPage{}, err
			}
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE status_pages
		SET slug = $2, title = $3, description = $4, custom_domain = $5, logo_url = $6,
		    accent_color = $7, theme = $8, is_public = $9, password_hash = $10, show_latency = $11,
		    updated_at = now()
		WHERE id = $1
	`, id, slug, title, desc, customDomain, logo, accent, theme, isPublic, pwHash, showLatency); err != nil {
		return model.StatusPage{}, mapErr(err)
	}

	if in.Groups != nil {
		if err := replaceStatusPageGroupsTx(ctx, tx, id, in.Groups); err != nil {
			return model.StatusPage{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return model.StatusPage{}, err
	}
	return s.GetStatusPage(ctx, id)
}

func (s *Store) UpsertStatusPageBySlug(ctx context.Context, in StatusPageInput) (model.StatusPage, error) {
	existing, err := s.GetStatusPageBySlug(ctx, Slugify(in.Slug))
	if err == nil {
		return s.UpdateStatusPage(ctx, existing.ID, in)
	}
	if !errors.Is(err, ErrNotFound) {
		return model.StatusPage{}, err
	}
	return s.CreateStatusPage(ctx, in)
}

func replaceStatusPageGroupsTx(ctx context.Context, tx pgx.Tx, pageID uuid.UUID, groups []StatusPageGroupInput) error {
	if _, err := tx.Exec(ctx, `DELETE FROM status_page_monitors WHERE status_page_id = $1`, pageID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM status_page_groups WHERE status_page_id = $1`, pageID); err != nil {
		return err
	}

	for gi, g := range groups {
		name := strings.TrimSpace(g.Name)
		if name == "" {
			name = "Services"
		}
		pos := g.Position
		if pos == 0 {
			pos = gi
		}
		var gid uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO status_page_groups (status_page_id, name, position)
			VALUES ($1, $2, $3)
			RETURNING id
		`, pageID, name, pos).Scan(&gid); err != nil {
			return err
		}

		for mi, item := range g.Items {
			mpos := item.Position
			if mpos == 0 {
				mpos = mi
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO status_page_monitors (status_page_id, group_id, monitor_id, display_name, position)
				VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (status_page_id, monitor_id) DO UPDATE SET
					group_id = EXCLUDED.group_id,
					display_name = EXCLUDED.display_name,
					position = EXCLUDED.position
			`, pageID, gid, item.MonitorID, strings.TrimSpace(item.DisplayName), mpos); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) DeleteStatusPage(ctx context.Context, id uuid.UUID) error {
	ct, err := s.pool.Exec(ctx, `DELETE FROM status_pages WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// StatusSubscriberTarget is a verified subscriber notification destination.
type StatusSubscriberTarget struct {
	Type      string
	Target    string
	Token     string
	PageSlug  string
	PageTitle string
}

func validateSubscriberTarget(subType, target string) (string, string, error) {
	subType = strings.ToLower(strings.TrimSpace(subType))
	if subType != "email" && subType != "webhook" {
		return "", "", invalidf("subscriber type must be email or webhook")
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return "", "", invalidf("subscriber target is required")
	}
	if subType == "email" {
		addr, err := mail.ParseAddress(target)
		if err != nil || addr.Address != target {
			return "", "", invalidf("invalid email address")
		}
	} else {
		u, err := url.Parse(target)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return "", "", invalidf("invalid webhook URL")
		}
	}
	return subType, target, nil
}

// CreatePendingSubscriber stores an unverified subscriber and returns its
// confirmation/unsubscribe token. alreadyVerified is true when the address was
// already confirmed earlier.
func (s *Store) CreatePendingSubscriber(ctx context.Context, slug, subType, target string) (token string, alreadyVerified bool, pageTitle string, err error) {
	subType, target, err = validateSubscriberTarget(subType, target)
	if err != nil {
		return "", false, "", err
	}
	var pageID uuid.UUID
	err = s.pool.QueryRow(ctx, `
		SELECT id, title FROM status_pages WHERE slug = $1 AND is_public = true
	`, slug).Scan(&pageID, &pageTitle)
	if err != nil {
		return "", false, "", mapErr(err)
	}
	var verified bool
	err = s.pool.QueryRow(ctx, `
		INSERT INTO status_subscribers (status_page_id, type, target, verified)
		VALUES ($1, $2, $3, false)
		ON CONFLICT (status_page_id, type, target) DO UPDATE SET target = EXCLUDED.target
		RETURNING unsubscribe_token, verified
	`, pageID, subType, target).Scan(&token, &verified)
	if err != nil {
		return "", false, "", err
	}
	return token, verified, pageTitle, nil
}

// ConfirmStatusSubscriber marks a pending subscriber as verified by token and
// returns the status page slug.
func (s *Store) ConfirmStatusSubscriber(ctx context.Context, token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", ErrNotFound
	}
	var slug string
	err := s.pool.QueryRow(ctx, `
		UPDATE status_subscribers s
		SET verified = true
		FROM status_pages p
		WHERE s.status_page_id = p.id AND s.unsubscribe_token = $1
		RETURNING p.slug
	`, token).Scan(&slug)
	if err != nil {
		return "", mapErr(err)
	}
	return slug, nil
}

// UnsubscribeStatusSubscriber removes a subscriber by token.
func (s *Store) UnsubscribeStatusSubscriber(ctx context.Context, token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", ErrNotFound
	}
	var slug string
	err := s.pool.QueryRow(ctx, `
		DELETE FROM status_subscribers s
		USING status_pages p
		WHERE s.status_page_id = p.id AND s.unsubscribe_token = $1
		RETURNING p.slug
	`, token).Scan(&slug)
	if err != nil {
		return "", mapErr(err)
	}
	return slug, nil
}

// DeleteStatusSubscriberByToken removes an unverified subscriber.
func (s *Store) DeleteStatusSubscriberByToken(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM status_subscribers WHERE unsubscribe_token = $1 AND verified = false`, token)
	return err
}

// GetPublicStatusAccess returns the public visibility and password hash for a
// status page so handlers can enforce password-protected access.
func (s *Store) GetPublicStatusAccess(ctx context.Context, slug string) (isPublic bool, passwordHash string, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT is_public, password_hash FROM status_pages WHERE slug = $1
	`, slug).Scan(&isPublic, &passwordHash)
	if err != nil {
		return false, "", mapErr(err)
	}
	return isPublic, passwordHash, nil
}

// ListVerifiedSubscribers returns verified subscribers for public pages that
// include any of monitorIDs. An empty monitorIDs slice targets every public page.
func (s *Store) ListVerifiedSubscribers(ctx context.Context, monitorIDs []uuid.UUID) ([]StatusSubscriberTarget, error) {
	ids := monitorIDs
	if ids == nil {
		ids = []uuid.UUID{}
	}
	rows, err := s.pool.Query(ctx, `
		SELECT s.type, s.target, s.unsubscribe_token, p.slug, p.title
		FROM status_subscribers s
		JOIN status_pages p ON p.id = s.status_page_id
		WHERE s.verified = true
		  AND p.is_public = true
		  AND (
		    cardinality($1::uuid[]) = 0
		    OR EXISTS (
		      SELECT 1 FROM status_page_monitors spm
		      WHERE spm.status_page_id = p.id AND spm.monitor_id = ANY($1::uuid[])
		    )
		  )
		ORDER BY p.id, s.created_at
	`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]StatusSubscriberTarget, 0)
	for rows.Next() {
		var t StatusSubscriberTarget
		if err := rows.Scan(&t.Type, &t.Target, &t.Token, &t.PageSlug, &t.PageTitle); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// AddStatusSubscriber registers an email or webhook subscriber on a public status page.
func (s *Store) AddStatusSubscriber(ctx context.Context, slug, subType, target string) error {
	subType, target, err := validateSubscriberTarget(subType, target)
	if err != nil {
		return err
	}
	var pageID uuid.UUID
	if err := s.pool.QueryRow(ctx, `SELECT id FROM status_pages WHERE slug = $1`, slug).Scan(&pageID); err != nil {
		return mapErr(err)
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO status_subscribers (status_page_id, type, target)
		VALUES ($1, $2, $3)
		ON CONFLICT (status_page_id, type, target) DO NOTHING
	`, pageID, subType, target)
	return err
}

// BuildPublicStatusPayload constructs the edge-cacheable public status payload.
// Private or password-protected pages are refused on the unauthenticated path,
// and internal incident metadata (evidence, staff names, source) is stripped.
func (s *Store) BuildPublicStatusPayload(ctx context.Context, slug string) (model.PublicStatusPayload, error) {
	page, err := s.GetStatusPageBySlug(ctx, slug)
	if err != nil {
		return model.PublicStatusPayload{}, err
	}
	if !page.IsPublic {
		return model.PublicStatusPayload{}, ErrNotFound
	}

	var monitorIDs []uuid.UUID
	monitorSet := make(map[uuid.UUID]bool)
	totalMonitors := 0
	downCount := 0
	degradedCount := 0
	maintCount := 0

	for gi := range page.Groups {
		for ii := range page.Groups[gi].Items {
			item := &page.Groups[gi].Items[ii]
			if !monitorSet[item.MonitorID] {
				monitorSet[item.MonitorID] = true
				monitorIDs = append(monitorIDs, item.MonitorID)
			}
			bars, uptime90, bErr := s.BuildDailyBars(ctx, item.MonitorID, 90)
			if bErr == nil {
				item.Bars = bars
				item.Uptime90d = uptime90
				var latSum float64
				var latCnt int
				for _, b := range bars {
					if b.TotalChecks > 0 {
						latSum += b.AvgLatencyMs * float64(b.TotalChecks)
						latCnt += b.TotalChecks
					}
				}
				if latCnt > 0 {
					item.AvgLatMs = round2(latSum / float64(latCnt))
				}
			}

			totalMonitors++
			switch item.Status {
			case model.StatusDown:
				downCount++
			case model.StatusDegraded:
				degradedCount++
			case model.StatusMaintenance:
				maintCount++
			}
		}
	}

	overallStatus := "operational"
	overallLabel := "All Systems Operational"
	switch {
	case downCount > 0 && downCount >= max(1, (totalMonitors+1)/2):
		overallStatus = "major_outage"
		overallLabel = "Major System Outage"
	case downCount > 0:
		overallStatus = "partial_outage"
		overallLabel = "Partial System Outage"
	case degradedCount > 0:
		overallStatus = "degraded"
		overallLabel = "Degraded Performance"
	case maintCount > 0:
		overallStatus = "maintenance"
		overallLabel = "Under Maintenance"
	}

	activeInc := make([]model.Incident, 0)
	pastInc := make([]model.Incident, 0)
	allInc, err := s.ListIncidents(ctx, "")
	if err == nil {
		cutoff := time.Now().UTC().AddDate(0, 0, -30)
		for _, inc := range allInc {
			if !inc.Public {
				continue
			}
			if inc.MonitorID != nil && len(monitorSet) > 0 && !monitorSet[*inc.MonitorID] {
				continue
			}
			pubInc := sanitizePublicIncident(inc)
			if pubInc.Status != model.IncidentResolved {
				activeInc = append(activeInc, pubInc)
			} else if pubInc.StartedAt.After(cutoff) && len(pastInc) < 20 {
				pastInc = append(pastInc, pubInc)
			}
		}
	}

	maint := make([]model.MaintenanceWindow, 0)
	allMaint, err := s.ListMaintenanceWindows(ctx)
	if err == nil {
		cutoff := time.Now().UTC().AddDate(0, 0, -7)
		for _, w := range allMaint {
			if w.Recurrence == "" && w.EndsAt.Before(cutoff) {
				continue
			}
			if len(w.MonitorIDs) > 0 && len(monitorSet) > 0 {
				relevant := false
				for _, mid := range w.MonitorIDs {
					if monitorSet[mid] {
						relevant = true
						break
					}
				}
				if !relevant {
					continue
				}
			}
			maint = append(maint, w)
			if w.Active && overallStatus == "operational" {
				overallStatus = "maintenance"
				overallLabel = "Scheduled Maintenance in Progress"
			}
		}
	}

	return model.PublicStatusPayload{
		Page:            page,
		OverallStatus:   overallStatus,
		OverallLabel:    overallLabel,
		Groups:          page.Groups,
		ActiveIncidents: activeInc,
		PastIncidents:   pastInc,
		Maintenance:     maint,
		CachedAt:        time.Now().UTC(),
		Stale:           false,
	}, nil
}

func sanitizePublicIncident(inc model.Incident) model.Incident {
	updates := make([]model.IncidentUpdate, 0, len(inc.Updates))
	for _, u := range inc.Updates {
		u.Author = ""
		updates = append(updates, u)
	}
	inc.Evidence = nil
	inc.AcknowledgedBy = ""
	inc.AcknowledgedAt = nil
	inc.Source = ""
	inc.Updates = updates
	return inc
}

func nullableJSON(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	return raw
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
