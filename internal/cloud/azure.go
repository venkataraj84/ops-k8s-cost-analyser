package cloud

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/to"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/costmanagement/armcostmanagement"

	"ops-engine/internal/config"
	"ops-engine/internal/model"
)

// Azure fetches month-to-date cost from Azure Cost Management.
type Azure struct {
	cfg config.AzureConfig
}

// NewAzure builds the Azure provider.
func NewAzure(cfg config.AzureConfig) *Azure { return &Azure{cfg: cfg} }

func (a *Azure) Name() model.CloudProvider { return model.ProviderAzure }

func (a *Azure) Fetch(ctx context.Context) (model.CloudCost, error) {
	if !a.cfg.Enabled || a.cfg.SubscriptionID == "" {
		return notConfigured(model.ProviderAzure, "Set OPS_AZURE_ENABLED=true and OPS_AZURE_SUBSCRIPTION_ID to enable Cost Management."), nil
	}

	cred, err := azidentity.NewDefaultAzureCredential(nil)
	if err != nil {
		return errorCost(model.ProviderAzure, fmt.Errorf("azure credential: %w", err)), nil
	}
	client, err := armcostmanagement.NewQueryClient(cred, nil)
	if err != nil {
		return errorCost(model.ProviderAzure, fmt.Errorf("query client: %w", err)), nil
	}

	scope := fmt.Sprintf("/subscriptions/%s", a.cfg.SubscriptionID)
	resp, err := client.Usage(ctx, scope, armcostmanagement.QueryDefinition{
		Type:      to.Ptr(armcostmanagement.ExportTypeActualCost),
		Timeframe: to.Ptr(armcostmanagement.TimeframeTypeMonthToDate),
		Dataset: &armcostmanagement.QueryDataset{
			// Granularity omitted: we want a single month-to-date total per service.
			Aggregation: map[string]*armcostmanagement.QueryAggregation{
				"totalCost": {Name: to.Ptr("Cost"), Function: to.Ptr(armcostmanagement.FunctionTypeSum)},
			},
			Grouping: []*armcostmanagement.QueryGrouping{
				{Type: to.Ptr(armcostmanagement.QueryColumnTypeDimension), Name: to.Ptr("ServiceName")},
			},
		},
	}, nil)
	if err != nil {
		return errorCost(model.ProviderAzure, fmt.Errorf("usage query: %w", err)), nil
	}

	return parseAzureResult(resp.QueryResult), nil
}

func parseAzureResult(qr armcostmanagement.QueryResult) model.CloudCost {
	cc := model.CloudCost{
		Provider:    model.ProviderAzure,
		Status:      model.StatusConnected,
		Currency:    "USD",
		ByService:   map[string]float64{},
		LastUpdated: time.Now(),
	}
	if qr.Properties == nil {
		return cc
	}

	costIdx, svcIdx, curIdx := -1, -1, -1
	for i, col := range qr.Properties.Columns {
		if col == nil || col.Name == nil {
			continue
		}
		switch strings.ToLower(*col.Name) {
		case "cost", "pretaxcost", "costusd":
			costIdx = i
		case "servicename":
			svcIdx = i
		case "currency":
			curIdx = i
		}
	}

	for _, row := range qr.Properties.Rows {
		if costIdx < 0 || costIdx >= len(row) {
			continue
		}
		amt := toFloat(row[costIdx])
		cc.MonthToDate += amt
		svc := "Other"
		if svcIdx >= 0 && svcIdx < len(row) {
			svc = fmt.Sprintf("%v", row[svcIdx])
		}
		cc.ByService[svc] += amt
		if curIdx >= 0 && curIdx < len(row) {
			if s, ok := row[curIdx].(string); ok && s != "" {
				cc.Currency = s
			}
		}
	}
	return cc
}

func toFloat(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int64:
		return float64(n)
	default:
		return 0
	}
}

func (a *Azure) NodePrices(_ context.Context) (map[string]float64, error) { return noPrices() }
