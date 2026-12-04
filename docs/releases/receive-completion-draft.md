# Guarded receive/output completion

A guarded end-of-turn now archives a batch only when its message names exactly match the output of a completed check in that serve session. An interrupted check leaves the batch held. An ordinary claiming check replays it. The runner cues held mail that the current session’s completion record does not cover.

Guarded remote acknowledgment requires wire v2 on the acknowledgment connection. Upgrade the hub first. An older hub can still report new inbox mail. Its held state is unknown to the runner. Manual and hookless acknowledgment retain their existing behavior.

The receipt assumes unique message names and immutable contents. A legacy sender that resets its sequence counter can violate that assumption. Receive/output completion means the CLI successfully wrote its output and received the terminal response when remote. It does not establish that the host exposed every byte to the model or that the requested work was done.

Held messages replay on each check. This preserves same-turn replies and can exceed the new-mail byte budget. In the round-2 workload, output grew from 10,683 to 53,400 bytes over nine rechecks. A transiently unreadable held file stays in place and its path is reported. Repair it and check again. The existing oversized-file quarantine still applies.
