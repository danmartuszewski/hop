package resolve

import (
	"fmt"
	"testing"

	"github.com/danmartuszewski/hop/internal/config"
)

func BenchmarkResolveTarget(b *testing.B) {
	cfg := &config.Config{Groups: make(map[string][]string)}
	for i := 0; i < 1000; i++ {
		env := []string{"prod", "test"}[i%2]
		id := fmt.Sprintf("web-%s-%04d", env, i)
		cfg.Connections = append(cfg.Connections, config.Connection{
			ID: id, Host: id + ".example.com", Project: "App", Env: env,
		})
		if i%2 == 0 {
			cfg.Groups["all-prod"] = append(cfg.Groups["all-prod"], id)
		}
	}
	cfg.Groups["pair"] = []string{"web-prod-0800", "web-test-0999"}
	for _, query := range []string{"all-prod", "pair", "app-prod", "web-test-*", "web-prod-0800", "absent"} {
		b.Run(query, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := ResolveTarget(query, cfg); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
