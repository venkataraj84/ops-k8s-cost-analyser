package cloud

import (
	"context"
	"fmt"
	"strconv"
	"time"

	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/costexplorer"
	cetypes "github.com/aws/aws-sdk-go-v2/service/costexplorer/types"

	"ops-engine/internal/config"
	"ops-engine/internal/model"
)

// AWS fetches month-to-date cost from AWS Cost Explorer.
type AWS struct {
	cfg config.AWSConfig
}

// NewAWS builds the AWS provider.
func NewAWS(cfg config.AWSConfig) *AWS { return &AWS{cfg: cfg} }

func (a *AWS) Name() model.CloudProvider { return model.ProviderAWS }

func (a *AWS) Fetch(ctx context.Context) (model.CloudCost, error) {
	if !a.cfg.Enabled {
		return notConfigured(model.ProviderAWS, "Set OPS_AWS_ENABLED=true and provide AWS credentials to enable Cost Explorer."), nil
	}

	awsConf, err := awscfg.LoadDefaultConfig(ctx, awscfg.WithRegion(a.cfg.Region))
	if err != nil {
		return errorCost(model.ProviderAWS, fmt.Errorf("load aws config: %w", err)), nil
	}
	client := costexplorer.NewFromConfig(awsConf)

	now := time.Now().UTC()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	// Cost Explorer's End is exclusive; use tomorrow to include today.
	end := now.AddDate(0, 0, 1)

	out, err := client.GetCostAndUsage(ctx, &costexplorer.GetCostAndUsageInput{
		TimePeriod: &cetypes.DateInterval{
			Start: strptr(start.Format("2006-01-02")),
			End:   strptr(end.Format("2006-01-02")),
		},
		Granularity: cetypes.GranularityMonthly,
		Metrics:     []string{"UnblendedCost"},
		GroupBy: []cetypes.GroupDefinition{
			{Type: cetypes.GroupDefinitionTypeDimension, Key: strptr("SERVICE")},
		},
	})
	if err != nil {
		return errorCost(model.ProviderAWS, fmt.Errorf("GetCostAndUsage: %w", err)), nil
	}

	cc := model.CloudCost{
		Provider:    model.ProviderAWS,
		Status:      model.StatusConnected,
		Currency:    "USD",
		ByService:   map[string]float64{},
		LastUpdated: time.Now(),
	}
	for _, period := range out.ResultsByTime {
		for _, g := range period.Groups {
			if len(g.Keys) == 0 {
				continue
			}
			m, ok := g.Metrics["UnblendedCost"]
			if !ok || m.Amount == nil {
				continue
			}
			amt, _ := strconv.ParseFloat(*m.Amount, 64)
			cc.ByService[g.Keys[0]] += amt
			cc.MonthToDate += amt
			if m.Unit != nil && *m.Unit != "" {
				cc.Currency = *m.Unit
			}
		}
	}

	cc.Forecast = a.forecast(ctx, client, end, now)
	return cc, nil
}

// forecast asks Cost Explorer for the projected spend for the remainder of the
// month. Best-effort: returns 0 on any error.
func (a *AWS) forecast(ctx context.Context, client *costexplorer.Client, start, now time.Time) float64 {
	monthEnd := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0)
	if !start.Before(monthEnd) {
		return 0
	}
	out, err := client.GetCostForecast(ctx, &costexplorer.GetCostForecastInput{
		TimePeriod: &cetypes.DateInterval{
			Start: strptr(start.Format("2006-01-02")),
			End:   strptr(monthEnd.Format("2006-01-02")),
		},
		Granularity: cetypes.GranularityMonthly,
		Metric:      cetypes.MetricUnblendedCost,
	})
	if err != nil || out.Total == nil || out.Total.Amount == nil {
		return 0
	}
	f, _ := strconv.ParseFloat(*out.Total.Amount, 64)
	return f
}

func (a *AWS) NodePrices(_ context.Context) (map[string]float64, error) { return noPrices() }

func strptr(s string) *string { return &s }
