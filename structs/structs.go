// Package structs defines data shared by MarGO's connection and generation packages.
package structs

// ConnectionOptions specifies an owned MariaDB connection. runner.Run requires
// all fields except Port and defaults an omitted Port to "3306" on a copy.
type ConnectionOptions struct {
	User     string
	Password string
	Host     string
	Port     string
	Database string
}

// TableField describes a database column used to generate bindings.
type TableField struct {
	Name       string
	DataType   string
	ColumnType string
}

// NamedQuery contains SQL and its binding-generation metadata.
type NamedQuery struct {
	Name         string
	Query        string
	QueryEncoded string

	Params  []string // from -- Params:
	Returns []string // from -- Returns:
	Mode    string   // from -- ResultMode: one|many|exec; query.CheckNamedQuery rejects other values
	MapAs   string   // from -- MapAs:

	// ResultType, from -- ResultType:, is the Go name of a table whose Entity
	// the query returns, or of a struct shared by the queries that name it.
	ResultType string

	Rows     []string // from -- Rows: one name per row-tuple placeholder
	RowStart int      // offset of the -- Rows tuple's "(" in Query
	RowEnd   int      // offset just past that tuple's ")"
}
