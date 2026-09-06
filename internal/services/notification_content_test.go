package services

import (
	"strings"
	"testing"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
)

func TestPrepareNotificationContentPlain(t *testing.T) {
	got, err := PrepareNotificationContent("  期末考试安排  ")
	if err != nil {
		t.Fatal(err)
	}
	if got != "期末考试安排" {
		t.Fatalf("got %q", got)
	}
}

func TestPrepareNotificationContentImage(t *testing.T) {
	hash := strings.Repeat("a", 64) + ".jpg"
	raw := "见图：\n\n![公示](https://wx.ntrun.com/images/" + hash + "?_ims=deadbeef1700000000)\n"
	got, err := PrepareNotificationContent(raw)
	if err != nil {
		t.Fatal(err)
	}
	want := "/images/" + hash
	if !strings.Contains(got, "![]("+want+")") && !strings.Contains(got, "]("+want+")") {
		t.Fatalf("canonical image missing: %s", got)
	}
}

func TestPrepareNotificationContentRejectsHTML(t *testing.T) {
	_, err := PrepareNotificationContent("hello <script>alert(1)</script>")
	if !isCode(err, constant.NotificationContentHTML) {
		t.Fatalf("err=%v", err)
	}
}

func TestPrepareNotificationContentRejectsRemoteImage(t *testing.T) {
	_, err := PrepareNotificationContent("![x](https://example.com/a.jpg)")
	if !isCode(err, constant.NotificationImageURIInvalid) {
		t.Fatalf("err=%v", err)
	}
}

func TestPrepareNotificationContentTooManyImages(t *testing.T) {
	hash := strings.Repeat("b", 64) + ".png"
	var b strings.Builder
	for i := 0; i < constant.NotificationContentMaxImages+1; i++ {
		b.WriteString("![](/images/")
		b.WriteString(hash)
		b.WriteString(")\n")
	}
	_, err := PrepareNotificationContent(b.String())
	if !isCode(err, constant.NotificationTooManyImages) {
		t.Fatalf("err=%v", err)
	}
}

func TestPrepareNotificationContentTooLong(t *testing.T) {
	_, err := PrepareNotificationContent(strings.Repeat("字", constant.NotificationContentMaxRunes+1))
	if !isCode(err, constant.NotificationContentTooLong) {
		t.Fatalf("err=%v", err)
	}
}

func TestPrepareNotificationContentEmpty(t *testing.T) {
	_, err := PrepareNotificationContent("   ")
	if !isCode(err, constant.CommonBadRequest) {
		t.Fatalf("err=%v", err)
	}
}

func isCode(err error, code constant.ResCode) bool {
	var ae *apperr.Error
	if err == nil {
		return false
	}
	if e, ok := err.(*apperr.Error); ok {
		ae = e
	} else {
		return false
	}
	return ae.Code == code
}
