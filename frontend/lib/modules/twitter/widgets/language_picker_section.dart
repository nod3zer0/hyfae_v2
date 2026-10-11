import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';
import '../understood_languages_provider.dart';

/// The understood-languages editor as a reusable section (i18n ticket 07
/// seam 4, promoted to a shared widget by ticket 09): the list as
/// removable chips, an add field validated by the same BCP-47 shape the
/// composer chip uses, and an inline invalid-code message. Every change
/// writes straight through to `understoodLanguagesProvider` — the
/// live-apply contract, so the feed re-filters as the reader edits, not
/// after a separate Apply. Two surfaces host this same widget (the feed
/// filter sheet and the settings screen's language sheet): one source of
/// truth, two doors.
class LanguagePickerSection extends ConsumerStatefulWidget {
  const LanguagePickerSection({super.key, this.controller});

  /// Host-owned text controller. The filter sheet passes one it
  /// disposes; other hosts may omit it and this widget creates and
  /// disposes its own.
  final TextEditingController? controller;

  @override
  ConsumerState<LanguagePickerSection> createState() =>
      _LanguagePickerSectionState();
}

class _LanguagePickerSectionState extends ConsumerState<LanguagePickerSection> {
  bool _invalidCode = false;
  TextEditingController? _ownedController;

  TextEditingController get _controller {
    if (widget.controller != null) return widget.controller!;
    return _ownedController ??= TextEditingController();
  }

  @override
  void dispose() {
    _ownedController?.dispose();
    super.dispose();
  }

  Future<void> _add(String raw) async {
    final bool accepted = await ref
        .read(understoodLanguagesProvider.notifier)
        .add(raw);
    if (!mounted) return;
    if (accepted) {
      _controller.clear();
      if (_invalidCode) setState(() => _invalidCode = false);
    } else {
      setState(() => _invalidCode = true);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final List<String> understood =
        ref.watch(understoodLanguagesProvider);

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Text(l10n.filterLanguagesTitle, style: HyfaeText.label),
        const SizedBox(height: HyfaeTokens.space1),
        if (understood.isNotEmpty) ...<Widget>[
          Wrap(
            spacing: HyfaeTokens.space2,
            runSpacing: HyfaeTokens.space1,
            children: <Widget>[
              for (final String lang in understood)
                InputChip(
                  label: Text(lang),
                  onDeleted: () => ref
                      .read(understoodLanguagesProvider.notifier)
                      .remove(lang),
                ),
            ],
          ),
          const SizedBox(height: HyfaeTokens.space2),
        ],
        Row(
          children: <Widget>[
            Expanded(
              child: TextField(
                controller: _controller,
                style: HyfaeText.body,
                decoration: InputDecoration(
                  hintText: l10n.filterLanguagesAddHint,
                  errorText:
                      _invalidCode ? l10n.filterLanguagesInvalidCode : null,
                  isDense: true,
                ),
                onSubmitted: _add,
              ),
            ),
            const SizedBox(width: HyfaeTokens.space2),
            OutlinedButton(
              onPressed: () => _add(_controller.text),
              child: Text(l10n.filterLanguagesAdd),
            ),
          ],
        ),
      ],
    );
  }
}
