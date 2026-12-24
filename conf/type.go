package conf

const (
	ResultModeMany = "many"
	ResultModeOne  = "one"
	ResultModeExec = "exec"
)

const (
	// SQLKeywordValues and SQLKeywordValue introduce the row tuple of a -- Rows query.
	SQLKeywordValues = "VALUES"
	SQLKeywordValue  = "VALUE"
)

// EntityType is the generated struct of one table row, declared in the
// package of each table.
const EntityType = "Entity"
