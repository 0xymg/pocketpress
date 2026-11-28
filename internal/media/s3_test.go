package media_test

import (
	"bytes"
	"context"
	"image"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pocketpress/pocketpress/internal/media"
	"github.com/pocketpress/pocketpress/internal/store"
)

func completeS3Config() media.Config {
	return media.Config{
		StorageDriver: media.DriverS3,
		S3Endpoint:    "s3.example.com",
		S3Region:      "us-east-1",
		S3Bucket:      "pocketpress-media",
		S3AccessKey:   "AKIAEXAMPLE",
		S3SecretKey:   "supersecret",
	}
}

// TestNewDriverS3CompleteConfigSucceeds confirms a fully-specified s3 config
// builds a driver without error (and without making any network call).
func TestNewDriverS3CompleteConfigSucceeds(t *testing.T) {
	d, err := media.NewDriver(completeS3Config())
	if err != nil {
		t.Fatalf("NewDriver() error = %v", err)
	}
	if _, ok := d.(*media.S3Driver); !ok {
		t.Fatalf("NewDriver() returned %T, want *media.S3Driver", d)
	}
}

// TestNewDriverS3MissingSettingsFailFast confirms every required PP_S3_*
// setting is individually enforced, and that the error names the missing
// one.
func TestNewDriverS3MissingSettingsFailFast(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*media.Config)
		wantErr string
	}{
		{"missing endpoint", func(c *media.Config) { c.S3Endpoint = "" }, "PP_S3_ENDPOINT"},
		{"missing bucket", func(c *media.Config) { c.S3Bucket = "" }, "PP_S3_BUCKET"},
		{"missing access key", func(c *media.Config) { c.S3AccessKey = "" }, "PP_S3_ACCESS_KEY"},
		{"missing secret key", func(c *media.Config) { c.S3SecretKey = "" }, "PP_S3_SECRET_KEY"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := completeS3Config()
			tc.mutate(&cfg)

			_, err := media.NewDriver(cfg)
			if err == nil {
				t.Fatal("NewDriver() error = nil, want a fail-fast config error")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("NewDriver() error = %q, want it to mention %s", err.Error(), tc.wantErr)
			}

			if _, err := media.NewS3Driver(cfg); err == nil {
				t.Fatal("NewS3Driver() error = nil, want a fail-fast config error")
			}
		})
	}
}

// TestNewDriverS3RegionAndForcePathStyleOptional confirms an s3 config with
// no region and no force-path-style setting still builds successfully (only
// endpoint/bucket/access key/secret key are required).
func TestNewDriverS3RegionAndForcePathStyleOptional(t *testing.T) {
	cfg := completeS3Config()
	cfg.S3Region = ""
	cfg.S3ForcePathStyle = false
	if _, err := media.NewDriver(cfg); err != nil {
		t.Fatalf("NewDriver() without region/force-path-style = %v, want nil", err)
	}
}

// TestNewDriverUnknownStorageDriver confirms a PP_STORAGE_DRIVER value other
// than "local"/""/"s3" is rejected.
func TestNewDriverUnknownStorageDriver(t *testing.T) {
	_, err := media.NewDriver(media.Config{StorageDriver: "dropbox", DataDir: t.TempDir()})
	if err == nil {
		t.Fatal("NewDriver() with unknown storage driver = nil, want an error")
	}
}

// TestNewDriverLocalDefault confirms an empty StorageDriver (the zero value)
// builds a local driver, matching PP_STORAGE_DRIVER's own default.
func TestNewDriverLocalDefault(t *testing.T) {
	d, err := media.NewDriver(media.Config{DataDir: t.TempDir()})
	if err != nil {
		t.Fatalf("NewDriver() error = %v", err)
	}
	if _, ok := d.(*media.LocalDriver); !ok {
		t.Fatalf("NewDriver() with empty StorageDriver returned %T, want *media.LocalDriver", d)
	}
}

func TestTransformOpensS3ObjectAndCachesVariant(t *testing.T) {
	_, st := newTestService(t)
	user := testUser(t, st)
	data := pngFixture(t)
	ctx := context.Background()
	const key = "2026/11/image.png"
	var reads atomic.Int32
	s3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pocketpress-media/"+key {
			t.Errorf("unexpected S3 request path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Header().Set("Last-Modified", time.Unix(1, 0).UTC().Format(http.TimeFormat))
		w.Header().Set("ETag", `"fixture"`)
		switch r.Method {
		case http.MethodHead:
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			reads.Add(1)
			_, _ = w.Write(data)
		default:
			t.Errorf("unexpected S3 request method %s", r.Method)
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(s3.Close)
	cfg := completeS3Config()
	cfg.S3Endpoint = s3.URL
	cfg.S3ForcePathStyle = true
	driver, err := media.NewS3Driver(cfg)
	if err != nil {
		t.Fatal(err)
	}
	m, err := store.CreateMedia(ctx, st.DB(), store.NewMedia{
		ID: "legacy-image", FileKey: key, OriginalName: "image.png", Mime: "image/png",
		Size: int64(len(data)), Storage: "s3", UploadedBy: user.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	svc := media.NewService(st.DB(), driver, 10, nil)
	options, err := media.ParseImageOptions("height=2&format=jpg")
	if err != nil {
		t.Fatal(err)
	}
	first, err := svc.Transform(ctx, m.ID, options)
	if err != nil {
		t.Fatal(err)
	}
	img, format, err := image.Decode(bytes.NewReader(first.Data))
	if err != nil || format != "jpeg" || img.Bounds().Size() != image.Pt(3, 2) {
		t.Fatalf("transform format = %q, image = %v, error = %v", format, img, err)
	}
	options, err = media.ParseImageOptions("format=JPEG&height=2")
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Transform(ctx, m.ID, options)
	if err != nil || second.ETag != first.ETag || !bytes.Equal(second.Data, first.Data) || reads.Load() != 1 {
		t.Fatalf("repeated transform etag = %q, object reads = %d, error = %v", second.ETag, reads.Load(), err)
	}
}
