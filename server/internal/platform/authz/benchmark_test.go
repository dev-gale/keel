package authz

import (
	"fmt"
	"strconv"
	"sync"
	"testing"

	"github.com/casbin/casbin/v2"
	"github.com/casbin/casbin/v2/model"
)

func benchmarkEnforcer(b testing.TB, users, roles, policies int) *casbin.Enforcer {
	m, err := model.NewModelFromString(casbinModel)
	if err != nil {
		b.Fatal(err)
	}
	enforcer, err := casbin.NewEnforcer(m)
	if err != nil {
		b.Fatal(err)
	}
	for role := 0; role < roles; role++ {
		for policy := 0; policy < policies; policy++ {
			_, _ = enforcer.AddNamedPolicy("p", "r:"+strconv.Itoa(role), fmt.Sprintf("/api/v1/resource%d/:id", policy), "GET")
		}
	}
	for user := 0; user < users; user++ {
		_, _ = enforcer.AddNamedGroupingPolicy("g", "u:"+strconv.Itoa(user), "r:"+strconv.Itoa(user%roles))
	}
	return enforcer
}

func TestPolicySnapshotConcurrentReplacement(t *testing.T) {
	old := newPolicySnapshot(benchmarkEnforcer(t, 1, 1, 1))
	current := newPolicySnapshot(benchmarkEnforcer(t, 1, 1, 0))
	var service Service
	service.snapshot.Store(old)
	var readers sync.WaitGroup
	for i := range 20 {
		readers.Go(func() {
			key := decisionKey{tenantID: int64(i), method: "GET", route: "/api/v1/resource0/42"}
			if allowed, err := old.decide(key, nil); !allowed || err != nil {
				t.Errorf("old snapshot = %v, %v", allowed, err)
			}
		})
	}
	service.snapshot.Store(current)
	key := decisionKey{tenantID: 1, method: "GET", route: "/api/v1/resource0/42"}
	if allowed, err := service.snapshot.Load().decide(key, nil); allowed || err != nil {
		t.Errorf("new snapshot = %v, %v", allowed, err)
	}
	readers.Wait()
	if len(old.cache) != 20 || len(current.cache) != 1 {
		t.Fatal("snapshots did not retain separate tenant-scoped entries")
	}
}

func BenchmarkPolicySnapshotHot(b *testing.B) {
	snapshot := newPolicySnapshot(benchmarkEnforcer(b, 10_000, 100, 50))
	key := decisionKey{tenantID: 1, userID: 9999, method: "GET", route: "/api/v1/resource49/42"}
	if allowed, err := snapshot.decide(key, nil); !allowed || err != nil {
		b.Fatalf("prime policy decision: %v %v", allowed, err)
	}
	b.ReportAllocs()
	for b.Loop() {
		_, _ = snapshot.decide(key, nil)
	}
}

func TestIndexedPolicyMatchesCasbin(t *testing.T) {
	enforcer := benchmarkEnforcer(t, 2, 2, 3)
	for _, policy := range [][]string{
		{"r:2", "/api/v1/wild/*", "*"},
		{"u:0", "/api/v1/direct", "POST"},
		{"r:0", "/api/v1/[ab]/:id", "PUT"},
	} {
		if _, err := enforcer.AddNamedPolicy("p", policy[0], policy[1], policy[2]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := enforcer.AddNamedGroupingPolicy("g", "r:0", "r:2"); err != nil {
		t.Fatal(err)
	}
	snapshot := newPolicySnapshot(enforcer)
	for _, subject := range []string{"u:0", "u:1", "u:absent"} {
		for _, path := range []string{"/api/v1/resource1/:id", "/api/v1/resource2/", "/api/v1/wild/a/b",
			"/api/v1/direct", "/api/v1/b/42", "/api/v1/unknown"} {
			for _, method := range []string{"GET", "POST", "PUT", "DELETE"} {
				want, err := enforcer.Enforce(subject, path, method)
				got, indexedErr := snapshot.enforce(subject, path, method)
				if err != nil || indexedErr != nil || got != want {
					t.Errorf("%s %s %s got %v (%v), Casbin %v (%v)", subject, method, path, got, indexedErr, want, err)
				}
			}
		}
	}
}

func BenchmarkIndexedPolicyMiss(b *testing.B) {
	snapshot := newPolicySnapshot(benchmarkEnforcer(b, 10_000, 100, 50))
	for _, tc := range []struct{ name, route, method string }{
		{"allow", "/api/v1/resource49/:id", "GET"},
		{"deny", "/api/v1/private/:id", "GET"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_, _ = snapshot.enforce("u:9999", tc.route, tc.method)
			}
		})
	}
}

func BenchmarkCasbinMemoryAuthorization(b *testing.B) {
	enforcer := benchmarkEnforcer(b, 10_000, 100, 50)
	subject := "u:9999"
	object := "/api/v1/resource49/42"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		allowed, err := enforcer.Enforce(subject, object, "GET")
		if err != nil {
			b.Fatal(err)
		}
		if !allowed {
			b.Fatal("expected policy to allow request")
		}
	}
}

func BenchmarkCasbinDeniedRequest(b *testing.B) {
	enforcer := benchmarkEnforcer(b, 10_000, 100, 50)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		allowed, err := enforcer.Enforce("u:9999", "/api/v1/private/42", "DELETE")
		if err != nil {
			b.Fatal(err)
		}
		if allowed {
			b.Fatal("expected request to be denied")
		}
	}
}
