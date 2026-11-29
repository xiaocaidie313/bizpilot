package service

import (
	"bizpilot/internal/types"
	"errors"
	"testing"
	"time"
)

// 仓储归一化错误后，导入失败行继续使用原有对外文案。
func TestTaskErrorMessageContract(t *testing.T) {
	for _, test := range []struct {
		name string
		err  error
		want string
	}{
		{"missing resource", types.Missing(), "数据处理失败，请检查字段和重复资源"},
		{"duplicate resource", types.Conflict("DUPLICATE_RESOURCE", "资源已存在"), "数据处理失败，请检查字段和重复资源"},
		{"invalid CSV value", bad("price 必须是非负整数"), "price 必须是非负整数"},
		{"storage failure", errors.New("storage failure"), "数据处理失败，请检查字段和重复资源"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := taskErrorMessage(test.err); got != test.want {
				t.Fatalf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestTimeBucketsAndMoney(t *testing.T) {
	loc, e := time.LoadLocation("Asia/Shanghai")
	if e != nil {
		t.Fatal(e)
	}
	sunday := time.Date(2026, 11, 29, 18, 0, 0, 0, loc)
	if bucket(sunday, "week", loc).Weekday() != time.Monday {
		t.Fatal("week should begin on Monday")
	}
	if _, e = amount(1<<62, 4); e == nil {
		t.Fatal("money multiplication overflow must be rejected")
	}
	if canTransition(types.Completed, types.Canceled) {
		t.Fatal("completed order cannot be canceled")
	}
	if !canTransition(types.Canceled, types.Canceled) {
		t.Fatal("cancel retries must be idempotent")
	}
}
