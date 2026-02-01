package postgres

// Mutation represents a SQL statement with its arguments for PostgreSQL.
// Your repositories will return these mutations which will be collected
// in a plan and executed together.
type Mutation struct {
	SQL  string
	Args []any
}

// NewMutation creates a new PostgreSQL mutation.
func NewMutation(sql string, args ...any) *Mutation {
	return &Mutation{
		SQL:  sql,
		Args: args,
	}
}

// Insert creates an INSERT mutation.
func Insert(table string, columns []string, values ...any) *Mutation {
	// Helper for simple inserts - you can expand this
	return &Mutation{
		SQL:  "", // Build your INSERT SQL here
		Args: values,
	}
}

// Update creates an UPDATE mutation.
func Update(table string, setClause string, args ...any) *Mutation {
	return &Mutation{
		SQL:  "", // Build your UPDATE SQL here
		Args: args,
	}
}

// Delete creates a DELETE mutation.
func Delete(table string, whereClause string, args ...any) *Mutation {
	return &Mutation{
		SQL:  "", // Build your DELETE SQL here
		Args: args,
	}
}
