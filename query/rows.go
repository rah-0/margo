package query

import (
	"fmt"
	"slices"
	"strings"

	"github.com/rah-0/margo/conf"
	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/structs"
	"github.com/rah-0/margo/util"
)

// CheckRows validates the -- Rows metadata of nq. A query without Rows passes.
// Otherwise nq must use ResultMode exec, its SQL must hold one VALUES or VALUE
// tuple containing every placeholder and no other row in its list, Rows must
// name each placeholder of that tuple, and RowStart and RowEnd must locate it.
// Errors wrap errs.ErrRowsRequireExec, errs.ErrRowsTuple, or errs.ErrRowsCount.
func CheckRows(nq structs.NamedQuery) error {
	if len(nq.Rows) == 0 {
		return nil
	}
	if util.NormalizeResultMode(nq.Mode) != conf.ResultModeExec {
		return fmt.Errorf(errs.FmtResultMode, errs.ErrRowsRequireExec, nq.Mode)
	}
	start, end, n, err := rowTuple(nq.Query)
	if err != nil {
		return err
	}
	if n != len(nq.Rows) {
		return fmt.Errorf(errs.FmtRowsCount, errs.ErrRowsCount, len(nq.Rows), n)
	}
	if start != nq.RowStart || end != nq.RowEnd {
		return fmt.Errorf(errs.FmtRowsTupleOffsets, errs.ErrRowsTuple, start, end, nq.RowStart, nq.RowEnd)
	}
	return nil
}

// rowParen is a "(" seen by rowTuple.
type rowParen struct {
	start int  // offset of the "("
	end   int  // offset just past the matching ")", once seen
	tuple bool // the "(" directly follows the word VALUES or VALUE
}

// rowTuple finds the row tuple of a -- Rows query: the one parenthesised group
// directly after VALUES or VALUE that holds placeholders, which must hold every
// placeholder of the query and be the only row of its list. It returns the
// offsets of the tuple's "(" and just past its ")", and the number of
// placeholders. Quoted text and # comments are skipped; -- and /* */ comments
// must already be stripped.
func rowTuple(query string) (start, end, placeholders int, err error) {
	var (
		marks        []int      // offsets of the placeholders
		open         []rowParen // unclosed "(", innermost last
		tuples       []rowParen // closed groups that follow VALUES or VALUE
		afterKeyword bool       // only whitespace since the word VALUES or VALUE
	)
	for i := 0; i < len(query); i++ {
		c := query[i]
		switch {
		case c == '\'' || c == '"' || c == '`':
			j := util.QuotedEnd(query, i)
			if j < 0 {
				return 0, 0, 0, fmt.Errorf(errs.FmtRowsUnterminatedQuote, errs.ErrRowsTuple, i)
			}
			i = j - 1
			afterKeyword = false
		case c == '#':
			i = util.LineEnd(query, i)
			afterKeyword = false
		case c == '?':
			marks = append(marks, i)
			afterKeyword = false
		case c == '(':
			open = append(open, rowParen{start: i, tuple: afterKeyword})
			afterKeyword = false
		case c == ')':
			if len(open) == 0 {
				return 0, 0, 0, fmt.Errorf(errs.FmtRowsUnbalancedParens, errs.ErrRowsTuple, i)
			}
			paren := open[len(open)-1]
			open = open[:len(open)-1]
			if paren.tuple {
				paren.end = i + 1
				tuples = append(tuples, paren)
			}
			afterKeyword = false
		case util.IsSQLWordByte(c):
			j := i + 1
			for j < len(query) && util.IsSQLWordByte(query[j]) {
				j++
			}
			word := query[i:j]
			afterKeyword = strings.EqualFold(word, conf.SQLKeywordValues) || strings.EqualFold(word, conf.SQLKeywordValue)
			i = j - 1
		case util.IsSQLSpace(c):
			// Whitespace may separate VALUES from its "(".
		default:
			afterKeyword = false
		}
	}
	if len(open) > 0 {
		return 0, 0, 0, fmt.Errorf(errs.FmtRowsUnbalancedParens, errs.ErrRowsTuple, open[len(open)-1].start)
	}

	var holding []rowParen
	for _, paren := range tuples {
		if slices.ContainsFunc(marks, func(mark int) bool { return paren.start < mark && mark < paren.end }) {
			holding = append(holding, paren)
		}
	}
	if len(holding) == 0 {
		return 0, 0, 0, fmt.Errorf(errs.FmtRowsNoTuple, errs.ErrRowsTuple)
	}
	if len(holding) > 1 {
		return 0, 0, 0, fmt.Errorf(errs.FmtRowsTuples, errs.ErrRowsTuple, len(holding))
	}
	tuple := holding[0]
	for _, mark := range marks {
		if mark < tuple.start || mark >= tuple.end {
			return 0, 0, 0, fmt.Errorf(errs.FmtRowsPlaceholderOutside, errs.ErrRowsTuple, mark)
		}
	}
	// Generated code repeats the tuple in place, so a further row of the list
	// would be written with every call.
	if next := util.SQLTokenStart(query, tuple.end); next < len(query) && query[next] == ',' {
		return 0, 0, 0, fmt.Errorf(errs.FmtRowsListExtraRow, errs.ErrRowsTuple)
	}
	return tuple.start, tuple.end, len(marks), nil
}
