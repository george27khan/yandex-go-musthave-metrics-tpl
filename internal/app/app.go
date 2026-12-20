package app

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	config "yandex-go-musthave-metrics-tpl/internal/config/server"
	h "yandex-go-musthave-metrics-tpl/internal/handler"
	"yandex-go-musthave-metrics-tpl/internal/handler/middleware"
	"yandex-go-musthave-metrics-tpl/internal/repository/dbstorage"
	"yandex-go-musthave-metrics-tpl/internal/repository/filestorage"
	"yandex-go-musthave-metrics-tpl/internal/repository/memstorage"
	s "yandex-go-musthave-metrics-tpl/internal/service/server"

	"github.com/go-chi/chi/v5"
)

// Run запуск сервера
func Run() {
	logger := slog.New(
		slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
			Level: slog.LevelDebug,
		}),
	)
	cfg, err := config.LoadConfig()
	if err != nil {
		logger.Error("Error loading config", "error", err.Error())
		os.Exit(1)
	}

	var repository s.MetricRepository
	var db *dbstorage.DBStorage

	if *cfg.DSN != "" {
		db, err = dbstorage.New(*cfg.DSN)
		if err != nil {
			return
		}
		defer db.Close()
		repository = db
	} else {
		repository = memstorage.NewMemStorage()
	}

	fs, err := filestorage.NewFileStorage(repository, *cfg.FileStoragePath, *cfg.StoreInterval, logger)
	if err != nil {
		logger.Error("Error creating file storage", "error", err.Error())
		os.Exit(1)
	}
	service := s.NewMetricService(repository, fs, *cfg.StoreInterval == 0)
	handler := h.NewMetricHandler(service, logger)
	middlewareLogger := middleware.NewMiddleware(logger)
	middlewareSign := middleware.NewMiddlewareSign(*cfg.KeySHA)
	r := chi.NewRouter()
	// добавление middleware
	router := r.With(middlewareLogger.WithLogger, middleware.WithCompression, middlewareSign.WithSign)

	router.Post("/update/{type}/{name}/{value}", handler.Update)
	router.Get("/value/{type}/{name}", handler.Get)
	router.Post("/update/", handler.UpdateJSON)
	router.Post("/updates/", handler.UpdatesJSON)
	router.Post("/value/", handler.GetJSON)
	router.Get("/", handler.GetAll)
	router.Get("/ping", handler.GetAll)

	// загрузка данных с файла в репозиторий
	if *cfg.Restore {
		err = fs.Load(context.Background())
		if err != nil {
			logger.Error("Error loading metrics from file", "error", err.Error())
		}
	}

	// запуск синхронизации файла с репозиторием
	go func() {
		err = fs.Run(context.Background())
		if err != nil {
			logger.Error("Error file storage", "error", err.Error())
		}
	}()

	logger.Info("Listening on", slog.String("address", *cfg.Host))
	if err = http.ListenAndServe(*cfg.Host, router); err != nil {
		logger.Error("server error", "error", err.Error())
	}
}
