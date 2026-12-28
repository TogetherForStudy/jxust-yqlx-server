package services

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/config"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
)

func TestSniffImage(t *testing.T) {
	jpeg := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10}
	mime, ext, ok := sniffImage(jpeg)
	if !ok || mime != "image/jpeg" || ext != "jpg" {
		t.Fatalf("jpeg sniff got mime=%s ext=%s ok=%v", mime, ext, ok)
	}

	png := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00}
	mime, ext, ok = sniffImage(png)
	if !ok || mime != "image/png" || ext != "png" {
		t.Fatalf("png sniff got mime=%s ext=%s ok=%v", mime, ext, ok)
	}

	if _, _, ok := sniffImage([]byte("not an image")); ok {
		t.Fatal("expected text to be rejected")
	}
}

func TestImageServicePersistFileAndDedup(t *testing.T) {
	dir := t.TempDir()
	svc := NewImageService(nil, &config.Config{
		ImageDir:      dir,
		ImageBaseURL:  "https://wx.ntrun.com/images",
		ImageMaxBytes: 1024,
		Scheme:        "https",
		Host:          "wx.ntrun.com",
	})
	if svc.Dir() != dir {
		t.Fatalf("dir = %s, want %s", svc.Dir(), dir)
	}

	payload := append([]byte{0xff, 0xd8, 0xff, 0xe0}, bytes.Repeat([]byte{0x00}, 64)...)
	rel, mime, hash, err := svc.persistFile(payload)
	if err != nil {
		t.Fatalf("persist: %v", err)
	}
	if mime != "image/jpeg" {
		t.Fatalf("mime = %s", mime)
	}
	if len(hash) != 64 || rel != hash+".jpg" {
		t.Fatalf("rel=%s hash=%s", rel, hash)
	}
	if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
		t.Fatalf("stored file missing: %v", err)
	}

	againRel, _, againHash, err := svc.persistFile(payload)
	if err != nil {
		t.Fatalf("second persist: %v", err)
	}
	if againRel != rel || againHash != hash {
		t.Fatalf("dedup mismatch %s/%s vs %s/%s", againRel, againHash, rel, hash)
	}
}

func TestImageServiceRejectsOversizeAndType(t *testing.T) {
	dir := t.TempDir()
	svc := NewImageService(nil, &config.Config{
		ImageDir:      dir,
		ImageBaseURL:  "https://wx.ntrun.com/images",
		ImageMaxBytes: 32,
	})

	_, err := svc.Save(context.Background(), bytes.NewReader([]byte("hello")), "a.txt", "", 1)
	if code := apperrCode(err); code != constant.StoreImageTypeNotAllowed {
		t.Fatalf("type: err=%v code=%d", err, code)
	}

	big := append([]byte{0xff, 0xd8, 0xff}, bytes.Repeat([]byte{0x01}, 64)...)
	_, err = svc.Save(context.Background(), bytes.NewReader(big), "big.jpg", "", 1)
	if code := apperrCode(err); code != constant.StoreImageTooLarge {
		t.Fatalf("size: err=%v code=%d", err, code)
	}
}

func apperrCode(err error) constant.ResCode {
	appErr, ok := apperr.As(err)
	if !ok {
		return 0
	}
	return appErr.Code
}

func TestResolveImagePublicBase(t *testing.T) {
	got := resolveImagePublicBase(&config.Config{Scheme: "https", Host: "wx.ntrun.com"})
	want := "https://wx.ntrun.com" + constant.DefaultImageURLPath
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	got = resolveImagePublicBase(&config.Config{ImageBaseURL: "https://wx.ntrun.com/images/"})
	if got != "https://wx.ntrun.com/images" {
		t.Fatalf("override got %s", got)
	}
}

func TestAllowUnsignedServe(t *testing.T) {
	dir := t.TempDir()
	debug := NewImageService(nil, &config.Config{
		Runtime:  config.Runtime{RunningLevel: "debug"},
		ImageDir: dir,
	})
	if !debug.AllowUnsignedServe() {
		t.Fatal("debug without secret should allow unsigned serve")
	}
	release := NewImageService(nil, &config.Config{
		Runtime:  config.Runtime{RunningLevel: "release"},
		ImageDir: dir,
	})
	if release.AllowUnsignedServe() {
		t.Fatal("release without secret must not allow unsigned serve")
	}
	if release.SignRequired() {
		t.Fatal("empty secret is not sign-required")
	}
	signed := NewImageService(nil, &config.Config{
		Runtime:         config.Runtime{RunningLevel: "release"},
		ImageDir:        dir,
		ImageSignSecret: "s",
	})
	if signed.AllowUnsignedServe() || !signed.SignRequired() {
		t.Fatal("configured secret must require sign")
	}
}
