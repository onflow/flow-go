package environment

import (
	"github.com/onflow/cadence"
	"github.com/onflow/cadence/interpreter"
	"github.com/onflow/cadence/sema"

	"github.com/onflow/flow-go/model/flow"
)

// ContractFunctionSpec specify all the information, except the function's
// address and arguments, needed to invoke the contract function.
type ContractFunctionSpec struct {
	AddressFromChain func(flow.Chain) flow.Address
	LocationName     string
	FunctionName     string
	ArgumentTypes    []sema.Type
}

// ContractFunctionInvoker invokes a contract function
type ContractFunctionInvoker interface {
	// Invoke invokes the contract function on a separate runtime,
	// i.e. on a storage of its own.
	Invoke(
		spec ContractFunctionSpec,
		arguments []cadence.Value,
	) (
		cadence.Value,
		error,
	)

	// InvokeOnContext invokes the contract function
	// on the given invocation context of the running program,
	// i.e. on the same storage as the program,
	// so the function observes the changes the program has made so far,
	// and the changes the function makes are committed by the program.
	InvokeOnContext(
		context interpreter.InvocationContext,
		spec ContractFunctionSpec,
		arguments []cadence.Value,
	) (
		cadence.Value,
		error,
	)
}
