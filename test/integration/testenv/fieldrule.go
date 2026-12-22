package testenv

// FieldRule is the rule an entry of a problem's errors[] names, as errs.FieldError.Rule gives it in process (R-API-009): the
// problem of an entry of invalid_value with the reason refused, the reason of any other entry of invalid_value, else its code.
func FieldRule(entry map[string]any) string {
	code, _ := entry["code"].(string)
	reason, _ := entry["reason"].(string)
	if code != "invalid_value" {
		return code
	}
	if p, _ := entry["problem"].(string); reason == "refused" && p != "" {
		return p
	}
	return reason
}
