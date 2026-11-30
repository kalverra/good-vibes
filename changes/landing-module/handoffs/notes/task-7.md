# Task 7

## Done

- Cut `internal/cli/land_test.go` from 1,587 to 385 lines. It now covers only cli wiring: implement through `App.Land`
  and its report, `commit --merge` with and without a screen (including `--sign`), `pr` replay before publishing, and
  the auto-closed landing output.
- Deleted `ShipScreenForTest` and `ShipWithPublishForTest` from `export_test.go`; `ShipForTest` is the only ship helper
  left.
- Added the ship fake cases the deleted cli tests needed: ask with no screen, a forge error, a failed stash pop,
  conflict keep, conflict switch, sign/grouping callbacks, and a no-screen manual merge.
- Extended `TestShipMergesThenPushesAndSavesState` with checkpoints, a seeded summary, and the "configured mode keeps
  the screen closed" assertion.
- Moved `shipTestConfig` to `ship_resync_test.go` and moved the base-branch refusal test to `publish_test.go`.

## Deleted test replacements

| Deleted from `land_test.go` | Replaced by |
| --- | --- |
| `TestShipRecordsItsOutcomeAndRefreshesTheSummary` | `ship.TestShipMergesThenPushesAndSavesState` (state and summary) and `orchestrate.TestRefreshRunSummaryReplacesOnlyTheShipSection` |
| `TestApplyLandMergesDoneRun` | `ship.TestShipMergesThenPushesAndSavesState`; `cli.TestCommitMergeLandsBranch` for the merge output |
| `TestApplyLandUsesSavedLandOverConfig` | `orchestrate.TestPolicyForSavedShipRecipe` (legacy land reads as a one-step recipe) |
| `TestApplyLandNeverLandsStoppedRun` | `ship.TestShipLeavesAStoppedRunAlone` |
| `TestApplyLandAskWithoutTerminalPrintsCommand` | `ship.TestShipKeepsTheBranchWithoutAScreenForAsk`; `TestCommitMergeUsesTheLandScreen/declines` for the printed land command |
| `TestApplyLandKeepReplaysAndUnlocksBranch` | `ship.TestReplayWritesTheBranchFromCheckpoints`; `orchestrate.TestMaterializeGrouping` for the saved head |
| `TestApplyLandSkipsReplayForRealCommitRun` | `ship.TestReplaySkipsRealCommitsAndMissingWorktrees` |
| `TestCommitMergeOverwritesStaleChangeFiles` | `TestCommitMergeUsesTheLandScreen/accepts`; `ship.TestLandWithAScreenOffersOverwriteThenLands`; `ship.TestGitRepoBackUpMovesAndRestoresTrackedFiles` |
| `TestCommitCheckoutOverwritesStaleChangeFiles` | `ship.TestLandWithAScreenOffersOverwriteThenLands`; `ship.TestGitRepoBackUpMovesAndRestoresTrackedFiles` |
| `TestCommitMergeDeclinedStaleOverwriteKeepsFiles` | `TestCommitMergeUsesTheLandScreen/declines`; `ship.TestShipKeepsTheStepsBeforeABlockedStep` |
| `TestCommitMergeWithoutTerminalRefusesDirtyTree` | `TestCommitMergeWithoutAScreenRefusesTheDirtyTree`; `ship.TestLandWithoutAScreenRefusesADirtyTree` |
| `TestCommitCheckoutWithoutTerminalRefusesFileMainChanged` | `ship.TestLandWithoutAScreenRefusesADirtyTree`; `TestCommitMergeWithoutAScreenRefusesTheDirtyTree` |
| `TestCommitMergeStashesOverlappingCodeEdits` | `ship.TestShipRecoversFromDirtyConflictOnTheScreen`; `ship.TestGitRepoStashesAndRestoresOverlappingEdits` |
| `TestCommitMergeKeepsStashWhenPopConflicts` | `ship.TestShipKeepsTheStashWhenThePopFails` |
| `TestCommitMergeConflictSwitchesToBranchWhenAsked` | `ship.TestLandConflictOffersSwitchAndChecksOut` |
| `TestCommitMergeConflictStaysWhenDeclined` | `ship.TestLandConflictKeepLeavesTheCheckoutAlone` |
| `TestApplyLandScreenChoosesMerge` | `ship.TestLandScreenOffersSignAndGrouping` (screen options and callbacks); `ship.TestLandWithoutAScreenMergesTheGivenMode` |
| `TestApplyLandScreenConfiguredModeLandsWithoutScreen` | `ship.TestShipMergesThenPushesAndSavesState` (now asserts the screen stays closed) |
| `TestApplyLandScreenRecoversFromStaleChangeFiles` | `ship.TestLandWithAScreenOffersOverwriteThenLands`; `TestCommitMergeUsesTheLandScreen/accepts` |
| `TestApplyLandScreenSwitchWarnsAboutFileOnlyMainChanged` | `ship.TestSwitchBlockersSubtractsTheMergePreflight`; `ship.TestBlockedReportsTheRecoveryActions` |
| `TestApplyLandScreenRecoversFromMergeConflict` | `ship.TestLandConflictOffersSwitchAndChecksOut` |
| `TestApplyLandScreenCyclesCommitGrouping` | `ship.TestLandScreenOffersSignAndGrouping` |
| `TestApplyLandScreenSignsAndLandsDeferredCommits` | `ship.TestLandScreenOffersSignAndGrouping`; `ship.TestLandWithAScreenOffersOverwriteThenLands` |
| `TestApplyLandScreenSignsUnsignedRun` | `ship.TestLandScreenOffersSignAndGrouping` (unsigned row) |
| `TestApplyLandScreenOmitsSignForSignedRun` | `ship.TestLandScreenOffersSignAndGrouping` (signed row) |
| `TestCommitSignMergeBlockerReportsSigned` | `TestCommitMergeUsesTheLandScreen/reports a signed branch on a blocker` |
| `TestCloseHintNamesTheNextStep` | `closing.TestNextStepReadsTheConfiguredChangesDir` |
| `TestCloseHintNamesThingsThatExist` | `templates.TestSkillNames` and the existing command-tree tests |
| `TestApplyLandAutoClosedMergesAndCleansUp` | `TestAutoClosedLandingCleansUpAndNamesTheADR` |
| `TestApplyLandAutoClosedCheckoutCleansUpRefs` | `TestAutoClosedLandingCleansUpAndNamesTheADR` (the cleanup print is mode-independent) |
| `TestApplyLandScreenAutoClosedStaleChangeAndKeep` | `TestAutoClosedLandingCleansUpAndNamesTheADR`; `TestCommitMergeUsesTheLandScreen/declines`; `ship.TestLandWithAScreenOffersOverwriteThenLands` |
| `TestApplyLandScreenOpenPRAutoClosedKeepsMainOnMain` | `publish_test.TestPRSinglePublishReplayCleanupAndRevisionAwareBody`; `ship.TestShipSignsThenOpensPR` |
| `TestApplyLandUnattendedPRAndSoftFail` | `ship.TestShipSignsThenOpensPR` (success); `ship.TestShipStopsAtAForgeError` (soft-fail) |
| `TestApplyLandScreenOpensPRForFeatureBranchAfterMerge` | `publish_test.TestPRCurrentUsesInjectedProviderLinks`; `ship` fake forge coverage |
| `TestPublishCurrentBranchRefusesTheBaseBranch` | moved as `publish_test.TestPRCurrentRefusesTheBaseBranch` |
| `TestShipSignsThenMergesWithoutScreen` | `ship.TestShipSignsThenOpensPR`; `ship.TestShipMergesThenPushesAndSavesState` |
| `TestShipSignsThenOpensPR` | `ship.TestShipSignsThenOpensPR` |
| `TestShipRecipeOpensScreenAtBlockingStep` | `ship.TestShipRecoversFromDirtyConflictOnTheScreen`; `ship.TestLandWithAScreenOffersOverwriteThenLands` |
| `TestShipRecipeWithoutTerminalPrintsFinishingCommand` | `ship.TestShipStopsAtBlockedStepWithoutAScreen` (next steps; the printed command is not replaced) |
| `TestShipMergeRefusesMergeCommitWhenBaseMoved` | `ship.TestShipRefusesAMergeThatCannotFastForward` (diverged row) |
| `TestShipMergeRefusesAnotherBaseBranch` | `ship.TestShipRefusesAMergeThatCannotFastForward` (wrong-branch row) |
| `TestShipMergeThenPush` | `ship.TestShipMergesThenPushesAndSavesState` |

