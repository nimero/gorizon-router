package store

// boolInt converts a bool to the 0/1 form used by STRICT SQLite columns.
func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// nullableID turns an optional foreign key into a SQL NULL. Values <= 0 clear it.
func nullableID(id *int64) any {
	if id == nil || *id <= 0 {
		return nil
	}
	return *id
}

// nullString stores an empty string as SQL NULL.
func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}
