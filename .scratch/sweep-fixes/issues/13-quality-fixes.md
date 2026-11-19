# Ticket 13 - Code quality (M1-M4)

- M1: delete shelf_list.dart + shelf_provider.dart + 3 l10n keys
- M2: extract shared _ResumeObserver helper (3 copies drift)
- M3: rewrite shared/engine/README.md to match reality
- M4: delete the stacked flagThreshold doc comment (moderation.go:917-953)

Status: implemented — M1 shelf_list.dart + shelf_provider.dart + 3 l10n keys deleted (regen ran); M2 shared AppResumeObserver/observeAppResume (dm notifier + thread controller + notifications unified, debugPrint-on-failure kept); M3 README notification-ownership paragraph rewritten to the per-surface reality; M4 retired flagThreshold/tallyRow comment blocks deleted (one doc each remains).
