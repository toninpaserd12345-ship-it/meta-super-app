package meta

import (
	"github.com/meta-super-app/backend/internal/domain"
	"testing"
)

func TestDailyBudgetEvidence(t *testing.T) {
	entity := graphAdEntityDetails{ID: "ad"}
	entity.Campaign.ID = "campaign"
	entity.Campaign.DailyBudget = "15000"
	entity.AdSet.ID = "adset"
	item := domain.MetaInsightItem{EntityType: "ad", EntityID: "ad", CampaignID: "campaign", AdSetID: "adset"}
	applyDailyBudgetEvidence(&item, entity)
	if item.DailyBudget == nil || *item.DailyBudget != 15000 || item.DailyBudgetOwnerID != "campaign" || item.DailyBudgetOwnerType != "campaign" {
		t.Fatalf("wrong campaign evidence: %+v", item)
	}
	entity.AdSet.DailyBudget = "10000"
	applyDailyBudgetEvidence(&item, entity)
	if item.DailyBudget != nil || item.DailyBudgetOwnerID != "" {
		t.Fatal("ambiguous budget must be unknown")
	}
	entity.Campaign.DailyBudget = "0"
	applyDailyBudgetEvidence(&item, entity)
	if item.DailyBudget == nil || *item.DailyBudget != 10000 || item.DailyBudgetOwnerID != "adset" {
		t.Fatal("missing adset budget evidence")
	}
	entity.AdSet.DailyBudget = ""
	applyDailyBudgetEvidence(&item, entity)
	if item.DailyBudget != nil {
		t.Fatal("missing budget must not be invented")
	}
}
