package storage

import (
	"database/sql"
	"errors"
	"log"

	_ "github.com/lib/pq"
)

type PostgresStorage struct {
	db *sql.DB
}

var _ Storage = &PostgresStorage{}

func NewPostgresStorage(connStr string) (*PostgresStorage, error) {
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, err
	}

	// urls.hits is the counter shown in the ui, hit_log keeps every redirect
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS urls (
			hash TEXT PRIMARY KEY,
			target TEXT NOT NULL,
			hits INTEGER NOT NULL DEFAULT 0,
			created TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			owner TEXT NOT NULL
		);
		CREATE INDEX IF NOT EXISTS target_idx ON urls (target);
		CREATE TABLE IF NOT EXISTS hit_log (
			id BIGSERIAL PRIMARY KEY,
			hash TEXT NOT NULL REFERENCES urls(hash) ON DELETE CASCADE,
			ip TEXT NOT NULL,
			time TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		);
		CREATE INDEX IF NOT EXISTS hit_log_hash_idx ON hit_log (hash);
	`)
	if err != nil {
		return nil, err
	}

	return &PostgresStorage{db: db}, nil
}

func (s *PostgresStorage) Store(hash, target, owner string) error {
	_, err := s.db.Exec(
		"INSERT INTO urls (hash, target, owner) VALUES ($1, $2, $3)",
		hash, target, owner)
	return err
}

func (s *PostgresStorage) Get(hash string, ip string) (string, error) {
	var target string
	err := s.db.QueryRow(
		"SELECT target FROM urls WHERE hash = $1",
		hash).Scan(&target)
	if err == sql.ErrNoRows {
		return "", errors.New("URL not found")
	}
	if err != nil {
		return "", err
	}

	if ip == "api" {
		return target, nil
	}

	_, err = s.db.Exec(`
		WITH hit AS (UPDATE urls SET hits = hits + 1 WHERE hash = $1 RETURNING hash)
		INSERT INTO hit_log (hash, ip) SELECT hash, $2 FROM hit`,
		hash, ip)

	// errors when updating hit count are not fatal, but must not go unnoticed.
	if err != nil {
		log.Printf("hit %s not recorded: %v", hash, err)
	}
	return target, nil
}

func (s *PostgresStorage) GetURLInfo(hash string) (*URLInfo, error) {
	var info URLInfo
	err := s.db.QueryRow(
		"SELECT hash, target, hits, created, updated, owner FROM urls WHERE hash = $1",
		hash).Scan(&info.Hash, &info.Target, &info.Hits, &info.Created, &info.Updated, &info.Owner)
	if err == sql.ErrNoRows {
		return nil, errors.New("URL not found")
	}
	if err != nil {
		return nil, err
	}
	return &info, nil
}

func (s *PostgresStorage) Close() error {
	return s.db.Close()
}

func (s *PostgresStorage) Search(target string) ([]URLInfo, error) {
	rows, err := s.db.Query(
		"SELECT hash, target, hits, created, updated, owner FROM urls WHERE target LIKE $1",
		"%"+target+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []URLInfo
	for rows.Next() {
		var info URLInfo
		err := rows.Scan(&info.Hash, &info.Target, &info.Hits, &info.Created, &info.Updated, &info.Owner)
		if err != nil {
			return nil, err
		}
		results = append(results, info)
	}
	return results, nil
}

func (s *PostgresStorage) SearchByOwner(owner string) ([]URLInfo, error) {
	rows, err := s.db.Query(
		"SELECT hash, target, hits, created, updated, owner FROM urls WHERE owner = $1",
		owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []URLInfo
	for rows.Next() {
		var info URLInfo
		err := rows.Scan(&info.Hash, &info.Target, &info.Hits, &info.Created, &info.Updated, &info.Owner)
		if err != nil {
			return nil, err
		}
		results = append(results, info)
	}
	return results, nil
}

func (s *PostgresStorage) Delete(hash string) error {
	_, err := s.db.Exec("DELETE FROM urls WHERE hash = $1", hash)
	return err
}
