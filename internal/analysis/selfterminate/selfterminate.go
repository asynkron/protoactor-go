// Package selfterminate detects actors synchronously awaiting their own termination.
package selfterminate

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

const actorPackagePath = "github.com/asynkron/protoactor-go/actor"

// Analyzer reports Wait and Result calls on the Receive context's own stop or
// poison future. It intentionally handles only direct calls and simple locals;
// it does not prove actor identity through aliases, helpers or closures.
var Analyzer = &analysis.Analyzer{
	Name: "selfterminate",
	Doc:  "report Receive methods synchronously waiting for their own actor to terminate",
	Run:  run,
}

type actorAPI struct {
	context                          types.Type
	self, stop, poison, wait, result *types.Func
}

func run(pass *analysis.Pass) (any, error) {
	pkg := findActorPackage(pass.Pkg, make(map[*types.Package]bool))
	if pkg == nil {
		return nil, nil
	}
	context := pkg.Scope().Lookup("Context")
	future := pkg.Scope().Lookup("Future")
	if context == nil || future == nil {
		return nil, nil
	}
	api := actorAPI{
		context: context.Type(),
		self:    interfaceMethod(context.Type(), "Self"),
		stop:    interfaceMethod(context.Type(), "StopFuture"),
		poison:  interfaceMethod(context.Type(), "PoisonFuture"),
		wait:    interfaceMethod(future.Type(), "Wait"),
		result:  interfaceMethod(future.Type(), "Result"),
	}
	for _, file := range pass.Files {
		for _, declaration := range file.Decls {
			method, ok := declaration.(*ast.FuncDecl)
			if !ok || method.Recv == nil || method.Body == nil || method.Name.Name != "Receive" {
				continue
			}
			object := pass.TypesInfo.Defs[method.Name]
			if object == nil {
				continue
			}
			signature, ok := object.Type().(*types.Signature)
			if !ok || signature.Variadic() || signature.Params().Len() != 1 || signature.Results().Len() != 0 {
				continue
			}
			context := signature.Params().At(0)
			if !types.Identical(context.Type(), api.context) {
				continue
			}
			state := receiveState{
				pass: pass, api: api, context: context,
				parents: make(map[ast.Node]ast.Node), locals: make(map[types.Object]*local),
			}
			state.collect(method.Body)
			// A replaced or address-taken context no longer proves this actor's PID.
			if contextLocal := state.locals[context]; contextLocal != nil && (contextLocal.writes != 0 || contextLocal.escaped) {
				continue
			}
			state.inspect(method.Body)
		}
	}
	return nil, nil
}

func findActorPackage(pkg *types.Package, seen map[*types.Package]bool) *types.Package {
	if seen[pkg] {
		return nil
	}
	seen[pkg] = true
	if pkg.Path() == actorPackagePath {
		return pkg
	}
	for _, imported := range pkg.Imports() {
		if actor := findActorPackage(imported, seen); actor != nil {
			return actor
		}
	}
	return nil
}

func interfaceMethod(typ types.Type, name string) *types.Func {
	iface, ok := typ.Underlying().(*types.Interface)
	if !ok {
		return nil
	}
	for i := 0; i < iface.NumMethods(); i++ {
		if method := iface.Method(i); method.Name() == name {
			return method
		}
	}
	return nil
}

type local struct {
	writes    int
	escaped   bool
	value     ast.Expr
	statement ast.Node
}

type receiveState struct {
	pass    *analysis.Pass
	api     actorAPI
	context *types.Var
	parents map[ast.Node]ast.Node
	locals  map[types.Object]*local
	hasGoto bool
}

// collect includes closure writes even though inspect does not analyze their
// execution: a captured assignment or escaped address invalidates a local proof.
func (s *receiveState) collect(body *ast.BlockStmt) {
	var stack []ast.Node
	ast.Inspect(body, func(node ast.Node) bool {
		if node == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if len(stack) != 0 {
			s.parents[node] = stack[len(stack)-1]
		}
		stack = append(stack, node)
		switch node := node.(type) {
		case *ast.AssignStmt:
			for i, target := range node.Lhs {
				var value ast.Expr
				if (node.Tok == token.ASSIGN || node.Tok == token.DEFINE) && len(node.Lhs) == len(node.Rhs) {
					value = node.Rhs[i]
				}
				s.write(target, value, node)
			}
		case *ast.ValueSpec:
			if len(node.Values) != 0 {
				for i, name := range node.Names {
					var value ast.Expr
					if len(node.Names) == len(node.Values) {
						value = node.Values[i]
					}
					// ValueSpec -> GenDecl -> DeclStmt -> BlockStmt.
					s.write(name, value, s.parents[s.parents[node]])
				}
			}
		case *ast.RangeStmt:
			s.write(node.Key, nil, node)
			s.write(node.Value, nil, node)
		case *ast.IncDecStmt:
			s.write(node.X, nil, node)
		case *ast.UnaryExpr:
			if node.Op == token.AND {
				if variable := s.variable(node.X); variable != nil {
					s.local(variable).escaped = true
				}
			}
		case *ast.BranchStmt:
			if node.Tok == token.GOTO {
				s.hasGoto = true
			}
		}
		return true
	})
}

