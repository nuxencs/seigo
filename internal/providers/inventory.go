package providers

import (
	"sort"
	"strings"
)

func normalizeProviderIDs(values map[string]string) []ProviderID {
	result := make([]ProviderID, 0, len(values))
	for namespace, value := range values {
		namespace = strings.ToLower(strings.TrimSpace(namespace))
		value = strings.TrimSpace(value)
		if namespace == "" || value == "" {
			continue
		}
		result = append(result, ProviderID{Namespace: namespace, Value: value})
	}
	sort.Slice(result, func(left, right int) bool {
		if result[left].Namespace == result[right].Namespace {
			return result[left].Value < result[right].Value
		}
		return result[left].Namespace < result[right].Namespace
	})
	return result
}

func parsePlexGUIDs(values []plexGUID) []ProviderID {
	ids := make(map[string]string, len(values))
	for _, value := range values {
		parts := strings.SplitN(value.ID, "://", 2)
		if len(parts) != 2 {
			continue
		}
		ids[parts[0]] = parts[1]
	}
	return normalizeProviderIDs(ids)
}
