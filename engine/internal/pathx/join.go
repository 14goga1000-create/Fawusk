package pathx

// Join joins any number of path elements into a single path, separating them
// with Separator and cleaning the result.
func Join(elem ...string) string {
	parts := make([]string, 0, len(elem))
	for _, e := range elem {
		if e != "" {
			parts = append(parts, e)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return Clean(joinElems(parts))
}
