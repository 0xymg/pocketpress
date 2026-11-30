package app

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pocketpress/pocketpress/internal/auth"
	"github.com/pocketpress/pocketpress/internal/backup"
	"github.com/pocketpress/pocketpress/internal/content"
	"github.com/pocketpress/pocketpress/internal/store"
	"github.com/pocketpress/pocketpress/internal/webhook"
)

const databaseSelectionFile = "database-driver"

// DatabaseDriver reads the installer selection. An existing data directory
// without a selection is a SQLite installation.
func (c Config) DatabaseDriver() (string, error) {
	driver, _, err := c.readDatabaseSelection()
	return driver, err
}

func (c Config) readDatabaseSelection() (string, string, error) {
	b, err := os.ReadFile(filepath.Join(c.DataDir, databaseSelectionFile))
	if errors.Is(err, os.ErrNotExist) {
		return store.SQLite, "", nil
	}
	if err != nil {
		return "", "", fmt.Errorf("read database driver selection: %w", err)
	}
	driver, secret, _ := strings.Cut(strings.TrimSpace(string(b)), "\n")
	switch driver {
	case store.PostgreSQL, store.MySQL:
		return driver, secret, nil
	default:
		return "", "", fmt.Errorf("invalid database driver selection")
	}
}

func (c Config) databaseAddress(engine string) string {
	switch engine {
	case store.PostgreSQL:
		return c.PostgresURL
	case store.MySQL:
		return c.MySQLDSN
	default:
		return ""
	}
}

func (c Config) databaseCipher() *webhook.Cipher {
	return webhook.NewCipher(sha256.Sum256([]byte("pocketpress/database:" + c.EncryptionKey)))
}

func (c Config) OpenStore(ctx context.Context) (*store.Store, error) {
	driver, secret, err := c.readDatabaseSelection()
	if err != nil {
		return nil, err
	}
	address := c.databaseAddress(driver)
	if address == "" && secret != "" {
		if c.EncryptionKey == "" {
			return nil, fmt.Errorf("PP_ENCRYPTION_KEY is required to read the saved database connection")
		}
		address, err = c.databaseCipher().Decrypt(secret)
		if err != nil {
			return nil, fmt.Errorf("could not decrypt the saved database connection")
		}
	}
	if driver != store.SQLite && address == "" {
		return nil, fmt.Errorf("the selected %s connection is missing from the server environment", driver)
	}
	return store.OpenDatabase(ctx, c.DataDir, driver, address)
}

type databaseRuntime struct {
	mu       sync.Mutex
	handler  atomic.Pointer[Components]
	ctx      context.Context
	cfg      Config
	logger   *slog.Logger
	build    func(*sql.DB) Components
	active   *store.Store
	started  bool
	cleanups []func()
	workers  []func()
}

func (r *databaseRuntime) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	r.handler.Load().Handler.ServeHTTP(w, req)
}

func (r *databaseRuntime) Options() auth.DatabaseOptions {
	r.mu.Lock()
	defer r.mu.Unlock()
	driver := store.Dialect(r.active.DB())
	options := auth.DatabaseOptions{
		DefaultDriver: driver, Drivers: []string{driver}, SetupTokenRequired: r.cfg.SetupToken != "",
	}
	if driver != store.SQLite {
		return options
	}
	for _, candidate := range []string{store.PostgreSQL, store.MySQL} {
		if r.cfg.databaseAddress(candidate) != "" {
			options.Drivers = append(options.Drivers, candidate)
		} else if r.cfg.SetupToken != "" {
			options.Drivers = append(options.Drivers, candidate)
			options.NeedsConnection = append(options.NeedsConnection, candidate)
		}
	}
	return options
}

func (r *databaseRuntime) install(st *store.Store) {
	r.stopWorkers()
	r.active = st
	comps := r.build(st.DB())
	r.cleanups = append(r.cleanups, func() {
		if err := st.Close(); err != nil {
			r.logger.Error("failed to close store", "error", err)
		}
	})
	if comps.Content != nil {
		r.workers = append(r.workers, runBackground(r.ctx, func(ctx context.Context) {
			content.NewScheduler(comps.Content, schedulerInterval, r.logger).Run(ctx)
		}))
	}
	if comps.Worker != nil {
		r.workers = append(r.workers, runBackground(r.ctx, comps.Worker.Run))
	}
	if r.cfg.BackupAuto && store.Dialect(st.DB()) == store.SQLite {
		driver := r.cfg.StorageDriver
		if chosen, err := store.GetSetupStorageDriver(r.ctx, st.DB()); err == nil && chosen != "" {
			driver = chosen
		}
		scheduler := backup.NewScheduler(backup.SchedulerOptions{
			DataDir: r.cfg.DataDir, Version: Version, StorageDriver: driver,
			Interval: r.cfg.BackupInterval, Keep: r.cfg.BackupKeep,
		}, r.logger)
		r.workers = append(r.workers, runBackground(r.ctx, scheduler.Run))
	}
	r.handler.Store(&comps)
}

func (r *databaseRuntime) stopWorkers() {
	for _, stop := range r.workers {
		stop()
	}
	r.workers = nil
}

func (r *databaseRuntime) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.started = false
	r.stopWorkers()
	for i := len(r.cleanups) - 1; i >= 0; i-- {
		r.cleanups[i]()
	}
}

