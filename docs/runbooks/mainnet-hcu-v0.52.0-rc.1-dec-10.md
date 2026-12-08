# Mainnet HCU v0.52.0-rc.1 — Runbook

**Target date**: Thursday **2026-12-10, 08:00 PT (16:00 UTC)**
**Target tag**: `v0.52.0-rc.1` (vanilla). `v0.52.0-rc.1-payloadless` also promoted to public ECR but unused on the active fleet (EN-002 is currently off).
**Scope (what Claude touches)**: FF-owned mainnet28 fleet on AWS account `315335024835` (us-east-2). DL mainnet fleet and partner operators are **coordinated via comms only** — Claude does not SSM into DL or partner nodes.
**Mode**: non-ZD (plain crash+restart at stop height). Brief sealing halt (~8 min while EN restarts) is accepted.
**Branch**:
- flow-go: `vishal/mainnet-hcu-v0.52.0-rc.1-dec-10` (runbook + log live here)
- service-account: `vishal/set_version_boundary_dec_10` (multisig PR)
- ff-sre-infrastructure: `vishal/mainnet-hcu-v0.52.0-rc.1-dec-10` (TF intent PR, filed post-HCU)

---

## Mainnet-specific guardrails (READ FIRST)

**Absolute rules — Claude will not violate without explicit "override" from operator**:

1. **Never stop, terminate, reboot, or replace any EC2 instance.** All state changes are via SSM into a running node and are limited to:
   - Writing `/var/flow/runtime-conf.env` (with `.pre-hcu` backup).
   - `systemctl restart` of flow services (`flow.service`, `flow-execution-ledger.service`).
   - Curl into `localhost:9002/admin/` for consensus-approvals toggle.
   - Read-only SSM probes (`cat`, `docker ps`, `systemctl is-active`).
2. **Version-beacon tx is multisig, not local-signer.** No `flow transactions send set_version_boundary.cdc ...` from Claude. Signing uses the Flow CLI build-sign-send flow with RLPs passed between signers via the service-account repo PR (Vercel multisig tool does not support AWS KMS keys). Operator drives the signing call.
3. **Public ECR promotion is an explicit T-H step with its own approval gate.** No images are promoted automatically; operator approves `promote-to-public-registry` jobs on the gated GitHub Actions run.
4. **AN restarts are serial + per-AN gated.** Mainnet ANs serve public RPC. Each `access-{001,007,008}` restart waits for operator "go" + REST health check on the previous AN before the next.
5. **Partner comms, Grafana silence, and all public-visible actions** are drafted by Claude, posted/applied by operator.
6. **Hard halts** (Claude stops immediately, reports, waits):
   - Public ECR missing `v0.52.0-rc.1` for any target role at pre-flight.
   - SSM baseline probe: any node reports an unexpected version string.
   - Epoch phase = 2 (Setup) at pre-fire re-check.
   - EN does NOT log `"new stop set"` within 2 min of the sealed version-beacon tx.
   - Any SSM invocation returns `Failed` / `TimedOut` and the retry also fails.
   - Any EN `result_id` disagreement on an overlapping height post-restart (we only have 1 active EN so this check is a single-node sanity, not a cross-EN comparison — adjust accordingly).
   - Sealing emergency rate > 0 at Landing STEP 1 decision time.

---

## Fleet scope (34 nodes touched)

Target image: `public.ecr.aws/onflow/<role>:v0.52.0-rc.1`

| Role | Count | Instances | Notes |
|---|---|---|---|
| AN  | 3  | `mainnet28-access-{001,007,008}` | Serial restart. `access-008` hosts dynamic-startup — restart LAST. `mainnet27-access-001` (historical spork terminus) is **NOT a target**, do not touch. |
| EN  | 1  | `mainnet28-execution-001` (vanilla, no sidecar) | `mainnet28-execution-002` (payloadless) is NOT running right now — skip. |
| VN  | 13 | `mainnet28-verification-{001..013}` | Fan-out restart via SSM. |
| CN  | 10 | `mainnet28-consensus-{001..010}` | Only toggle `consensus-required-approvals-for-sealing` 1→0 / 0→1. No binary restart (CNs stay on current version — SN upgrade happens on a later rolling-deploy). |
| LN  | 7  | `mainnet28-collection-{001..007}` | Serial rolling restart with 30s pause, at Landing. Use 3-digit padding `mainnet28-collection-NNN`. |
| EVM GW | 1 | `mainnet0-evm-001` | **SKIP.** Health-check only post-HCU (expect `flow-evm-gateway:v1.5.9-rc.2` unchanged, RPC `:8000` advancing). |

