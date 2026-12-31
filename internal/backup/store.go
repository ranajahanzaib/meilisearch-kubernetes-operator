package backup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	search "github.com/ranajahanzaib/meilisearch-kubernetes-operator/api/v1alpha1"
)

type Manifest struct {
	Indexes            map[string]search.IndexEvidence `json:"indexes,omitempty"`
	EvidenceCapturedAt *time.Time                      `json:"evidenceCapturedAt,omitempty"`

	BackupID      string    `json:"backupId"`
	ClusterUID    string    `json:"clusterUID"`
	ClusterName   string    `json:"clusterName"`
	Namespace     string    `json:"namespace"`
	Version       string    `json:"version"`
	TaskID        int64     `json:"taskId"`
	ObjectKey     string    `json:"objectKey"`
	Size          int64     `json:"size"`
	SHA256        string    `json:"sha256"`
	Created       time.Time `json:"created"`
	Verified      time.Time `json:"verified"`
	Format        string    `json:"format"`
	RestoreTested bool      `json:"restoreTested"`
}

var accountPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

func R2(account, id, secret string) (*s3.Client, error) {
	if !accountPattern.MatchString(account) || id == "" || secret == "" {
		return nil, fmt.Errorf("invalid R2 credentials")
	}
	return s3.New(s3.Options{Region: "auto", BaseEndpoint: aws.String("https://" + account + ".r2.cloudflarestorage.com"), Credentials: credentials.NewStaticCredentialsProvider(id, secret, "")}), nil
}
func digest(r io.Reader) (string, int64, error) {
	h := sha256.New()
	n, e := io.Copy(h, r)
	return hex.EncodeToString(h.Sum(nil)), n, e
}

// Upload uses bounded, sequential multipart uploads and aborts incomplete uploads.
func Upload(ctx context.Context, s *s3.Client, bucket string, m Manifest, file string) (Manifest, error) {
	f, e := os.Open(file)
	if e != nil {
		return m, e
	}
	defer func() { _ = f.Close() }()
	m.SHA256, m.Size, e = digest(f)
	if e != nil || m.Size == 0 {
		return m, fmt.Errorf("empty or unreadable dump")
	}
	if m.ObjectKey == "" || bucket == "" {
		return m, fmt.Errorf("missing destination")
	}
	if _, e = f.Seek(0, io.SeekStart); e != nil {
		return m, e
	}
	init, e := s.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{Bucket: &bucket, Key: &m.ObjectKey})
	if e != nil {
		return m, fmt.Errorf("start upload failed")
	}
	completed := false
	defer func() {
		if !completed {
			abortCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_, _ = s.AbortMultipartUpload(abortCtx, &s3.AbortMultipartUploadInput{Bucket: &bucket, Key: &m.ObjectKey, UploadId: init.UploadId})
		}
	}()
	buf := make([]byte, 8<<20)
	parts := []types.CompletedPart{}
	for i := int32(1); ; i++ {
		n, err := io.ReadFull(f, buf)
		if err == io.EOF {
			break
		}
		if err != nil && err != io.ErrUnexpectedEOF {
			return m, err
		}
		if i > 10000 {
			return m, fmt.Errorf("multipart limit exceeded")
		}
		p, e := s.UploadPart(ctx, &s3.UploadPartInput{Bucket: &bucket, Key: &m.ObjectKey, UploadId: init.UploadId, PartNumber: &i, Body: bytes.NewReader(buf[:n])})
		if e != nil {
			return m, fmt.Errorf("upload part failed")
		}
		parts = append(parts, types.CompletedPart{ETag: p.ETag, PartNumber: &i})
		if err == io.ErrUnexpectedEOF {
			break
		}
	}
	_, e = s.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{Bucket: &bucket, Key: &m.ObjectKey, UploadId: init.UploadId, MultipartUpload: &types.CompletedMultipartUpload{Parts: parts}})
	if e != nil {
		return m, fmt.Errorf("complete upload failed")
	}
	completed = true
	obj, e := s.GetObject(ctx, &s3.GetObjectInput{Bucket: &bucket, Key: &m.ObjectKey})
	if e != nil {
		return m, fmt.Errorf("verification download failed")
	}
	sum, n, e := digest(obj.Body)
	_ = obj.Body.Close()
	if e != nil || sum != m.SHA256 || n != m.Size {
		return m, fmt.Errorf("uploaded object checksum mismatch")
	}
	m.Verified = time.Now().UTC()
	m.Format = "meilisearch-dump"
	data, e := json.Marshal(m)
	if e != nil {
		return m, e
	}
	key := m.ObjectKey + ".manifest.json"
	_, e = s.PutObject(ctx, &s3.PutObjectInput{Bucket: &bucket, Key: &key, Body: bytes.NewReader(data), ContentType: aws.String("application/json")})
	if e != nil {
		return m, fmt.Errorf("manifest publication failed")
	}
	return m, nil
}

// Download verifies the full artifact before publishing the destination file.
func Download(ctx context.Context, s *s3.Client, bucket string, m Manifest, dest string) error {
	if m.Format != "meilisearch-dump" || len(m.SHA256) != 64 || m.Size <= 0 || m.Verified.IsZero() {
		return fmt.Errorf("invalid manifest")
	}
	obj, e := s.GetObject(ctx, &s3.GetObjectInput{Bucket: &bucket, Key: &m.ObjectKey})
	if e != nil {
		return fmt.Errorf("download failed")
	}
	defer func() { _ = obj.Body.Close() }()
	f, e := os.CreateTemp(filepath.Dir(dest), ".restore-*")
	if e != nil {
		return e
	}
	name := f.Name()
	defer func() { _ = os.Remove(name) }()
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(f, h), io.LimitReader(obj.Body, m.Size+1))
	closeErr := f.Close()
	if e != nil || closeErr != nil || n != m.Size || hex.EncodeToString(h.Sum(nil)) != m.SHA256 {
		return fmt.Errorf("download checksum mismatch")
	}
	// Link prevents overwriting an existing recovery file.
	return os.Link(name, dest)
}

func FileDigest(r io.Reader) (string, int64, error) { return digest(r) }