func (r *databaseRuntime) Initialize(ctx context.Context, connection auth.SetupConnection, in auth.SetupInput) (store.User, string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.started {
		return store.User{}, "", fmt.Errorf("setup service is shutting down")
	}
	current := store.Dialect(r.active.DB())
	engine := connection.Driver
	failure := func(field, message string) (store.User, string, error) {
		return store.User{}, "", &auth.SetupDatabaseError{Field: field, Message: message}
	}
	initialized, err := store.IsInitialized(ctx, r.active.DB())
	if err != nil {
		return store.User{}, "", err
	}
	if initialized {
		return store.User{}, "", auth.ErrAlreadyInitialized
	}
	if err := r.validateSetupToken(connection.Token); err != nil {
		return store.User{}, "", err
	}
	if engine == "" || engine == current {
		return auth.NewService(r.active.DB(), r.logger).Setup(ctx, in)
	}
	if current != store.SQLite {
		return failure("database_driver", "The database for this installation has already been selected.")
	}
	st, enteredAddress, err := r.openSetupConnection(ctx, connection)
	if err != nil {
		return store.User{}, "", err
	}
	adopted := false
	defer func() {
		if !adopted {
			_ = st.Close()
		}
	}()
	if _, err := store.Up(ctx, st.DB()); err != nil {
		r.logger.Error("external database migration failed", "driver", engine, "error", err)
		return failure("database_driver", "Could not create the database schema. Check the database permissions and server logs.")
	}
	initialized, err = store.IsInitialized(ctx, st.DB())
	if err != nil {
		return store.User{}, "", err
	}
	if initialized {
		return failure("database_driver", "This database already contains a PocketPress installation.")
	}

	if err := r.cfg.saveDatabaseDriver(engine, enteredAddress); err != nil {
		return store.User{}, "", err
	}
	r.install(st)
	adopted = true
	return auth.NewService(st.DB(), r.logger).Setup(ctx, in)
}

func (r *databaseRuntime) TestConnection(ctx context.Context, connection auth.SetupConnection) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	r.mu.Lock()
	active, started := r.active, r.started
	r.mu.Unlock()
	if !started {
		return fmt.Errorf("setup service is shutting down")
	}
	initialized, err := store.IsInitialized(ctx, active.DB())
	if err != nil {
		return err
	}
	if initialized {
		return auth.ErrAlreadyInitialized
	}
	if err := r.validateSetupToken(connection.Token); err != nil {
		return err
	}
	current := store.Dialect(active.DB())
	if connection.Driver == current {
		if err := active.DB().PingContext(ctx); err != nil {
			return &auth.SetupDatabaseError{Field: "database_driver", Message: "Could not connect to the selected database."}
		}
		return nil
	}
	if current != store.SQLite {
		return &auth.SetupDatabaseError{Field: "database_driver", Message: "The database for this installation has already been selected."}
	}
	st, _, err := r.openSetupConnection(ctx, connection)
	if err != nil {
		return err
	}
	return st.Close()
}

func (r *databaseRuntime) validateSetupToken(token string) error {
	if r.cfg.SetupToken == "" {
		return nil
	}
	submitted := sha256.Sum256([]byte(token))
	configured := sha256.Sum256([]byte(r.cfg.SetupToken))
	if subtle.ConstantTimeCompare(submitted[:], configured[:]) != 1 {
		return &auth.SetupDatabaseError{Field: "database_setup_token", Message: "Enter the setup code for this installation."}
	}
	return nil
}

func (r *databaseRuntime) openSetupConnection(ctx context.Context, connection auth.SetupConnection) (*store.Store, string, error) {
	failure := func(field, message string) (*store.Store, string, error) {
		return nil, "", &auth.SetupDatabaseError{Field: field, Message: message}
	}
	engine := connection.Driver
	if engine != store.PostgreSQL && engine != store.MySQL {
		return failure("database_driver", "Select a supported database.")
	}
	address := r.cfg.databaseAddress(engine)
	var enteredAddress string
	field := "database_driver"
	if address == "" {
		if r.cfg.SetupToken == "" {
			return failure("database_setup_token", "Enter the setup token configured for this installation.")
		}
		enteredAddress = strings.TrimSpace(connection.Address)
		if enteredAddress == "" {
			return failure("database_connection", "Enter a database connection string.")
		}
		address, field = enteredAddress, "database_connection"
	}
	st, err := store.OpenDatabase(ctx, r.cfg.DataDir, engine, address)
	if err != nil {
		return failure(field, "Could not connect. Check the database connection settings.")
	}
	return st, enteredAddress, nil
}

func (c Config) saveDatabaseDriver(engine, enteredAddress string) error {
	record := engine + "\n"
	if enteredAddress != "" {
		secret, err := c.databaseCipher().Encrypt(enteredAddress)
		if err != nil {
			return fmt.Errorf("could not encrypt database connection")
		}
		record += secret + "\n"
	}
	file, err := os.CreateTemp(c.DataDir, "db-selection-*")
	if err != nil {
		return fmt.Errorf("create database selection: %w", err)
	}
	defer os.Remove(file.Name())
	_, writeErr := file.WriteString(record)
	if err := errors.Join(writeErr, file.Sync(), file.Close()); err != nil {
		return fmt.Errorf("write database selection: %w", err)
	}
	// Link creates the selection atomically and refuses to replace one.
	if err := os.Link(file.Name(), filepath.Join(c.DataDir, databaseSelectionFile)); err != nil {
		return fmt.Errorf("save database selection: %w", err)
	}
	return nil
}
