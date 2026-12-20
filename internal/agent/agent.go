package agent

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"sync"
	"time"
	"yandex-go-musthave-metrics-tpl/internal/model"
	"yandex-go-musthave-metrics-tpl/internal/service/agent"
)

type Agent struct {
	metrics         []model.Metrics // актуальные метрики
	poolCnt         int64           // счетчик опроса метрик
	poolTicker      *time.Ticker    // тикер опроса метрик
	reportTicker    *time.Ticker    // тикер отправки метрик
	mutex           *sync.Mutex
	cfg             Config
	maxRetries      int                   // число ретраев для отправки метрик
	retriesInterval map[int]time.Duration // интервалы для ретраев
}

func NewAgent() *Agent {
	cfg := loadCfg()
	return &Agent{
		poolTicker:      time.NewTicker((time.Duration)(*cfg.PoolInterval) * time.Second),
		reportTicker:    time.NewTicker((time.Duration)(*cfg.ReportInterval) * time.Second),
		cfg:             cfg,
		maxRetries:      3,
		retriesInterval: map[int]time.Duration{0: 1, 1: 3, 2: 5},
		mutex:           &sync.Mutex{},
	}
}

func (a *Agent) Run(ctx context.Context) {
	log.Println("Agent listening on", *a.cfg.ServerHost)
	go a.getMetrics(ctx)
	go a.sendMetrics(ctx)
	select {
	case <-ctx.Done():
		return
	}
}

// getMetrics запуск получения метрик в горутинах
func (a *Agent) getMetrics(ctx context.Context) {
	var metrics1, metrics2 []model.Metrics

	res1 := a.getRuntimeMetrics(ctx)
	res2 := a.getGopsMetrics(ctx)

	for {
		select {
		case m, ok := <-res1:
			if !ok {
				return
			}
			metrics1 = m
		case <-ctx.Done():
			return

		}

		select {
		case m, ok := <-res2:
			if !ok {
				return
			}
			metrics2 = m
		case <-ctx.Done():
			return

		}
		a.mutex.Lock()
		a.metrics = append(a.metrics, metrics1...)
		a.metrics = append(a.metrics, metrics2...)
		a.poolCnt++
		a.mutex.Unlock()
	}
}

// getRuntimeMetrics получение runtime метрик
func (a *Agent) getRuntimeMetrics(ctx context.Context) chan []model.Metrics {
	output := make(chan []model.Metrics)
	go func() {
		t := time.NewTicker((time.Duration)(*a.cfg.PoolInterval) * time.Second)
		defer t.Stop()
		defer close(output)
		for {
			select {
			case <-t.C:
				output <- agent.GetRuntimeMetrics()
				log.Println("getRuntimeMetrics")
			case <-ctx.Done():
				return
			}
		}
	}()

	return output
}

// getGopsMetrics получение gops метрик
func (a *Agent) getGopsMetrics(ctx context.Context) chan []model.Metrics {
	output := make(chan []model.Metrics)
	go func() {
		t := time.NewTicker((time.Duration)(*a.cfg.PoolInterval) * time.Second)
		defer t.Stop()
		defer close(output)
		for {
			select {
			case <-t.C:
				output <- agent.GetGopsMetrics()
				log.Println("getGopsMetrics")
			case <-ctx.Done():
				return
			}
		}
	}()

	return output
}

// sendMetrics запуск отправки метрик
func (a *Agent) sendMetrics(ctx context.Context) {
	for {
		select {
		case <-a.reportTicker.C:
			for iter := range a.maxRetries {
				err := a.sendArrayJSON()
				if err != nil {
					log.Println("Error sending metrics to server:", err)
					time.Sleep(a.retriesInterval[iter] * time.Second)
					continue
				}
				break
			}
		case <-ctx.Done():
			return
		}
	}
}

