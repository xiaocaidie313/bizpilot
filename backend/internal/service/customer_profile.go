package service

import (
	"bizpilot/internal/types"
	"context"
	"sort"
	"strings"
	"unicode/utf8"
)

// Profile values are recorded facts; missing values are never inferred from names or orders.
func normalizeCustomerProfile(c *types.Customer) error {
	if c.Age != nil && (*c.Age < 0 || *c.Age > 120) {
		return bad("年龄须在 0～120 岁之间")
	}
	c.Gender = strings.TrimSpace(c.Gender)
	if c.Gender != "" && c.Gender != "female" && c.Gender != "male" && c.Gender != "other" {
		return bad("性别支持 female、male、other 或留空")
	}
	c.Identity = strings.TrimSpace(c.Identity)
	if utf8.RuneCountInString(c.Identity) > 40 {
		return bad("身份最多 40 字")
	}
	tags, seen := []string{}, map[string]bool{}
	for _, tag := range c.PreferenceTags {
		tag = strings.TrimSpace(tag)
		if tag == "" || seen[tag] {
			continue
		}
		if utf8.RuneCountInString(tag) > 30 {
			return bad("每个偏好标签最多 30 字")
		}
		seen[tag] = true
		tags = append(tags, tag)
	}
	if len(tags) > 12 {
		return bad("最多填写 12 个偏好标签")
	}
	c.PreferenceTags = tags
	return nil
}

type profileBucket struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}
type customerProfileSummary struct {
	Total            int             `json:"total"`
	AgeKnown         int             `json:"age_known"`
	GenderKnown      int             `json:"gender_known"`
	IdentityKnown    int             `json:"identity_known"`
	PreferencesKnown int             `json:"preferences_known"`
	Complete         int             `json:"complete"`
	Age              []profileBucket `json:"age"`
	Gender           []profileBucket `json:"gender"`
	Identity         []profileBucket `json:"identity"`
	Preferences      []profileBucket `json:"preferences"`
}

func aggregateCustomerProfiles(customers []types.Customer) customerProfileSummary {
	s := customerProfileSummary{Total: len(customers), Age: []profileBucket{{"18 岁以下", 0}, {"18–24 岁", 0}, {"25–34 岁", 0}, {"35–44 岁", 0}, {"45–54 岁", 0}, {"55 岁及以上", 0}, {"未知", 0}}, Gender: []profileBucket{{"女性", 0}, {"男性", 0}, {"其他", 0}, {"未知", 0}}}
	identities, preferences := map[string]int{}, map[string]int{}
	for _, c := range customers {
		ageIndex := 6
		if c.Age != nil && *c.Age >= 0 && *c.Age <= 120 {
			s.AgeKnown++
			switch a := *c.Age; {
			case a < 18:
				ageIndex = 0
			case a < 25:
				ageIndex = 1
			case a < 35:
				ageIndex = 2
			case a < 45:
				ageIndex = 3
			case a < 55:
				ageIndex = 4
			default:
				ageIndex = 5
			}
		}
		s.Age[ageIndex].Count++
		genderIndex := 3
		switch c.Gender {
		case "female":
			genderIndex = 0
		case "male":
			genderIndex = 1
		case "other":
			genderIndex = 2
		}
		if genderIndex != 3 {
			s.GenderKnown++
		}
		s.Gender[genderIndex].Count++
		identity := strings.TrimSpace(c.Identity)
		if identity == "" {
			identity = "未填写"
		} else {
			s.IdentityKnown++
		}
		identities[identity]++
		seen := map[string]bool{}
		for _, tag := range c.PreferenceTags {
			if tag = strings.TrimSpace(tag); tag != "" && !seen[tag] {
				seen[tag] = true
				preferences[tag]++
			}
		}
		if len(seen) > 0 {
			s.PreferencesKnown++
		}
		if ageIndex != 6 && genderIndex != 3 && strings.TrimSpace(c.Identity) != "" && len(seen) > 0 {
			s.Complete++
		}
	}
	s.Identity = sortedProfileBuckets(identities)
	s.Preferences = sortedProfileBuckets(preferences)
	return s
}

func sortedProfileBuckets(counts map[string]int) []profileBucket {
	buckets := []profileBucket{}
	for label, count := range counts {
		buckets = append(buckets, profileBucket{label, count})
	}
	sort.Slice(buckets, func(i, j int) bool {
		if buckets[i].Count == buckets[j].Count {
			return buckets[i].Label < buckets[j].Label
		}
		return buckets[i].Count > buckets[j].Count
	})
	return buckets
}

func (s *Service) CustomerProfile(ctx context.Context, shop uint, query types.Query) (types.Response, error) {
	if err := checkQuery(query); err != nil {
		return types.Response{}, err
	}
	customers, err := s.repo.WithContext(ctx).CustomersAll(shop, false)
	if err != nil {
		return types.Response{}, err
	}
	return types.Response{Data: aggregateCustomerProfiles(customers)}, nil
}
