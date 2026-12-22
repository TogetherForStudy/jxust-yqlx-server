package services

import (
	"strings"
	"testing"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
)

func TestNormalizeLocalImageURI(t *testing.T) {
	hash := strings.Repeat("a", 64) + ".jpg"
	got, err := NormalizeLocalImageURI(hash)
	if err != nil || got != "/images/"+hash {
		t.Fatalf("filename: got %s err %v", got, err)
	}
	got, err = NormalizeLocalImageURI("/images/" + hash)
	if err != nil || got != "/images/"+hash {
		t.Fatalf("path: got %s err %v", got, err)
	}
	got, err = NormalizeLocalImageURI("https://wx.ntrun.com/images/" + hash + "?x=1")
	if err != nil || got != "/images/"+hash {
		t.Fatalf("url: got %s err %v", got, err)
	}
	if _, err := NormalizeLocalImageURI("/uploads/a.jpg"); err == nil {
		t.Fatal("expected reject upyun path")
	}
}

func TestSignAndVerifyLocalImage(t *testing.T) {
	secret := "test-secret"
	uri := "/images/" + strings.Repeat("b", 64) + ".png"
	now := time.Unix(1700000000, 0)
	sign, exp, signed, err := SignLocalImage(secret, "https://wx.ntrun.com/images", uri, time.Minute, now)
	if err != nil {
		t.Fatal(err)
	}
	if exp != now.Add(time.Minute).Unix() {
		t.Fatalf("exp %d", exp)
	}
	if !strings.Contains(signed, constant.ImageSignQueryKey+"=") {
		t.Fatalf("signed %s", signed)
	}
	if len(sign) < 9 {
		t.Fatalf("sign %s", sign)
	}
	if err := VerifyLocalImageSign(secret, uri, sign, now); err != nil {
		t.Fatalf("verify now: %v", err)
	}
	if err := VerifyLocalImageSign(secret, uri, sign, now.Add(61*time.Second)); err == nil {
		t.Fatal("expected expired")
	}
	if err := VerifyLocalImageSign(secret, uri, "deadbeef"+sign[8:], now); err == nil {
		t.Fatal("expected bad mid")
	}
}

func TestSignMarkdownLocalImages(t *testing.T) {
	secret := "test-secret"
	hash := strings.Repeat("d", 64) + ".jpg"
	uri := "/images/" + hash
	now := time.Unix(1700000000, 0)
	md := "见图：\n\n![公示](" + uri + ")\n"
	out := SignMarkdownLocalImages(secret, "https://wx.ntrun.com/images", md, time.Minute, now)
	if !strings.Contains(out, "https://wx.ntrun.com/images/"+hash+"?"+constant.ImageSignQueryKey+"=") {
		t.Fatalf("signed markdown: %s", out)
	}
	if strings.Contains(out, "]("+uri+")") {
		t.Fatalf("raw uri still present: %s", out)
	}
}

func TestSignLocalImageRequiresSecret(t *testing.T) {
	_, _, _, err := SignLocalImage("", "https://wx.ntrun.com/images", strings.Repeat("c", 64)+".jpg", 0, time.Now())
	if err == nil {
		t.Fatal("expected secret missing")
	}
}

func TestVerifyLocalImageSignRequiresSecret(t *testing.T) {
	uri := "/images/" + strings.Repeat("c", 64) + ".jpg"
	if err := VerifyLocalImageSign("", uri, "deadbeef1700000000", time.Now()); err == nil {
		t.Fatal("expected secret missing")
	}
}
