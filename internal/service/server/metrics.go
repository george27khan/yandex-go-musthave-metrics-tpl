package server

import (
	"context"
	"errors"
	"io"
	"net"
	"time"
	"yandex-go-musthave-metrics-tpl/internal/model"
	storage "yandex-go-musthave-metrics-tpl/internal/repository/postgres"

	"github.com/jackc/pgx/v5/pgconn"
)

// var _ MetricRepository = (*storage.MemStorage)(nil)
//
//go:generate mockgen -package server -source=metrics.go -destination=mock_metrics_test.go
var _ MetricRepository = (*storage.DBStorage)(nil)

type MetricRepository interface {
	Add(ctx context.Context, m model.Metrics) error
	AddList(ctx context.Context, m []model.Metrics) error
	Get(ctx context.Context, name string) (model.Metrics, error)
	GetAll(ctx context.Context) ([]model.Metrics, error)
	Ping(ctx context.Context) error
}

type MetricFile interface {
	Save(ctx context.Context) error
}

type MetricService struct {
	repository      MetricRepository
	fileStorage     MetricFile
	snc             bool
	maxRetries      int
	retriesInterval map[int]time.Duration
}

func NewMetricService(mr MetricRepository, mf MetricFile, snc bool) *MetricService {
	return &MetricService{
		repository:      mr,
		fileStorage:     mf,
		snc:             snc,
		maxRetries:      3,
		retriesInterval: map[int]time.Duration{0: 1, 1: 3, 2: 5},
	}
}

// Add добавление одной метрики
func (s *MetricService) Add(ctx context.Context, m model.Metrics) error {
	var (
		err error
	)
	for iter := range s.maxRetries {
		if err = s.repository.Add(ctx, m); isConnectionError(err) {
			time.Sleep(s.retriesInterval[iter] * time.Second)
			continue
		}
		break
	}
	if err != nil {
		return err
	}
	if s.snc {
		return s.fileStorage.Save(ctx)
	}
	return nil
}

// AddList добавление списка метрик
func (s *MetricService) AddList(ctx context.Context, m []model.Metrics) error {
	var (
		err error
	)
	for iter := range s.maxRetries {
		if err = s.repository.AddList(ctx, m); isConnectionError(err) {
			time.Sleep(s.retriesInterval[iter] * time.Second)
			continue
		}
		break
	}
	return err
}

// GetAll получение всех метрик
func (s *MetricService) GetAll(ctx context.Context) ([]model.Metrics, error) {
	var (
		err     error
		metrics []model.Metrics
	)
	for iter := range s.maxRetries {
		metrics, err = s.repository.GetAll(ctx)
		if isConnectionError(err) {
			time.Sleep(s.retriesInterval[iter] * time.Second)
			continue
		}
		break
	}

	if err != nil {
		return nil, err
	}
	return metrics, nil
}

// GetMetric получение метрики
func (s *MetricService) GetMetric(ctx context.Context, m model.Metrics) (model.Metrics, error) {
	var (
		err    error
		metric model.Metrics
	)
	for iter := range s.maxRetries {
		metric, err = s.repository.Get(ctx, m.ID)
		if isConnectionError(err) {
			time.Sleep(s.retriesInterval[iter] * time.Second)
			continue
		}
		break
	}
	if err != nil {
		return model.Metrics{}, err
	}
	return metric, nil
}

// PingRepository пинг для бд
func (s *MetricService) PingRepository(ctx context.Context) error {
	return s.repository.Ping(ctx)
}

// isConnectionError проверка ошибки на проблему соединения с БД
func isConnectionError(err error) bool {
	if err == nil {
		return false
	}

	var connectErr *pgconn.ConnectError
	var netErr *net.OpError

	return errors.As(err, &connectErr) ||
		errors.Is(err, pgconn.ErrConnClosed) ||
		errors.As(err, &netErr) ||
		errors.Is(err, io.EOF) ||
		errors.Is(err, context.DeadlineExceeded)
}
