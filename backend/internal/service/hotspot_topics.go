package service

import "strings"

// Small, versioned apparel vocabulary: transparent grouping without a model call.
// Broad category membership never makes two independent numeric series equivalent.
var apparelTopics = []struct {
	label string
	terms []string
}{
	{"T恤", []string{"T恤", "t-shirt", "短袖T"}},
	{"工装裤", []string{"工装裤", "cargo pants", "cargopants"}},
	{"卫衣", []string{"卫衣", "hoodie", "sweatshirt"}},
	{"衬衫", []string{"衬衫", "shirt", "blouse"}},
	{"针织", []string{"针织", "毛衣", "knitwear", "sweater"}},
	{"羽绒服", []string{"羽绒服", "羽绒衣", "down jacket", "puffer jacket"}},
	{"牛仔裤", []string{"牛仔裤", "jeans", "denim pants"}},
	{"连衣裙", []string{"连衣裙", "dress"}},
	{"外套", []string{"外套", "夹克", "jacket", "coat"}},
	{"运动裤", []string{"运动裤", "sweatpants", "joggers"}},
}
var apparelStyles = []struct {
	label string
	terms []string
}{
	{"复古", []string{"复古", "vintage", "retro"}},
	{"通勤", []string{"通勤", "officewear"}},
	{"极简", []string{"极简", "minimalist"}},
	{"休闲", []string{"休闲", "casual"}},
	{"户外", []string{"户外", "outdoor", "gorpcore"}},
}

func apparelTopic(text string) (string, []string) {
	normalized := normalizeHotTitle(text)
	category := ""
	tags := []string{}
	for _, topic := range apparelTopics {
		for _, term := range topic.terms {
			if strings.Contains(normalized, normalizeHotTitle(term)) {
				category = topic.label
				break
			}
		}
		if category != "" {
			break
		}
	}
	for _, style := range apparelStyles {
		for _, term := range style.terms {
			if strings.Contains(normalized, normalizeHotTitle(term)) {
				tags = append(tags, style.label)
				break
			}
		}
	}
	return category, tags
}
