package agent

import (
	"bytes"
	"compress/gzip"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"
	"yandex-go-musthave-metrics-tpl/internal/model"
	"yandex-go-musthave-metrics-tpl/internal/service/agent"
)

type Config struct {
	ServerHost     *string
	ReportInterval *int
	PoolInterval   *int
	KeySHA         *string
}

func Run() {
	const maxRetries = 3
	var (
		metrics         []model.Metrics
		poolCnt         int64 = 0
		retriesInterval       = map[int]time.Duration{0: 1, 1: 3, 2: 5}
	)
	cfg := loadCfg()

	fmt.Println("Agent listening on", *cfg.ServerHost)
	tPool := time.NewTicker((time.Duration)(*cfg.PoolInterval) * time.Second)
	tSend := time.NewTicker((time.Duration)(*cfg.ReportInterval) * time.Second)

	for {
		select {
		case <-tPool.C:
			metrics = agent.GetMetrics()
			poolCnt++
		case <-tSend.C:
			metrics = append(metrics, model.Metrics{
				ID:    "PollCount",
				MType: model.Counter,
				Delta: &poolCnt,
				Value: nil,
				Hash:  "",
			})
			for iter := range maxRetries {
				err := sendArrayJSON(*cfg.ServerHost, metrics, *cfg.KeySHA)
				if err != nil {
					log.Println("Error sending metrics to server:", err)
					time.Sleep(retriesInterval[iter] * time.Second)
					continue
				}
				break
			}
			poolCnt = 0
		}

	}
}

func loadCfg() Config {
	cfg := Config{}
	cfg.ServerHost = flag.String("a", "localhost:8080", "Set the path to the metrics endpoint")
	cfg.ReportInterval = flag.Int("r", 10, "Set report interval in seconds")
	cfg.PoolInterval = flag.Int("p", 2, "Set pool interval in seconds")
	cfg.KeySHA = flag.String("k", "", "Key for SHA algorithm")
	flag.Parse()

	if val, ok := os.LookupEnv("ADDRESS"); ok {
		*cfg.ServerHost = val
	}
	if val, ok := os.LookupEnv("KEY"); ok {
		*cfg.KeySHA = val
	}
	if val, ok := os.LookupEnv("REPORT_INTERVAL"); ok {
		valInt, err := strconv.Atoi(val)
		if err != nil {
			log.Fatalf("Could not parse REPORT_INTERVAL environment variable, %v", err)
			return Config{}
		}
		*cfg.ReportInterval = valInt
	}
	if val, ok := os.LookupEnv("POOL_INTERVAL"); ok {
		valInt, err := strconv.Atoi(val)
		if err != nil {
			log.Fatalf("Could not parse POOL_INTERVAL environment variable, %v", err)
			return Config{}
		}
		*cfg.PoolInterval = valInt
	}
	return cfg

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
func sendArrayJSON(serverHost string, m []model.Metrics, secretKey string) error {

	fmt.Println("Sending metrics to ", m)
	urlReq := &url.URL{Scheme: "http", Host: serverHost, Path: "/updates/"}

	var data []byte
	//if secretKey != "" {
	err := errors.New("")
	data, err = json.Marshal(m)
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
	if secretKey != "" {
		req.Header.Set("HashSHA256", getSign(data, secretKey))
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("could not send request to server, %w", err)
	}
	defer resp.Body.Close()
	for name, values := range resp.Header {
		for _, value := range values {
			fmt.Printf("%s: %s\n", name, value)
		}
	}
	buff, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("could not read response, %w", err)
	}
	fmt.Println(string(buff))

	return nil
}

func getSign(data []byte, secretKey string) string {
	h := hmac.New(sha256.New, []byte(secretKey))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}
