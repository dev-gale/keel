package observability

import (
	"database/sql"

	"github.com/prometheus/client_golang/prometheus"
)

type dbStatsCollector struct {
	specs []*prometheus.Desc
	stats func() sql.DBStats
}

func (m *Metrics) RegisterDBStats(stats func() sql.DBStats) {
	names := []struct{ name, help string }{
		{"wait_count", "Connection waits in the application pool."},
		{"wait_duration_seconds", "Time spent waiting for connections in the application pool."},
		{"in_use", "Connections in use."},
		{"idle", "Idle connections."},
		{"open", "Open connections."},
	}
	c := &dbStatsCollector{stats: stats}
	for _, metric := range names {
		c.specs = append(c.specs, prometheus.NewDesc("db_pool_"+metric.name, metric.help, []string{"pool"}, nil))
	}
	m.registry.MustRegister(c)
}

func (c *dbStatsCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, spec := range c.specs {
		ch <- spec
	}
}

func (c *dbStatsCollector) Collect(ch chan<- prometheus.Metric) {
	s := c.stats()
	values := [...]float64{float64(s.WaitCount), s.WaitDuration.Seconds(), float64(s.InUse), float64(s.Idle), float64(s.OpenConnections)}
	for i, value := range values {
		ch <- prometheus.MustNewConstMetric(c.specs[i], prometheus.GaugeValue, value, "app")
	}
}
