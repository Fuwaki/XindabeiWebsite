package main

import (
	"smartcar/internal/web"
	"testing"
)

func TestFeatureConfig(t *testing.T) {
	for _, name := range []string{"FORUM_ENABLED", "VIDEO_DIR", "VIDEO_QUOTA_MIB", "S3_STYLE", "S3_REGION", "S3_ENDPOINT", "S3_BUCKET", "S3_ACCESS_KEY", "S3_SECRET_KEY"} {
		t.Setenv(name, "")
	}
	var a web.App
	if err := configureFeatures(&a); err != nil || a.ForumEnabled || a.VideoQuotaMiB != 10240 || a.S3.Endpoint != "" {
		t.Fatal("defaults", err)
	}
	t.Setenv("FORUM_ENABLED", "true")
	t.Setenv("S3_ENDPOINT", "https://objects.example.org/")
	if configureFeatures(&a) == nil {
		t.Fatal("missing bucket & credentials")
	}
	t.Setenv("S3_STYLE", "virtual")
	t.Setenv("S3_BUCKET", "competition")
	t.Setenv("S3_ACCESS_KEY", "dev-id")
	t.Setenv("S3_SECRET_KEY", "dev-value")
	if err := configureFeatures(&a); err != nil || !a.ForumEnabled || a.S3.Endpoint != "https://competition.objects.example.org" || a.S3.Region != "us-east-1" {
		t.Fatal("virtual host", err)
	}
	t.Setenv("S3_STYLE", "path")
	t.Setenv("S3_ENDPOINT", "http://objects.example.org")
	if configureFeatures(&a) == nil {
		t.Fatal("remote HTTP endpoint")
	}
	t.Setenv("S3_ENDPOINT", "http://127.0.0.1:9000")
	if err := configureFeatures(&a); err != nil || a.S3.VirtualHost {
		t.Fatal("local endpoint", err)
	}
	t.Setenv("FORUM_ENABLED", "default")
	if configureFeatures(&a) == nil {
		t.Fatal("unknown switch")
	}
}