// send первая реализация отправки метрик в url
//func send(c http.Client, serverHost string, m model.Metrics) {
//	urlReq := &url.URL{}
//	if m.MType == model.Counter {
//		urlReq = &url.URL{Scheme: "http", Host: serverHost, Path: fmt.Sprintf("/update/%s/%s/%v", m.MType, m.ID, *m.Delta)}
//	} else {
//		urlReq = &url.URL{Scheme: "http", Host: serverHost, Path: fmt.Sprintf("/update/%s/%s/%v", m.MType, m.ID, *m.Value)}
//
//	}
//	resp, err := c.Post(urlReq.String(), "text/plain", nil)
//	if err != nil {
//		log.Printf("Could not send request to server, %v/n", err)
//	} else {
//		resp.Body.Close()
//	}
//}

// sendJSON вторая реализация отправки метрик в теле в виде json
//func sendJSON(serverHost string, m model.Metrics) {
//	body := &bytes.Buffer{}
//	urlReq := &url.URL{Scheme: "http", Host: serverHost, Path: "/update/"}
//	gw, err := gzip.NewWriterLevel(body, gzip.BestCompression)
//	if err != nil {
//		fmt.Errorf("Could not create gzip writer, %v/n", err)
//		return
//	}
//
//	err = json.NewEncoder(gw).Encode(m)
//	if err != nil {
//		log.Printf("Could not encode json, %v/n", err)
//		_ = gw.Close()
//		return
//	}
//	if err = gw.Close(); err != nil {
//		log.Printf("Could not close gzip writer, %v/n", err)
//		return
//	}
//
//	req, err := http.NewRequest("POST", urlReq.String(), body)
//	if err != nil {
//		log.Printf("Could not create request, %v/n", err)
//	}
//	req.Header.Set("Content-Encoding", "gzip")
//	req.Header.Set("Content-Type", "application/json")
//	resp, err := http.DefaultClient.Do(req)
//	if err != nil {
//		log.Printf("Could not send request to server, %v/n", err)
//		return
//	}
//	defer resp.Body.Close()
//}

// sendArrayJSON третья реализация отправки метрик в теле в виде json массива
func (a *Agent) sendArrayJSON() error {
	log.Println("Sending metrics...")
	urlReq := &url.URL{Scheme: "http", Host: *a.cfg.ServerHost, Path: "/updates/"}
	fmt.Println(a.metrics)
	var data []byte
	//if *a.cfg.KeySHA != "" {
	err := errors.New("")
	a.mutex.Lock()
	delta := a.poolCnt
	a.poolCnt = 0
	a.metrics = append(a.metrics, model.Metrics{
		ID:    "PollCount",
		MType: model.Counter,
		Delta: &delta,
		Value: nil,
		Hash:  "",
	})
	a.mutex.Unlock()
	data, err = json.Marshal(a.metrics)
	if err != nil {
		return fmt.Errorf("could not marshal body, %w", err)
	}
	//}

	// Сжимаем JSON.
	body := &bytes.Buffer{}
	gw, err := gzip.NewWriterLevel(body, gzip.BestCompression)
	if err != nil {
		return fmt.Errorf("could not create gzip writer: %w", err)
	}

	_, err = gw.Write(data)
	if err != nil {
		_ = gw.Close()
		return fmt.Errorf("could not write to compressor: %w", err)
	}

	if err = gw.Close(); err != nil {
		return fmt.Errorf("could not close gzip writer, %w", err)
	}

	req, err := http.NewRequest("POST", urlReq.String(), body)
	if err != nil {
		return fmt.Errorf("could not create request, %w", err)
	}
	req.Header.Set("Content-Encoding", "gzip")
	req.Header.Set("Content-Type", "application/json")
	if *a.cfg.KeySHA != "" {
		req.Header.Set("HashSHA256", getSign(data, *a.cfg.KeySHA))
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("could not send request to server, %w", err)
	}
	defer resp.Body.Close()

	buff, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("could not read response, %w", err)
	}
	fmt.Println(string(buff))

	return nil
}

// getSign генерация подписи sha256 в формате hex
func getSign(data []byte, secretKey string) string {
	h := hmac.New(sha256.New, []byte(secretKey))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}
