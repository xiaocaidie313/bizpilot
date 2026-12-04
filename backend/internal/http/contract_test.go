package http

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"os"
	"strings"
	"testing"
)

// OpenAPI 和真实路由保持一致----接口新增或改名时同时更新契约
func TestOpenAPIRoutes(t *testing.T) {
	raw, e := os.ReadFile("../../openapi.json")
	if e != nil {
		t.Fatal(e)
	}
	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if e = json.Unmarshal(raw, &spec); e != nil {
		t.Fatal(e)
	}
	gin.SetMode(gin.TestMode)
	r := SetupRouter(nil)
	actual := map[string]bool{}
	for _, route := range r.Routes() {
		path := route.Path
		for _, name := range []string{"hotspot_id", "source_id", "shop_id", "conversation_id", "run_id", "memory_id", "decision_id", "feedback_id", "revision_id", "product_id", "sku_id", "customer_id", "order_id", "purchase_id", "receipt_id", "topic_id", "opportunity_id", "evidence_id", "task_id", "action_id", "observation_id", "adjustment_id", "review_id", "import_id", "export_id"} {
			path = strings.ReplaceAll(path, ":"+name, "{"+name+"}")
		}
		method := strings.ToLower(route.Method)
		actual[method+" "+path] = true
		if _, ok := spec.Paths[path][method]; !ok {
			t.Errorf("OpenAPI 缺少 %s %s", method, path)
		}
	}
	for path, methods := range spec.Paths {
		for method := range methods {
			if !actual[method+" "+path] {
				t.Errorf("OpenAPI 声明了未实现路由 %s %s", method, path)
			}
		}
	}
}
