package agent

import (
	"flag"
	"log"
	"os"
	"strconv"
)

type Config struct {
	ServerHost     *string
	ReportInterval *int
	PoolInterval   *int
	KeySHA         *string
	RateLimit      *int
}

// loadCfg чтение параметров клиента из флагов и env
func loadCfg() Config {
	cfg := Config{}
	cfg.ServerHost = flag.String("a", "localhost:8080", "Set the path to the metrics endpoint")
	cfg.ReportInterval = flag.Int("r", 10, "Set report interval in seconds")
	cfg.PoolInterval = flag.Int("p", 2, "Set pool interval in seconds")
	cfg.KeySHA = flag.String("k", "", "Key for SHA algorithm")
	cfg.RateLimit = flag.Int("l", 2, "Set rate limit to send metrics")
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

	if val, ok := os.LookupEnv("RATE_LIMIT"); ok {
		valInt, err := strconv.Atoi(val)
		if err != nil {
			log.Fatalf("Could not parse RATE_LIMIT environment variable, %v", err)
			return Config{}
		}
		*cfg.RateLimit = valInt
	}

	return cfg
}
