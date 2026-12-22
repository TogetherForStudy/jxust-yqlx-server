package services

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/cache"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
)

type bindLimitRecordingCache struct {
	cache.Cache

	trimmedKey string
	trimmedMin float64
	trimmedMax float64

	zaddKey    string
	zaddScore  float64
	zaddMember interface{}

	expireKey string
	expireTTL time.Duration

	removedKey    string
	removedMember interface{}
}

func (c *bindLimitRecordingCache) ZRemRangeByScore(_ context.Context, key string, min, max float64) (int64, error) {
	c.trimmedKey = key
	c.trimmedMin = min
	c.trimmedMax = max
	return 0, nil
}

func (c *bindLimitRecordingCache) ZAdd(_ context.Context, key string, score float64, member interface{}) error {
	c.zaddKey = key
	c.zaddScore = score
	c.zaddMember = member
	return nil
}

func (c *bindLimitRecordingCache) Expire(_ context.Context, key string, expiration time.Duration) error {
	c.expireKey = key
	c.expireTTL = expiration
	return nil
}

func (c *bindLimitRecordingCache) ZRem(_ context.Context, key string, members ...interface{}) (int64, error) {
	c.removedKey = key
	if len(members) > 0 {
		c.removedMember = members[0]
	}
	return 1, nil
}

func TestRecordCourseTableBindLimitTrigger(t *testing.T) {
	ca := &bindLimitRecordingCache{}
	svc := NewCourseTableService(nil, ca)

	before := time.Now().UnixMilli()
	svc.recordCourseTableBindLimitTrigger(context.Background(), 42)
	after := time.Now().UnixMilli()

	if ca.trimmedKey != constant.CacheKeyCourseTableBindLimitRecords {
		t.Fatalf("trimmed key = %q", ca.trimmedKey)
	}
	if !math.IsInf(ca.trimmedMin, -1) {
		t.Fatalf("trimmed min = %v, want -inf", ca.trimmedMin)
	}
	if ca.trimmedMax < float64(before-constant.CourseTableBindLimitRecordTTL.Milliseconds())-1000 ||
		ca.trimmedMax > float64(after-constant.CourseTableBindLimitRecordTTL.Milliseconds())+1000 {
		t.Fatalf("trimmed max = %v, out of expected 7-day cutoff", ca.trimmedMax)
	}
	if ca.zaddKey != constant.CacheKeyCourseTableBindLimitRecords {
		t.Fatalf("zadd key = %q", ca.zaddKey)
	}
	if ca.zaddMember != "42" {
		t.Fatalf("zadd member = %v, want 42", ca.zaddMember)
	}
	if ca.zaddScore < float64(before) || ca.zaddScore > float64(after) {
		t.Fatalf("zadd score = %v, expected between %d and %d", ca.zaddScore, before, after)
	}
	if ca.expireKey != constant.CacheKeyCourseTableBindLimitRecords || ca.expireTTL != constant.CourseTableBindLimitRecordTTL {
		t.Fatalf("expire = %q/%v", ca.expireKey, ca.expireTTL)
	}
}

func TestRemoveCourseTableBindLimitRecord(t *testing.T) {
	ca := &bindLimitRecordingCache{}
	svc := NewCourseTableService(nil, ca)

	svc.removeCourseTableBindLimitRecord(context.Background(), 7)

	if ca.removedKey != constant.CacheKeyCourseTableBindLimitRecords {
		t.Fatalf("removed key = %q", ca.removedKey)
	}
	if ca.removedMember != "7" {
		t.Fatalf("removed member = %v, want 7", ca.removedMember)
	}
}

func TestListCourseTableBindLimitRecordsWithoutCache(t *testing.T) {
	svc := NewCourseTableService(nil, nil)

	items, total, err := svc.ListCourseTableBindLimitRecords(context.Background(), &request.AdminListBindLimitRecordsRequest{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if total != 0 || len(items) != 0 {
		t.Fatalf("items=%d total=%d, want empty", len(items), total)
	}
}

func TestMatchesCourseTableBindLimitKeyword(t *testing.T) {
	user := models.User{
		ID:        10001,
		StudentID: "2023100101",
		RealName:  "张三",
		Nickname:  "小张",
		ClassID:   "软件工程2023-1班",
	}

	cases := []struct {
		keyword string
		want    bool
	}{
		{"10001", true},
		{"202310", true},
		{"张三", true},
		{"小张", true},
		{"软件工程", true},
		{"李四", false},
	}
	for _, tc := range cases {
		if got := matchesCourseTableBindLimitKeyword(user, user.ID, tc.keyword); got != tc.want {
			t.Fatalf("keyword %q = %v, want %v", tc.keyword, got, tc.want)
		}
	}
}
