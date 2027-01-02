package wiki

import (
	"fmt"
	"strings"
)

const (
	AlertingNoEvidence  = "Insufficient evidence"
	AlertingUnavailable = "Review unavailable"
	AlertingReviewed    = "Reviewed"
)

// AlertEvidence keeps the provenance captured for the exact wiki revision.
// The model only returns IDs. Dartex fills in the cited facts.
type AlertEvidence struct {
	ID, Page, PageTitle, Source, Plugin, Observed, Field, Text string
}

type AlertRecommendation struct {
	Title, Signal, Condition, Rationale, Severity string
	Evidence                                      []AlertEvidence
}

type AlertingReview struct {
	Status          string
	CoverageGap     string                `json:",omitempty"`
	Sampled         bool                  `json:",omitempty"`
	Recommendations []AlertRecommendation `json:",omitempty"`
}

func (s Snapshot) SetAlerting(reviews map[string]AlertingReview) {
	for id, review := range reviews {
		page, exists := s.Pages[id]
		if exists {
			page.Alerting = &review
			s.Pages[id] = page
		}
	}
}

func (s Snapshot) writeAlerting(out *strings.Builder, page Page) {
	out.WriteString("\n## Alerting recommendations\n\n")
	review := page.Alerting
	if review == nil {
		out.WriteString("This revision has no alerting review.\n")
		return
	}
	fmt.Fprintln(out, review.Status+".")
	if review.Sampled {
		out.WriteString("\nThe review used a subset of available evidence.\n")
	}
	if review.CoverageGap != "" {
		fmt.Fprintf(out, "\nTelemetry gap · %s\n", markdownLabel.Replace(review.CoverageGap))
	}
	if review.Status == AlertingReviewed && len(review.Recommendations) == 0 {
		out.WriteString("\nThe model recommended no alerts from the evidence reviewed.\n")
	}
	for _, recommendation := range review.Recommendations {
		fmt.Fprintf(out, "\n### %s\n\n- Suggested severity · %s\n- Signal · %s\n- Condition · %s\n- Rationale · %s\n",
			markdownLabel.Replace(recommendation.Title), recommendation.Severity, markdownLabel.Replace(recommendation.Signal),
			markdownLabel.Replace(recommendation.Condition), markdownLabel.Replace(recommendation.Rationale))
		for _, fact := range recommendation.Evidence {
			title := markdownLabel.Replace(s.Pages[fact.Page].Title)
			if fact.Page != page.ID {
				title = fmt.Sprintf("[%s](%s)", title, markdownLink(page.ID, fact.Page))
			}
			fmt.Fprintf(out, "- Evidence · %s · %s · %s · %s\n", title, markdownLabel.Replace(fact.Plugin), fact.Observed, markdownLabel.Replace(fact.Text))
		}
	}
}