Expected at pre-flight baseline: CN/LN/VN on `v0.51.0-rc.1`, EN-001 on `v0.51.2`, AN mix per locals.tf. Verify with SSM before firing.

---

## T-7D (2026-12-03) — scheduling + PR

### Multi-sign meeting
- [ ] Schedule multisig call for 2026-12-10 ~08:00 PT via the usual signer channel. Minimum 4 signers (weight ≥1000) required.
- [ ] Notion placeholder: `https://app.notion.com/p/de60e012c5234d47b38103e7e8745602` (Mainnet HCU multisig scheduling).

### Service-account PR
- [ ] Branch `vishal/set_version_boundary_dec_10` on `onflow/service-account` (already created).
- [ ] Skeleton at `transactions/set-version-boundary/2026/dec-10/{README.md, arguments.json}`.
- [ ] Args: `0, 52, 0, "rc.1", STOP_HEIGHT_PLACEHOLDER` — stop height filled in on HCU day.
- [ ] Open PR against `main`, add other signers as reviewers.

### Change-log draft
- [ ] One-pager for comms: v0.52.0-rc.1 contains the Cadence security fix (`"resource container modified during iteration"` is now enforced at init) + general flow-go bump. Full changelog link.

---

## T-24h (2026-12-09 08:00 PT / 16:00 UTC) — partner comms + final pre-flight

### Partner & community comms (operator posts, Claude drafts)

Channels (same as HCU-15):
- Status page scheduled maintenance: Notion template `https://app.notion.com/p/9119304af19d4621ad56ab439edc5e94` — auto-posts to Discord `#developer-updates` + Slack `#dapper-flow-integration`.
- Discord `#developer-chat`
- Slack `#flow-dapper-integration` (`slackChannel://dapperlabs.slack.com/CTGAW0TM2`)
- DM: QuickNode (`#chain-flow-quicknode`), Alchemy, LayerZero, Coinbase, Axelar
- Forum post on `forum.flow.com`

Template:
```
Flow Mainnet HCU scheduled for Thursday 2026-12-10, 08:00 PT (16:00 UTC).
Target version: v0.52.0-rc.1
Public image: public.ecr.aws/onflow/<role>:v0.52.0-rc.1
Expect a brief sealing halt (~8 min) while execution nodes restart.
Node operators: please be ready to upgrade your Access / Verification nodes
to v0.52.0-rc.1 shortly after the stop height. VN operators MUST be on the
new version before approvals-for-sealing is re-enabled (~30 min after fire).
```

### Pre-flight read-only probes (autonomous)

- [ ] SSM baseline: `cat /var/flow/runtime-conf.env | grep -E 'FLOW_GO_NODE_VERSION|DOCKER_REGISTRY'` across all 34 target nodes. Expect current versions as in the fleet-scope table above. Record command ID + per-node results.
- [ ] Docker ps grep: `docker ps --format '{{.Image}}'` on all targets. Image should match `FLOW_GO_NODE_VERSION`.
- [ ] Semver validity: operator confirms via `https://dapperlabs.grafana.net/goto/ZZSZdUnIR?orgId=1` (`network=mainnet28` view) that **all** execution nodes (including partner ENs) run valid semver. Invalid semver sorts HIGHER than any release tag — those ENs will NOT stop at the HCU height.

---

## T-H day (2026-12-10) — pre-flight

### Pre-flight STEP 1: public ECR promotion (GATED)

- [ ] Operator identifies the flow-go workflow run that built `v0.52.0-rc.1` (testnet HCU used run `46530383737` — may differ). Promote-to-public-registry jobs are held behind manual approval.
- [ ] Operator approves these jobs:
  - `promote-to-public-registry (access)`
  - `promote-to-public-registry (collection)`
  - `promote-to-public-registry (consensus)`
  - `promote-to-public-registry (execution)`
  - `promote-to-public-registry (execution-ledger)` — for `-payloadless` tag even though we don't need it on the active fleet
  - `promote-to-public-registry (verification)`
  - `promote-to-public-registry (observer)`
