package cloud

import (
	"context"
	"fmt"
	"time"

	"cloud.google.com/go/bigquery"
	"google.golang.org/api/iterator"

	"ops-engine/internal/config"
	"ops-engine/internal/model"
)

// GCP fetches month-to-date cost from the BigQuery billing export, which is the
// authoritative source for actual GCP spend.
type GCP struct {
	cfg config.GCPConfig
}

// NewGCP builds the GCP provider.
func NewGCP(cfg config.GCPConfig) *GCP { return &GCP{cfg: cfg} }

func (g *GCP) Name() model.CloudProvider { return model.ProviderGCP }

func (g *GCP) Fetch(ctx context.Context) (model.CloudCost, error) {
	if !g.cfg.Enabled || g.cfg.ProjectID == "" || g.cfg.BigQueryTable == "" {
		return notConfigured(model.ProviderGCP,
			"Set OPS_GCP_ENABLED=true, OPS_GCP_PROJECT_ID and OPS_GCP_BIGQUERY_TABLE (billing export) to enable."), nil
	}

	client, err := bigquery.NewClient(ctx, g.cfg.ProjectID)
	if err != nil {
		return errorCost(model.ProviderGCP, fmt.Errorf("bigquery client: %w", err)), nil
	}
	defer client.Close()

	// Sum net cost (cost + credits) month-to-date, grouped by service. The table
	// name is interpolated (it's operator-supplied config, not user input) since
	// BigQuery doesn't allow parameterized table identifiers.
	sql := fmt.Sprintf(`
SELECT
  service.description AS service,
  SUM(cost) + SUM(IFNULL((SELECT SUM(c.amount) FROM UNNEST(credits) c), 0)) AS net_cost,
  ANY_VALUE(currency) AS currency
FROM `+"`%s`"+`
WHERE usage_start_time >= TIMESTAMP_TRUNC(CURRENT_TIMESTAMP(), MONTH)
GROUP BY service
ORDER BY net_cost DESC`, sanitizeTable(g.cfg.BigQueryTable))

	it, err := client.Query(sql).Read(ctx)
	if err != nil {
		return errorCost(model.ProviderGCP, fmt.Errorf("bigquery read: %w", err)), nil
	}

	cc := model.CloudCost{
		Provider:    model.ProviderGCP,
		Status:      model.StatusConnected,
		Currency:    "USD",
		ByService:   map[string]float64{},
		LastUpdated: time.Now(),
	}
	for {
		var row struct {
			Service  bigquery.NullString
			NetCost  bigquery.NullFloat64
			Currency bigquery.NullString
		}
		err := it.Next(&row)
		if err == iterator.Done {
			break
		}
		if err != nil {
			return errorCost(model.ProviderGCP, fmt.Errorf("bigquery iterate: %w", err)), nil
		}
		svc := "Other"
		if row.Service.Valid {
			svc = row.Service.StringVal
		}
		amt := 0.0
		if row.NetCost.Valid {
			amt = row.NetCost.Float64
		}
		cc.ByService[svc] += amt
		cc.MonthToDate += amt
		if row.Currency.Valid && row.Currency.StringVal != "" {
			cc.Currency = row.Currency.StringVal
		}
	}
	return cc, nil
}

// sanitizeTable strips backticks to avoid breaking the quoted identifier.
func sanitizeTable(t string) string {
	out := make([]rune, 0, len(t))
	for _, r := range t {
		if r == '`' {
			continue
		}
		out = append(out, r)
	}
	return string(out)
}

func (g *GCP) NodePrices(_ context.Context) (map[string]float64, error) { return noPrices() }
