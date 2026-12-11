package environment

import (
	"github.com/onflow/cadence"
	"github.com/onflow/cadence/common"
	"github.com/onflow/cadence/interpreter"
	"github.com/onflow/cadence/runtime"
	"github.com/onflow/cadence/sema"
	"go.opentelemetry.io/otel/attribute"

	"github.com/onflow/flow-go/fvm/systemcontracts"
	"github.com/onflow/flow-go/fvm/tracing"
	"github.com/onflow/flow-go/model/flow"
	"github.com/onflow/flow-go/module/trace"
)

// SystemContracts provides methods for invoking system contract functions as
// service account.
type SystemContracts struct {
	chain flow.Chain

	tracer  tracing.TracerSpan
	logger  *ProgramLogger
	runtime CadenceRuntimeProvider
}

func NewSystemContracts(
	chain flow.Chain,
	tracer tracing.TracerSpan,
	logger *ProgramLogger,
	runtime CadenceRuntimeProvider,
) *SystemContracts {
	return &SystemContracts{
		chain:   chain,
		tracer:  tracer,
		logger:  logger,
		runtime: runtime,
	}
}

// Invoke invokes the contract function on a separate runtime,
// i.e. on a storage of its own.
func (sys *SystemContracts) Invoke(
	spec ContractFunctionSpec,
	arguments []cadence.Value,
) (
	cadence.Value,
	error,
) {
	return sys.invoke(
		spec,
		func(contractLocation common.AddressLocation) (cadence.Value, error) {
			reusableRuntime := sys.runtime.BorrowCadenceRuntime()
			defer sys.runtime.ReturnCadenceRuntime(reusableRuntime)

			return reusableRuntime.InvokeContractFunction(
				contractLocation,
				spec.FunctionName,
				arguments,
				spec.ArgumentTypes,
			)
		},
	)
}

// InvokeOnContext invokes the contract function
// on the given invocation context of the running program,
// i.e. on the same storage as the program,
// so the function observes the changes the program has made so far,
// and the changes the function makes are committed by the program.
func (sys *SystemContracts) InvokeOnContext(
	context interpreter.InvocationContext,
	spec ContractFunctionSpec,
	arguments []cadence.Value,
) (
	cadence.Value,
	error,
) {
	return sys.invoke(
		spec,
		func(contractLocation common.AddressLocation) (cadence.Value, error) {
			return runtime.InvokeContractFunctionOnContext(
				context,
				contractLocation,
				spec.FunctionName,
				arguments,
				spec.ArgumentTypes,
			)
		},
	)
}

// invokeOnContextIfGiven invokes the contract function
// on the given invocation context if one is given,
// and on a separate runtime otherwise.
func (sys *SystemContracts) invokeOnContextIfGiven(
	context interpreter.InvocationContext,
	spec ContractFunctionSpec,
	arguments []cadence.Value,
) (
	cadence.Value,
	error,
) {
	if context != nil {
		return sys.InvokeOnContext(context, spec, arguments)
	}
	return sys.Invoke(spec, arguments)
}

// invoke traces the invocation of the contract function
// and logs its failure.
func (sys *SystemContracts) invoke(
	spec ContractFunctionSpec,
	invoke func(contractLocation common.AddressLocation) (cadence.Value, error),
) (
	cadence.Value,
	error,
) {
	contractLocation := common.AddressLocation{
		Address: common.Address(spec.AddressFromChain(sys.chain)),
		Name:    spec.LocationName,
	}

	span := sys.tracer.StartChildSpan(trace.FVMInvokeContractFunction)
	if span.Tracer != nil {
		span.SetAttributes(
			attribute.String(
				"transaction.ContractFunctionCall",
				contractLocation.String()+"."+spec.FunctionName))
	}
	defer span.End()

	value, err := invoke(contractLocation)
	if err != nil {
		log := sys.logger.Logger()
		log.Info().
			Err(err).
			Str("contract", contractLocation.String()).
			Str("function", spec.FunctionName).
			Msg("Contract function call executed with error")
	}
	return value, err
}

func FlowFeesAddress(chain flow.Chain) flow.Address {
	sc := systemcontracts.SystemContractsForChain(chain.ChainID())
	return sc.FlowFees.Address
}

func ServiceAddress(chain flow.Chain) flow.Address {
	return chain.ServiceAddress()
}

var verifyPayersBalanceForTransactionExecutionSpec = ContractFunctionSpec{
	AddressFromChain: FlowFeesAddress,
	LocationName:     systemcontracts.ContractNameFlowFees,
	FunctionName:     systemcontracts.ContractServiceAccountFunction_verifyPayersBalanceForTransactionExecution,
	ArgumentTypes: []sema.Type{
		sema.NewReferenceType(
			nil,
			sema.NewEntitlementSetAccess(
				[]*sema.EntitlementType{
					sema.BorrowValueType,
				},
				sema.Conjunction,
			),
			sema.AccountType,
		),
		sema.UFix64Type,
		sema.UFix64Type,
	},
}

