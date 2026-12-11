package environment

import (
	"fmt"

	"github.com/onflow/cadence"
	"github.com/onflow/cadence/common"
	"github.com/onflow/cadence/interpreter"

	"github.com/onflow/flow-go/fvm/blueprints"
	"github.com/onflow/flow-go/fvm/storage/state"
	"github.com/onflow/flow-go/fvm/tracing"
	"github.com/onflow/flow-go/model/flow"
	"github.com/onflow/flow-go/module/trace"
)

// AccountInfo exposes various account balance and storage statistics.
type AccountInfo interface {
	// Cadence's runtime APIs.
	GetStorageUsed(context interpreter.InvocationContext, runtimeAddress common.Address) (uint64, error)
	GetStorageCapacity(context interpreter.InvocationContext, runtimeAddress common.Address) (uint64, error)
	GetAccountBalance(context interpreter.InvocationContext, runtimeAddress common.Address) (uint64, error)
	GetAccountAvailableBalance(context interpreter.InvocationContext, runtimeAddress common.Address) (uint64, error)

	GetAccount(address flow.Address) (*flow.Account, error)
	GetAccountKeys(address flow.Address) ([]flow.AccountPublicKey, error)
	GetAccountKeyByIndex(address flow.Address, index uint32) (*flow.AccountPublicKey, error)
}

type ParseRestrictedAccountInfo struct {
	txnState state.NestedTransactionPreparer
	impl     AccountInfo
}

func NewParseRestrictedAccountInfo(
	txnState state.NestedTransactionPreparer,
	impl AccountInfo,
) AccountInfo {
	return ParseRestrictedAccountInfo{
		txnState: txnState,
		impl:     impl,
	}
}

func (info ParseRestrictedAccountInfo) GetStorageUsed(
	context interpreter.InvocationContext,
	runtimeAddress common.Address,
) (
	uint64,
	error,
) {
	return parseRestrict2Arg1Ret(
		info.txnState,
		trace.FVMEnvGetStorageUsed,
		info.impl.GetStorageUsed,
		context,
		runtimeAddress)
}

func (info ParseRestrictedAccountInfo) GetStorageCapacity(
	context interpreter.InvocationContext,
	runtimeAddress common.Address,
) (
	uint64,
	error,
) {
	return parseRestrict2Arg1Ret(
		info.txnState,
		trace.FVMEnvGetStorageCapacity,
		info.impl.GetStorageCapacity,
		context,
		runtimeAddress)
}

func (info ParseRestrictedAccountInfo) GetAccountBalance(
	context interpreter.InvocationContext,
	runtimeAddress common.Address,
) (
	uint64,
	error,
) {
	return parseRestrict2Arg1Ret(
		info.txnState,
		trace.FVMEnvGetAccountBalance,
		info.impl.GetAccountBalance,
		context,
		runtimeAddress)
}

func (info ParseRestrictedAccountInfo) GetAccountAvailableBalance(
	context interpreter.InvocationContext,
	runtimeAddress common.Address,
) (
	uint64,
	error,
) {
	return parseRestrict2Arg1Ret(
		info.txnState,
		trace.FVMEnvGetAccountAvailableBalance,
		info.impl.GetAccountAvailableBalance,
		context,
		runtimeAddress)
}

func (info ParseRestrictedAccountInfo) GetAccount(
	address flow.Address,
) (
	*flow.Account,
	error,
) {
	return parseRestrict1Arg1Ret(
		info.txnState,
		trace.FVMEnvGetAccount,
		info.impl.GetAccount,
		address)
}

func (info ParseRestrictedAccountInfo) GetAccountKeys(
	address flow.Address,
) (
	[]flow.AccountPublicKey,
	error,
) {
	return parseRestrict1Arg1Ret(
		info.txnState,
		trace.FVMEnvGetAccountKeys,
		info.impl.GetAccountKeys,
		address)
}

func (info ParseRestrictedAccountInfo) GetAccountKeyByIndex(
	address flow.Address,
	index uint32,
) (
	*flow.AccountPublicKey,
	error,
) {
	return parseRestrict2Arg1Ret(
		info.txnState,
		trace.FVMEnvGetAccountKey,
		info.impl.GetAccountKeyByIndex,
		address,
		index,
	)
}

type accountInfo struct {
	tracer tracing.TracerSpan
	meter  Meter

	accounts        Accounts
	systemContracts *SystemContracts

	serviceAccountEnabled bool
}

func NewAccountInfo(
	tracer tracing.TracerSpan,
	meter Meter,
	accounts Accounts,
	systemContracts *SystemContracts,
	serviceAccountEnabled bool,
) AccountInfo {
	return &accountInfo{
		tracer:                tracer,
		meter:                 meter,
		accounts:              accounts,
		systemContracts:       systemContracts,
		serviceAccountEnabled: serviceAccountEnabled,
	}
}

func (info *accountInfo) GetStorageUsed(
	_ interpreter.InvocationContext,
	runtimeAddress common.Address,
) (
	uint64,
	error,
) {
	defer info.tracer.StartChildSpan(trace.FVMEnvGetStorageUsed).End()

	err := info.meter.MeterComputation(
		common.ComputationUsage{
			Kind:      ComputationKindGetStorageUsed,
			Intensity: 1,
		},
	)
	if err != nil {
		return 0, fmt.Errorf("get storage used failed: %w", err)
	}

	value, err := info.accounts.GetStorageUsed(
		flow.Address(runtimeAddress))
	if err != nil {
		return 0, fmt.Errorf("get storage used failed: %w", err)
	}

	return value, nil
}

