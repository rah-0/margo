package template

import "strings"

// variant is one of the four forms of a generated function: the base form
// and the Ctx, Tx, and CtxTx forms, which add a ctx context.Context
// parameter, a tx *sql.Tx parameter, or both.
type variant struct {
	suffix  string // appended to the function name
	ctx, tx bool   // whether the form takes ctx and tx
}

// variants lists the four forms in the order they are rendered.
var variants = []variant{
	{suffix: ""},
	{suffix: "Ctx", ctx: true},
	{suffix: "Tx", tx: true},
	{suffix: "CtxTx", ctx: true, tx: true},
}

// name returns decl followed by the form's suffix. decl may start with a
// receiver.
func (v variant) name(decl string) string {
	return decl + v.suffix
}

// variantNames returns the names of the four forms of function name, in the
// order they are rendered.
func variantNames(name string) []string {
	names := make([]string, 0, len(variants))
	for _, v := range variants {
		names = append(names, v.name(name))
	}
	return names
}

// signature renders "func <decl><suffix>(<params>) <ret>", where params are
// the form's ctx and tx followed by extra. decl may start with a receiver.
func (v variant) signature(decl string, extra []string, ret string) string {
	var ps []string
	if v.ctx {
		ps = append(ps, "ctx context.Context")
	}
	if v.tx {
		ps = append(ps, "tx *sql.Tx")
	}
	ps = append(ps, extra...)
	return "func " + v.name(decl) + "(" + strings.Join(ps, ", ") + ") " + ret
}

// args renders the ctx and tx arguments that the form passes on, with nil
// for each one it does not take, as in "nil, tx".
func (v variant) args() string {
	ctx, tx := "nil", "nil"
	if v.ctx {
		ctx = "ctx"
	}
	if v.tx {
		tx = "tx"
	}
	return ctx + ", " + tx
}

// paramsDecl declares the params *QueryParams parameter that follows ctx and
// tx in generated functions.
var paramsDecl = []string{"params *QueryParams"}

// variantFuncs renders the four forms of decl as one-line functions that take
// extra after ctx and tx and return ret, followed by a blank line. body
// receives the form's ctx and tx arguments and returns the statements.
func variantFuncs(decl string, extra []string, ret string, body func(ctxTx string) string) string {
	t := ""
	for _, v := range variants {
		t += v.signature(decl, extra, ret) + " { " + body(v.args()) + " }\n"
	}
	return t + "\n"
}

// variantBlocks is variantFuncs for multi-line functions: body returns
// newline-terminated statements, and a blank line follows each function.
func variantBlocks(decl string, extra []string, ret string, body func(ctxTx string) string) string {
	t := ""
	for _, v := range variants {
		t += v.signature(decl, extra, ret) + " {\n" + body(v.args()) + "}\n\n"
	}
	return t
}
