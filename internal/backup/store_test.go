package backup

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func TestDigest(t *testing.T) {
	sum, n, e := digest(strings.NewReader("abc"))
	if e != nil || n != 3 || sum != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("%s %d %v", sum, n, e)
	}
}
func TestR2RejectsUnsafeEndpoint(t *testing.T) {
	if _, e := R2("evil.example", "id", "secret"); e == nil {
		t.Fatal("invalid account accepted")
	}
}

func TestUploadAndRestoreWireProtocol(t *testing.T) {
	var object, manifest []byte
	corrupt := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case r.Method == "POST" && q.Has("uploads"):
			_, _ = io.WriteString(w, `<InitiateMultipartUploadResult><UploadId>upload</UploadId></InitiateMultipartUploadResult>`)
		case r.Method == "PUT" && q.Get("partNumber") != "":
			object, _ = io.ReadAll(r.Body)
			w.Header().Set("ETag", `"part"`)
		case r.Method == "POST" && q.Get("uploadId") != "":
			_, _ = io.WriteString(w, `<CompleteMultipartUploadResult><ETag>"complete"</ETag></CompleteMultipartUploadResult>`)
		case r.Method == "PUT" && strings.HasSuffix(r.URL.Path, ".manifest.json"):
			manifest, _ = io.ReadAll(r.Body)
			w.Header().Set("ETag", `"manifest"`)
		case r.Method == "GET":
			if corrupt {
				_, _ = w.Write([]byte("corrupt"))
			} else {
				_, _ = w.Write(object)
			}
		default:
			http.Error(w, "unexpected request", http.StatusBadRequest)
		}
	}))
	defer server.Close()
	store := s3.New(s3.Options{Region: "auto", BaseEndpoint: aws.String(server.URL), UsePathStyle: true, Credentials: credentials.NewStaticCredentialsProvider("test", "test", ""), RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired})
	dir := t.TempDir()
	file := filepath.Join(dir, "source.dump")
	if err := os.WriteFile(file, []byte("logical dump"), 0600); err != nil {
		t.Fatal(err)
	}
	m, err := Upload(context.Background(), store, "bucket", Manifest{BackupID: "backup", ObjectKey: "prefix/dump"}, file)
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest) == 0 || m.Verified.IsZero() {
		t.Fatal("manifest not published")
	}
	dest := filepath.Join(dir, "restored.dump")
	if err = Download(context.Background(), store, "bucket", m, dest); err != nil {
		t.Fatal(err)
	}
	actual, err := os.ReadFile(dest)
	if err != nil || string(actual) != "logical dump" {
		t.Fatal("incorrect restored content")
	}
	corrupt = true
	if err = Download(context.Background(), store, "bucket", m, filepath.Join(dir, "bad.dump")); err == nil {
		t.Fatal("corrupt download accepted")
	}
}
