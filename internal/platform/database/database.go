package database

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"strconv"
	"time"

	"diary-api/internal/platform/config"

	"github.com/go-sql-driver/mysql"
)

func New(ctx context.Context, cfg config.DatabaseConfig) (*sql.DB, error) {
	mysqlConfig := mysql.NewConfig()

	mysqlConfig.User = cfg.User
	mysqlConfig.Passwd = cfg.Password
	mysqlConfig.Net = "tcp"
	mysqlConfig.Addr = net.JoinHostPort(
		cfg.Host,
		strconv.Itoa(cfg.Port),
	)
	mysqlConfig.DBName = cfg.Name
	mysqlConfig.ParseTime = true
	mysqlConfig.Loc = time.UTC

	mysqlConfig.Timeout = 5 * time.Second
	mysqlConfig.ReadTimeout = 10 * time.Second
	mysqlConfig.WriteTimeout = 10 * time.Second

	mysqlConfig.Params = map[string]string{
		"charset":   "utf8mb4",
		"time_zone": "'+00:00'",
	}

	db, err := sql.Open("mysql", mysqlConfig.FormatDSN())
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	db.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := db.PingContext(pingCtx); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return db, nil
}
