package services

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

var notificationMarkdown = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
)

// PrepareNotificationContent 校验 Markdown 正文：字数、禁止原始 HTML、本地图 URI、图片张数。
// 会把图片地址收成规范的 /images/{sha256}.ext。
func PrepareNotificationContent(raw string) (string, error) {
	content := strings.TrimSpace(raw)
	if content == "" {
		return "", apperr.New(constant.CommonBadRequest)
	}
	if utf8.RuneCountInString(content) > constant.NotificationContentMaxRunes {
		return "", apperr.New(constant.NotificationContentTooLong)
	}

	source := []byte(content)
	doc := notificationMarkdown.Parser().Parse(text.NewReader(source))

	type destRewrite struct {
		from string
		to   string
	}
	var rewrites []destRewrite
	imageCount := 0
	htmlFound := false

	err := ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n.Kind() {
		case ast.KindHTMLBlock, ast.KindRawHTML:
			htmlFound = true
			return ast.WalkStop, nil
		case ast.KindImage:
			img, ok := n.(*ast.Image)
			if !ok {
				return ast.WalkContinue, nil
			}
			imageCount++
			if imageCount > constant.NotificationContentMaxImages {
				return ast.WalkStop, nil
			}
			dest := strings.TrimSpace(string(img.Destination))
			canonical, err := NormalizeLocalImageURI(dest)
			if err != nil {
				return ast.WalkStop, apperr.New(constant.NotificationImageURIInvalid)
			}
			if dest != canonical {
				rewrites = append(rewrites, destRewrite{from: dest, to: canonical})
			}
		}
		return ast.WalkContinue, nil
	})
	if err != nil {
		return "", err
	}
	if htmlFound {
		return "", apperr.New(constant.NotificationContentHTML)
	}
	if imageCount > constant.NotificationContentMaxImages {
		return "", apperr.New(constant.NotificationTooManyImages)
	}

	if len(rewrites) == 0 {
		return content, nil
	}
	sort.Slice(rewrites, func(i, j int) bool {
		return len(rewrites[i].from) > len(rewrites[j].from)
	})
	seen := make(map[string]struct{}, len(rewrites))
	for _, item := range rewrites {
		if _, ok := seen[item.from]; ok {
			continue
		}
		seen[item.from] = struct{}{}
		content = strings.ReplaceAll(content, item.from, item.to)
	}
	return content, nil
}
