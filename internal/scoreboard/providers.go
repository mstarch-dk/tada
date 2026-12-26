package scoreboard

import (
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/modelgateway"
)

// providers puts the models below their provider. The rows have the total of a
// provider before its models.
func providers(rows []db.ListUseOfProvidersRow) (list []*tadav1.ProviderUse) {
	for _, r := range rows {
		use := &tadav1.Use{
			Calls: r.Calls, Outages: r.Outages, OtherFailures: r.OtherFailures, Retries: r.Retries, MedianSeconds: r.MedianSeconds,
			CostMicroeuro: r.CostMicroeuro, InputTokens: r.InputTokens, OutputTokens: r.OutputTokens,
		}
		if r.InputTokens > 0 {
			use.Cached = float64(r.CachedTokens) / float64(r.InputTokens)
		}
		if r.Total {
			list = append(list, &tadav1.ProviderUse{Provider: r.Provider, Total: use})
			continue
		}
		p := list[len(list)-1]
		p.Models = append(p.Models, &tadav1.ModelUse{
			Model: r.Model, Version: r.Version, VersionUnknown: r.Version == "" && modelgateway.NamesVersions(r.Provider), Use: use,
		})
	}
	return list
}
