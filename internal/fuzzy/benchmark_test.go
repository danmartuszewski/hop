package fuzzy

import (
	"fmt"
	"testing"

	"github.com/danmartuszewski/hop/internal/config"
)

func benchmarkConnections(n int) []config.Connection {
	conns := make([]config.Connection, n)
	for i := range conns {
		env := []string{"prod", "staging", "test"}[i%3]
		role := []string{"web", "db", "api", "worker"}[i%4]
		conns[i] = config.Connection{
			ID:      fmt.Sprintf("app-%s-%s-%04d", env, role, i),
			Host:    fmt.Sprintf("%s%04d.%s.example.com", role, i, env),
			Project: "App",
			Env:     env,
			Tags:    []string{role, "TeamA"},
		}
	}
	return conns
}

func BenchmarkFindMatches(b *testing.B) {
	for _, n := range []int{16, 1000} {
		conns := benchmarkConnections(n)
		for _, query := range []string{"app", "prod web", "teamA", "absent"} {
			b.Run(fmt.Sprintf("%d/%s", n, query), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					FindMatches(query, conns)
				}
			})
		}
	}
}

func BenchmarkFindBestMatch(b *testing.B) {
	conns := benchmarkConnections(1000)
	for _, query := range []string{conns[999].ID, "app", "db0099"} {
		b.Run(query, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				FindBestMatch(query, conns)
			}
		})
	}
}

func BenchmarkMatchByTag(b *testing.B) {
	conns := benchmarkConnections(1000)
	for _, query := range []string{"web", "TeamA", "absent"} {
		b.Run(query, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				MatchByTag(query, conns)
			}
		})
	}
}
