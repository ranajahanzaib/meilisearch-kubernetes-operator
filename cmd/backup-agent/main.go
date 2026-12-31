package main

import (
	"context"
	"encoding/json"
	"flag"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/ranajahanzaib/meilisearch-kubernetes-operator/internal/backup"
)

func main() {
	file := flag.String("file", "", "Dump file")
	bucket := flag.String("bucket", "", "R2 bucket")
	key := flag.String("key", "", "Unique object key")
	manifest := flag.String("manifest", "", "JSON manifest metadata")
	restore := flag.Bool("restore", false, "Download and verify a backup manifest and dump")
	expected := flag.String("backup-id", "", "Expected backup UID")
	version := flag.String("version", "", "Expected source version")
	flag.Parse()
	if *restore {
		store, e := backup.R2(os.Getenv("R2_ACCOUNT_ID"), os.Getenv("AWS_ACCESS_KEY_ID"), os.Getenv("AWS_SECRET_ACCESS_KEY"))
		if e != nil {
			log.Fatal(e)
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
		defer cancel()
		if *key == "" || *expected == "" || *version == "" {
			log.Fatal("missing restore identity")
		}
		manifestKey := *key + ".manifest.json"
		obj, e := store.GetObject(ctx, &s3.GetObjectInput{Bucket: bucket, Key: &manifestKey})
		if e != nil {
			log.Fatal("manifest download failed")
		}
		var m backup.Manifest
		e = json.NewDecoder(io.LimitReader(obj.Body, 1<<20)).Decode(&m)
		_ = obj.Body.Close()
		if e != nil || m.BackupID != *expected || m.Version != *version || m.ObjectKey != *key {
			log.Fatal("manifest identity mismatch")
		}
		if existing, e := os.Open(*file); e == nil {
			h, n, e := backup.FileDigest(existing)
			_ = existing.Close()
			if e == nil && h == m.SHA256 && n == m.Size {
				return
			}
			log.Fatal("existing restore file does not match")
		}
		if e = backup.Download(ctx, store, *bucket, m, *file); e != nil {
			log.Fatal(e)
		}
		return
	}
	var m backup.Manifest
	var e error
	if raw := os.Getenv("BACKUP_MANIFEST"); raw != "" {
		e = json.Unmarshal([]byte(raw), &m)
	} else {
		f, err := os.Open(*manifest)
		if err != nil {
			log.Fatal("manifest unavailable")
		}
		e = json.NewDecoder(f).Decode(&m)
		_ = f.Close()
	}
	if e != nil {
		log.Fatal("invalid manifest")
	}
	m.ObjectKey = *key
	s, e := backup.R2(os.Getenv("R2_ACCOUNT_ID"), os.Getenv("AWS_ACCESS_KEY_ID"), os.Getenv("AWS_SECRET_ACCESS_KEY"))
	if e != nil {
		log.Fatal(e)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, time.Hour)
	defer cancel()
	m, e = backup.Upload(ctx, s, *bucket, m, *file)
	if e != nil {
		log.Fatal(e)
	}
	_ = json.NewEncoder(os.Stdout).Encode(m)
}
