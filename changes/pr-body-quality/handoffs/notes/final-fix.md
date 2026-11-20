## Commit

Require mermaid diagram for empty Overview section

An empty Overview section previously hit the generic empty-section check and told the close-out repair turn to write "None.", which violates the close-out contract and fails validation on the next attempt. Reporting the mermaid diagram requirement directly keeps orchestrated close-out repairs on track.
