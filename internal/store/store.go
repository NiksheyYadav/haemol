// Package store is the only place that talks to the database.
// RULE: every function that touches user data takes the owner's id and puts it in the SQL.
// There is deliberately no "get by id" without an owner. A wrong owner looks exactly like "not found".
package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/biomarkly/biomarkly/internal/match"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrations embed.FS

// ErrNotFound is returned when a row does not exist or belongs to someone else.
var ErrNotFound = errors.New("not found")

// Store wraps the connection pool.
type Store struct{ db *pgxpool.Pool }

// New connects and runs migrations (explicitly, at start, never at import).
func New(ctx context.Context, url string) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, err
	}
	s := &Store{db: pool}
	if err := s.migrate(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Close()                         { s.db.Close() }
func (s *Store) Ping(ctx context.Context) error { return s.db.Ping(ctx) }

func (s *Store) migrate(ctx context.Context) error {
	ents, _ := migrations.ReadDir("migrations")
	var names []string
	for _, e := range ents {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, n := range names {
		b, _ := migrations.ReadFile("migrations/" + n)
		if _, err := s.db.Exec(ctx, string(b)); err != nil {
			return fmt.Errorf("migration %s: %w", n, err)
		}
	}
	return nil
}

// NewID makes a random 128-bit id in uuid form.
func NewID() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

func hash(b []byte) []byte { h := sha256.Sum256(b); return h[:] }

// ---------- users and sessions (these are looked up by login, not by owner)

type User struct {
	ID, Email, PWHash string
}

func (s *Store) CreateUser(ctx context.Context, email, pwHash string) (string, error) {
	id := NewID()
	_, err := s.db.Exec(ctx, `INSERT INTO users (id,email,pw_hash) VALUES ($1,$2,$3)`, id, email, pwHash)
	return id, err
}

func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	var u User
	err := s.db.QueryRow(ctx, `SELECT id::text,email,pw_hash FROM users WHERE email=$1`, email).Scan(&u.ID, &u.Email, &u.PWHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

func (s *Store) CountUsersToday(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRow(ctx, `SELECT count(*) FROM users WHERE created_at >= date_trunc('day', now())`).Scan(&n)
	return n, err
}

func (s *Store) CreateSession(ctx context.Context, userID string, ttl time.Duration) (string, error) {
	raw := make([]byte, 32)
	rand.Read(raw)
	tok := hex.EncodeToString(raw)
	_, err := s.db.Exec(ctx, `INSERT INTO sessions (token_hash,user_id,expires_at) VALUES ($1,$2,$3)`, hash([]byte(tok)), userID, time.Now().Add(ttl))
	return tok, err
}

func (s *Store) SessionUser(ctx context.Context, tok string) (string, error) {
	var id string
	err := s.db.QueryRow(ctx, `SELECT user_id::text FROM sessions WHERE token_hash=$1 AND expires_at>now()`, hash([]byte(tok))).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

func (s *Store) DeleteSession(ctx context.Context, tok string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM sessions WHERE token_hash=$1`, hash([]byte(tok)))
	return err
}

// ---------- reports (all owner-scoped)

type Report struct {
	ID            string     `json:"id"`
	Status        string     `json:"status"`
	StatusDetail  string     `json:"status_detail"`
	FileName      string     `json:"file_name"`
	Mime          string     `json:"mime"`
	Pages         int        `json:"pages"`
	Sex           string     `json:"sex"`
	Age           int        `json:"age"`
	Keep          bool       `json:"keep"`
	ConfirmedHash string     `json:"confirmed_hash"`
	CreatedAt     time.Time  `json:"created_at"`
	ConfirmedAt   *time.Time `json:"confirmed_at,omitempty"`
}

const reportCols = `id::text,status,status_detail,file_name,mime,pages,sex,age,keep,confirmed_hash,created_at,confirmed_at`

func scanReport(row pgx.Row) (Report, error) {
	var r Report
	err := row.Scan(&r.ID, &r.Status, &r.StatusDetail, &r.FileName, &r.Mime, &r.Pages, &r.Sex, &r.Age, &r.Keep, &r.ConfirmedHash, &r.CreatedAt, &r.ConfirmedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

func (s *Store) CreateReport(ctx context.Context, owner, fileName, mime string, pages int, data []byte) (string, error) {
	id := NewID()
	sum := sha256.Sum256(data)
	_, err := s.db.Exec(ctx, `INSERT INTO reports (id,owner_id,status,file_name,mime,size_bytes,pages,file,sha256) VALUES ($1,$2,'reading',$3,$4,$5,$6,$7,$8)`,
		id, owner, fileName, mime, len(data), pages, data, hex.EncodeToString(sum[:]))
	return id, err
}

func (s *Store) GetReport(ctx context.Context, owner, id string) (Report, error) {
	return scanReport(s.db.QueryRow(ctx, `SELECT `+reportCols+` FROM reports WHERE id=$1 AND owner_id=$2`, id, owner))
}

func (s *Store) ListReports(ctx context.Context, owner string) ([]Report, error) {
	rows, err := s.db.Query(ctx, `SELECT `+reportCols+` FROM reports WHERE owner_id=$1 ORDER BY created_at DESC LIMIT 100`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Report{}
	for rows.Next() {
		r, err := scanReport(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) ReportFile(ctx context.Context, owner, id string) ([]byte, string, error) {
	var b []byte
	var mime string
	err := s.db.QueryRow(ctx, `SELECT file,mime FROM reports WHERE id=$1 AND owner_id=$2`, id, owner).Scan(&b, &mime)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	return b, mime, err
}

func (s *Store) SetReportStatus(ctx context.Context, owner, id, status, detail string) error {
	ct, err := s.db.Exec(ctx, `UPDATE reports SET status=$3,status_detail=$4 WHERE id=$1 AND owner_id=$2`, id, owner, status, detail)
	if err == nil && ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (s *Store) SetReportFacts(ctx context.Context, owner, id, sex string, age int) error {
	_, err := s.db.Exec(ctx, `UPDATE reports SET sex=$3,age=$4 WHERE id=$1 AND owner_id=$2`, id, owner, sex, age)
	return err
}

func (s *Store) SetKeep(ctx context.Context, owner, id string, keep bool) error {
	ct, err := s.db.Exec(ctx, `UPDATE reports SET keep=$3 WHERE id=$1 AND owner_id=$2`, id, owner, keep)
	if err == nil && ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (s *Store) DeleteReport(ctx context.Context, owner, id string) error {
	ct, err := s.db.Exec(ctx, `DELETE FROM reports WHERE id=$1 AND owner_id=$2`, id, owner)
	if err == nil && ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	_, _ = s.db.Exec(ctx, `INSERT INTO audit (owner_id,report_id,event) VALUES ($1,$2,'report_deleted')`, owner, id)
	return err
}

// DeleteAccount removes the user and, by cascade, every report, file, value and session.
func (s *Store) DeleteAccount(ctx context.Context, owner string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM users WHERE id=$1`, owner)
	_, _ = s.db.Exec(ctx, `INSERT INTO audit (owner_id,event) VALUES ($1,'account_deleted')`, owner)
	return err
}

// PurgeExpired deletes reports older than the retention time unless the owner chose to keep them.
func (s *Store) PurgeExpired(ctx context.Context, older time.Duration) (int64, error) {
	ct, err := s.db.Exec(ctx, `DELETE FROM reports WHERE keep=false AND created_at < $1`, time.Now().Add(-older))
	return ct.RowsAffected(), err
}

func (s *Store) CountReportsToday(ctx context.Context, owner string) (int, error) {
	var n int
	err := s.db.QueryRow(ctx, `SELECT count(*) FROM reports WHERE owner_id=$1 AND created_at >= date_trunc('day', now())`, owner).Scan(&n)
	return n, err
}

// ---------- observations

type Obs struct {
	ID    string            `json:"id"`
	State string            `json:"state"`
	Obs   match.Observation `json:"obs"`
}

func (s *Store) SetObservations(ctx context.Context, owner, reportID string, obs []match.Observation) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM observations WHERE report_id=$1 AND owner_id=$2`, reportID, owner); err != nil {
		return err
	}
	for i, o := range obs {
		b, _ := json.Marshal(o)
		if _, err := tx.Exec(ctx, `INSERT INTO observations (id,owner_id,report_id,position,data) VALUES ($1,$2,$3,$4,$5)`, NewID(), owner, reportID, i, b); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) Observations(ctx context.Context, owner, reportID string) ([]Obs, error) {
	rows, err := s.db.Query(ctx, `SELECT id::text,state,data FROM observations WHERE report_id=$1 AND owner_id=$2 ORDER BY position`, reportID, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Obs{}
	for rows.Next() {
		var o Obs
		var b []byte
		if err := rows.Scan(&o.ID, &o.State, &b); err != nil {
			return nil, err
		}
		json.Unmarshal(b, &o.Obs)
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Store) UpdateObservation(ctx context.Context, owner, reportID, id, state string, o match.Observation) error {
	b, _ := json.Marshal(o)
	ct, err := s.db.Exec(ctx, `UPDATE observations SET state=$4,data=$5 WHERE id=$1 AND owner_id=$2 AND report_id=$3`, id, owner, reportID, state, b)
	if err == nil && ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (s *Store) AddObservation(ctx context.Context, owner, reportID string, o match.Observation) (string, error) {
	var pos int
	if err := s.db.QueryRow(ctx, `SELECT COALESCE(max(position),-1)+1 FROM observations WHERE report_id=$1 AND owner_id=$2`, reportID, owner).Scan(&pos); err != nil {
		return "", err
	}
	id := NewID()
	b, _ := json.Marshal(o)
	_, err := s.db.Exec(ctx, `INSERT INTO observations (id,owner_id,report_id,position,state,data) VALUES ($1,$2,$3,$4,'edited',$5)`, id, owner, reportID, pos, b)
	return id, err
}

func (s *Store) DeleteObservation(ctx context.Context, owner, reportID, id string) error {
	ct, err := s.db.Exec(ctx, `UPDATE observations SET state='deleted' WHERE id=$1 AND owner_id=$2 AND report_id=$3`, id, owner, reportID)
	if err == nil && ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ConfirmReport marks every remaining value as confirmed and stores a hash of the confirmed set.
func (s *Store) ConfirmReport(ctx context.Context, owner, id, setHash string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	ct, err := tx.Exec(ctx, `UPDATE reports SET status='confirmed',confirmed_hash=$3,confirmed_at=now() WHERE id=$1 AND owner_id=$2`, id, owner, setHash)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `UPDATE observations SET state='confirmed' WHERE report_id=$1 AND owner_id=$2 AND state='proposed'`, id, owner); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ReopenReport sends a confirmed report back to review (after an edit), invalidating the explanation.
func (s *Store) ReopenReport(ctx context.Context, owner, id string) error {
	_, err := s.db.Exec(ctx, `UPDATE reports SET status='review',confirmed_hash='',confirmed_at=NULL WHERE id=$1 AND owner_id=$2 AND status='confirmed'`, id, owner)
	return err
}

// ---------- global daily counters (cost caps)

// TakeDaily adds n to today's counter for kind and reports whether it is still within limit.
func (s *Store) TakeDaily(ctx context.Context, kind string, n, limit int) (bool, error) {
	var total int
	err := s.db.QueryRow(ctx, `INSERT INTO usage_daily (day,kind,n) VALUES (current_date,$1,$2)
		ON CONFLICT (day,kind) DO UPDATE SET n = usage_daily.n + EXCLUDED.n RETURNING n`, kind, n).Scan(&total)
	if err != nil {
		return false, err
	}
	if total > limit {
		_, _ = s.db.Exec(ctx, `UPDATE usage_daily SET n = n - $2 WHERE day=current_date AND kind=$1`, kind, n)
		return false, nil
	}
	return true, nil
}

func (s *Store) Usage(ctx context.Context, kind string) (int, error) {
	var n int
	err := s.db.QueryRow(ctx, `SELECT COALESCE(sum(n),0) FROM usage_daily WHERE day=current_date AND kind=$1`, kind).Scan(&n)
	return n, err
}

// CountByReport counts every row that still refers to a report (used by tests to prove deletion).
func (s *Store) CountByReport(ctx context.Context, reportID string) (int, error) {
	var a, b int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM reports WHERE id=$1`, reportID).Scan(&a); err != nil {
		return 0, err
	}
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM observations WHERE report_id=$1`, reportID).Scan(&b); err != nil {
		return 0, err
	}
	return a + b, nil
}

// FailStuck marks reports that have been "reading" for too long (for example after a restart) as failed,
// so the page offers "Try again" instead of waiting forever.
func (s *Store) FailStuck(ctx context.Context, older time.Duration) error {
	_, err := s.db.Exec(ctx, `UPDATE reports SET status='failed', status_detail='Reading was interrupted. Please try again.' WHERE status='reading' AND created_at < $1`, time.Now().Add(-older))
	return err
}
