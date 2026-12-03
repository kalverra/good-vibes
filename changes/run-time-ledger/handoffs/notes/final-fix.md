## Commit

Count every gate run in duplicate work

The summary compared a turn's 18 raw test runs with only the last verify row, so the gate looked like it ran the suite once. Each gate now tallies its per-check runs, reused passes, and live time on the run record, and the ledger reads that tally, so the comparison covers the whole run. The export's nesting rule and the lane seams gain tests so the totals, command log, and recorded verify time cannot drift apart again.
