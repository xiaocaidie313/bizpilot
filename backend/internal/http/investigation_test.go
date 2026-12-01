package http

import (
	"bizpilot/agent/llm"
	"bizpilot/internal/model"
	"bizpilot/internal/repo"
	"bizpilot/internal/service"
	"bizpilot/internal/types"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestInventoryInvestigationContext(t *testing.T) {
	database, _, shop, foreign := inventorySignalFixture(t)
	product := types.Product{ShopID: shop.ID, Title: "已恢复库存的服装", Price: 9900, Stock: 20}
	secret := types.Product{ShopID: foreign.ID, Title: "其他店铺服装", Price: 9900, Stock: 0}
	for _, p := range []*types.Product{&product, &secret} {
		if err := database.Create(p).Error; err != nil {
			t.Fatal(err)
		}
	}
	var calls atomic.Int32
	var skipEvidence atomic.Bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var request struct {
			Messages []struct{ Role, Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		if !skipEvidence.Load() && request.Messages[len(request.Messages)-1].Role != "tool" {
			if !strings.Contains(request.Messages[0].Content, fmt.Sprintf("商品 #%d", product.ID)) {
				t.Error("signal context missing")
			}
			_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"target","type":"function","function":{"name":"get_product","arguments":"{\"product_id\":%d}"}}]},"finish_reason":"tool_calls"}]}`, product.ID)
			return
		}
		if !skipEvidence.Load() && !strings.Contains(request.Messages[len(request.Messages)-1].Content, `"stock":20`) {
			t.Error("old signal used instead of current data")
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"当前库存20件，原缺货信号已变化。"},"finish_reason":"stop"}]}`)
	}))
	defer upstream.Close()
	client, err := model.New(llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "test-key", Model: "test-model", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(service.New(repo.New(database), client))
	path := fmt.Sprintf("/api/v1/shops/%d/chat/stream", shop.ID)
	payload := func(signal string) []byte {
		return []byte(fmt.Sprintf(`{"stream":true,"messages":[{"role":"user","content":"请调查原缺货信号"}],"context":{"shop_id":%d,"module":"products","path":"/products","inventory_signal":%s}}`, shop.ID, signal))
	}
	for _, test := range []struct {
		signal string
		status int
	}{
		{fmt.Sprintf(`{"product_id":%d,"kind":"out_of_stock","threshold":10}`, secret.ID), 404},
		{`{"product_id":99999999,"kind":"out_of_stock","threshold":10}`, 404},
		{fmt.Sprintf(`{"product_id":%d,"kind":"out_of_stock"}`, product.ID), 400},
		{fmt.Sprintf(`{"product_id":%d,"kind":"prediction","threshold":10}`, product.ID), 400},
		{fmt.Sprintf(`{"product_id":%d,"kind":"out_of_stock","threshold":-1}`, product.ID), 400},
		{fmt.Sprintf(`{"product_id":%d,"kind":"out_of_stock","threshold":1000000001}`, product.ID), 400},
		{fmt.Sprintf(`{"product_id":%d,"kind":"out_of_stock","threshold":10,"stock":0}`, product.ID), 400},
	} {
		response := request(router, "POST", path, payload(test.signal), "")
		if response.Code != test.status {
			t.Fatalf("context validation: %d %s", response.Code, response.Body.String())
		}
	}
	if calls.Load() != 0 {
		t.Fatal("invalid or foreign context reached the model")
	}
	valid := payload(fmt.Sprintf(`{"product_id":%d,"kind":"out_of_stock","threshold":10}`, product.ID))
	response := request(router, "POST", path, valid, "")
	if response.Code != 200 || !strings.Contains(response.Body.String(), "库存20件") || !strings.Contains(response.Body.String(), `"type":"tool_result"`) || !strings.Contains(response.Body.String(), "data: [DONE]") {
		t.Fatalf("current-data investigation failed: %s", response.Body.String())
	}
	if calls.Load() != 2 {
		t.Fatalf("unexpected provider requests: %d", calls.Load())
	}
	skipEvidence.Store(true)
	response = request(router, "POST", path, valid, "")
	if !strings.Contains(response.Body.String(), "AGENT_MISSING_EVIDENCE") || strings.Contains(response.Body.String(), "data: [DONE]") || strings.Contains(response.Body.String(), `"type":"replace"`) {
		t.Fatalf("answer without evidence escaped: %s", response.Body.String())
	}
}
