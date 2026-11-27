package types

import (
	"encoding/json"
	"sync"
	"testing"

	"gorm.io/gorm/schema"
)

// 检查模型能否被 GORM 解析----不连接真实数据库
func TestModelsHaveValidSchema(t *testing.T) {
	for _, model := range []any{
		&Owner{}, &Shop{}, &Product{}, &Customer{}, &Order{}, &OrderItem{}, &Review{},
	} {
		if _, err := schema.Parse(model, &sync.Map{}, schema.NamingStrategy{}); err != nil {
			t.Errorf("%T 解析失败: %v", model, err)
		}
	}
}

// 关联方向要正确----商家和门店多对多 订单和明细一对多
func TestModelRelationships(t *testing.T) {
	for _, test := range []struct {
		model any
		field string
		kind  schema.RelationshipType
	}{
		{&Owner{}, "Shops", schema.Many2Many},
		{&Order{}, "Items", schema.HasMany},
		{&Review{}, "Customer", schema.BelongsTo},
	} {
		parsed, err := schema.Parse(test.model, &sync.Map{}, schema.NamingStrategy{})
		if err != nil {
			t.Fatal(err)
		}
		relation := parsed.Relationships.Relations[test.field]
		if relation == nil || relation.Type != test.kind {
			t.Errorf("%T.%s 的关联类型不正确", test.model, test.field)
		}
		if test.kind == schema.Many2Many && relation != nil && relation.JoinTable.Table != "owner_shops" {
			t.Fatal("商家和门店应使用 owner_shops 关联表")
		}
	}
}

func TestOwnerJSONExcludesPassword(t *testing.T) {
	encoded, err := json.Marshal(Owner{Username: "owner", Password: "hashed-secret"})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	if _, exists := fields["Password"]; exists {
		t.Fatal("接口不应返回密码字段")
	}
}
