package routes_test

import (
	"net/http"
	"testing"

	mocks "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/onflow/flow-go/access/mock"
	"github.com/onflow/flow-go/engine/access/rest/http/request"
	"github.com/onflow/flow-go/engine/access/rest/router"
	"github.com/onflow/flow-go/model/flow"
	"github.com/onflow/flow-go/utils/unittest"
)

// TestGetBlocksByHeightRangeCap verifies that the MaxBlockRequestHeightRange
// cap is enforced for both numeric ranges and ranges whose end is the
// "sealed" or "final" sentinel. The parser skips the cap check for sentinels
// because the resolved height is not yet known, so the handler must re-apply
// the cap after resolving the sentinel to a concrete height.
func TestGetBlocksByHeightRangeCap(t *testing.T) {
	t.Run("numeric range exceeding the cap is rejected with 400", func(t *testing.T) {
		backend := &mock.API{}
		req := requestURL(t, nil, "5", "1054", false, []string{})
		rr := router.ExecuteRequest(req, backend)

		require.Equal(t, http.StatusBadRequest, rr.Code,
			"numeric oversized range must be rejected by request parser")
		require.Empty(t, backend.Calls,
			"rejected numeric range must not reach the backend")
	})

	t.Run("sealed sentinel with resolved range exceeding the cap is rejected with 400", func(t *testing.T) {
		backend := &mock.API{}

		const startHeight = 5
		const latestSealedHeight = 1005

		latestBlock := unittest.BlockFixture(unittest.Block.WithHeight(latestSealedHeight))
		backend.Mock.On("GetLatestBlock", mocks.Anything, true).
			Return(latestBlock, flow.BlockStatusSealed, nil).Once()

		req := requestURL(t, nil, "5", "sealed", false, []string{})
		rr := router.ExecuteRequest(req, backend)

		require.Equal(t, http.StatusBadRequest, rr.Code,
			"sentinel-resolved oversized range must be rejected by the handler")

		getBlockByHeightCalls := 0
		getExecResultCalls := 0
		for _, c := range backend.Calls {
			switch c.Method {
			case "GetBlockByHeight":
				getBlockByHeightCalls++
			case "GetExecutionResultForBlockID":
				getExecResultCalls++
			}
		}
		require.Zero(t, getBlockByHeightCalls,
			"rejected sentinel range must not fan out to block lookups")
		require.Zero(t, getExecResultCalls,
			"rejected sentinel range must not fan out to execution-result lookups")
	})

	t.Run("final sentinel with resolved range exceeding the cap is rejected with 400", func(t *testing.T) {
		backend := &mock.API{}

		latestBlock := unittest.BlockFixture(unittest.Block.WithHeight(100))
		backend.Mock.On("GetLatestBlock", mocks.Anything, false).
			Return(latestBlock, flow.BlockStatusFinalized, nil).Once()

		req := requestURL(t, nil, "5", "final", false, []string{})
		rr := router.ExecuteRequest(req, backend)

		require.Equal(t, http.StatusBadRequest, rr.Code,
			"final sentinel-resolved oversized range must be rejected")
	})

	t.Run("sealed sentinel with resolved range within cap is allowed", func(t *testing.T) {
		backend := &mock.API{}

		const startHeight = 5
		const latestSealedHeight = startHeight + request.MaxBlockRequestHeightRange - 1 // 54, range 49

		latestBlock := unittest.BlockFixture(unittest.Block.WithHeight(latestSealedHeight))
		backend.Mock.On("GetLatestBlock", mocks.Anything, true).
			Return(latestBlock, flow.BlockStatusSealed, nil).Once()

		block := unittest.BlockFixture(unittest.Block.WithHeight(startHeight))
		backend.Mock.On("GetBlockByHeight", mocks.Anything, mocks.Anything).
			Return(block, flow.BlockStatusSealed, nil)

		execResult := unittest.ExecutionResultFixture()
		execResult.BlockID = block.ID()
		backend.Mock.On("GetExecutionResultForBlockID", mocks.Anything, mocks.Anything).
			Return(execResult, nil)

		req := requestURL(t, nil, "5", "sealed", false, []string{})
		rr := router.ExecuteRequest(req, backend)

		require.Equal(t, http.StatusOK, rr.Code,
			"sentinel-resolved range within the cap must be served")
	})
}