// CheckPayerBalanceAndGetMaxTxFees executes the verifyPayersBalanceForTransactionExecution
// on the FlowFees account.
// It checks whether the given payer has enough balance to cover inclusion fee and max execution
// fee.
// It returns (maxTransactionFee, ErrCodeInsufficientPayerBalance) if the payer doesn't have enough balance
// It returns (maxTransactionFee, nil) if the payer has enough balance
func (sys *SystemContracts) CheckPayerBalanceAndGetMaxTxFees(
	payer flow.Address,
	inclusionEffort uint64,
	maxExecutionEffort uint64,
) (cadence.Value, error) {
	return sys.Invoke(
		verifyPayersBalanceForTransactionExecutionSpec,
		[]cadence.Value{
			cadence.Address(payer),
			cadence.UFix64(inclusionEffort),
			cadence.UFix64(maxExecutionEffort),
		},
	)
}

var deductTransactionFeeSpec = ContractFunctionSpec{
	AddressFromChain: FlowFeesAddress,
	LocationName:     systemcontracts.ContractNameFlowFees,
	FunctionName:     systemcontracts.ContractServiceAccountFunction_deductTransactionFee,
	ArgumentTypes: []sema.Type{
		sema.NewReferenceType(
			nil,
			sema.NewEntitlementSetAccess(
				[]*sema.EntitlementType{
					sema.BorrowValueType,
				},
				sema.Conjunction,
			),
			sema.AccountType,
		),
		sema.UFix64Type,
		sema.UFix64Type,
	},
}

// DeductTransactionFees executes the fee deduction function
// on the FlowFees account.
func (sys *SystemContracts) DeductTransactionFees(
	payer flow.Address,
	inclusionEffort uint64,
	executionEffort uint64,
) (cadence.Value, error) {
	return sys.Invoke(
		deductTransactionFeeSpec,
		[]cadence.Value{
			cadence.Address(payer),
			cadence.UFix64(inclusionEffort),
			cadence.UFix64(executionEffort),
		},
	)
}

var accountAvailableBalanceSpec = ContractFunctionSpec{
	AddressFromChain: ServiceAddress,
	LocationName:     systemcontracts.ContractNameStorageFees,
	FunctionName:     systemcontracts.ContractStorageFeesFunction_defaultTokenAvailableBalance,
	ArgumentTypes: []sema.Type{
		sema.TheAddressType,
	},
}

// AccountAvailableBalance executes the get available balance contract on the
// storage fees contract.
func (sys *SystemContracts) AccountAvailableBalance(
	address flow.Address,
) (cadence.Value, error) {
	return sys.Invoke(
		accountAvailableBalanceSpec,
		[]cadence.Value{
			cadence.Address(address),
		},
	)
}

var accountStorageCapacitySpec = ContractFunctionSpec{
	AddressFromChain: ServiceAddress,
	LocationName:     systemcontracts.ContractNameStorageFees,
	FunctionName:     systemcontracts.ContractStorageFeesFunction_calculateAccountCapacity,
	ArgumentTypes: []sema.Type{
		sema.TheAddressType,
	},
}

// ReadStored reads a value stored at the given path in an account's storage
// directly from the state, without invoking any contract code.
// It returns a nil value (and no error) if nothing is stored at the path.
func (sys *SystemContracts) ReadStored(
	address flow.Address,
	path cadence.Path,
) (cadence.Value, error) {
	reusableRuntime := sys.runtime.BorrowCadenceRuntime()
	defer sys.runtime.ReturnCadenceRuntime(reusableRuntime)

	return reusableRuntime.ReadStored(common.Address(address), path)
}

// FlowTokenVaultTypeID returns the fully qualified type ID of the
// FlowToken.Vault resource for this chain
// (e.g. "A.0ae53cb6e3f42a79.FlowToken.Vault").
func (sys *SystemContracts) FlowTokenVaultTypeID() common.TypeID {
	return systemcontracts.SystemContractsForChain(sys.chain.ChainID()).FlowTokenVaultTypeID()
}

// AccountStorageCapacity executes the get storage capacity contract on the
// service account.
//
// When an invocation context is given,
// the contract function is invoked on it,
// i.e. on the same storage as the running program,
// so the result reflects the changes the program has made so far.
// Otherwise, it is invoked on a separate runtime.
func (sys *SystemContracts) AccountStorageCapacity(
	context interpreter.InvocationContext,
	address flow.Address,
) (cadence.Value, error) {
	return sys.invokeOnContextIfGiven(
		context,
		accountStorageCapacitySpec,
		[]cadence.Value{
			cadence.Address(address),
		},
	)
}

// AccountsStorageCapacity gets storage capacity for multiple accounts at once.
func (sys *SystemContracts) AccountsStorageCapacity(
	addresses []flow.Address,
	payer flow.Address,
	maxTxFees uint64,
) (cadence.Value, error) {
	arrayValues := make([]cadence.Value, len(addresses))
	for i, address := range addresses {
		arrayValues[i] = cadence.Address(address)
	}

	return sys.Invoke(
		ContractFunctionSpec{
			AddressFromChain: ServiceAddress,
			LocationName:     systemcontracts.ContractNameStorageFees,
			FunctionName:     systemcontracts.ContractStorageFeesFunction_getAccountsCapacityForTransactionStorageCheck,
			ArgumentTypes: []sema.Type{
				sema.NewVariableSizedType(
					nil,
					sema.TheAddressType,
				),
				sema.TheAddressType,
				sema.UFix64Type,
			},
		},
		[]cadence.Value{
			cadence.NewArray(arrayValues),
			cadence.Address(payer),
			cadence.UFix64(maxTxFees),
		},
	)
}
