package router

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"gorizon-router/internal/adminauth"
	"gorizon-router/internal/cache"
	"gorizon-router/internal/db"
)

func TestStatusAndReloadShareSkippedRowsSafely(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "status.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("hunter2"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}
	auth := adminauth.New(hash, []byte("test-signing-key"), time.Hour, time.Now)
	token, ok := auth.Login("hunter2")
	if !ok {
		t.Fatal("login failed")
	}

	hot := cache.New()
	server := &Server{
		cache:     hot,
		db:        conn,
		adminAuth: auth,
		now:       time.Now,
		started:   time.Now(),
	}
	req := httptest.NewRequest(http.MethodGet, "/admin/status", nil)
	req.AddCookie(&http.Cookie{Name: adminauth.CookieName, Value: token})

	var wg sync.WaitGroup
	for worker := 0; worker < 4; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				_ = server.reload(context.Background())
			}
		}()
	}
	for worker := 0; worker < 4; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				recorder := httptest.NewRecorder()
				server.handleAdminStatus(recorder, req)
			}
		}()
	}
	wg.Wait()
}
