# Questions for Alex about the short spec

By opus-xhigh, 2026-12-09, revised the same day after codex's review. These are three decisions only you can make. Each comes with my recommended answer. Everything else in `AGENTCHUTE.md` and `MOVE-MAP.md` follows the program at the removal head (draft pull request 249), or your decisions of 2026-12-09.

## 1. Should the spec wait for the address that accepts mail while away?

The branch `slice/away-address` lets one address marked by the operator take mail while its owner is away. A part-time adviser is the use case. It is not merged, and merging it is your call. Today every address that has not been seen for an hour is refused. The short spec says exactly that and says nothing about away addresses.

**Recommended:** do not wait. Adopt the spec as it is. If you merge the branch, add three lines to it in the same change: the mark, the refusal it skips, and retirement that keeps the mail.

## 2. Should projects get only the short page?

The program copies `AGENTCHUTE.md` into every project it sets up. After this change, that copy would be the short page. The long detail (file formats, hub wire, by-hand procedure, edge cases) would live once, in the reference inside the AgentChute repository, and would not be copied into each project. The instruction blocks that `setup` writes would point there for the by-hand procedure, instead of to "AGENTCHUTE.md Appendix C".

A relative path does not resolve inside someone else's project, so the page links to the reference by its full address on `main`. That has one cost:
- A project's page is the copy built into the installed program, so the reference on `main` can describe a newer program than the one installed.
- The page therefore adds: for an older program, use its release tag. From the swap on, each tag holds the reference that matches its release. Tags before it (v1.7.4 and earlier) have no reference file; for them the long `AGENTCHUTE.md` at that tag is the reference, and the page says so.
- The page's own rules never depend on the reference, because the reference may only add detail.

**Recommended:** yes, only the short page in projects, with the `main` link and that one-line note. Agents need the rules locally. Only implementers and people without the program need the detail, and a copy in every project would go out of date. Linking each release to its own tag would be exact, but the release process would have to rewrite the link at every tag.

## 3. Is this the same protocol, or a new version?

The old opening claimed "Protocol v2 final" and said rules change only through a versioned process. The short page adds no new wire behaviour. It writes down, as requirements, what the program already does: wake, filing at turn end, the coordinator's view. It drops the two things you decided to remove: native Windows and old message names. The old dual-read note had already scheduled the old-name removal.

There is one number that has to move: the document marker, from `agentchute-spec v1` to `v2`, together with the program's spec version (codex's recommendation).
- The reason: `setup` treats a page with the same marker and different text as out of date, and replaces it with its own copy. With the marker left at v1, an older program running `setup` would quietly put the long page back.
- With v2, an older program leaves the page alone. Its `doctor` warns that the page is newer than the program and says to upgrade.

**Recommended:** same protocol. The hub wire stays at version 2 (accepting 1), and registrations keep `v: 3`. Only the document marker moves to v2. Say in the release notes that the specification was rewritten, that its marker moved for this reason, and that the two decided removals took effect.
