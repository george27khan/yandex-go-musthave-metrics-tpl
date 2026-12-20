package main

import (
	"context"
	"yandex-go-musthave-metrics-tpl/internal/agent"
)

func main() {
	a := agent.NewAgent()
	a.Run(context.Background())
}
