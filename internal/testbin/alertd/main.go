// Збирач окремо (як колишній alertd) — лише для наскрізних тестів internal/collector:
//
//	go build -o /tmp/alertd ./internal/testbin/alertd && ALERTD_BIN=/tmp/alertd go test ./internal/collector
package main

import "github.com/Hyrol7/ukrainealarm-hub/internal/collector"

func main() { collector.Main() }
