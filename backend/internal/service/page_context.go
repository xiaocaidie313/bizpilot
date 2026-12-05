package service

import (
	"bizpilot/internal/types"
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

func (s *Service) normalizePageContext(ctx context.Context, shop uint, in types.ChatContext) (types.ChatContext, error) {
	tx := s.repo.WithContext(ctx)
	if len(in.Page) > 64 || strings.ContainsAny(in.Page, "\r\n") {
		return in, bad("页面类型无效")
	}
	if in.Entity != nil {
		if in.Entity.ID == 0 || utf8.RuneCountInString(in.Entity.Name) > 200 {
			return in, bad("页面业务对象无效")
		}
		e := *in.Entity
		in.Entity = &e
		target := &in.SelectedProductID
		switch e.Type {
		case "product":
			target = &in.SelectedProductID
		case "opportunity":
			target = &in.SelectedOpportunityID
		case "decision":
			target = &in.SelectedDecisionID
		case "task":
			target = &in.SelectedTaskID
		case "topic":
			target = &in.SelectedTopicID
		default:
			return in, bad("页面对象类型不支持")
		}
		if *target != nil && **target != e.ID {
			return in, bad("页面对象编号不一致")
		}
		*target = &e.ID
	}
	setName := func(kind string, id uint, name string) {
		if in.Entity == nil {
			in.Entity = &types.PageEntity{Type: kind, ID: id, Name: clipped(name, 200)}
		} else if in.Entity.Type == kind && in.Entity.ID == id {
			in.Entity.Name = clipped(name, 200)
		}
	}
	if in.SelectedProductID != nil {
		p, err := tx.GetProduct(shop, *in.SelectedProductID, false, false)
		if err != nil {
			return in, err
		}
		setName("product", p.ID, p.Title)
		if in.SelectedSKUID != nil {
			if _, err = tx.GetSKU(shop, p.ID, *in.SelectedSKUID, false); err != nil {
				return in, err
			}
		}
	} else if in.SelectedSKUID != nil {
		return in, bad("选中规格需要对应商品")
	}
	derived := uint(0)
	if in.SelectedDecisionID != nil {
		d, err := tx.GetDecision(shop, *in.SelectedDecisionID, false)
		if err != nil {
			return in, err
		}
		setName("decision", d.ID, d.Problem)
		if d.OpportunityID != nil {
			derived = *d.OpportunityID
		}
	}
	if in.SelectedTaskID != nil {
		t, err := tx.GetBusinessTask(shop, *in.SelectedTaskID, false)
		if err != nil {
			return in, err
		}
		setName("task", t.ID, t.Title)
		if t.SourceKind == "opportunity" {
			derived = t.SourceID
		}
	}
	if in.SelectedTopicID != nil {
		t, err := tx.GetRadarTopic(shop, *in.SelectedTopicID)
		if err != nil {
			return in, err
		}
		setName("topic", t.ID, t.Name)
	}
	if in.SelectedOpportunityID != nil {
		o, err := tx.GetOpportunity(shop, *in.SelectedOpportunityID, false)
		if err != nil {
			return in, err
		}
		setName("opportunity", o.ID, o.Title)
	}
	if derived == 0 && (in.SelectedDecisionID != nil || in.SelectedTaskID != nil) && in.RelatedOpportunityID != nil {
		return in, bad("当前行动方案或任务未关联该机会")
	}
	if derived > 0 {
		if in.RelatedOpportunityID != nil && *in.RelatedOpportunityID != derived {
			return in, bad("行动方案或任务与关联机会不一致")
		}
		in.RelatedOpportunityID = &derived
	}
	if in.RelatedOpportunityID != nil {
		if _, err := tx.GetOpportunity(shop, *in.RelatedOpportunityID, false); err != nil {
			return in, err
		}
	}
	if in.SelectedOpportunityID != nil && in.RelatedOpportunityID != nil && *in.SelectedOpportunityID != *in.RelatedOpportunityID {
		return in, bad("页面机会编号不一致")
	}
	if in.Simulation != nil {
		p := in.Simulation
		if p.Status != "prepared" && p.Status != "editing" {
			return in, bad("情景表单状态无效")
		}
		if p.Strategy != "purchase_simulation" && p.Strategy != "observe_existing" {
			return in, bad("情景类型无效")
		}
		if len(p.ProposalHash) > 64 || contextOpportunity(in) == 0 {
			return in, bad("情景上下文需要关联机会")
		}
		if p.ProductID > 0 {
			if _, err := tx.GetProduct(shop, p.ProductID, false, false); err != nil {
				return in, err
			}
			if p.SKUID != nil {
				if _, err := tx.GetSKU(shop, p.ProductID, *p.SKUID, false); err != nil {
					return in, err
				}
			}
		} else if p.SKUID != nil {
			return in, bad("情景规格需要对应商品")
		}
		for _, n := range []*int{p.Quantity, p.TargetUnits, p.ObservationDays, p.AssumedSellBPS} {
			if n != nil && (*n < 0 || *n > 100000000) {
				return in, bad("情景假设数值无效")
			}
		}
		if p.ObservationDays != nil && *p.ObservationDays > 90 || p.AssumedSellBPS != nil && *p.AssumedSellBPS > 10000 {
			return in, bad("情景观察期或售罄率无效")
		}
		for _, n := range []*int64{p.UnitCost, p.SalePrice, p.BudgetMax} {
			if n != nil && (*n < 0 || *n > maxPurchaseCost) {
				return in, bad("情景金额无效")
			}
		}
	}
	raw, _ := json.Marshal(in)
	if len(raw) > 8192 {
		return in, bad("页面上下文过大，请仅传对象编号、筛选条件和情景假设")
	}
	return in, nil
}