// StorageMBUFixToBytesUInt converts the return type of storage capacity which
// is a UFix64 with the unit of megabytes to UInt with the unit of bytes.
func StorageMBUFixToBytesUInt(result cadence.Value) uint64 {
	// Divide the unsigned int by (1e8 (the scale of Fix64) / 1e6 (for mega))
	// to get bytes (rounded down)
	return uint64(result.(cadence.UFix64) / 100)
}

func (info *accountInfo) GetStorageCapacity(
	context interpreter.InvocationContext,
	runtimeAddress common.Address,
) (
	uint64,
	error,
) {
	defer info.tracer.StartChildSpan(trace.FVMEnvGetStorageCapacity).End()

	err := info.meter.MeterComputation(
		common.ComputationUsage{
			Kind:      ComputationKindGetStorageCapacity,
			Intensity: 1,
		},
	)
	if err != nil {
		return 0, fmt.Errorf("get storage capacity failed: %w", err)
	}

	result, invokeErr := info.systemContracts.AccountStorageCapacity(
		context,
		flow.Address(runtimeAddress))
	if invokeErr != nil {
		return 0, invokeErr
	}

	// Return type is actually a UFix64 with the unit of megabytes so some
	// conversion is necessary divide the unsigned int by (1e8 (the scale of
	// Fix64) / 1e6 (for mega)) to get bytes (rounded down)
	return StorageMBUFixToBytesUInt(result), nil
}

// flowTokenVaultBalanceFieldName is the name of the balance field on the
// FlowToken.Vault resource stored at blueprints.FlowTokenVaultStoragePath.
const flowTokenVaultBalanceFieldName = "balance"

func (info *accountInfo) GetAccountBalance(
	_ interpreter.InvocationContext,
	runtimeAddress common.Address,
) (
	uint64,
	error,
) {
	defer info.tracer.StartChildSpan(trace.FVMEnvGetAccountBalance).End()

	err := info.meter.MeterComputation(
		common.ComputationUsage{
			Kind:      ComputationKindGetAccountBalance,
			Intensity: 1,
		},
	)
	if err != nil {
		return 0, fmt.Errorf("get account balance failed: %w", err)
	}

	// Read the balance of the account's canonical FlowToken vault directly
	// from storage, without invoking any contract code.
	value, err := info.systemContracts.ReadStored(
		flow.Address(runtimeAddress),
		blueprints.FlowTokenVaultStoragePath,
	)
	if err != nil {
		return 0, fmt.Errorf("get account balance failed: %w", err)
	}

	// Accounts are not required to have a vault; they have a balance of 0.
	if value == nil {
		return 0, nil
	}

	// The account owner can store any value at the vault path. Only a real
	// FlowToken.Vault of this chain counts towards the account's balance;
	// anything else is treated as "no vault", matching the typed
	// borrow of the previous contract-based implementation, which evaluates
	// to nil (balance 0) for any type mismatch.
	vault, ok := value.(cadence.Resource)
	if !ok {
		return 0, nil
	}

	if vaultType := vault.Type(); vaultType == nil ||
		vaultType.ID() != string(info.systemContracts.FlowTokenVaultTypeID()) {
		return 0, nil
	}

	// At this point the value is verified to be this chain's FlowToken.Vault,
	// which always has a balance: UFix64 field. A missing or wrongly typed
	// field is therefore not a type mismatch (balance 0) but an error.
	balance, ok := cadence.FieldsMappedByName(vault)[flowTokenVaultBalanceFieldName].(cadence.UFix64)
	if !ok {
		return 0, fmt.Errorf(
			"get account balance failed: FlowToken.Vault at %s has no UFix64 field %q",
			blueprints.FlowTokenVaultStoragePath,
			flowTokenVaultBalanceFieldName)
	}

	return uint64(balance), nil
}

func (info *accountInfo) GetAccountAvailableBalance(
	_ interpreter.InvocationContext,
	runtimeAddress common.Address,
) (
	uint64,
	error,
) {
	defer info.tracer.StartChildSpan(
		trace.FVMEnvGetAccountAvailableBalance).End()

	err := info.meter.MeterComputation(
		common.ComputationUsage{
			Kind:      ComputationKindGetAccountAvailableBalance,
			Intensity: 1,
		},
	)
	if err != nil {
		return 0, fmt.Errorf("get account available balance failed: %w", err)
	}

	result, invokeErr := info.systemContracts.AccountAvailableBalance(flow.Address(runtimeAddress))
	if invokeErr != nil {
		return 0, invokeErr
	}

	return uint64(result.(cadence.UFix64)), nil
}

func (info *accountInfo) GetAccount(
	address flow.Address,
) (
	*flow.Account,
	error,
) {
	defer info.tracer.StartChildSpan(trace.FVMEnvGetAccount).End()

	account, err := info.accounts.Get(address)
	if err != nil {
		return nil, err
	}

	if info.serviceAccountEnabled {
		// No program is running, so there is no invocation context
		balance, err := info.GetAccountBalance(
			nil,
			common.Address(address))
		if err != nil {
			return nil, err
		}

		account.Balance = balance
	}

	return account, nil
}

func (info *accountInfo) GetAccountKeys(
	address flow.Address,
) (
	[]flow.AccountPublicKey,
	error,
) {
	defer info.tracer.StartChildSpan(trace.FVMEnvGetAccountKeys).End()

	accountKeys, err := info.accounts.GetAccountPublicKeys(address)

	if err != nil {
		return nil, err
	}

	return accountKeys, nil
}

func (info *accountInfo) GetAccountKeyByIndex(
	address flow.Address,
	index uint32,
) (
	*flow.AccountPublicKey,
	error,
) {
	defer info.tracer.StartChildSpan(trace.FVMEnvGetAccountKey).End()

	accountKey, err := info.accounts.GetAccountPublicKey(address, index)

	if err != nil {
		return nil, err
	}

	return &accountKey, nil
}
