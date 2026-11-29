package http

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// 约束层间依赖，防止 SQL 或 Web 上下文再次回流到业务层。
func TestLayerDependencies(t *testing.T) {
	rules := map[string][]string{
		"handler": {"gorm.io/", "bizpilot/internal/repo", "bizpilot/internal/db", "database/sql"},
		"service": {"github.com/gin-gonic/", "gorm.io/", "bizpilot/internal/handler", "bizpilot/internal/http", "database/sql", "net/http"},
		"repo":    {"github.com/gin-gonic/", "bizpilot/internal/service", "bizpilot/internal/handler", "bizpilot/internal/http"},
	}
	for layer, forbidden := range rules {
		t.Run(layer, func(t *testing.T) {
			directory := filepath.Join("..", layer)
			files, e := os.ReadDir(directory)
			if e != nil {
				t.Fatal(e)
			}
			for _, file := range files {
				if file.IsDir() || !strings.HasSuffix(file.Name(), ".go") || strings.HasSuffix(file.Name(), "_test.go") {
					continue
				}
				name := filepath.Join(directory, file.Name())
				parsed, e := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
				if e != nil {
					t.Fatal(e)
				}
				for _, imported := range parsed.Imports {
					dependency, e := strconv.Unquote(imported.Path.Value)
					if e != nil {
						t.Fatal(e)
					}
					for _, prefix := range forbidden {
						if strings.HasPrefix(dependency, prefix) {
							t.Errorf("%s 不应依赖 %s", name, dependency)
						}
					}
				}
			}
		})
	}
}
