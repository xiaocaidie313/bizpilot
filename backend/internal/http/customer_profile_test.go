package http

import (
	"bizpilot/internal/types"
	"fmt"
	"testing"
)

func TestCustomerProfileContract(t *testing.T) {
	tx, router, shop, foreign := inventorySignalFixture(t)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	created := dataAs[types.Customer](t, call(t, router, "POST", base+"/customers", types.Map{"name": "画像测试", "age": 24, "gender": "female", "identity": " 学生 ", "preference_tags": []string{"通勤", "通勤", "简约"}}, "", 201))
	if created.Age == nil || *created.Age != 24 || len(created.PreferenceTags) != 2 {
		t.Fatalf("profile was not saved: %+v", created)
	}
	for i := 0; i < 105; i++ {
		if err := tx.Create(&types.Customer{ShopID: shop.ID, Name: fmt.Sprintf("未知%d", i)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Create(&types.Customer{ShopID: foreign.ID, Name: "隔离客户"}).Error; err != nil {
		t.Fatal(err)
	}
	deleted := types.Customer{ShopID: shop.ID, Name: "已删除"}
	tx.Create(&deleted)
	tx.Delete(&deleted)
	summary := dataAs[types.Map](t, call(t, router, "GET", base+"/analytics/customer-profile", nil, "", 200))
	if summary["total"] != float64(106) || summary["age_known"] != float64(1) {
		t.Fatalf("scope/pagination/deletion incorrect: %+v", summary)
	}
	path := fmt.Sprintf("%s/customers/%d", base, created.ID)
	patched := dataAs[types.Customer](t, call(t, router, "PATCH", path, types.Map{"preference_tags": []string{" 宽松 ", "宽松"}, "age": nil, "identity": "", "gender": "male"}, "", 200))
	if patched.Age != nil || patched.Gender != "male" || len(patched.PreferenceTags) != 1 || patched.PreferenceTags[0] != "宽松" {
		t.Fatalf("patch roundtrip failed: %+v", patched)
	}
	call(t, router, "PATCH", path, types.Map{"age": 121}, "", 400)
	call(t, router, "POST", base+"/customers", types.Map{"name": "无效", "gender": "guessed"}, "", 400)
	call(t, router, "GET", base+"/analytics/customer-profile?page_size=10", nil, "", 400)
	call(t, router, "GET", fmt.Sprintf("/api/v1/shops/%d/analytics/customer-profile", foreign.ID), nil, "", 404)
	cleared := dataAs[types.Customer](t, call(t, router, "PATCH", path, types.Map{"preference_tags": []string{}}, "", 200))
	if len(cleared.PreferenceTags) != 0 {
		t.Fatal("clearing preferences failed")
	}
}