- [ ] Verify each public image is pullable (autonomous, Claude):
  ```bash
  for role in access collection consensus execution execution-ledger verification observer; do
    aws ecr-public describe-images \
      --region us-east-1 \
      --repository-name "$role" \
      --image-ids imageTag=v0.52.0-rc.1 \
      --query 'imageDetails[0].{tag:imageTags[0],digest:imageDigest,pushed:imagePushedAt}' \
      --output json
  done
  ```
  Hard halt if any role missing. Record digests to the log.

### Pre-flight STEP 2: epoch phase (autonomous, re-checked at T-H-5min)

- [ ] Grafana epoch panel for mainnet28: confirm **not phase 2 (Setup)**. Preferred: phase 0 (Staking) or phase 3 (Commit). Hard halt if Setup.
- [ ] If close to a phase boundary (within ~1h), defer per operator.

### Pre-flight STEP 3: Grafana silence (GATED, operator applies)

- [ ] `https://flowfoundation.grafana.net/alerting/silences` → `+ Add Silence` → `environment=mainnet28`, comment `Mainnet28 HCU 16 v0.52.0-rc.1 Dec 10`.
- [ ] Record silence ID into the log.

### Pre-flight STEP 4: SSM baseline re-check (autonomous)

- [ ] Re-run the T-24h baseline probes. Any drift (unexpected version, missing node, non-active service) is a hard halt.

### Pre-flight STEP 5: changelog / Notion head

- [ ] Operator confirms Notion HCU-16 header properties are populated (Date, Branch/Tag, Docker Tag, Git Commit, Docker Image hash, Notes).

---

## 🛫 Takeoff (fire window begins at 08:00 PT)

### Takeoff STEP 1: pre-position `FLOW_GO_NODE_VERSION` on 34 target nodes (autonomous)

**Method**: in-place sed via SSM, backup to `.pre-hcu`, no restart. The crash/restart happens when ENs hit the stop height and systemd pulls the new image on restart.

**STEP 1a — 33 non-EN nodes** (AN×3 + VN×13 + CN×10 + LN×7):
```
sudo cp /var/flow/runtime-conf.env /var/flow/runtime-conf.env.pre-hcu-$(date +%s)
sudo sed -i 's|^FLOW_GO_NODE_VERSION=.*|FLOW_GO_NODE_VERSION=v0.52.0-rc.1|' /var/flow/runtime-conf.env
grep FLOW_GO_NODE_VERSION /var/flow/runtime-conf.env
```
- SSM fan-out target: tag `Name=mainnet28-{access,verification,consensus,collection}-*` filtered to the 33 instance IDs (resolve at runtime, do NOT use broad wildcards).
- Record `CommandId`. Expect 33/33 Success.

**STEP 1b — EN-001** (vanilla, same env change):
```
sudo cp /var/flow/runtime-conf.env /var/flow/runtime-conf.env.pre-hcu-$(date +%s)
sudo sed -i 's|^FLOW_GO_NODE_VERSION=.*|FLOW_GO_NODE_VERSION=v0.52.0-rc.1|' /var/flow/runtime-conf.env
grep -E 'FLOW_GO_NODE_VERSION|DOCKER_REGISTRY' /var/flow/runtime-conf.env
```
- Single-node SSM. Record `CommandId`. Expect 1/1 Success.

**STEP 1c — verify no restart happened** (autonomous):
```
docker ps --format '{{.Image}}' | grep flow-go
```
- Expect the OLD image still running on every node. If any node shows the new image, something restarted — investigate before firing.

### Takeoff STEP 2: approvals-for-sealing — SKIP (already at 0 on mainnet)

**Confirmed via dry-run 2026-12-08**: all 10 CNs already report `{"output":0}`. This is the intentional mainnet baseline (differs from testnet). Toggling to 0 would be a no-op.

- [ ] (optional) Re-probe baseline to confirm still 0 before fire:
  ```
  curl -s localhost:9002/admin/run_command \
    -H 'Content-Type: application/json' \
    -d '{"commandName":"get-config","data":"consensus-required-approvals-for-sealing"}'
  ```
- If any CN unexpectedly reports non-0, discuss with operator before proceeding.

