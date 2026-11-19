# Ticket 08 - tallyLabelsWith early exit (perf H3)

Zero label rows -> early return before postAuthor/postTags/followGraph/
ListFlagVotesForPost.

Status: implemented — the early exit needs BOTH labels and votes empty (rows can be born from votes alone, ticket 09’s vote join); the vote fetch moved up to the function head with the label fetch.
