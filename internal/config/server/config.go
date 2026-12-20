package server

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Host            *string
	StoreInterval   *time.Duration
	FileStoragePath *string
	Restore         *bool
	DSN             *string
	KeySHA          *string
}

// LoadConfig загрузка параметров сервера из флагов и env
func LoadConfig() (Config, error) {
	cfg := Config{}
	cfg.Host = flag.String("a", "localhost:8080", "Address to listen server on")
	cfg.StoreInterval = flag.Duration("i", 15, "Interval to store metrics")
	cfg.FileStoragePath = flag.String("f", "/tmp/metrics-db.json", "Path to file storage path")
	cfg.Restore = flag.Bool("r", true, "Restore metrics from a file")
	cfg.DSN = flag.String("d", "dbstorage://dbstorage:dbstorage@127.0.0.1:5432/metrics?sslmode=disable", "Dns name to use") //dbstorage://dbstorage:dbstorage@127.0.0.1:5432/metrics?sslmode=disable
	cfg.KeySHA = flag.String("k", "", "Key for SHA algorithm")
	flag.Parse()

	if val, ok := os.LookupEnv("ADDRESS"); ok {
		*cfg.Host = val
	}
	if val, ok := os.LookupEnv("STORE_INTERVAL"); ok {
		i, err := strconv.Atoi(val)
		if err != nil {
			return Config{}, fmt.Errorf("STORE_INTERVAL error: %w", err)
		}
		*cfg.StoreInterval = time.Duration(i)
	}
	if val, ok := os.LookupEnv("FILE_STORAGE_PATH"); ok {
		*cfg.FileStoragePath = val
	}
	if val, ok := os.LookupEnv("RESTORE"); ok {
		b, err := strconv.ParseBool(val)
		if err != nil {
			return Config{}, fmt.Errorf("RESTORE error: %w", err)
		}
		*cfg.Restore = b
	}
	if val, ok := os.LookupEnv("DATABASE_DSN"); ok {
		*cfg.DSN = val
	}
	if val, ok := os.LookupEnv("KEY"); ok {
		*cfg.KeySHA = val
	}
	return cfg, nil
}
