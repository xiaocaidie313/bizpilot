package service

import (
	"bizpilot/internal/types"
	"testing"
)

func TestCustomerProfileAgeBoundariesAndUnknowns(t *testing.T) {
	ages := []int{0, 17, 18, 24, 25, 34, 35, 44, 45, 54, 55, 120}
	customers := []types.Customer{{}}
	for _, age := range ages {
		a := age
		customers = append(customers, types.Customer{Age: &a, Gender: "female", Identity: "学生", PreferenceTags: []string{"通勤", "通勤", " 简约 "}})
	}
	s := aggregateCustomerProfiles(customers)
	if s.Total != 13 || s.AgeKnown != 12 || s.Complete != 12 {
		t.Fatalf("incorrect coverage: %+v", s)
	}
	for _, bucket := range s.Age[:6] {
		if bucket.Count != 2 {
			t.Fatalf("boundary error: %+v", s.Age)
		}
	}
	if s.Age[6].Count != 1 || s.Gender[3].Count != 1 {
		t.Fatal("unknown values disappeared")
	}
	if len(s.Preferences) != 2 || s.Preferences[0].Count != 12 || s.PreferencesKnown != 12 {
		t.Fatalf("preferences must count each customer once per tag: %+v", s)
	}
	if len(s.Identity) != 2 || s.Identity[1].Label != "未填写" {
		t.Fatal("missing identity not counted")
	}
	empty := aggregateCustomerProfiles(nil)
	if empty.Total != 0 || empty.Identity == nil || empty.Preferences == nil {
		t.Fatal("empty result must contain arrays")
	}
}

func TestCustomerProfileValidation(t *testing.T) {
	negative, excess := -1, 121
	for _, c := range []types.Customer{{Age: &negative}, {Age: &excess}, {Gender: "guess"}, {PreferenceTags: make([]string, 13), Identity: string(make([]rune, 41))}} {
		if normalizeCustomerProfile(&c) == nil {
			t.Fatalf("accepted invalid profile: %+v", c)
		}
	}
	c := types.Customer{Identity: " 学生 ", PreferenceTags: []string{" 通勤 ", "通勤", "", "简约"}}
	if err := normalizeCustomerProfile(&c); err != nil || len(c.PreferenceTags) != 2 || c.Identity != "学生" {
		t.Fatalf("normalization failed: %+v %v", c, err)
	}
}
