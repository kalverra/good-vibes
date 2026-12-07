package change

import "strings"

// NormalizeAmends trims each name and removes blanks and duplicates. Values may
// be comma-separated. The names are checked against the configured high-level
// docs by `check`, so a project can declare an amendment before it adds the doc
// table.
func NormalizeAmends(values []string) []string {
	seen := make(map[string]bool, len(values))
	var names []string
	for _, value := range values {
		for name := range strings.SplitSeq(value, ",") {
			name = strings.TrimSpace(name)
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			names = append(names, name)
		}
	}
	return names
}

// NormalizeDependsOn trims each slug and validates its form. Existence is not
// required: a change may depend on one proposed later. `check` reports a
// missing dependency.
func NormalizeDependsOn(values []string) ([]string, error) {
	var slugs []string
	for _, value := range values {
		slug := strings.TrimSpace(value)
		if slug == "" {
			continue
		}
		if err := ValidateSlug(slug); err != nil {
			return nil, err
		}
		slugs = append(slugs, slug)
	}
	return slugs, nil
}