### Takeoff STEP 3: stop-height calculation (autonomous)

**Live block rate measured 2026-12-08 16:23 UTC**: **1.233 bps** (matches operator's 1.2 bps baseline). Use 1.2 bps for buffer math.

**Projection for Thursday 2026-12-10 16:00 UTC fire**: current height at fire ≈ **173,908,140** (projected from height 173,702,498 @ 16:23 UTC Mon + 47.6h × 1.2 bps). Real fire-time height will be fetched live.

- [ ] Fetch current finalized height:
  ```bash
  curl -s https://rest-mainnet.onflow.org/v1/blocks?height=final | jq -r '.[0].header.height'
  ```
- [ ] Choose buffer. At 1.2 bps:

  | buffer | window |
  |---|---|
  | 2000 blocks | ~28 min — tight for mainnet multisig |
  | **3000 blocks** | **~42 min — recommended** |
  | 4000 blocks | ~56 min — comfortable |
  | 5000 blocks | ~69 min — very safe |

  Recommendation: **3000 blocks** given 4-signer multisig (build → 4× sign → submit ≈ 15-25 min end to end; want ≥15 min slack between tx-seal and stop-height).

- [ ] `stop_height = current + buffer`.
- [ ] Update `arguments.json` on the service-account PR branch:
  ```json
  { "type": "UInt64", "value": "<stop_height>" }
  ```
- [ ] Also update `README.md` on the service-account PR with the stop height and expected timing.

**External tracker** (observe height closing in on stop): [HCU Reset Tracker](https://j1010001.github.io/flow-hcu-tracker/) (Jan's tool).

### Takeoff STEP 4: version-beacon multi-sign tx (GATED — operator drives)

- [ ] Operator chairs multi-sign call at ~08:00 PT.
- [ ] Fill stop height into `arguments.json` on the service-account PR branch, commit, push (per [README](https://github.com/onflow/service-account/blob/vishal/set_version_boundary_dec_10/transactions/set-version-boundary/2026/dec-10/README.md)).
- [ ] Each signer runs their copy-paste block from the README in order (Flow CLI, build → sign-1 → sign-2 → sign-3 → sign-complete), publishing their signed RLP back to the branch.
- [ ] Final signer (or designee) submits with `flow transactions send-signed --network mainnet ...`.
- [ ] On sealed, Claude records tx hash to log and Notion. URL pattern: `https://www.flowscan.io/tx/<hash>`.

### Takeoff STEP 5: verify ENs picked up the version beacon (autonomous)

- [ ] Loki query (Grafana MCP), 2-min window after tx seal:
  ```
  {network="mainnet28", app="execution"} |= "new stop set"
  ```
- [ ] Expect `"new_stop":"crash@<stop_height>[versionBeacon]"` from mainnet28-execution-001 (the only active EN).
- [ ] If not logged within 2 min of seal → HARD HALT.

### Takeoff STEP 6: monitor height until stop (autonomous)

- [ ] Background watcher polls REST every 10s:
  ```bash
  curl -s https://rest-mainnet.onflow.org/v1/blocks?height=final | jq -r '.[0].header.height'
  ```
- [ ] Emit status at deltas 1000 / 500 / 200 / 50 / 10 / 0 blocks from `stop_height`.
- [ ] Also open [HCU Reset Tracker](https://j1010001.github.io/flow-hcu-tracker/) for a visual countdown.
- [ ] On stop reached, fire STEP 7 immediately.

### Takeoff STEP 7: EN restart verification (autonomous)

- [ ] Wait ~60s after stop height for EN crash + systemd restart.
- [ ] SSM `mainnet28-execution-001`:
  ```
  systemctl is-active flow.service
  docker ps --format '{{.Image}}\t{{.Status}}' | grep execution
  grep FLOW_GO_NODE_VERSION /var/flow/runtime-conf.env
  ```
- [ ] Expect `active`, image `public.ecr.aws/onflow/execution:v0.52.0-rc.1`, env matches.
- [ ] If EN not active within 3 min → HARD HALT.

### Takeoff STEP 8: restart VNs (autonomous fan-out)

- [ ] SSM fan-out to `mainnet28-verification-{001..013}`:
  ```
  sudo systemctl restart flow.service
  sleep 5
  systemctl is-active flow.service
  docker ps --format '{{.Image}}' | grep verification
  ```
- [ ] Expect 13/13 `active`, image = `verification:v0.52.0-rc.1`.
- [ ] Record CommandId.

### Takeoff STEP 9: restart ANs (GATED — serial, one at a time)

**Order**: `access-001` → `access-007` → `access-008` (last — hosts dynamic-startup).

For each AN:
- [ ] Operator says "fire AN-NNN".
- [ ] SSM `mainnet28-access-NNN`:
  ```
  sudo systemctl restart flow.service
  sleep 10
  systemctl is-active flow.service
  docker ps --format '{{.Image}}' | grep access
  ```
- [ ] Health probe (REST, localhost on the AN):
  ```
  curl -s localhost:8071/v1/blocks?height=final | jq -r '.[0].header.height'
  ```
- [ ] Expect height past `stop_height`. Log CommandId + observed height.
- [ ] Only after green → operator says "fire next AN".

### Takeoff STEP 10: fleetwide version verify (autonomous)

- [ ] SSM across all 34 targets:
  ```
  docker ps --format '{{.Image}}' | grep flow-go
  ```
- [ ] Expected image counts after STEPs 7-9:
  - access: 3 × `v0.52.0-rc.1`
  - execution: 1 × `v0.52.0-rc.1`
  - verification: 13 × `v0.52.0-rc.1`
  - consensus: 10 × `v0.51.0-rc.1` (NOT bumped during HCU — rolling deploy later)
  - collection: 7 × `v0.51.0-rc.1` (bumped at Landing STEP 2)
- [ ] 34/34 Success. Record CommandId.

### Takeoff STEP 11: single-EN sanity (autonomous)

Since we only have 1 active EN, there's no cross-EN fork comparison to run. Instead:
- [ ] Loki 2-min window:
  ```
  {network="mainnet28", app="execution"} |= "block executed" | json
  ```
- [ ] Expect steady emit (heights advancing monotonically). Count `block executed` events in 2-min window; if < 50 (indicating <~1 block/2.5s), something is wrong — HARD HALT.
- [ ] Also check Grafana sealing panel: `https://flowfoundation.grafana.net/d/PkvVJj4Mz/mainnet-general?var-network=mainnet28` — sealed-final gap should recover to <20 within 5 min.

---

## 🛬 Landing

### Landing STEP 1: approvals-for-sealing — SKIP (baseline is already 0)

Since Takeoff STEP 2 didn't change state (already 0 → 0), nothing to restore at Landing. The intentional mainnet baseline remains 0.

If the operator wants to change the baseline post-HCU (e.g., to 1 because partner VNs have caught up), do it separately from this runbook.

### Landing STEP 2: rolling LN restart (GATED kickoff, autonomous loop)

- [ ] Operator says "fire LN rolling".
- [ ] Serial loop over `mainnet28-collection-{001..007}` with 30s pause between:
  ```bash
  for i in $(seq 1 7); do
    node=$(printf 'mainnet28-collection-%03d' "$i")
    # ... SSM: restart + is-active + image grep ...
    sleep 30
  done
  ```
  **IMPORTANT**: 3-digit padding (`-001`, not `-01`) — testnet retry burned on this.
- [ ] Expect 7/7 `active`, image `collection:v0.52.0-rc.1`.

### Landing STEP 3: unsilence Grafana (GATED — operator does)

- [ ] Operator deletes the silence or lets it expire.

### Landing STEP 4: post-HCU comms (GATED — operator posts, Claude drafts)

Template:
```
The Mainnet HCU to v0.52.0-rc.1 is complete.
Stop height: <stop_height>
Version beacon tx: https://www.flowscan.io/tx/<tx_hash>
Node operators: please upgrade your Access and Verification nodes to
public.ecr.aws/onflow/<role>:v0.52.0-rc.1 at your earliest convenience.
```
Channels: same as T-24h (Discord, Slack, Forum, partner DMs).

### Landing STEP 5: Cadence security-fix verification (autonomous)

Bastian's probe tx from the testnet HCU (`cadence_fix_probe.cdc`) — submit against mainnet. Expected result: `"resource container modified during iteration"` → status_code=1 (execution failed). Record tx hash.

### Landing STEP 6: EVM GW health (autonomous)

- [ ] SSM `mainnet0-evm-001` (do NOT restart):
  ```
  systemctl is-active flow-evm.service
  docker ps --format '{{.Image}}' | grep evm-gateway
  curl -s http://localhost:8000 -X POST -H 'Content-Type: application/json' \
    -d '{"jsonrpc":"2.0","method":"eth_blockNumber","params":[],"id":1}' | jq .
  ```
- [ ] Expect `active`, `flow-evm-gateway:v1.5.9-rc.2` unchanged, block number advancing.

### Landing STEP 7: TF intent PR (GATED — operator merges + atlantis applies)

- [ ] Claude drafts PR on `ff-sre-infrastructure`:
  - Branch: `vishal/mainnet-hcu-v0.52.0-rc.1-dec-10`
  - File: `Flow-AWS-Mainnet/locals.tf`
  - Change: `flow_version = "v0.52.0-rc.1"` on the 33 nodes whose version was pre-positioned (AN×3, VN×13, CN×10 at same old version, LN×7 — treatment depends on current-vs-new mismatch per-node; Claude will compute the diff)
  - **Expected plan**: launch-template-only updates (`aws_launch_template.role[*]`). Zero `aws_instance` changes. If plan shows any instance replacement — HARD HALT.
- [ ] Operator reviews, approves, `atlantis apply`.
- [ ] Post-apply: re-run fleet verify SSM to confirm no instance was replaced.

---

## Rollback

**If the HCU must be aborted BEFORE the stop height is reached**:

1. Submit the `delete_version_boundary.cdc` transaction via the same multi-sign flow (service-account repo — open a sibling dated dir with `templates/delete_version_boundary.cdc` and per-signer CLI blocks, same pattern as Dec 10):
   ```
   Args: <stop_height>  // same height used in set_version_boundary
   ```
2. Revert the pre-positioned env files:
   ```
   sudo cp /var/flow/runtime-conf.env.pre-hcu-<timestamp> /var/flow/runtime-conf.env
   grep FLOW_GO_NODE_VERSION /var/flow/runtime-conf.env
   ```
3. Revert approvals: fire `consensus-required-approvals-for-sealing: 1` on all 10 CNs.
4. ENs do NOT restart on their own if version beacon is deleted — the network continues on OLD version.

**If the HCU fails AFTER the stop height (EN won't start on new version)**:
- Do NOT roll back the version beacon (sealed, can't undo).
- Revert `FLOW_GO_NODE_VERSION` on EN-001 back to `v0.51.2`.
- `sudo systemctl restart flow.service` on EN-001.
- EN will restart on old version and resume execution (the version beacon is a stop-trigger, not an enforcement — it is safe to restart on any version after stop).
- Communicate to partners that HCU is being rolled back and they should NOT upgrade.
- File incident.

---

## Live log (fill in as we go)

### Pre-flight
| Check | Result | Timestamp (UTC) | Notes |
|---|---|---|---|
| Public ECR tags present | | | |
| SSM baseline versions | | | |
| Epoch phase | | | |
| Semver dashboard | | | |
| Grafana silence | | | Silence ID: |

### Takeoff
| Step | CommandId / Tx | Time (UTC) | Result |
|---|---|---|---|
| STEP 1a (33 non-EN pre-position) | | | |
| STEP 1b (EN pre-position) | | | |
| STEP 2 (approvals=0) | | | |
| STEP 3 (stop-height calc) | current=?, stop=? | | buffer=2000 |
| STEP 4 (version-beacon tx) | | | multisig; service-account PR #? |
| STEP 5 (Loki "new stop set") | | | |
| STEP 7 (EN verify) | | | |
| STEP 8 (VN restart) | | | |
| STEP 9 (AN restart serial) | 001:, 007:, 008: | | |
| STEP 10 (fleet verify) | | | |
| STEP 11 (EN block-executed rate) | | | |

### Landing
| Step | CommandId / Tx | Time (UTC) | Result |
|---|---|---|---|
| STEP 1 (approvals=1) | | | |
| STEP 2 (LN rolling) | | | |
| STEP 3 (Grafana unsilence) | | | |
| STEP 4 (post-HCU comms) | | | channels: |
| STEP 5 (Cadence fix probe) | | | |
| STEP 6 (EVM GW health) | | | |
| STEP 7 (TF intent PR) | | | PR # / apply time: |
