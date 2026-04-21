package cortex

import "strings"

type ConditionalItem struct {
	Condition bool
	Message   string
}

func BuildSpecialistReport(title, summary string, observations, risks, recommendations []string) string {
	sections := make([]string, 0, 4)
	sections = append(sections, title)
	sections = append(sections, "Summary:\n"+safeContent(summary))
	sections = append(sections, "Observations:\n"+renderBulletList(observations, "No major observations recorded."))
	sections = append(sections, "Risks:\n"+renderBulletList(risks, "No material risk signaled by this module."))
	sections = append(sections, "Recommendations:\n"+renderBulletList(recommendations, "No further recommendation from this module."))
	return strings.Join(sections, "\n\n")
}

func renderBulletList(items []string, fallback string) string {
	clean := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item != "" {
			clean = append(clean, "- "+item)
		}
	}
	if len(clean) == 0 {
		return "- " + fallback
	}
	return strings.Join(clean, "\n")
}

func safeContent(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "No summary available."
	}
	return value
}

func CollectConditional(items ...ConditionalItem) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if item.Condition && strings.TrimSpace(item.Message) != "" {
			out = append(out, item.Message)
		}
	}
	return out
}
