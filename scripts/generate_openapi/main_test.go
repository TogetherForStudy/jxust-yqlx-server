package main

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// 直接读取注册语句，避免构建生产路由时访问数据库、Redis 和对象存储。
func TestOpenAPIRoutes(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "../../internal/router/router.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	documented := make(map[string]operation)
	for _, op := range buildOperations() {
		method := op.Method
		if op.RouterMethod != "" {
			method = op.RouterMethod
		}
		key := method + " " + op.Path
		if _, exists := documented[key]; exists {
			t.Errorf("重复的接口定义 %s", key)
		}
		documented[key] = op
	}

	groups := map[string]string{"r": ""}
	param := regexp.MustCompile("[:*]([a-zA-Z0-9_]+)")
	for node := range ast.Preorder(file) {
		var call *ast.CallExpr
		var group string
		switch stmt := node.(type) {
		case *ast.AssignStmt:
			if len(stmt.Lhs) == 1 && len(stmt.Rhs) == 1 {
				call, _ = stmt.Rhs[0].(*ast.CallExpr)
				group = identifierName(stmt.Lhs[0])
			}
		case *ast.ExprStmt:
			call, _ = stmt.X.(*ast.CallExpr)
		}
		if call == nil || len(call.Args) == 0 {
			continue
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			continue
		}
		prefix, ok := groups[identifierName(sel.X)]
		if !ok {
			continue
		}
		method := sel.Sel.Name
		switch method {
		case "Group", "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "Any":
		default:
			continue
		}
		suffix := ""
		if group == "minioProxy" {
			suffix = "/{bucketName}"
		} else if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
			suffix, _ = strconv.Unquote(lit.Value)
		} else {
			t.Fatalf("%v 的动态路径需要显式映射", fset.Position(call.Pos()))
		}
		route := path.Join(prefix, suffix)
		if strings.HasSuffix(suffix, "/") && route != "/" {
			route += "/"
		}
		if method == "Group" {
			groups[group] = route
			continue
		}
		key := strings.ToUpper(method) + " " + param.ReplaceAllString(route, "{$1}")
		op, exists := documented[key]
		if !exists {
			t.Errorf("文档缺少 %s", key)
			continue
		}
		delete(documented, key)
		idempotent := false
		for _, arg := range call.Args[1:] {
			middleware, ok := arg.(*ast.CallExpr)
			if !ok {
				continue
			}
			if fn, ok := middleware.Fun.(*ast.SelectorExpr); ok && strings.HasPrefix(fn.Sel.Name, "Idempotency") {
				idempotent = true
			}
		}
		if idempotent != op.Idempotent {
			t.Errorf("%s 的幂等请求头与路由不一致", key)
		}
	}
	for key := range documented {
		t.Errorf("接口未注册 %s", key)
	}
}

func identifierName(expr ast.Expr) string {
	if id, ok := expr.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func TestOpenAPIDocument(t *testing.T) {
	want, err := json.MarshalIndent(newGenerator().buildDocument(), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../docs/openapi/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.TrimSpace(got), want) {
		t.Fatal("请在仓库根目录执行 make openapi 更新文档")
	}
}
