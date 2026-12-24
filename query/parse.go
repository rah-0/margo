package query

import (
	"encoding/base64"
	"fmt"
	"regexp"
	"strings"

	"github.com/rah-0/margo/conf"
	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/structs"
	"github.com/rah-0/margo/util"
)

// selectStarRegex matches SELECT * where SELECT is a whole word: the character
// before it, if any, cannot belong to an unquoted SQL word, as
// util.IsSQLWordByte defines them, so last_select * 2 does not match.
var selectStarRegex = regexp.MustCompile(`(?i)(?:^|[^0-9A-Za-z_$\x{80}-\x{10FFFF}])select\s*\*`)

// CheckNoSelectStar rejects SELECT * in queries with errs.ErrSelectStarNotAllowed,
// naming the index of the first query that holds it. Quoted text and comments
// are ignored.
func CheckNoSelectStar(queries []string) error {
	for i, q := range queries {
		normalized := strings.Join(strings.Fields(util.SQLSyntax(q)), " ")
		if selectStarRegex.MatchString(normalized) {
			return fmt.Errorf(errs.FmtSelectStarIndex, errs.ErrSelectStarNotAllowed, i)
		}
	}
	return nil
}

// CheckNamedQuery validates a parsed query. Its Name must be able to follow
// the Query or Exec prefix in a Go identifier, its Mode must be many, one, or
// exec in any case (empty means many), and a many or one query without Rows
// must have Returns. A ResultType must be an exported Go identifier on a many
// or one query without MapAs. It then
// validates the Rows metadata with CheckRows, which requires ResultMode exec.
// Errors wrap errs.ErrQueryName, errs.ErrResultModeInvalid,
// errs.ErrReturnsRequired, errs.ErrResultTypeName, errs.ErrResultTypeMode,
// errs.ErrResultTypeMapAs, or a sentinel returned by CheckRows.
// CheckResultTypes validates ResultType across queries.
func CheckNamedQuery(nq structs.NamedQuery) error {
	if !util.IsIdentifierSuffix(nq.Name) {
		return fmt.Errorf(errs.FmtWrapQuoted, errs.ErrQueryName, nq.Name)
	}
	mode := util.NormalizeResultMode(nq.Mode)
	switch mode {
	case conf.ResultModeMany, conf.ResultModeOne, conf.ResultModeExec:
	default:
		return fmt.Errorf(errs.FmtWrapQuoted, errs.ErrResultModeInvalid, nq.Mode)
	}
	// A Rows query must be exec, which CheckRows reports more precisely.
	if mode != conf.ResultModeExec && len(nq.Returns) == 0 && len(nq.Rows) == 0 {
		return fmt.Errorf(errs.FmtResultMode, errs.ErrReturnsRequired, mode)
	}
	if err := checkResultType(nq); err != nil {
		return err
	}
	return CheckRows(nq)
}

// ExtractNamedQuery parses SQL and its Params, Returns, ResultMode, ResultType,
// MapAs, and Rows metadata without validating them; CheckNamedQuery does. Mode keeps an
// unknown ResultMode value in lower case so that it can be reported. With
// Rows, RowStart and RowEnd locate the VALUES tuple that holds every
// placeholder in Query. They stay zero when the SQL has no such tuple, which
// CheckRows reports.
func ExtractNamedQuery(content string, name string) structs.NamedQuery {
	var (
		params, returns, rows []string
		mode                  = conf.ResultModeMany
		cleanLines            []string
		mapAs, resultType     string
	)

	for line := range strings.SplitSeq(content, "\n") {
		trim := strings.TrimSpace(line)

		if v, ok := util.TrimPrefixCase(trim, "-- Params:"); ok {
			if fields := util.FieldsOrNil(v); fields != nil {
				params = fields
			}
			continue
		}
		if v, ok := util.TrimPrefixCase(trim, "-- Returns:"); ok {
			if fields := util.FieldsOrNil(v); fields != nil {
				returns = fields
			}
			continue
		}
		if v, ok := util.TrimPrefixCase(trim, "-- Rows:"); ok {
			if fields := util.FieldsOrNil(v); fields != nil {
				rows = fields
			}
			continue
		}
		if v, ok := util.TrimPrefixCase(trim, "-- MapAs:"); ok {
			if v != "" {
				mapAs = v
			}
			continue
		}
		if v, ok := util.TrimPrefixCase(trim, "-- ResultMode:"); ok {
			mode = util.ParseResultMode(v)
			continue
		}
		if v, ok := util.TrimPrefixCase(trim, "-- ResultType:"); ok {
			if v != "" {
				resultType = v
			}
			continue
		}
		// ignore other comment lines
		if util.IsSQLLineComment(trim) {
			continue
		}
		cleanLines = append(cleanLines, line)
	}

	clean := strings.TrimSpace(util.StripSQLComments(strings.Join(cleanLines, "\n")))

	nq := structs.NamedQuery{
		Name:         name,
		Query:        clean,
		QueryEncoded: base64.StdEncoding.EncodeToString([]byte(clean)),
		Params:       params,
		Returns:      returns,
		Mode:         mode, // "many" | "one" | "exec", or an unknown value CheckNamedQuery rejects
		MapAs:        mapAs,
		ResultType:   resultType,
		Rows:         rows,
	}
	if len(rows) > 0 {
		if start, end, _, err := rowTuple(clean); err == nil {
			nq.RowStart, nq.RowEnd = start, end
		}
	}
	return nq
}
