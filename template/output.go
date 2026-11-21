package template

import (
	"fmt"

	"github.com/rah-0/margo/errs"
	"github.com/rah-0/margo/util"
)

func (r Renderer) PathCreateOutputDir() error {
	return util.EnsureDir(r.OutputPath)
}

// outputImportPath returns the Go import path of OutputPath in its module.
func (r Renderer) outputImportPath() (string, error) {
	p, err := util.GetGoModuleImportPath(r.OutputPath)
	if err != nil {
		return "", fmt.Errorf(errs.FmtResolveOutputModule, r.OutputPath, err)
	}
	return p, nil
}
