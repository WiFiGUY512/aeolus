package conditions

import "database/sql"

// collect reads every row a query gives into a list, each by read, and
// closes the rows: an empty list, not nil, where there are none, so that it
// says [] as JSON. A query that failed is its error, as is a row read wrong.
func collect[T any](rows *sql.Rows, err error, read func(*sql.Rows) (T, error)) ([]T, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		v, err := read(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// orNil is a list read as nil where it is empty: for the readers whose
// callers, or whose tests, take nil for none.
func orNil[T any](out []T, err error) ([]T, error) {
	if len(out) == 0 {
		return nil, err
	}
	return out, err
}

// pairs reads a query's two text columns into a map, the first to the
// second, and closes the rows: an empty map where there are none.
func pairs(rows *sql.Rows, err error) (map[string]string, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}
