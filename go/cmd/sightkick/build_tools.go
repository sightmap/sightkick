package main

import (
	"fmt"

	"sightkick/internal/gen"
	"sightkick/internal/signals"
)

// buildIR is the IR an app ships: the hand-written tool layer's tools
// (internal/gen) and the tools its signals export (`tools:` entries with
// `signal:`), compiled together.
func buildIR(target string) (gen.IR, []gen.Diagnostic, error) {
	return withSignalTools(target, gen.Build)
}

// buildIRVerified is buildIR whose layer tools are also verified against snapshots.
func buildIRVerified(target string) (gen.IR, []gen.Diagnostic, error) {
	return withSignalTools(target, gen.BuildVerified)
}

func withSignalTools(target string, build func(string) (gen.IR, []gen.Diagnostic, error)) (gen.IR, []gen.Diagnostic, error) {
	ir, diags, err := build(target)
	if err != nil {
		return ir, diags, err
	}
	l, err := signals.Load(target)
	if err != nil {
		return ir, diags, err
	}
	if len(l.Doc.Tools) == 0 {
		return ir, diags, nil
	}
	tools, sd := signals.CompileTools(l)
	for _, d := range sd {
		diags = append(diags, gen.Diagnostic{Severity: d.Severity, Code: d.Code, Message: d.Message, Where: fmt.Sprintf("%s:%d", d.File, d.Line)})
	}
	layer := map[string]bool{}
	for _, t := range ir.Tools {
		layer[t.Name] = true
	}
	for _, t := range tools {
		if layer[t.Name] {
			diags = append(diags, gen.Diagnostic{Severity: "error", Code: "build.tool-twice", Where: t.Name,
				Message: fmt.Sprintf("tool %q is defined twice: by the hand-written tool layer and by a `tools:` entry exporting signal %s. Delete the hand-written one", t.Name, t.Procedure.Signal)})
			continue
		}
		ir.Tools = append(ir.Tools, t)
	}
	if ir.Tools == nil {
		ir.Tools = []gen.Tool{}
	}
	return ir, diags, nil
}
