package postgres

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tecs/pvz-service/internal/domain"
)

type Repository struct {
	pool *pgxpool.Pool
}

func (r *Repository) Pool() *pgxpool.Pool {
	return r.pool
}

func New(ctx context.Context, dsn string) (*Repository, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err = pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Repository{pool: pool}, nil
}

func (r *Repository) Close() {
	r.pool.Close()
}

func (r *Repository) CreateUser(ctx context.Context, email string, passwordHash string, role domain.Role) (domain.User, error) {
	q := `INSERT INTO users (email, password_hash, role) VALUES ($1,$2,$3) RETURNING id, email, password_hash, role`
	var u domain.User
	err := r.pool.QueryRow(ctx, q, email, passwordHash, string(role)).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Role)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.User{}, domain.ErrUserAlreadyExists
		}
		return domain.User{}, err
	}
	return u, nil
}

func (r *Repository) GetUserByEmail(ctx context.Context, email string) (domain.User, error) {
	q := `SELECT id, email, password_hash, role FROM users WHERE email = $1`
	var u domain.User
	err := r.pool.QueryRow(ctx, q, email).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Role)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, domain.ErrInvalidCredentials
		}
		return domain.User{}, err
	}
	return u, nil
}

func (r *Repository) CreatePVZ(ctx context.Context, city domain.City) (domain.PVZ, error) {
	q := `
		INSERT INTO pvz (city_id)
		VALUES ((SELECT id FROM cities WHERE name = $1))
		RETURNING id, registration_date, (SELECT name FROM cities WHERE id = city_id)
	`
	var p domain.PVZ
	err := r.pool.QueryRow(ctx, q, string(city)).Scan(&p.ID, &p.RegistrationDate, &p.City)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.PVZ{}, domain.ErrInvalidCity
		}
		return domain.PVZ{}, err
	}
	return p, nil
}

func (r *Repository) ListPVZ(ctx context.Context) ([]domain.PVZ, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT p.id, p.registration_date, c.name
		FROM pvz p
		JOIN cities c ON c.id = p.city_id
		ORDER BY p.registration_date DESC, p.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	res := make([]domain.PVZ, 0)
	for rows.Next() {
		var p domain.PVZ
		if err = rows.Scan(&p.ID, &p.RegistrationDate, &p.City); err != nil {
			return nil, err
		}
		res = append(res, p)
	}
	return res, rows.Err()
}

func (r *Repository) ListPVZReports(ctx context.Context, startDate *time.Time, endDate *time.Time, page int, limit int) ([]domain.PVZReport, error) {
	offset := (page - 1) * limit

	args := []any{limit, offset}
	filter := ""
	if startDate != nil || endDate != nil {
		clauses := make([]string, 0, 2)
		if startDate != nil {
			args = append(args, *startDate)
			clauses = append(clauses, fmt.Sprintf("r.date_time >= $%d", len(args)))
		}
		if endDate != nil {
			args = append(args, *endDate)
			clauses = append(clauses, fmt.Sprintf("r.date_time <= $%d", len(args)))
		}
		filter = "WHERE EXISTS (SELECT 1 FROM receptions r WHERE r.pvz_id = p.id AND " + strings.Join(clauses, " AND ") + ")"
	}

	pvzRows, err := r.pool.Query(ctx, `
		SELECT p.id, p.registration_date, c.name
		FROM pvz p
		JOIN cities c ON c.id = p.city_id
		`+filter+`
		ORDER BY p.registration_date DESC, p.id DESC
		LIMIT $1 OFFSET $2`, args...)
	if err != nil {
		return nil, err
	}
	defer pvzRows.Close()

	reports := make([]domain.PVZReport, 0)
	pvzIDs := make([]string, 0)
	for pvzRows.Next() {
		var p domain.PVZ
		if err = pvzRows.Scan(&p.ID, &p.RegistrationDate, &p.City); err != nil {
			return nil, err
		}
		reports = append(reports, domain.PVZReport{PVZ: p, Receptions: []domain.ReceptionWithProducts{}})
		pvzIDs = append(pvzIDs, p.ID)
	}
	if err = pvzRows.Err(); err != nil {
		return nil, err
	}
	if len(pvzIDs) == 0 {
		return reports, nil
	}

	indexByPVZ := map[string]int{}
	for i := range reports {
		indexByPVZ[reports[i].PVZ.ID] = i
	}

	receptionArgs := []any{pvzIDs}
	receptionWhere := "r.pvz_id = ANY($1)"
	if startDate != nil {
		receptionArgs = append(receptionArgs, *startDate)
		receptionWhere += fmt.Sprintf(" AND r.date_time >= $%d", len(receptionArgs))
	}
	if endDate != nil {
		receptionArgs = append(receptionArgs, *endDate)
		receptionWhere += fmt.Sprintf(" AND r.date_time <= $%d", len(receptionArgs))
	}

	receptionRows, err := r.pool.Query(ctx, `
		SELECT r.id, r.date_time, r.pvz_id, s.name
		FROM receptions r
		JOIN reception_statuses s ON s.id = r.status_id
		WHERE `+receptionWhere+`
		ORDER BY r.date_time DESC, r.id DESC`, receptionArgs...)
	if err != nil {
		return nil, err
	}
	defer receptionRows.Close()

	receptionByID := map[string]*domain.ReceptionWithProducts{}
	receptionIDs := make([]string, 0)
	for receptionRows.Next() {
		var rec domain.Reception
		if err = receptionRows.Scan(&rec.ID, &rec.DateTime, &rec.PVZID, &rec.Status); err != nil {
			return nil, err
		}
		i := indexByPVZ[rec.PVZID]
		reports[i].Receptions = append(reports[i].Receptions, domain.ReceptionWithProducts{Reception: rec, Products: []domain.Product{}})
		last := &reports[i].Receptions[len(reports[i].Receptions)-1]
		receptionByID[rec.ID] = last
		receptionIDs = append(receptionIDs, rec.ID)
	}
	if err = receptionRows.Err(); err != nil {
		return nil, err
	}
	if len(receptionIDs) == 0 {
		return reports, nil
	}

	productRows, err := r.pool.Query(ctx, `
		SELECT p.id, p.date_time, p.reception_id, t.name
		FROM products p
		JOIN product_types t ON t.id = p.type_id
		WHERE p.reception_id = ANY($1)
		ORDER BY p.date_time DESC, p.id DESC`, receptionIDs)
	if err != nil {
		return nil, err
	}
	defer productRows.Close()

	for productRows.Next() {
		var pr domain.Product
		if err = productRows.Scan(&pr.ID, &pr.DateTime, &pr.ReceptionID, &pr.Type); err != nil {
			return nil, err
		}
		if rec, ok := receptionByID[pr.ReceptionID]; ok {
			rec.Products = append(rec.Products, pr)
		}
	}
	if err = productRows.Err(); err != nil {
		return nil, err
	}

	for i := range reports {
		sort.SliceStable(reports[i].Receptions, func(a, b int) bool {
			return reports[i].Receptions[a].Reception.DateTime.After(reports[i].Receptions[b].Reception.DateTime)
		})
	}

	return reports, nil
}

