package http

import (
	"bytes"
	"context"
	"database/sql"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pocketpress/pocketpress/internal/app"
	"github.com/pocketpress/pocketpress/internal/auth"
	"github.com/pocketpress/pocketpress/internal/media"
)

func TestNetworkDatabaseSetup(t *testing.T) {
	for _, target := range []struct {
		driver string
		env    string
	}{
		{"postgresql", "PP_TEST_POSTGRES_URL"},
		{"mysql", "PP_TEST_MYSQL_DSN"},
	} {
		t.Run(target.driver, func(t *testing.T) {
			address := os.Getenv(target.env)
			if address == "" {
				t.Skipf("set %s to a disposable, empty database", target.env)
			}
			cfg := app.Config{DataDir: t.TempDir()}
			if target.driver == "postgresql" {
				cfg.SetupToken = "postgres-setup-integration-token-2026"
				cfg.EncryptionKey = "postgres-setup-integration-encryption-key-2026"
			} else {
				cfg.MySQLDSN = address
			}
			local, err := media.NewLocalDriver(cfg.DataDir)
			if err != nil {
				t.Fatal(err)
			}
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			cfg.HTTPAddr = ln.Addr().String()
			ln.Close()
			var logs bytes.Buffer
			t.Cleanup(func() {
				if t.Failed() {
					t.Log(logs.String())
				}
			})
			logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelWarn}))
			build := func(db *sql.DB, setup auth.DatabaseSetup) app.Components {
				srv := Build(Config{DB: db, SetupDatabase: setup, Logger: logger, MediaDriver: local, AppSecret: testAppSecret})
				return app.Components{Handler: srv.Handler, Content: srv.Content, Worker: srv.Worker}
			}
			jar, _ := cookiejar.New(nil)
			client := &http.Client{Jar: jar, Timeout: 20 * time.Second}
			env := &testEnv{srv: &httptest.Server{URL: "http://" + cfg.HTTPAddr}, client: client}
			start := func() func() {
				t.Helper()
				ctx, cancel := context.WithCancel(t.Context())
				done := make(chan error, 1)
				go func() { done <- app.Serve(ctx, cfg, logger, build) }()
				for i := 0; i < 50; i++ {
					select {
					case err := <-done:
						cancel()
						t.Fatalf("server exited during startup: %v", err)
					default:
					}
					resp, err := client.Get(env.srv.URL + "/healthz")
					if err == nil {
						resp.Body.Close()
						if resp.StatusCode == http.StatusOK {
							return func() {
								cancel()
								if err := <-done; err != nil {
									t.Errorf("shutdown: %v", err)
								}
							}
						}
					}
					time.Sleep(100 * time.Millisecond)
				}
				cancel()
				t.Fatalf("server did not start: %v", <-done)
				return nil
			}
			const admin = "/api/admin/v1"
			do := func(method, path string, body any, code int) map[string]any {
				t.Helper()
				return roadmapJSON(t, env.do(t, method, path, body), code)
			}
			var postID string
			func() {
				stop := start()
				defer stop()
				setup := validSetupBody()
				setup["database_driver"] = target.driver
				setup["storage_driver"] = "local"
				if cfg.SetupToken != "" {
					setup["database_connection"] = address
					setup["database_setup_token"] = "invalid"
					do("POST", admin+"/setup/database/test", setup, 400)
					do("POST", admin+"/setup", setup, 400)
					setup["database_setup_token"] = cfg.SetupToken
				}
				connection := map[string]any{"database_driver": target.driver}
				if cfg.SetupToken != "" {
					connection["database_connection"] = address
					connection["database_setup_token"] = cfg.SetupToken
				}
				resp := env.do(t, "POST", admin+"/setup/database/test", connection)
				if resp.StatusCode != http.StatusNoContent {
					t.Errorf("connection test HTTP status = %d, want 204", resp.StatusCode)
				}
				resp.Body.Close()
				if _, err := os.Stat(filepath.Join(cfg.DataDir, "database-driver")); !os.IsNotExist(err) {
					t.Fatal("connection test persisted the database selection")
				}
				do("POST", admin+"/setup", setup, 201)
				do("POST", admin+"/setup/database/test", connection, 403)
				selection, err := os.ReadFile(filepath.Join(cfg.DataDir, "database-driver"))
				if err != nil || strings.Contains(string(selection), address) {
					t.Fatal("database selection was missing or contained the original connection string")
				}
				do("GET", admin+"/auth/me", nil, 200)
				asset := env.createMedia(t, "cover.png", pngBytes(t))
				post := env.createPost(t, map[string]any{"title": "Network engine", "cover_image": asset["id"], "content_html": "<p>Database article at a café</p>"})
				postID = post["id"].(string)
				path := admin + "/posts/" + postID
				do("DELETE", admin+"/media/"+asset["id"].(string), nil, 400)
				do("GET", admin+"/posts?search=engine", nil, 200)
				do("POST", path+"/review/submit", nil, 200)
				do("PATCH", path, map[string]string{"excerpt": "Ready"}, 200)
				do("POST", path+"/publish", nil, 200)
				do("PATCH", path+"/working-draft", map[string]string{"title": "Revised title"}, 200)
				do("POST", path+"/working-draft/publish", nil, 200)
				do("GET", "/api/v1/posts/network-engine", nil, 200)
				result := do("GET", "/api/v1/posts?search=cafe", nil, 200)
				if len(result["data"].([]any)) != 1 {
					t.Fatalf("accent-insensitive search did not find the published post: %v", result)
				}
				unused := env.createMedia(t, "unused.png", pngBytes(t))
				do("DELETE", admin+"/media/"+unused["id"].(string), nil, 204)
			}()
			stop := start()
			defer stop()
			do("GET", admin+"/auth/me", nil, 200)
			post := do("GET", admin+"/posts/"+postID, nil, 200)["post"].(map[string]any)
			if post["title"] != "Revised title" {
				t.Fatalf("expected revised network post after restart, got %v", post["title"])
			}
		})
	}
}
