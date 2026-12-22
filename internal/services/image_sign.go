package services

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
)

// 本地图路径：/images/<sha256>.<ext>
var localImageURIPattern = regexp.MustCompile(`(?i)^/images/[a-f0-9]{64}\.(jpg|png|webp|gif)$`)
var localImageFilePattern = regexp.MustCompile(`(?i)^[a-f0-9]{64}\.(jpg|png|webp|gif)$`)

func NormalizeLocalImageURI(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", apperr.New(constant.ImageSignURIInvalid)
	}
	if strings.ContainsAny(raw, "?#") {
		if u, err := url.Parse(raw); err == nil {
			raw = u.Path
		}
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		u, err := url.Parse(raw)
		if err != nil || u.Path == "" {
			return "", apperr.New(constant.ImageSignURIInvalid)
		}
		raw = u.Path
	}
	raw = path.Clean("/" + strings.TrimPrefix(raw, "/"))
	if localImageFilePattern.MatchString(strings.TrimPrefix(raw, "/")) {
		raw = constant.DefaultImageURLPath + "/" + strings.TrimPrefix(raw, "/")
	}
	if !localImageURIPattern.MatchString(raw) {
		return "", apperr.New(constant.ImageSignURIInvalid)
	}
	return raw, nil
}

func SignLocalImage(secret, publicBase, uri string, ttl time.Duration, now time.Time) (sign string, expireAt int64, signedURL string, err error) {
	if strings.TrimSpace(secret) == "" {
		return "", 0, "", apperr.New(constant.ImageSignSecretMissing)
	}
	uri, err = NormalizeLocalImageURI(uri)
	if err != nil {
		return "", 0, "", err
	}
	if ttl <= 0 {
		ttl = constant.DefaultImageSignTTL
	}
	if ttl > constant.MaxImageSignTTL {
		ttl = constant.MaxImageSignTTL
	}
	if now.IsZero() {
		now = time.Now()
	}
	expireAt = now.Add(ttl).Unix()
	sign = buildImageSign(secret, expireAt, uri)
	signedURL = buildSignedImageURL(publicBase, uri, sign)
	return sign, expireAt, signedURL, nil
}

var markdownImagePattern = regexp.MustCompile(`(!\[[^\]]*\]\()([^)\s]+)([^)]*\))`)

// SignMarkdownLocalImages 把 Markdown 里的本地图换成带 _ims 的可访问 URL，供 MCP/通知拉图。
func SignMarkdownLocalImages(secret, publicBase, content string, ttl time.Duration, now time.Time) string {
	if strings.TrimSpace(content) == "" {
		return content
	}
	return markdownImagePattern.ReplaceAllStringFunc(content, func(match string) string {
		parts := markdownImagePattern.FindStringSubmatch(match)
		if len(parts) != 4 {
			return match
		}
		uri, err := NormalizeLocalImageURI(parts[2])
		if err != nil {
			return match
		}
		base := strings.TrimRight(strings.TrimSpace(publicBase), "/")
		if strings.TrimSpace(secret) == "" {
			if base == "" {
				return match
			}
			return parts[1] + base + "/" + path.Base(uri) + parts[3]
		}
		sign, _, signedURL, err := SignLocalImage(secret, publicBase, uri, ttl, now)
		if err != nil {
			return match
		}
		if signedURL != "" {
			return parts[1] + signedURL + parts[3]
		}
		return parts[1] + uri + "?" + constant.ImageSignQueryKey + "=" + sign + parts[3]
	})
}

func buildSignedImageURL(publicBase, uri, sign string) string {
	base := strings.TrimRight(strings.TrimSpace(publicBase), "/")
	if base == "" {
		return ""
	}
	name := path.Base(uri)
	return fmt.Sprintf("%s/%s?%s=%s", base, name, constant.ImageSignQueryKey, sign)
}

func VerifyLocalImageSign(secret, uri, sign string, now time.Time) error {
	if strings.TrimSpace(secret) == "" {
		return apperr.New(constant.ImageSignSecretMissing)
	}
	uri, err := NormalizeLocalImageURI(uri)
	if err != nil {
		return apperr.New(constant.ImageSignInvalid)
	}
	sign = strings.TrimSpace(sign)
	if len(sign) < 9 {
		return apperr.New(constant.ImageSignInvalid)
	}
	mid, etimeStr := sign[:8], sign[8:]
	expireAt, err := strconv.ParseInt(etimeStr, 10, 64)
	if err != nil || expireAt <= 0 {
		return apperr.New(constant.ImageSignInvalid)
	}
	if now.IsZero() {
		now = time.Now()
	}
	if now.Unix() > expireAt {
		return apperr.New(constant.ImageSignInvalid)
	}
	expect := buildImageSign(secret, expireAt, uri)
	if len(expect) < 8 || expect[:8] != mid || expect[8:] != etimeStr {
		return apperr.New(constant.ImageSignInvalid)
	}
	return nil
}

func buildImageSign(secret string, expireAt int64, uri string) string {
	raw := fmt.Sprintf("%s&%d&%s", secret, expireAt, uri)
	sum := md5.Sum([]byte(raw))
	hexSign := hex.EncodeToString(sum[:])
	midStart := (len(hexSign) - 8) / 2
	mid := hexSign[midStart : midStart+8]
	return fmt.Sprintf("%s%d", mid, expireAt)
}