func (r *Repository) CreateReception(ctx context.Context, pvzID string) (domain.Reception, error) {
	var out domain.Reception
	err := r.withTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pvz WHERE id = $1)`, pvzID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return domain.ErrPVZNotFound
		}

		var existingID string
		err := tx.QueryRow(ctx, `
			SELECT r.id
			FROM receptions r
			JOIN reception_statuses s ON s.id = r.status_id
			WHERE r.pvz_id = $1 AND s.name = 'in_progress'
			LIMIT 1
			FOR UPDATE`, pvzID).Scan(&existingID)
		if err == nil {
			return domain.ErrReceptionAlreadyOpen
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		return tx.QueryRow(ctx, `
			INSERT INTO receptions (pvz_id, status_id)
			VALUES ($1, (SELECT id FROM reception_statuses WHERE name = 'in_progress'))
			RETURNING id, date_time, pvz_id, 'in_progress'`, pvzID).Scan(&out.ID, &out.DateTime, &out.PVZID, &out.Status)
	})
	if err != nil {
		return domain.Reception{}, err
	}
	return out, nil
}

func (r *Repository) AddProductToOpenReception(ctx context.Context, pvzID string, productType domain.ProductType) (domain.Product, error) {
	var out domain.Product
	err := r.withTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		receptionID, err := getOpenReceptionID(ctx, tx, pvzID)
		if err != nil {
			return err
		}

		q := `
			INSERT INTO products (reception_id, type_id)
			VALUES ($1, (SELECT id FROM product_types WHERE name = $2))
			RETURNING id, date_time, reception_id, $2
		`
		if err = tx.QueryRow(ctx, q, receptionID, string(productType)).Scan(&out.ID, &out.DateTime, &out.ReceptionID, &out.Type); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrInvalidProductType
			}
			return err
		}
		return nil
	})
	if err != nil {
		return domain.Product{}, err
	}
	return out, nil
}

func (r *Repository) DeleteLastProductFromOpenReception(ctx context.Context, pvzID string) error {
	return r.withTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		receptionID, err := getOpenReceptionID(ctx, tx, pvzID)
		if err != nil {
			return err
		}

		var productID string
		err = tx.QueryRow(ctx, `
			SELECT id FROM products
			WHERE reception_id = $1
			ORDER BY date_time DESC, id DESC
			LIMIT 1
			FOR UPDATE`, receptionID).Scan(&productID)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNoProductsToDelete
		}
		if err != nil {
			return err
		}

		_, err = tx.Exec(ctx, `DELETE FROM products WHERE id = $1`, productID)
		return err
	})
}

func (r *Repository) CloseOpenReception(ctx context.Context, pvzID string) (domain.Reception, error) {
	var out domain.Reception
	err := r.withTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		receptionID, err := getOpenReceptionID(ctx, tx, pvzID)
		if err != nil {
			return err
		}
		q := `
			UPDATE receptions
			SET status_id = (SELECT id FROM reception_statuses WHERE name = 'close')
			WHERE id = $1
			RETURNING id, date_time, pvz_id, 'close'
		`
		if err = tx.QueryRow(ctx, q, receptionID).Scan(&out.ID, &out.DateTime, &out.PVZID, &out.Status); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return domain.Reception{}, err
	}
	return out, nil
}

func getOpenReceptionID(ctx context.Context, tx pgx.Tx, pvzID string) (string, error) {
	var receptionID string
	err := tx.QueryRow(ctx, `
		SELECT r.id
		FROM receptions r
		JOIN reception_statuses s ON s.id = r.status_id
		WHERE r.pvz_id = $1 AND s.name = 'in_progress'
		ORDER BY r.date_time DESC, r.id DESC
		LIMIT 1
		FOR UPDATE`, pvzID).Scan(&receptionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domain.ErrReceptionNotFound
	}
	if err != nil {
		return "", err
	}
	return receptionID, nil
}

func (r *Repository) withTx(ctx context.Context, fn func(context.Context, pgx.Tx) error) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = fn(ctx, tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