## Deviations

- The task named four cli wiring cases. I kept a `--sign --merge` subtest under "commit --merge with a screen" because
  it was the only test of the `commit --sign` flag and the signed state the screen reports.
- I moved `TestPublishCurrentBranchRefusesTheBaseBranch` to `publish_test.go` as
  `TestPRCurrentRefusesTheBaseBranch` instead of deleting it. It tests `publishCurrentBranch`, which is not landing
  wiring, and had no other test.
- Added seven ship tests to cover deleted cases task 6 had missed: ask with no screen, a forge error, a failed stash
  pop, conflict keep, conflict switch, the sign/grouping callbacks, and a no-screen manual merge.
- Extended `TestShipMergesThenPushesAndSavesState` rather than keeping a separate ship summary test.

## Open issues

- `cliForge` has no direct test now that `ShipWithPublishForTest` is gone. `publish_test` covers the publish functions
  it calls and `ship`'s fake covers the `Forge` port, but its label functions and screen PR actions are untested.
- `printRecipeCommands` has no test now. `ship` tests assert `Outcome.Next`; nothing asserts the cli prints the
  `sign:`/`merge:`/`pr:` commands for it.
- Checkout-mode stale overwrite and no-screen dirty-tree refusal share the merge path, but only merge is asserted.
- The auto-closed, stale-change, keep combination is no longer one test.

## Next-phase notes

- Phase 3 is complete. Before closing, decide whether the `cliForge` adapter and `Outcome.Next` rendering need new cli
  tests.
- The ship fake gained `fakeRepo.unstashErr` and `fakeForge.runPRErr`; `fakeRepo.Replay` now reports `opts.Per` and one
  commit for squash.
- `sshSigningKey` and `assertSignedHistory` stay in `land_test.go` for the signed commit subtest.

## Commit

Cut land tests to cli wiring

The recipe, recovery, and adapter cases moved to internal/ship, so the cli file only needs the four wires the design
names. Deleting the screen and publish helpers leaves one ship entry for cli tests.