func (s *receiveState) variable(expression ast.Expr) *types.Var {
	if expression == nil {
		return nil
	}
	identifier, ok := ast.Unparen(expression).(*ast.Ident)
	if !ok {
		return nil
	}
	variable, _ := s.pass.TypesInfo.ObjectOf(identifier).(*types.Var)
	return variable
}

func (s *receiveState) local(variable *types.Var) *local {
	if s.locals[variable] == nil {
		s.locals[variable] = &local{}
	}
	return s.locals[variable]
}

func (s *receiveState) write(target, value ast.Expr, statement ast.Node) {
	if variable := s.variable(target); variable != nil {
		binding := s.local(variable)
		binding.writes++
		binding.value = value
		binding.statement = statement
	}
}

func (s *receiveState) inspect(body *ast.BlockStmt) {
	ast.Inspect(body, func(node ast.Node) bool {
		if _, ok := node.(*ast.FuncLit); ok {
			return false
		}
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		// Only the outer go call runs asynchronously; its arguments and receiver
		// are still evaluated on this turn and may contain a blocking call.
		if _, asynchronous := s.parents[call].(*ast.GoStmt); asynchronous {
			return true
		}
		selector, method := s.methodCall(call)
		if method == nil || (method != s.api.wait && method != s.api.result) || len(call.Args) != 0 {
			return true
		}
		future := ast.Unparen(selector.X)
		if variable := s.variable(future); variable != nil {
			future = s.localValue(variable, call)
		}
		operation := s.selfFuture(future)
		if operation != "" {
			alternative := "Stop"
			if operation == "PoisonFuture" {
				alternative = "Poison"
			}
			s.pass.Report(analysis.Diagnostic{
				Pos: call.Pos(), End: call.End(),
				Message: "Receive synchronously calls " + method.Name() + " on " + operation +
					"(Self()); use " + alternative + "(Self()) and return so the actor can terminate",
			})
		}
		return true
	})
}

// localValue accepts only a single, unescaped write in an enclosing statement
// list before this call. Branch-only assignments and goto flow are unproven.
func (s *receiveState) localValue(variable *types.Var, call *ast.CallExpr) ast.Expr {
	binding := s.locals[variable]
	if s.hasGoto || variable.Parent() == s.pass.Pkg.Scope() || binding == nil || binding.writes != 1 || binding.escaped || binding.value == nil || binding.statement == nil {
		return nil
	}
	list := s.parents[binding.statement]
	switch list.(type) {
	case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause:
	default:
		return nil
	}
	if binding.statement.End() >= call.Pos() {
		return nil
	}
	for node := ast.Node(call); node != nil; node = s.parents[node] {
		if node == list {
			return binding.value
		}
	}
	return nil
}

func (s *receiveState) methodCall(call *ast.CallExpr) (*ast.SelectorExpr, *types.Func) {
	selector, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return nil, nil
	}
	selection := s.pass.TypesInfo.Selections[selector]
	if selection == nil || selection.Kind() != types.MethodVal {
		return nil, nil
	}
	method, _ := selection.Obj().(*types.Func)
	return selector, method
}

func (s *receiveState) selfFuture(expression ast.Expr) string {
	if expression == nil {
		return ""
	}
	call, ok := ast.Unparen(expression).(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return ""
	}
	selector, method := s.methodCall(call)
	if method == nil || (method != s.api.stop && method != s.api.poison) || s.variable(selector.X) != s.context {
		return ""
	}
	self, ok := ast.Unparen(call.Args[0]).(*ast.CallExpr)
	if !ok || len(self.Args) != 0 {
		return ""
	}
	selfSelector, selfMethod := s.methodCall(self)
	if selfMethod == nil || selfMethod != s.api.self || s.variable(selfSelector.X) != s.context {
		return ""
	}
	return method.Name()
}
