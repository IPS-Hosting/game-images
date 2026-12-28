package cartridge

// CheckCondition checks a condition of a document next to the definition (an integration, SPEC §14.4) against the
// settings of the definition. The paths of the errors start with at.
//
// Only the catalog and the platform use it, so this file is not part of the fingerprint of the game images.
func CheckCondition(d *Definition, at string, c Condition) []Error {
	v := &validator{definition: d}
	v.checkCondition(at, c, 0)
	return v.errors
}
